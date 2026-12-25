package services

import (
	"slices"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/peterstace/simplefeatures/geom"
)

// crossedRunners returns the runners whose unfinished trail is crossed by the step from a to b.
// The part of a line that is inside the runner's own land is not a trail, so crossing it does nothing.
// Neither does crossing a part that is newer than b. The runner of b was there first, and b only arrived late.
func crossedRunners(
	a, b dtoschema.LiveLinesData,
	lines map[string][]dtoschema.LiveLinesData,
	polygons []dtoschema.PolygonData) []string {
	crossed := []string{}
	if a.X == b.X && a.Y == b.Y {
		return crossed // standing still
	}
	for runner, line := range lines {
		if runner == b.Sender {
			continue
		}
		for i := 1; i < len(line) && !line[i].Time.After(b.Time); i++ {
			at, ok := crossing(toXY(a), toXY(b), toXY(line[i-1]), toXY(line[i]))
			if ok && !isOwnLand(at, runner, polygons) {
				crossed = append(crossed, runner)
				break
			}
		}
	}
	return crossed
}

func toXY(p dtoschema.LiveLinesData) geom.XY {
	return geom.XY{X: p.X, Y: p.Y}
}

// crossing returns the place where the step from a to b meets the step from c to d.
func crossing(a, b, c, d geom.XY) (geom.XY, bool) {
	// Most steps are far apart, and this is quick
	if max(a.X, b.X) < min(c.X, d.X) || max(c.X, d.X) < min(a.X, b.X) ||
		max(a.Y, b.Y) < min(c.Y, d.Y) || max(c.Y, d.Y) < min(a.Y, b.Y) {
		return geom.XY{}, false
	}
	shared, err := geom.Intersection(
		geom.NewLineStringXY(a.X, a.Y, b.X, b.Y).AsGeometry(),
		stepGeometry(c, d))
	if err != nil || shared.IsEmpty() {
		return geom.XY{}, false
	}
	return shared.Centroid().XY()
}

// stepGeometry is a point if the runner stood still, because a line needs two different points.
func stepGeometry(a, b geom.XY) geom.Geometry {
	if a == b {
		return geom.NewPointXY(a.X, a.Y).AsGeometry()
	}
	return geom.NewLineStringXY(a.X, a.Y, b.X, b.Y).AsGeometry()
}

func isOwnLand(at geom.XY, runner string, polygons []dtoschema.PolygonData) bool {
	point := geom.NewPointXY(at.X, at.Y).AsGeometry()
	for _, polygon := range polygons {
		if polygon.Runner == runner && geom.Intersects(toPolygon(polygon).AsGeometry(), point) {
			return true
		}
	}
	return false
}

// recentPoints drops the points that are more than RECENT_MINUTES older than the last one.
func recentPoints(line []dtoschema.LiveLinesData) []dtoschema.LiveLinesData {
	last := line[len(line)-1].Time
	first := slices.IndexFunc(line, func(p dtoschema.LiveLinesData) bool {
		return last.Sub(p.Time) <= constants.RECENT_MINUTES*time.Minute
	})
	return line[first:]
}

// sideBySide checks if two runners are moving along together. They are close to each other now, and they
// already were TOGETHER_SECONDS ago. Someone who cuts across was still further away at that time.
func sideBySide(a, b []dtoschema.LiveLinesData, now time.Time, config RunProcessorConfig) bool {
	const lookBack = constants.TOGETHER_SECONDS * time.Second
	if len(a) == 0 || len(b) == 0 || now.Sub(b[len(b)-1].Time) > lookBack {
		return false // nobody knows where the other runner is now
	}

	// Just after the start there is less to look back on
	before := now.Add(-lookBack)
	for _, first := range []time.Time{a[0].Time, b[0].Time} {
		if first.After(before) {
			before = first
		}
	}
	for _, at := range []time.Time{now, before} {
		p, q := placeAt(a, at), placeAt(b, at)
		if config.DistanceFunc(p.X, p.Y, q.X, q.Y) > constants.TOGETHER_METERS {
			return false
		}
	}
	return true
}

// placeAt returns where a runner was at a time between two of their points.
func placeAt(line []dtoschema.LiveLinesData, at time.Time) geom.XY {
	i := slices.IndexFunc(line, func(p dtoschema.LiveLinesData) bool { return !p.Time.Before(at) })
	if i == -1 {
		return toXY(line[len(line)-1])
	}
	if i == 0 {
		return toXY(line[0])
	}
	a, b := line[i-1], line[i]
	part := float64(at.Sub(a.Time)) / float64(b.Time.Sub(a.Time))
	return geom.XY{X: a.X + part*(b.X-a.X), Y: a.Y + part*(b.Y-a.Y)}
}
