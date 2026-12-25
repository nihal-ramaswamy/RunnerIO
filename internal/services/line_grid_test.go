package services

import (
	"math"
	"math/rand"
	"slices"
	"testing"
	"time"

	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.uber.org/zap"
)

// randomRun returns a run through streets with GPS wobble, long straight parts, breaks and phones without signal.
func randomRun(r *rand.Rand, points int, latitude, longitude float64) []dtoschema.LiveLinesData {
	shrink := math.Cos(latitude * math.Pi / 180)
	line := []dtoschema.LiveLinesData{}
	x, y, seconds := 0.0, 0.0, 0.0
	direction := 0.0
	block := []float64{15, 30, 60, 200}[r.Intn(4)] // metres to the next corner
	left := block
	for range points {
		step := []float64{1, 1, 2, 3, 10, 40}[r.Intn(6)]
		speed := []float64{0, 3, 3, 3, 5}[r.Intn(5)]
		seconds += step
		for ahead := step * speed; ahead > 0; {
			walk := min(ahead, left)
			x, y = x+walk*math.Cos(direction), y+walk*math.Sin(direction)
			ahead, left = ahead-walk, left-walk
			if left <= 0 {
				direction += []float64{0, math.Pi / 2, -math.Pi / 2, math.Pi / 2, math.Pi}[r.Intn(5)]
				left = block
			}
		}
		line = append(line, dtoschema.LiveLinesData{
			X:      latitude + (x+r.NormFloat64()*2)*metre,
			Y:      math.Mod(longitude+(y+r.NormFloat64()*2)*metre/shrink+540, 360) - 180,
			Sender: "nihal",
			Time:   time.Unix(1_000_000, 0).Add(time.Duration(seconds * float64(time.Second))),
		})
	}
	return line
}

// Issue 28: the grid only makes it quicker. It must find the same loops as checking every point of the line
func TestGridFindsTheSameLoops(t *testing.T) {
	config := GameConfig()
	places := [][2]float64{{0, 0}, {52, 4.9}, {-33.9, 151.2}, {69.6, 18.9}, {83, 10}, {89, 0}, {-17, 179.9999}}
	loops := 0
	for seed := range 140 {
		place := places[seed%len(places)]
		run := randomRun(rand.New(rand.NewSource(int64(seed))), 250, place[0], place[1])
		start := 0
		var grid *lineGrid
		for end := 2; end <= len(run); end++ {
			line := run[start:end]
			if len(line) < 2 {
				continue
			}
			if grid == nil {
				grid = newLineGrid(line, config)
			} else {
				grid.add(line[len(line)-1])
			}
			expected, expectedOk := findLoop(line, nil, config)
			actual, ok := findLoop(line, grid, config)
			if ok != expectedOk || len(actual) != len(expected) {
				t.Fatalf("Run %v at %v, point %v: expected a loop of %v points, got %v", seed, place, end, len(expected), len(actual))
			}
			if ok {
				loops++
				start, grid = end-1, nil
			}
		}
	}
	if loops < 100 {
		t.Errorf("Expected many loops to compare, got %v", loops)
	}
}

// The grid of a line must always match the line, also after loops, lost trails and points that arrive late
func TestGridFollowsTheLine(t *testing.T) {
	config := GameConfig()
	for seed := range 20 {
		r := rand.New(rand.NewSource(int64(seed)))
		s := newState("nihal", "nihal1")
		points := randomRun(r, 200, 0, 0)
		for _, p := range randomRun(r, 200, 0, 0) {
			p.Sender = "nihal1"
			points = append(points, p)
		}
		slices.SortStableFunc(points, func(a, b dtoschema.LiveLinesData) int { return a.Time.Compare(b.Time) })
		for range 40 { // some arrive late
			i := r.Intn(len(points) - 5)
			points[i], points[i+4] = points[i+4], points[i]
		}
		for _, p := range points {
			s.addPoint(p, config, zap.NewNop())
			for runner, grid := range s.Grids {
				expected := newLineGrid(s.Lines[runner], config)
				if !slices.Equal(grid.flat, expected.flat) || !slices.Equal(grid.loopStarts(), expected.loopStarts()) {
					t.Fatalf("Run %v: the grid of %v does not match the line", seed, runner)
				}
			}
		}
	}
}

func TestUpAndDownOneStreetIsQuick(t *testing.T) {
	line := lineInMetres()
	for i := range 7200 {
		at := math.Abs(float64(i*3%400 - 200))
		p := lineInMetres([2]float64{at, float64(i % 3)})[0]
		p.Time = p.Time.Add(time.Duration(i) * time.Second)
		line = append(line, p)
	}
	if starts := newLineGrid(line, GameConfig()).loopStarts(); len(starts) > 10 {
		t.Errorf("Expected nearly every loop to be too narrow, but %v still need a real check", len(starts))
	}
}
