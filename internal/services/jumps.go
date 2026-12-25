package services

import (
	"math"
	"slices"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
)

// jump is a runner who suddenly seems to be somewhere else. It is nearly always a wrong GPS reading.
type jump struct {
	first, last dtoschema.LiveLinesData
}

/*
accepts checks if a runner can have run to this point from the points around it.
A point that is too far away is ignored, and the next one is compared with the last good one again.

If the points stay in the new place, the runner really is there. They start a new line there,
because the old one would get a straight piece that nobody ran.

mapChanged is true if the old line was dropped, and the map must be saved.
*/
func (s *groupState) accepts(point dtoschema.LiveLinesData, config RunProcessorConfig) (ok, mapChanged bool) {
	runner := point.Sender
	recent := s.Recent[runner]
	if len(recent) == 0 {
		return true, false
	}
	next := slices.IndexFunc(recent, func(p dtoschema.LiveLinesData) bool { return p.Time.After(point.Time) })
	switch {
	case next == 0:
		// Older than that, and there is nothing to compare it with
		inTime := recent[len(recent)-1].Time.Sub(point.Time) <= time.Minute
		return inTime && canRun(point, recent[0], config), false
	case next > 0:
		return canRun(recent[next-1], point, config) && canRun(point, recent[next], config), false
	case canRun(recent[len(recent)-1], point, config):
		delete(s.Jumped, runner)
		return true, false
	}

	jumped, before := s.Jumped[runner]
	if !before || !point.Time.After(jumped.last.Time) || !canRun(jumped.last, point, config) {
		jumped.first = point
	}
	jumped.last = point
	s.Jumped[runner] = jumped
	if jumped.last.Time.Sub(jumped.first.Time) < constants.NEW_PLACE_SECONDS*time.Second {
		return false, false
	}

	s.Map.Lost[runner] = recent[len(recent)-1].Time
	s.setLine(runner, nil)
	delete(s.Recent, runner)
	delete(s.Jumped, runner)
	return true, true
}

// canRun checks if someone can get from a to b in the time between them.
func canRun(a, b dtoschema.LiveLinesData, config RunProcessorConfig) bool {
	seconds := math.Abs(b.Time.Sub(a.Time).Seconds())
	return config.DistanceFunc(a.X, a.Y, b.X, b.Y) <=
		seconds*constants.MAX_METERS_PER_SECOND+constants.JUMP_TOLERANCE_METERS
}

// trimLine drops the oldest points of a line that is too long. It returns true if the map must be saved.
func (s *groupState) trimLine(runner string) bool {
	line := s.Lines[runner]
	if len(line) <= constants.MAX_LINE_POINTS {
		return false
	}
	// Drop some more, so this does not happen again for the next point
	drop := len(line) - constants.MAX_LINE_POINTS*9/10
	s.Map.Lost[runner] = line[drop-1].Time
	s.setLine(runner, slices.Clone(line[drop:]))
	return true
}
