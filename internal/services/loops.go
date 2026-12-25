package services

import (
	"math"
	"slices"
	"time"

	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/peterstace/simplefeatures/geom"
)

const cm = 1e-7 // about 1 cm, in degrees

// usedSpan is a stretch of a runner's line that a loop has used up.
// The points at From and To stay in the line, so what is left still joins up.
type usedSpan struct {
	From time.Time `bson:"from"`
	To   time.Time `bson:"to"`
}

func (s usedSpan) contains(t time.Time) bool {
	return t.After(s.From) && t.Before(s.To)
}

// addSpan adds a span and drops the older ones that it covers.
func addSpan(spans []usedSpan, span usedSpan) []usedSpan {
	spans = slices.DeleteFunc(spans, func(s usedSpan) bool {
		return !s.From.Before(span.From) && !s.To.After(span.To)
	})
	return append(spans, span)
}

// closeLines finds the loops that have just closed, and the part of each line they used up.
func closeLines(
	lines map[string][]dtoschema.LiveLinesData,
	polygons []dtoschema.PolygonData,
	config RunProcessorConfig) ([]dtoschema.PolygonData, map[string]usedSpan, error) {
	loops := []dtoschema.PolygonData{}
	used := make(map[string]usedSpan)

	for runner, line := range lines {
		if len(line) < 2 {
			continue
		}
		found, span, err := closeLine(line, nil, polygons, config)
		if err != nil {
			return nil, nil, err
		}
		if len(found) > 0 {
			loops = append(loops, found...)
			used[runner] = span
		}
	}
	return loops, used, nil
}

// closeLine does the same for one line of at least 2 points. The grid of that line makes it quick, and may be nil.
func closeLine(
	line []dtoschema.LiveLinesData,
	grid *lineGrid,
	polygons []dtoschema.PolygonData,
	config RunProcessorConfig) ([]dtoschema.PolygonData, usedSpan, error) {
	last := line[len(line)-1]
	// Back at an earlier point of the line, or back at the runner's own land
	if loop, ok := findLoop(line, grid, config); ok {
		return []dtoschema.PolygonData{dtoschema.ToPolygonData(&loop)}, usedSpan{From: loop[0].Time, To: last.Time}, nil
	}
	found, start, err := homeLoops(line, polygons, config)
	return found, usedSpan{From: start.Time, To: last.Time}, err
}

// findLoop checks if the newest point is back at any earlier point of the line.
func findLoop(line []dtoschema.LiveLinesData, grid *lineGrid, config RunProcessorConfig) ([]dtoschema.LiveLinesData, bool) {
	last := line[len(line)-1]
	starts := []int{}
	if grid != nil {
		starts = grid.loopStarts()
	} else {
		for i := range line {
			starts = append(starts, i)
		}
	}
	for _, i := range starts {
		if config.DistanceFunc(line[i].X, line[i].Y, last.X, last.Y) > config.MetersThresholdForCycle {
			continue
		}
		loop := line[i:]
		if !isFar(loop, config) {
			return nil, false // the runner has not been anywhere since, so no later start can work either
		}
		if IsCycle(&loop, &config) && isWide(dtoschema.ToPolygonData(&loop), config) {
			return loop, true
		}
	}
	return nil, false
}

// isFar checks if any point is far enough from the last one.
func isFar(line []dtoschema.LiveLinesData, config RunProcessorConfig) bool {
	last := line[len(line)-1]
	return slices.ContainsFunc(line, func(p dtoschema.LiveLinesData) bool {
		return config.DistanceFunc(p.X, p.Y, last.X, last.Y) >= config.MinLoopDistanceMeters
	})
}

// isWide is false for a runner going up and down the same street.
func isWide(loop dtoschema.PolygonData, config RunProcessorConfig) bool {
	length := 0.0
	for i, a := range loop.Coords {
		b := loop.Coords[(i+1)%len(loop.Coords)]
		length += config.DistanceFunc(a.X, a.Y, b.X, b.Y)
	}
	return areaInSquareMetres(loop) > length/2*config.MetersThresholdForCycle
}

