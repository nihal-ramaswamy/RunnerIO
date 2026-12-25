package services

import (
	"testing"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
)

const metre = 1 / 111195.0 // in degrees, close to the equator

// lineInMetres returns a line that starts at (0, 0) degrees, with a point every 10 seconds
func lineInMetres(points ...[2]float64) []dtoschema.LiveLinesData {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	line := []dtoschema.LiveLinesData{}
	for i, p := range points {
		line = append(line, dtoschema.LiveLinesData{
			X:      p[0] * metre,
			Y:      p[1] * metre,
			Sender: "nihal",
			Time:   start.Add(time.Duration(i) * 10 * time.Second),
		})
	}
	return line
}

func TestCloseLines(t *testing.T) {
	config := RunProcessorConfig{
		DistanceFunc:            distance,
		DoSecondsForCycleCheck:  true,
		NumSecondsForCycle:      10,
		MetersThresholdForCycle: 5,
		MinLoopDistanceMeters:   constants.MIN_LOOP_DISTANCE_METERS,
	}
	// The runner's land in the last tests is a 100 m square
	land := []dtoschema.PolygonData{squareLoop("nihal", 0, 0, 100*metre, 100*metre)}
	otherLand := []dtoschema.PolygonData{squareLoop("nihal1", 0, 0, 100*metre, 100*metre)}

	tests := []struct {
		name string
		line []dtoschema.LiveLinesData
		land []dtoschema.PolygonData
		area float64 // new land in square metres, 0 if no loop closes
		from int     // the points between this one and the last are used up
	}{
		{"back at the start", lineInMetres([2]float64{0, 0}, [2]float64{50, 0}, [2]float64{50, 50}, [2]float64{0, 50}, [2]float64{0, 0}), nil, 2500, 0},
		{"partway along the line keeps the street before it", lineInMetres([2]float64{-200, 0}, [2]float64{-100, 0}, [2]float64{0, 0}, [2]float64{50, 0}, [2]float64{50, 50}, [2]float64{0, 50}, [2]float64{0, 0}), nil, 2500, 2},
		{"standing still", lineInMetres([2]float64{0, 0}, [2]float64{3, 0}, [2]float64{0, 3}, [2]float64{2, 2}, [2]float64{0, 1}), nil, 0, 0},
		{"up and back on the same street", lineInMetres([2]float64{0, 0}, [2]float64{100, 0}, [2]float64{200, 0}, [2]float64{100, 2}, [2]float64{0, 2}), nil, 0, 0},
		{"back inside own land", lineInMetres([2]float64{90, 10}, [2]float64{150, 10}, [2]float64{150, 90}, [2]float64{90, 90}), land, 4000, 0},
		{"back at the edge of own land", lineInMetres([2]float64{100, 10}, [2]float64{150, 10}, [2]float64{150, 90}, [2]float64{100, 90}), land, 4000, 0},
		{"4 m short of the edge of own land", lineInMetres([2]float64{104, 10}, [2]float64{150, 10}, [2]float64{150, 90}, [2]float64{104, 90}), land, 4000, 0},
		{"8 m short of the edge of own land", lineInMetres([2]float64{100, 10}, [2]float64{150, 10}, [2]float64{150, 90}, [2]float64{108, 90}), land, 0, 0},
		{"back at the edge of another runner's land", lineInMetres([2]float64{100, 10}, [2]float64{150, 10}, [2]float64{150, 90}, [2]float64{100, 90}), otherLand, 0, 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			lines := map[string][]dtoschema.LiveLinesData{"nihal": test.line}
			loops, used, err := closeLines(lines, test.land, config)
			if err != nil {
				t.Fatalf("Failed to close lines: %s", err)
			}

			polygons := test.land
			before := areaOf("nihal", polygons)
			for _, loop := range loops {
				polygons, err = addLoop(polygons, loop)
				if err != nil {
					t.Fatalf("Failed to add loop: %s", err)
				}
			}
			won := areaOf("nihal", polygons) - before
			if won < test.area*0.99 || won > test.area*1.01 {
				t.Errorf("Expected %v square metres, got %v", test.area, won)
			}

			span, ok := used["nihal"]
			if ok != (test.area > 0) {
				t.Fatalf("Expected points used: %v, got %v", test.area > 0, ok)
			}
			if !ok {
				return
			}
			for i, p := range test.line {
				expected := i > test.from && i < len(test.line)-1
				if span.contains(p.Time) != expected {
					t.Errorf("Expected point %v used: %v, got %v", i, expected, !expected)
				}
			}
		})
	}
}

func areaOf(runner string, polygons []dtoschema.PolygonData) float64 {
	area := 0.0
	for _, polygon := range polygons {
		if polygon.Runner == runner {
			area += areaInSquareMetres(polygon)
		}
	}
	return area
}
