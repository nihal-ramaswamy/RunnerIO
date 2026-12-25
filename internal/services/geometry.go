package services

import (
	"math"

	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/peterstace/simplefeatures/geom"
)

const earthRadius = 6371008.8 // metres

func toRing(coords []dtoschema.CoordinateStruct) geom.LineString {
	xys := []float64{}
	for _, c := range coords {
		xys = append(xys, c.X, c.Y)
	}
	xys = append(xys, coords[0].X, coords[0].Y) // the library wants the ring closed
	return geom.NewLineStringXY(xys...)
}

func fromRing(ring geom.LineString) []dtoschema.CoordinateStruct {
	coords := []dtoschema.CoordinateStruct{}
	seq := ring.Coordinates()
	for i := 0; i < seq.Length()-1; i++ { // skip the repeated last point
		xy := seq.GetXY(i)
		coords = append(coords, dtoschema.CoordinateStruct{X: xy.X, Y: xy.Y})
	}
	return coords
}

func toPolygon(p dtoschema.PolygonData) geom.Polygon {
	if len(p.Coords) == 0 {
		return geom.Polygon{}
	}
	rings := []geom.LineString{toRing(p.Coords)}
	for _, hole := range p.Holes {
		rings = append(rings, toRing(hole))
	}
	return geom.NewPolygon(rings)
}

// A cut can leave zero, one or many pieces. Each piece becomes its own PolygonData.
func toPolygonData(g geom.Geometry, old dtoschema.PolygonData) []dtoschema.PolygonData {
	pieces := []dtoschema.PolygonData{}
	for _, part := range g.Dump() {
		if !part.IsPolygon() || part.IsEmpty() {
			continue
		}
		polygon := part.MustAsPolygon()
		piece := dtoschema.PolygonData{
			Runner: old.Runner,
			Time:   old.Time,
			Coords: fromRing(polygon.ExteriorRing()),
		}
		for i := 0; i < polygon.NumInteriorRings(); i++ {
			piece.Holes = append(piece.Holes, fromRing(polygon.InteriorRingN(i)))
		}
		if areaInSquareMetres(piece) < 1 {
			continue // crumbs left by GPS wobble
		}
		pieces = append(pieces, piece)
	}
	return pieces
}

// toShape returns everything the polygon's line encloses, even if the line crosses itself.
func toShape(p dtoschema.PolygonData) (geom.Geometry, error) {
	polygon := toPolygon(p)
	if polygon.Validate() == nil {
		return polygon.AsGeometry(), nil
	}

	// The line crosses itself. Widen it by about 1 cm, fill it in, and take the 1 cm off again.
	const cm = 1e-7 // degrees
	mitre := geom.BufferJoinStyleMitre(2)
	wide, err := geom.Buffer(toRing(p.Coords).AsGeometry(), cm, mitre)
	if err != nil {
		return geom.Geometry{}, err
	}
	filled := []geom.Geometry{}
	for _, part := range wide.Dump() {
		filled = append(filled, geom.NewPolygon([]geom.LineString{part.MustAsPolygon().ExteriorRing()}).AsGeometry())
	}
	all, err := geom.UnionMany(filled)
	if err != nil {
		return geom.Geometry{}, err
	}
	return geom.Buffer(all, -cm, mitre)
}

// addLoop gives the loop's land to its runner and takes it from everyone else.
func addLoop(polygons []dtoschema.PolygonData, loop dtoschema.PolygonData) ([]dtoschema.PolygonData, error) {
	shape, err := toShape(loop)
	if err != nil {
		return nil, err
	}

	result := []dtoschema.PolygonData{}
	mine := []geom.Geometry{shape}
	for _, old := range polygons {
		oldShape, err := toShape(old)
		if err != nil {
			return nil, err
		}
		if old.Runner == loop.Runner {
			mine = append(mine, oldShape)
			continue
		}
		left, err := geom.Difference(oldShape, shape)
		if err != nil {
			return nil, err
		}
		result = append(result, toPolygonData(left, old)...)
	}

	merged, err := geom.UnionMany(mine)
	if err != nil {
		return nil, err
	}
	return append(result, toPolygonData(merged, loop)...), nil
}

// addLoops does the same for more loops, the oldest first.
func addLoops(polygons, loops []dtoschema.PolygonData) ([]dtoschema.PolygonData, error) {
	for _, loop := range loops {
		var err error
		polygons, err = addLoop(polygons, loop)
		if err != nil {
			return nil, err
		}
	}
	return polygons, nil
}

// areaInSquareMetres treats X as latitude and Y as longitude.
func areaInSquareMetres(p dtoschema.PolygonData) float64 {
	return toPolygon(p).Area(geom.WithTransform(equalArea))
}

// equalArea returns a point in metres, on a map that is out of shape but where every area is right.
func equalArea(c geom.XY) geom.XY {
	return geom.XY{
		X: earthRadius * c.Y * math.Pi / 180,
		Y: earthRadius * math.Sin(c.X*math.Pi/180),
	}
}
