package runner_ws

import (
	"testing"
	"time"

	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
)

func TestCheckPoint(t *testing.T) {
	waiting := dtoschema.RunnerGroupSchema{Members: []string{"nihal"}}
	running := dtoschema.RunnerGroupSchema{Members: []string{"nihal"}, StartedAt: 1000, EndsAt: 2000}

	tests := []struct {
		name  string
		group dtoschema.RunnerGroupSchema
		sub   string
		at    int64
		err   string
	}{
		{"member during the game", running, "nihal", 1500, ""},
		{"stranger", running, "nihal1", 1500, "you are not a member of this group"},
		{"before the owner starts", waiting, "nihal", 1500, "the game has not started"},
		{"after the timer", running, "nihal", 2000, "the game is over"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual := ""
			if err := checkPoint(&test.group, test.sub, time.UnixMilli(test.at)); err != nil {
				actual = err.Error()
			}
			if actual != test.err {
				t.Errorf("Expected %q, got %q", test.err, actual)
			}
		})
	}
}

func TestCheckTime(t *testing.T) {
	start := time.UnixMilli(1_000_000_000)
	group := dtoschema.RunnerGroupSchema{StartedAt: start.UnixMilli()}
	now := start.Add(10 * time.Minute)

	tests := []struct {
		name string
		at   time.Time
		ok   bool
	}{
		{"now", now, true},
		{"saved while offline", start.Add(time.Minute), true},
		{"clock a bit behind at the start", start.Add(-5 * time.Second), true},
		{"clock a bit ahead", now.Add(5 * time.Second), true},
		{"before the game", start.Add(-time.Minute), false},
		{"in the future", now.Add(time.Minute), false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := checkTime(&group, test.at, now); (err == nil) != test.ok {
				t.Errorf("Expected ok %v, got %v", test.ok, err)
			}
		})
	}
}
