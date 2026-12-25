package services

import (
	"encoding/json"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"go.uber.org/zap"
)

func newState(members ...string) *groupState {
	return &groupState{
		Group:  dtoschema.RunnerGroupSchema{GroupCode: "abc", Members: members, StartedAt: 1, EndsAt: 2},
		Map:    groupMap{GroupCode: "abc", Used: map[string][]usedSpan{}, Lost: map[string]time.Time{}},
		Lines:  map[string][]dtoschema.LiveLinesData{},
		Recent: map[string][]dtoschema.LiveLinesData{},
		Jumped: map[string]jump{},
		Grids:  map[string]*lineGrid{},
	}
}

// run adds the points for a runner, after everything that is already there. It returns how often the map changed.
func (s *groupState) run(runner string, points ...[2]float64) int {
	changes := 0
	for _, p := range lineInMetres(points...) {
		p.Sender = runner
		for _, recent := range s.Recent {
			if next := recent[len(recent)-1].Time.Add(10 * time.Second); next.After(p.Time) {
				p.Time = next
			}
		}
		if s.addPoint(p, GameConfig(), zap.NewNop()) {
			changes++
		}
	}
	return changes
}

func expectArea(t *testing.T, s *groupState, runner string, expected float64) {
	t.Helper()
	area := areaByRunner(s.Map.Polygons)[runner]
	if area < expected*0.99-0.5 || area > expected*1.01+0.5 {
		t.Errorf("Expected %v square metres for %v, got %v", expected, runner, area)
	}
}

// expectSameAfterRestart checks that the engine gets the same lines back from MongoDB.
func expectSameAfterRestart(t *testing.T, s *groupState, all []dtoschema.LiveLinesData) {
	t.Helper()
	left := segregatePointsByUser(slices.DeleteFunc(slices.Clone(all), s.Map.isGone))
	for _, runner := range s.Group.Members {
		if len(left[runner]) != len(s.Lines[runner]) {
			t.Errorf("Expected %v points for %v after a restart, got %v", len(s.Lines[runner]), runner, len(left[runner]))
		}
	}
}

func TestAddPointClosesLoop(t *testing.T) {
	s := newState("nihal")
	if changes := s.run("nihal", [2]float64{0, 0}, [2]float64{50, 0}, [2]float64{50, 50}, [2]float64{0, 50}); changes != 0 {
		t.Errorf("Expected no change before the loop closes, got %v", changes)
	}
	if !s.Changed {
		t.Errorf("Expected new points to reach the cached map")
	}
	if changes := s.run("nihal", [2]float64{0, 0}); changes != 1 {
		t.Errorf("Expected the last point to close the loop, got %v changes", changes)
	}
	expectArea(t, s, "nihal", 2500)

	// The same loop must not count again
	if changes := s.run("nihal", [2]float64{-5, 0}); changes != 0 {
		t.Errorf("Expected no change after the loop, got %v", changes)
	}
}

func TestAddPointCrossedTrailIsLost(t *testing.T) {
	s := newState("nihal", "nihal1")
	s.run("nihal1", [2]float64{0, 0}, [2]float64{50, 0}, [2]float64{50, 50}, [2]float64{0, 50})
	all := slices.Clone(s.Lines["nihal1"])

	if changes := s.run("nihal", [2]float64{25, -100}, [2]float64{25, 20}); changes != 1 {
		t.Errorf("Expected the crossing to change the map, got %v changes", changes)
	}
	if len(s.Lines["nihal1"]) != 0 {
		t.Errorf("Expected the whole trail to be lost, %v points are left", len(s.Lines["nihal1"]))
	}
	if len(s.Lines["nihal"]) != 2 {
		t.Errorf("Expected the runner who crossed to keep 2 points, got %v", len(s.Lines["nihal"]))
	}

	// Going back to the start would have closed the loop
	s.run("nihal1", [2]float64{0, 0})
	expectArea(t, s, "nihal1", 0)
	expectSameAfterRestart(t, s, append(append(all, s.Lines["nihal1"]...), s.Lines["nihal"]...))

	// A late point from the lost trail stays lost
	if s.addPoint(all[1], GameConfig(), zap.NewNop()) || len(s.Lines["nihal1"]) != 1 {
		t.Errorf("Expected the late point to be ignored")
	}
}

func TestAddPointCrossingKeepsLandAlreadyWon(t *testing.T) {
	s := newState("nihal", "nihal1")
	s.run("nihal1", [2]float64{0, 0}, [2]float64{50, 0}, [2]float64{50, 50}, [2]float64{0, 50}, [2]float64{0, 0})
	s.run("nihal1", [2]float64{-50, 0}, [2]float64{-100, 0})
	// Starts far away, so the two are not side by side
	s.run("nihal", [2]float64{-75, -300}, [2]float64{-75, -200}, [2]float64{-75, -100}, [2]float64{-75, 20})

	expectArea(t, s, "nihal1", 2500)
	if len(s.Lines["nihal1"]) != 0 {
		t.Errorf("Expected the new trail to be lost, %v points are left", len(s.Lines["nihal1"]))
	}
}