// homeLoops checks if the newest point is back at the edge of the runner's own land, or inside it.
// If it is, it returns the ground between that land and the line, and the point where the line left the land.
func homeLoops(
	line []dtoschema.LiveLinesData,
	polygons []dtoschema.PolygonData,
	config RunProcessorConfig) ([]dtoschema.PolygonData, dtoschema.LiveLinesData, error) {
	last := line[len(line)-1]
	land := []geom.Polygon{}
	shapes := []geom.Geometry{}
	for _, polygon := range polygons {
		if polygon.Runner == last.Sender && len(polygon.Coords) > 0 {
			land = append(land, toPolygon(polygon))
			shapes = append(shapes, toPolygon(polygon).AsGeometry())
		}
	}

	end, ok := nearestLand(last, land, config)
	if !ok {
		return nil, last, nil
	}

	// Only the part since the runner was last at their land matters
	left := len(line) - 2
	start, ok := nearestLand(line[left], land, config)
	for left > 0 && !ok {
		left--
		start, ok = nearestLand(line[left], land, config)
	}
	if !ok {
		return nil, last, nil // the line did not start at their land, so there is no ring
	}

	// Join both ends of the trail to the land
	xys := []float64{start.X, start.Y}
	for _, p := range line[left:] {
		xys = append(xys, p.X, p.Y)
	}
	xys = append(xys, end.X, end.Y)
	trail, err := geom.Buffer(geom.NewLineStringXY(xys...).AsGeometry(), 2*cm)
	if err != nil {
		return nil, last, err
	}
	all, err := geom.UnionMany(append(shapes, trail))
	if err != nil {
		return nil, last, err
	}

	// The trail and the land together form a ring. The ground inside that ring is won.
	loops := []dtoschema.PolygonData{}
	for _, part := range all.Dump() {
		ring := part.MustAsPolygon()
		for i := 0; i < ring.NumInteriorRings(); i++ {
			gap := geom.NewPolygon([]geom.LineString{ring.InteriorRingN(i)}).AsGeometry()
			if !geom.Intersects(gap, trail) {
				continue // this hole was there before
			}
			gap, err = geom.Buffer(gap, 4*cm)
			if err != nil {
				return nil, last, err
			}
			for _, loop := range toPolygonData(gap, dtoschema.PolygonData{Runner: last.Sender, Time: last.Time}) {
				if isWide(loop, config) {
					loops = append(loops, loop)
				}
			}
		}
	}
	return loops, line[left], nil
}

// nearestLand returns the closest place on the runner's land, if it is within the closing distance.
func nearestLand(p dtoschema.LiveLinesData, land []geom.Polygon, config RunProcessorConfig) (geom.XY, bool) {
	point := geom.XY{X: p.X, Y: p.Y}
	nearest, best := point, math.Inf(1)
	for _, polygon := range land {
		if geom.Intersects(polygon.AsGeometry(), geom.NewPointXY(p.X, p.Y).AsGeometry()) {
			return point, true
		}
		for _, ring := range polygon.DumpRings() {
			seq := ring.Coordinates()
			for i := 1; i < seq.Length(); i++ {
				edge := nearestOnEdge(point, seq.GetXY(i-1), seq.GetXY(i))
				distance := config.DistanceFunc(p.X, p.Y, edge.X, edge.Y)
				if distance < best {
					nearest, best = edge, distance
				}
			}
		}
	}
	return nearest, best <= config.MetersThresholdForCycle
}

// nearestOnEdge returns the point between a and b that is closest to p.
func nearestOnEdge(p, a, b geom.XY) geom.XY {
	shrink := math.Cos(p.X * math.Pi / 180) // a degree of longitude is shorter away from the equator
	dx, dy := b.X-a.X, (b.Y-a.Y)*shrink
	if dx == 0 && dy == 0 {
		return a
	}
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*shrink*dy) / (dx*dx + dy*dy)
	t = max(0, min(1, t))
	return geom.XY{X: a.X + t*(b.X-a.X), Y: a.Y + t*(b.Y-a.Y)}
}
