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

	// runner -> where they were in the last minute, also if those points are used or lost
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
		recent[runner] = slices.Clone(lastMinute(line)) // so the older points can be freed
	}
	points = slices.DeleteFunc(points, saved.isGone)
	return &groupState{Group: group, Map: saved, Lines: segregatePointsByUser(points), Recent: recent, Jumped: map[string]jump{}}, nil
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
 2. If the runner has closed a loop, the land inside it is theirs.

It returns true if the map has changed and must be saved.
*/
func (s *groupState) addPoint(point dtoschema.LiveLinesData, config RunProcessorConfig, log *zap.Logger) bool {
	runner := point.Sender
	if recent := s.Recent[runner]; len(recent) == 0 || point.Time.After(recent[len(recent)-1].Time) {
		s.Recent[runner] = lastMinute(append(recent, point))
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
		line = slices.Insert(line, at, point)
		s.Lines[runner] = line
	}
	s.Changed = true

	mapChanged := false
	if at > 0 {
		for _, other := range crossedRunners(line[at-1], line[at], s.Lines, s.Map.Polygons) {
			if sideBySide(s.Recent[runner], s.Recent[other], point.Time, config) {
				continue // GPS is not exact, so the lines of friends who run together keep crossing
			}
			trail := s.Lines[other]
			s.Map.Lost[other] = trail[len(trail)-1].Time
			delete(s.Lines, other)
			log.Info("Trail was crossed", zap.String("runner", other), zap.String("by", runner))
			mapChanged = true
		}
	}

	// Only this runner has moved, so only this runner can have closed a loop
	_, closed, err := closeLines(map[string][]dtoschema.LiveLinesData{runner: line}, s.Map.Polygons, config)
	if err != nil {
		log.Error("Failed to find loops", zap.Error(err))
	}
	span, ok := closed[runner]
	if !ok {
		return s.trimLine(runner) || mapChanged
	}

	_, polygons, err := processData(line, s.Map.Polygons, config)
	if err != nil {
		log.Error("Skipping a loop that could not be processed", zap.Error(err))
	} else {
		s.Map.Polygons = polygons
	}
	s.Map.Used[runner] = addSpan(s.Map.Used[runner], span)
	s.Lines[runner] = slices.DeleteFunc(line, s.Map.isGone)
	return true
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
