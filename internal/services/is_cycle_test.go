package services

import (
	"testing"

	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
)

// A loop needs a point at least MIN_LOOP_DISTANCE_METERS (20 m) from the last one
func TestIsCycleMinLoopDistance(t *testing.T) {
	config := GameConfig()
	noMinimum := GameConfig()
	noMinimum.MinLoopDistanceMeters = 0

	tests := []struct {
		name     string
		line     []dtoschema.LiveLinesData
		config   RunProcessorConfig
		expected bool
	}{
		{"standing still", lineInMetres([2]float64{0, 0}, [2]float64{3, 0}, [2]float64{0, 3}, [2]float64{1, 1}), config, false},
		{"19 m away", lineInMetres([2]float64{0, 0}, [2]float64{19, 0}, [2]float64{0, 0}), config, false},
		{"21 m away", lineInMetres([2]float64{0, 0}, [2]float64{21, 0}, [2]float64{0, 0}), config, true},
		{"far from the last point counts, not far from the first", lineInMetres([2]float64{0, 0}, [2]float64{-15, 0}, [2]float64{8, 0}), config, true},
		{"0 turns the check off", lineInMetres([2]float64{0, 0}, [2]float64{3, 0}, [2]float64{0, 0}), noMinimum, true},
		{"far away but not back yet", lineInMetres([2]float64{0, 0}, [2]float64{50, 0}, [2]float64{12, 0}), config, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if actual := IsCycle(&test.line, &test.config); actual != test.expected {
				t.Errorf("Expected %v, got %v", test.expected, actual)
			}
		})
	}
}