func TestAddPointOneStepCanCrossAndClose(t *testing.T) {
	s := newState("nihal", "nihal1")
	s.run("nihal1", [2]float64{-20, 25}, [2]float64{20, 25})
	// Starts far away, so the two are not side by side
	s.run("nihal", [2]float64{-300, 0}, [2]float64{-200, 0}, [2]float64{-100, 0},
		[2]float64{0, 0}, [2]float64{50, 0}, [2]float64{50, 50}, [2]float64{0, 50}, [2]float64{0, 0})

	expectArea(t, s, "nihal", 2500)
	if len(s.Lines["nihal1"]) != 0 {
		t.Errorf("Expected the trail to be lost, %v points are left", len(s.Lines["nihal1"]))
	}
}

func TestAddPointSentTwiceOrLate(t *testing.T) {
	s := newState("nihal")
	line := lineInMetres([2]float64{0, 0}, [2]float64{50, 0}, [2]float64{50, 50}, [2]float64{0, 50}, [2]float64{0, 0})
	for _, i := range []int{0, 1, 1, 3, 2, 4} {
		s.addPoint(line[i], GameConfig(), zap.NewNop())
	}
	expectArea(t, s, "nihal", 2500)
	expectSameAfterRestart(t, s, line)
}

func TestRanking(t *testing.T) {
	s := newState("a", "b", "c", "d")
	s.Map.Polygons = []dtoschema.PolygonData{
		squareLoop("b", 0, 0, 100*metre, 100*metre),
		squareLoop("c", 0, 200*metre, 100*metre, 400*metre),
		squareLoop("b", 0, 500*metre, 100*metre, 550*metre),
	}
	runners := []string{}
	for _, score := range s.ranking() {
		runners = append(runners, score.Runner)
	}
	if expected := []string{"c", "b", "a", "d"}; !slices.Equal(runners, expected) {
		t.Errorf("Expected %v, got %v", expected, runners)
	}
}

func TestResponseHasNoNulls(t *testing.T) {
	data, err := json.Marshal(newState("nihal").response(time.UnixMilli(1)))
	if err != nil {
		t.Fatal(err)
	}
	expected := `{"game":{"status":"running","started_at":1,"ends_at":2,"ranking":[],"winners":[]},"polygons":[],"liveLines":[]}`
	if string(data) != expected {
		t.Errorf("Expected %s, got %s", expected, data)
	}
}

// aroundSquare returns where a runner is on a 200 m square, at 4 metres per second.
// The runner swings 3 m to both sides, like GPS does, so two runners keep crossing each other.
func aroundSquare(swing float64) func(float64) [2]float64 {
	return func(second float64) [2]float64 {
		d := math.Mod(4*second, 800)
		side := swing * 3 * math.Sin(second)
		switch {
		case d < 200:
			return [2]float64{d, side}
		case d < 400:
			return [2]float64{200 + side, d - 200}
		case d < 600:
			return [2]float64{600 - d, 200 + side}
		default:
			return [2]float64{side, 800 - d}
		}
	}
}

// runTogether adds the points of both runners in the order that they arrive.
func (s *groupState) runTogether(lines map[string][]dtoschema.LiveLinesData) {
	points := []dtoschema.LiveLinesData{}
	for runner, line := range lines {
		for _, p := range line {
			p.Sender = runner
			points = append(points, p)
		}
	}
	slices.SortStableFunc(points, func(a, b dtoschema.LiveLinesData) int { return a.Time.Compare(b.Time) })
	for _, p := range points {
		s.addPoint(p, GameConfig(), zap.NewNop())
	}
}

func TestFriendsSideBySide(t *testing.T) {
	s := newState("first", "second")
	first := walk(0, 200, aroundSquare(1))
	second := walk(2, 192, aroundSquare(-1)) // 2 seconds behind, and not back yet
	s.runTogether(map[string][]dtoschema.LiveLinesData{"first": first, "second": second})

	// The first one to close the loop gets the land, and the friend keeps every point
	if len(s.Map.Lost) != 0 {
		t.Fatalf("Expected no trail to be lost, got %v", s.Map.Lost)
	}
	expectArea(t, s, "first", areaInSquareMetres(dtoschema.ToPolygonData(&first)))
	expectArea(t, s, "second", 0)
	if len(s.Lines["second"]) != len(second) {
		t.Errorf("Expected the friend to keep %v points, got %v", len(second), len(s.Lines["second"]))
	}

	// Then the friend closes theirs, and takes the land that both went around
	before := areaByRunner(s.Map.Polygons)["first"]
	rest := walk(197, 202, aroundSquare(-1))
	s.runTogether(map[string][]dtoschema.LiveLinesData{"second": rest})
	areas := areaByRunner(s.Map.Polygons)
	if areas["second"] < 35000 {
		t.Errorf("Expected the friend to win about 40000 square metres, got %v", areas["second"])
	}
	if areas["first"] > before*0.1 {
		t.Errorf("Expected the first runner to keep only the edges, got %v of %v", areas["first"], before)
	}
}

