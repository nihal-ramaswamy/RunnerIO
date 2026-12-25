package services

import (
	"math"
	"slices"
	"testing"

	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
)

// squareLoop returns a closed loop with corners (x1, y1) and (x2, y2)
func squareLoop(runner string, x1, y1, x2, y2 float64) dtoschema.PolygonData {
	return dtoschema.PolygonData{
		Runner: runner,
		Coords: []dtoschema.CoordinateStruct{
			{X: x1, Y: y1},
			{X: x2, Y: y1},
			{X: x2, Y: y2},
			{X: x1, Y: y2},
			{X: x1, Y: y1},
		},
	}
}

func TestAddLoop(t *testing.T) {
	tests := []struct {
		name  string
		loops []dtoschema.PolygonData // in the order they were run
		areas map[string][]float64    // runner -> area of each piece, smallest first
		holes map[string]int          // runner -> number of holes
	}{
		{
			name:  "same loop twice",
			loops: []dtoschema.PolygonData{squareLoop("nihal", 0, 0, 10, 10), squareLoop("nihal", 0, 0, 10, 10)},
			areas: map[string][]float64{"nihal": {100}},
		},
		{
			name:  "overlapping own loop is merged",
			loops: []dtoschema.PolygonData{squareLoop("nihal", 0, 0, 10, 10), squareLoop("nihal", 5, 5, 15, 15)},
			areas: map[string][]float64{"nihal": {175}},
		},
		{
			name:  "another runner takes a corner",
			loops: []dtoschema.PolygonData{squareLoop("nihal", 0, 0, 10, 10), squareLoop("nihal1", 5, 5, 15, 15)},
			areas: map[string][]float64{"nihal": {75}, "nihal1": {100}},
		},
		{
			name:  "a strip across the middle leaves two pieces",
			loops: []dtoschema.PolygonData{squareLoop("nihal", 0, 0, 10, 10), squareLoop("nihal1", 4, -2, 6, 12)},
			areas: map[string][]float64{"nihal": {40, 40}, "nihal1": {28}},
		},
		{
			name:  "a loop inside leaves a hole",
			loops: []dtoschema.PolygonData{squareLoop("nihal", 0, 0, 10, 10), squareLoop("nihal1", 3, 3, 7, 7)},
			areas: map[string][]float64{"nihal": {84}, "nihal1": {16}},
			holes: map[string]int{"nihal": 1},
		},
		{
			name:  "fully covered land is removed",
			loops: []dtoschema.PolygonData{squareLoop("nihal", 3, 3, 7, 7), squareLoop("nihal1", 0, 0, 10, 10)},
			areas: map[string][]float64{"nihal1": {100}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			polygons := []dtoschema.PolygonData{}
			for _, loop := range test.loops {
				var err error
				polygons, err = addLoop(polygons, loop)
				if err != nil {
					t.Fatalf("Failed to add loop: %s", err)
				}
			}

			areas := map[string][]float64{}
			holes := map[string]int{}
			for _, polygon := range polygons {
				areas[polygon.Runner] = append(areas[polygon.Runner], toPolygon(polygon).Area())
				holes[polygon.Runner] += len(polygon.Holes)
			}

			if len(areas) != len(test.areas) {
				t.Errorf("Expected areas %v, got %v", test.areas, areas)
			}
			for runner, expected := range test.areas {
				slices.Sort(areas[runner])
				if !slices.EqualFunc(areas[runner], expected, func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }) {
					t.Errorf("Expected areas %v for runner %v, got %v", expected, runner, areas[runner])
				}
				if holes[runner] != test.holes[runner] {
					t.Errorf("Expected %v holes for runner %v, got %v", test.holes[runner], runner, holes[runner])
				}
			}
		})
	}
}
