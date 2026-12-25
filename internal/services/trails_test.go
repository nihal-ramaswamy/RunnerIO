package services

import (
	"slices"
	"testing"
	"time"

	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
)

func TestCrossedRunners(t *testing.T) {
	// The other runner went 100 m along the x axis. "nihal1" also stood still for a while at 50 m
	trail := lineInMetres([2]float64{0, 0}, [2]float64{50, 0}, [2]float64{50, 0}, [2]float64{100, 0})
	for i := range trail {
		trail[i].Sender = "nihal1"
	}
	allOfIt := []dtoschema.PolygonData{squareLoop("nihal1", -10*metre, -10*metre, 110*metre, 10*metre)}
	firstHalf := []dtoschema.PolygonData{squareLoop("nihal1", -10*metre, -10*metre, 50*metre, 10*metre)}
	someoneElses := []dtoschema.PolygonData{squareLoop("nihal", -10*metre, -10*metre, 110*metre, 10*metre)}

	tests := []struct {
		name    string
		step    []dtoschema.LiveLinesData
		land    []dtoschema.PolygonData
		crossed bool
	}{
		{"straight across", lineInMetres([2]float64{70, -10}, [2]float64{70, 10}), nil, true},
		{"across where the other runner stood still", lineInMetres([2]float64{50, -10}, [2]float64{50, 10}), nil, true},
		{"ends on the trail", lineInMetres([2]float64{70, -10}, [2]float64{70, 0}), nil, true},
		{"stops just before the trail", lineInMetres([2]float64{70, -10}, [2]float64{70, -1}), nil, false},
		{"past the end of the trail", lineInMetres([2]float64{120, -10}, [2]float64{120, 10}), nil, false},
		{"next to the trail", lineInMetres([2]float64{0, 5}, [2]float64{100, 5}), nil, false},
		{"standing still on the trail", lineInMetres([2]float64{70, 0}, [2]float64{70, 0}), nil, false},
		{"across a line that is inside the other runner's own land", lineInMetres([2]float64{70, -10}, [2]float64{70, 10}), allOfIt, false},
		{"across the part that is outside their own land", lineInMetres([2]float64{70, -10}, [2]float64{70, 10}), firstHalf, true},
		{"across a trail on your own land", lineInMetres([2]float64{70, -10}, [2]float64{70, 10}), someoneElses, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			for i := range test.step {
				test.step[i].Time = test.step[i].Time.Add(time.Minute) // after the other runner
			}
			lines := map[string][]dtoschema.LiveLinesData{"nihal1": trail, "nihal": test.step}
			crossed := crossedRunners(test.step[0], test.step[1], lines, test.land)
			if slices.Contains(crossed, "nihal1") != test.crossed {
				t.Errorf("Expected crossed: %v, got %v", test.crossed, crossed)
			}
			if slices.Contains(crossed, "nihal") {
				t.Errorf("A runner cannot cross their own trail")
			}
		})
	}
}

// walk returns a line with a point every 5 seconds, from start to end seconds, in metres
func walk(start, end int, at func(second float64) [2]float64) []dtoschema.LiveLinesData {
	line := []dtoschema.LiveLinesData{}
	for second := start; second <= end; second += 5 {
		p := lineInMetres(at(float64(second)))[0]
		p.Time = p.Time.Add(time.Duration(second) * time.Second)
		line = append(line, p)
	}
	return line
}

func TestSideBySide(t *testing.T) {
	// The other runner goes along the x axis at 3 metres per second
	along := func(ahead, gap float64) func(float64) [2]float64 {
		return func(second float64) [2]float64 { return [2]float64{3*second + ahead, gap} }
	}
	other := walk(0, 60, along(0, 0))

	tests := []struct {
		name     string
		line     []dtoschema.LiveLinesData
		other    []dtoschema.LiveLinesData
		expected bool
	}{
		{"next to each other", walk(0, 60, along(0, 2)), other, true},
		{"10 m apart", walk(0, 60, along(0, 10)), other, true},
		{"20 m apart", walk(0, 60, along(0, 20)), other, true},
		{"40 m ahead", walk(0, 60, along(40, 2)), other, true},
		{"60 m ahead", walk(0, 60, along(60, 2)), other, false},
		{"cuts across right behind the other runner", walk(0, 60, func(second float64) [2]float64 {
			return [2]float64{175, 3 * (second - 58)}
		}), other, false},
		{"walks across right behind the other runner", walk(0, 60, func(second float64) [2]float64 {
			return [2]float64{175, 1.4 * (second - 58)}
		}), other, false},
		{"both have only just started", walk(50, 60, along(0, 2)), walk(50, 60, along(0, 0)), true},
		{"the other phone stopped sending a minute ago", walk(0, 60, along(0, 2)), walk(0, 0, along(180, 0)), false},
		{"the other runner has no points", walk(0, 60, along(0, 2)), nil, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			now := test.line[len(test.line)-1].Time
			if actual := sideBySide(test.line, test.other, now, GameConfig()); actual != test.expected {
				t.Errorf("Expected %v, got %v", test.expected, actual)
			}
		})
	}
}