func TestCutAcrossOneOfTwoFriends(t *testing.T) {
	s := newState("first", "second", "stranger")
	s.runTogether(map[string][]dtoschema.LiveLinesData{
		"first":  walk(0, 45, aroundSquare(1)),
		"second": walk(2, 47, aroundSquare(-1)),
		// Runs straight across the first side of the square, 60 m behind the friends
		"stranger": walk(0, 45, func(second float64) [2]float64 { return [2]float64{100, 4 * (second - 40)} }),
	})
	if len(s.Lines["stranger"]) == 0 {
		t.Errorf("Expected the stranger to keep their trail")
	}
	for _, friend := range []string{"first", "second"} {
		if _, lost := s.Map.Lost[friend]; !lost {
			t.Errorf("Expected %v to lose their trail", friend)
		}
	}
}

func TestRecentPoints(t *testing.T) {
	line := walk(0, 2000, aroundSquare(0))
	recent := recentPoints(line)
	const expected = constants.RECENT_MINUTES*60/5 + 1 // a point every 5 seconds
	if len(recent) != expected || !recent[0].Time.Equal(line[len(line)-expected].Time) {
		t.Errorf("Expected the last %v points, got %v", expected, len(recent))
	}
}

// addAll adds the points of a runner in the order that they are given.
func (s *groupState) addAll(runner string, line []dtoschema.LiveLinesData) {
	for _, p := range line {
		p.Sender = runner
		s.addPoint(p, GameConfig(), zap.NewNop())
	}
}

// Issue 27: the points of a phone that was offline arrive after those of a friend who ran later
func TestLatePointsWipeNothingNewer(t *testing.T) {
	north := func(from float64) func(float64) [2]float64 {
		return func(second float64) [2]float64 { return [2]float64{0, 3 * (second - from)} }
	}
	east := func(from float64) func(float64) [2]float64 {
		return func(second float64) [2]float64 { return [2]float64{3 * (second - from), 0} }
	}
	tests := []struct {
		name                      string
		offlineAt, friendAt       float64 // when each of them was at the place where the lines cross
		phoneWorks                bool
		offlineLoses, friendLoses bool
	}{
		{"nobody is offline and the friend crosses last", 100, 202, true, true, false},
		{"nobody is offline and the friend crosses first", 202, 100, true, false, true},
		{"offline, and the friend crosses last", 100, 202, false, false, false},
		{"offline, and the friend crosses first", 202, 100, false, false, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s := newState("offline", "friend")
			line, friend := walk(0, 400, north(test.offlineAt)), walk(0, 400, east(test.friendAt))
			if test.phoneWorks {
				s.runTogether(map[string][]dtoschema.LiveLinesData{"offline": line, "friend": friend})
			} else {
				s.addAll("offline", line[:10])
				s.addAll("friend", friend)
				s.addAll("offline", line[10:])
			}
			if _, lost := s.Map.Lost["offline"]; lost != test.offlineLoses {
				t.Errorf("Expected the offline runner to lose their trail: %v, got %v", test.offlineLoses, lost)
			}
			if !test.offlineLoses && len(s.Lines["offline"]) != len(line) {
				t.Errorf("Expected the offline runner to keep all %v points, got %v", len(line), len(s.Lines["offline"]))
			}
			if _, lost := s.Map.Lost["friend"]; lost != test.friendLoses {
				t.Errorf("Expected the friend to lose their trail: %v, got %v", test.friendLoses, lost)
			}
			if !test.friendLoses && len(s.Lines["friend"]) != len(friend) {
				t.Errorf("Expected the friend to keep all %v points, got %v", len(friend), len(s.Lines["friend"]))
			}
			// The friend really was crossed, but only loses what was there at that time
			if test.friendLoses && (len(s.Lines["friend"]) == 0 || !s.Lines["friend"][0].Time.After(line[int(test.offlineAt)/5].Time)) {
				t.Errorf("Expected the friend to keep only what they ran after the crossing, got %v points", len(s.Lines["friend"]))
			}
			all := []dtoschema.LiveLinesData{}
			for runner, points := range map[string][]dtoschema.LiveLinesData{"offline": line, "friend": friend} {
				for _, p := range points {
					p.Sender = runner
					all = append(all, p)
				}
			}
			expectSameAfterRestart(t, s, all)
		})
	}
}

// Issue 27: friends who run together both keep their trail, also if one of them has no signal for a while
func TestFriendsSideBySideOffline(t *testing.T) {
	straight := func(swing float64) func(float64) [2]float64 {
		return func(second float64) [2]float64 { return [2]float64{3 * second, swing * math.Sin(second)} }
	}
	for _, minutes := range []int{1, 2, 5, 14, 30} {
		s := newState("offline", "friend")
		end := 60 + minutes*60
		line, friend := walk(1, end, straight(3)), walk(0, end, straight(-3))
		s.addAll("offline", line[:12])
		s.addAll("friend", friend)
		s.addAll("offline", line[12:])
		if len(s.Map.Lost) != 0 || len(s.Lines["offline"]) != len(line) || len(s.Lines["friend"]) != len(friend) {
			t.Errorf("Expected both to keep their trail after %v minutes offline, but lost %v", minutes, s.Map.Lost)
		}
	}
}
