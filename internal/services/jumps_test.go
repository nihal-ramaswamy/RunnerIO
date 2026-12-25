package services

import (
	"testing"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.uber.org/zap"
)

// sendAt does what the engine does with a point that is x and y metres from (0, 0). It returns false if it was ignored.
func (s *groupState) sendAt(runner string, seconds float64, x, y float64) bool {
	p := lineInMetres([2]float64{x, y})[0]
	p.Sender = runner
	p.Time = time.Unix(1_000_000, 0).Add(time.Duration(seconds * float64(time.Second)))
	ok, _ := s.accepts(p, GameConfig())
	if ok {
		s.addPoint(p, GameConfig(), zap.NewNop())
	}
	return ok
}

func TestJumpIsIgnored(t *testing.T) {
	s := newState("nihal")
	for i := range 60 {
		x := float64(i) * 3
		if i == 30 {
			if s.sendAt("nihal", float64(i), x+300, 0) {
				t.Errorf("Expected a jump of 300 m in a second to be ignored")
			}
			continue
		}
		if !s.sendAt("nihal", float64(i), x, 0) {
			t.Errorf("Expected point %v to count", i)
		}
	}
	if points := len(s.Lines["nihal"]); points != 59 {
		t.Errorf("Expected 59 points, got %v", points)
	}
}

func TestSpeeds(t *testing.T) {
	tests := []struct {
		name            string
		metresPerSecond float64
		ok              bool
	}{
		{"walking", 1.5, true},
		{"running", 4, true},
		{"world record sprint", 10.5, true},
		{"driving", 25, false},
	}
	for _, test := range tests {
		s := newState("nihal")
		s.sendAt("nihal", 0, 0, 0)
		if ok := s.sendAt("nihal", 5, 5*test.metresPerSecond, 0); ok != test.ok {
			t.Errorf("%v: expected %v, got %v", test.name, test.ok, ok)
		}
	}
}

// Issue 22: four fake corners used to win a whole city
func TestFakeCornersWinNothing(t *testing.T) {
	for _, gap := range []float64{1, 10, 40} {
		s := newState("nihal")
		for i, corner := range [][2]float64{{0, 0}, {5000, 0}, {5000, 5000}, {0, 5000}, {0, 0}, {5000, 0}, {5000, 5000}, {0, 5000}, {0, 0}} {
			s.sendAt("nihal", float64(i)*gap, corner[0], corner[1])
		}
		if len(s.Map.Polygons) != 0 {
			t.Errorf("Expected no land with %v seconds between the corners, got %v", gap, areaByRunner(s.Map.Polygons))
		}
	}
}

func TestNewPlaceStartsNewLine(t *testing.T) {
	s := newState("nihal")
	for i := range 20 {
		s.sendAt("nihal", float64(i), float64(i)*3, 0)
	}
	// 2 km away, and really there
	first := -1
	for i := range 60 {
		if s.sendAt("nihal", float64(20+i), 2000+float64(i)*3, 0) && first == -1 {
			first = i
		}
	}
	if first != constants.NEW_PLACE_SECONDS {
		t.Errorf("Expected points to count again after %v seconds, got %v", constants.NEW_PLACE_SECONDS, first)
	}
	line := s.Lines["nihal"]
	if len(line) != 60-first {
		t.Errorf("Expected only the %v points in the new place, got %v", 60-first, len(line))
	}
	for i := 1; i < len(line); i++ {
		if !canRun(line[i-1], line[i], GameConfig()) {
			t.Errorf("Expected no straight piece between the two places")
		}
	}
}

func TestLatePoints(t *testing.T) {
	s := newState("nihal")
	for i := range 30 {
		if i != 10 {
			s.sendAt("nihal", float64(i)*3, float64(i)*9, 0)
		}
	}
	if !s.sendAt("nihal", 31, 93, 0) {
		t.Errorf("Expected a late point that fits to count")
	}
	if s.sendAt("nihal", 34, 500, 0) {
		t.Errorf("Expected a late point that does not fit to be ignored")
	}
	if s.sendAt("nihal", -300, 0, 0) {
		t.Errorf("Expected a point that is minutes late to be ignored")
	}
}

func TestLongLineIsTrimmed(t *testing.T) {
	s := newState("nihal")
	all := []dtoschema.LiveLinesData{}
	line := lineInMetres(make([][2]float64, constants.MAX_LINE_POINTS+1)...)
	for i := range line {
		line[i].Sender = "nihal"
		line[i].Time = time.Unix(1_000_000+int64(i), 0)
	}
	all = append(all, line...)
	s.Lines["nihal"] = line[:constants.MAX_LINE_POINTS]
	if !s.addPoint(line[constants.MAX_LINE_POINTS], GameConfig(), zap.NewNop()) {
		t.Errorf("Expected the map to be saved")
	}
	if left := len(s.Lines["nihal"]); left > constants.MAX_LINE_POINTS*9/10 {
		t.Errorf("Expected a shorter line, got %v points", left)
	}
	expectSameAfterRestart(t, s, all)
}
