package services

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.mongodb.org/mongo-driver/mongo"
	"go.uber.org/zap"
)

// groupState is everything about one game. The engine keeps it in memory, so a new point does not
// have to load all the older ones again. MongoDB always has the same data, for when the engine restarts.
type groupState struct {
	Group dtoschema.RunnerGroupSchema
	Map   groupMap
	Lines map[string][]dtoschema.LiveLinesData // runner -> points that are not used or lost, oldest first

	// runner -> the grid of their line, or nothing if it must be made again because the line changed
	Grids map[string]*lineGrid

	// runner -> where they were in the last RECENT_MINUTES, also if those points are used or lost
	Recent map[string][]dtoschema.LiveLinesData
	// runner -> the ignored points since they jumped to a new place
	Jumped map[string]jump

	Changed  bool // since the cached map was last updated
	LastUsed time.Time
}

func loadGroupState(ctx context.Context, mongoClient *mongo.Client, group dtoschema.RunnerGroupSchema, log *zap.Logger) (*groupState, error) {
	saved, err := loadGroupMap(ctx, constants.RUNNER_POLYGON_COLLECTION, mongoClient, group.GroupCode)
	if err != nil {
		return nil, fmt.Errorf("Failed to get polygon data from mongo: %s", err)
	}
	points, err := getLiveLinesDataFromMongo(ctx, mongoClient, group.GroupCode, log)
	if err != nil {
		return nil, fmt.Errorf("Failed to get live lines data from mongo: %s", err)
	}
	recent := segregatePointsByUser(points)
	for runner, line := range recent {
		recent[runner] = slices.Clone(recentPoints(line)) // so the older points can be freed
	}
	points = slices.DeleteFunc(points, saved.isGone)
	return &groupState{Group: group, Map: saved, Lines: segregatePointsByUser(points), Grids: map[string]*lineGrid{}, Recent: recent, Jumped: map[string]jump{}}, nil
}

// isGone checks if a loop has used the point up, or if it was part of a trail that was lost.
func (m *groupMap) isGone(p dtoschema.LiveLinesData) bool {
	if lost, ok := m.Lost[p.Sender]; ok && !p.Time.After(lost) {
		return true
	}
	return slices.ContainsFunc(m.Used[p.Sender], func(s usedSpan) bool { return s.contains(p.Time) })
}

/*
addPoint adds a runner's newest point.
 1. Anyone whose unfinished trail the runner has just crossed loses that trail, unless the two are side by side.
    Points of a phone that was offline arrive late. They only cross what was already there at that time.
 2. If the runner has closed a loop, the land inside it is theirs.

It returns true if the map has changed and must be saved.
*/
func (s *groupState) addPoint(point dtoschema.LiveLinesData, config RunProcessorConfig, log *zap.Logger) bool {
	runner := point.Sender
	if recent := s.Recent[runner]; len(recent) == 0 || point.Time.After(recent[len(recent)-1].Time) {
		s.Recent[runner] = recentPoints(append(recent, point))
	}
	if s.Map.isGone(point) {
		return false
	}

	line := s.Lines[runner]
	// Points nearly always arrive in order, so this is nearly always the end of the line
	at := len(line)
	for at > 0 && line[at-1].Time.After(point.Time) {
		at--
	}
	// The point is already there if it came straight from MongoDB, or if it was sent twice
	if at > 0 && line[at-1].Time.Equal(point.Time) {
		at--
	} else {
		atEnd := at == len(line)
		line = slices.Insert(line, at, point)
		if grid, ok := s.Grids[runner]; ok && atEnd {
			s.Lines[runner] = line
			grid.add(point)
		} else {
			s.setLine(runner, line)
		}
	}
	s.Changed = true

	mapChanged := false
	if at > 0 {
		for _, other := range crossedRunners(line[at-1], line[at], s.Lines, s.Map.Polygons) {
			if sideBySide(s.Recent[runner], s.Recent[other], point.Time, config) {
				continue // GPS is not exact, so the lines of friends who run together keep crossing
			}
			if s.Recent[other][0].Time.After(point.Time) {
				continue // so late that nobody knows if the two were side by side
			}
			s.loseTrail(other, point.Time)
			log.Info("Trail was crossed", zap.String("runner", other), zap.String("by", runner))
			mapChanged = true
		}
	}

	// Only this runner has moved, so only this runner can have closed a loop
	if len(line) < 2 {
		return mapChanged
	}
	if s.Grids[runner] == nil {
		s.Grids[runner] = newLineGrid(line, config)
	}
	loops, span, err := closeLine(line, s.Grids[runner], s.Map.Polygons, config)
	if err != nil {
		log.Error("Failed to find loops", zap.Error(err))
	}
	if err != nil || len(loops) == 0 {
		return s.trimLine(runner) || mapChanged
	}

	polygons, err := addLoops(s.Map.Polygons, loops)
	if err != nil {
		log.Error("Skipping a loop that could not be processed", zap.Error(err))
	} else {
		s.Map.Polygons = polygons
	}
	s.Map.Used[runner] = addSpan(s.Map.Used[runner], span)
	s.setLine(runner, slices.DeleteFunc(line, s.Map.isGone))
	return true
}

// setLine replaces a line. Its grid is made again when it is needed.
func (s *groupState) setLine(runner string, line []dtoschema.LiveLinesData) {
	delete(s.Grids, runner)
	if len(line) == 0 {
		delete(s.Lines, runner)
		return
	}
	s.Lines[runner] = line
}

// loseTrail drops the trail of a runner up to the given time. What they ran after that is a new trail.
func (s *groupState) loseTrail(runner string, until time.Time) {
	line := s.Lines[runner]
	left := slices.IndexFunc(line, func(p dtoschema.LiveLinesData) bool { return p.Time.After(until) })
	if left == -1 {
		s.Map.Lost[runner] = line[len(line)-1].Time
		s.setLine(runner, nil)
		return
	}
	s.Map.Lost[runner] = line[left-1].Time
	s.setLine(runner, slices.Clone(line[left:]))
}

// ranking returns every member of the group, largest area first.
func (s *groupState) ranking() []dtoschema.RunnerScore {
	areas := areaByRunner(s.Map.Polygons)
	ranking := []dtoschema.RunnerScore{}
	for _, member := range s.Group.Members {
		ranking = append(ranking, dtoschema.RunnerScore{Runner: member, Area: areas[member]})
	}
	slices.SortStableFunc(ranking, func(a, b dtoschema.RunnerScore) int {
		switch {
		case a.Area > b.Area:
			return -1
		case a.Area < b.Area:
			return 1
		default:
			return strings.Compare(a.Runner, b.Runner)
		}
	})
	return ranking
}

// response is the live map that phones draw.
func (s *groupState) response(now time.Time) dtoschema.RunnerResponse {
	runners := []string{}
	for runner := range s.Lines {
		runners = append(runners, runner)
	}
	slices.Sort(runners)

	response := dtoschema.RunnerResponse{
		Game:      s.Group.GameInfo(now),
		Polygons:  append([]dtoschema.PolygonData{}, s.Map.Polygons...),
		LiveLines: []dtoschema.LiveLinesData{},
	}
	for _, runner := range runners {
		response.LiveLines = append(response.LiveLines, s.Lines[runner]...)
	}
	return response
}
