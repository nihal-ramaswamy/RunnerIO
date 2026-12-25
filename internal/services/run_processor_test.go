package services

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/peterstace/simplefeatures/geom"
)

func distanceForTest(lat1 float64, lng1 float64, lat2 float64, lng2 float64) float64 {
	dist := math.Sqrt(math.Pow(lat2-lat1, 2) + math.Pow(lng2-lng1, 2))
	return dist
}

func getRunProcessorConfig() RunProcessorConfig {
	return NewRunProcessorConfig(distanceForTest, false, 0, 3)
}

func sortCoordsFunc2(a, b dtoschema.CoordinateStruct) int {
	if a.X < b.X {
		return -1
	}
	if a.X > b.X {
		return 1
	}
	return 0
}

// landByRunner joins each runner's polygons into one shape
func landByRunner(polygons []dtoschema.PolygonData) (map[string]geom.Geometry, error) {
	land := make(map[string]geom.Geometry)
	for _, polygon := range polygons {
		var err error
		land[polygon.Runner], err = geom.Union(land[polygon.Runner], toPolygon(polygon).AsGeometry())
		if err != nil {
			return nil, err
		}
	}
	return land, nil
}

// checkIfEqualPolygonData checks that every runner has the same land. The order of the corners does not matter
func checkIfEqualPolygonData(result, expected []dtoschema.PolygonData) bool {
	if len(result) != len(expected) {
		fmt.Printf("Expected %v, got %v\n", len(expected), len(result))
		return false
	}

	resultLand, err := landByRunner(result)
	if err != nil {
		fmt.Println(err)
		return false
	}
	expectedLand, err := landByRunner(expected)
	if err != nil {
		fmt.Println(err)
		return false
	}
	if len(resultLand) != len(expectedLand) {
		return false
	}

	for runner, land := range resultLand {
		diff, err := geom.SymmetricDifference(land, expectedLand[runner])
		if err != nil || diff.Area() > 1e-9 {
			fmt.Printf("Land not matching for runner %v: expected area %v, got %v\n", runner, expectedLand[runner].Area(), land.Area())
			return false
		}
	}

	return true
}

func checkIfEqualLiveLinesData(result, expected []dtoschema.LiveLinesData) bool {
	if len(result) != len(expected) {
		return false
	}

	resultToRunnerMap := make(map[string][]dtoschema.CoordinateStruct)
	expectedToRunnerMap := make(map[string][]dtoschema.CoordinateStruct)

	for _, resultPolygon := range result {
		resultToRunnerMap[resultPolygon.Sender] = append(resultToRunnerMap[resultPolygon.Sender], dtoschema.CoordinateStruct{
			X: resultPolygon.X,
			Y: resultPolygon.Y,
		})
	}
	for _, expectedPolygon := range expected {
		expectedToRunnerMap[expectedPolygon.Sender] = append(expectedToRunnerMap[expectedPolygon.Sender], dtoschema.CoordinateStruct{
			X: expectedPolygon.X,
			Y: expectedPolygon.Y,
		})
	}

	for _, resultCoords := range resultToRunnerMap {
		slices.SortFunc(resultCoords, sortCoordsFunc2)
	}
	for _, expectedCoords := range expectedToRunnerMap {
		slices.SortFunc(expectedCoords, sortCoordsFunc2)
	}

	for sender, resultCoords := range resultToRunnerMap {
		expectedCoords := expectedToRunnerMap[sender]
		if len(resultCoords) != len(expectedCoords) {
			return false
		}
		for i, resultCoord := range resultCoords {
			expectedCoord := expectedCoords[i]
			if resultCoord.X != expectedCoord.X || resultCoord.Y != expectedCoord.Y {
				return false
			}
		}
	}

	return true
}

func addToLiveLinesData(liveLinesData *[]dtoschema.LiveLinesData, X, Y float64, sender string) {
	currentTime := time.Now()
	newLiveLines := dtoschema.LiveLinesData{
		X:         X,
		Y:         Y,
		Time:      currentTime,
		Sender:    sender,
		GroupCode: "nihal",
	}
	*liveLinesData = append(*liveLinesData, newLiveLines)
}

func prettyPrint(val string, data []dtoschema.PolygonData) {
	fmt.Println(val)
	for _, polygon := range data {
		fmt.Println("Runner: " + polygon.Runner)
		for _, coord := range polygon.Coords {
			fmt.Println(coord.X, coord.Y)
		}
	}
}

func prettyPrint2(val string, data []dtoschema.LiveLinesData) {
	fmt.Println(val)
	for _, polygon := range data {
		fmt.Printf("Runner: %v, X: %v, Y: %v\n", polygon.Sender, polygon.X, polygon.Y)
	}
}

// Test two runners with no pre existing polygons.
// The first runner has a live path. The second runner has a live path.
// The second runner eats into the first runner's live path
func TestEatPolygon1(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")

	addToLiveLinesData(&liveLinesData, 4.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 10.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 10.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")

	_, result, err := processData(liveLinesData, []dtoschema.PolygonData{}, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 0.0},
			{X: 5.0, Y: 1.0},
			{X: 4.0, Y: 2.0},
			{X: 4.0, Y: 4.0},
			{X: 5.0, Y: 5.0},
			{X: 4.0, Y: 6.0},
			{X: 2.0, Y: 6.0},
			{X: 0.0, Y: 4.0},
			{X: 0.0, Y: 2.0},
			{X: 2.0, Y: 0.0},
		}},
		{Runner: "nihal1", Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 4.0},
			{X: 4.0, Y: 2.0},
			{X: 6.0, Y: 0.0},
			{X: 8.0, Y: 0.0},
			{X: 10.0, Y: 2.0},
			{X: 10.0, Y: 4.0},
			{X: 8.0, Y: 6.0},
			{X: 6.0, Y: 6.0},
		}},
	}

	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected", expected)
		prettyPrint("Got", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Only a single runner with a live path and a polygon. The polygon and the live path intersect.
func TestEatPolygon2(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")

	polygonData := []dtoschema.PolygonData{}
	p1 := dtoschema.PolygonData{
		Runner: "nihal",
		Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 4.0},
			{X: 4.0, Y: 2.0},
			{X: 6.0, Y: 0.0},
			{X: 8.0, Y: 0.0},
			{X: 10.0, Y: 2.0},
			{X: 10.0, Y: 4.0},
			{X: 8.0, Y: 6.0},
			{X: 6.0, Y: 6.0},
		},
	}
	polygonData = append(polygonData, p1)

	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: 6.0, Y: 0.0},
			{X: 8.0, Y: 0.0},
			{X: 10.0, Y: 2.0},
			{X: 10.0, Y: 4.0},
			{X: 8.0, Y: 6.0},
			{X: 6.0, Y: 6.0},
			{X: 5.0, Y: 5.0},
			{X: 4.0, Y: 6.0},
			{X: 2.0, Y: 6.0},
			{X: 0.0, Y: 4.0},
			{X: 0.0, Y: 2.0},
			{X: 2.0, Y: 0.0},
			{X: 4.0, Y: 0.0},
			{X: 5.0, Y: 1.0},
		}},
	}

	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Only a single runner with a live path and a polygon.
// The polygon and the live path do not intersect.
func TestEatPolygon3(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")

	polygonData := []dtoschema.PolygonData{}
	p1 := dtoschema.PolygonData{
		Runner: "nihal",
		Coords: []dtoschema.CoordinateStruct{
			{X: 8.0, Y: 0.0},
			{X: 10.0, Y: 2.0},
			{X: 10.0, Y: 4.0},
			{X: 8.0, Y: 6.0},
		},
	}
	polygonData = append(polygonData, p1)

	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: 8.0, Y: 0.0},
			{X: 10.0, Y: 2.0},
			{X: 10.0, Y: 4.0},
			{X: 8.0, Y: 6.0},
		}},
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 0.0},
			{X: 6.0, Y: 2.0},
			{X: 6.0, Y: 4.0},
			{X: 4.0, Y: 6.0},
			{X: 2.0, Y: 6.0},
			{X: 0.0, Y: 4.0},
			{X: 0.0, Y: 2.0},
			{X: 2.0, Y: 0.0},
		}},
	}

	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// The first runner has one polygon and a live path. The two do not intersect.
// The second runner has no polygon and a live path
// The second runner eats into the first runner's live path
func TestEatPolygon4(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")

	addToLiveLinesData(&liveLinesData, 4.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 10.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 10.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")

	polygonData := []dtoschema.PolygonData{}
	p1 := dtoschema.PolygonData{
		Runner: "nihal",
		Coords: []dtoschema.CoordinateStruct{
			{X: -8.0, Y: 0.0},
			{X: -10.0, Y: -2.0},
			{X: -10.0, Y: -4.0},
			{X: -8.0, Y: -6.0},
		},
	}
	polygonData = append(polygonData, p1)

	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 0.0},
			{X: 5.0, Y: 1.0},
			{X: 4.0, Y: 2.0},
			{X: 4.0, Y: 4.0},
			{X: 5.0, Y: 5.0},
			{X: 4.0, Y: 6.0},
			{X: 2.0, Y: 6.0},
			{X: 0.0, Y: 4.0},
			{X: 0.0, Y: 2.0},
			{X: 2.0, Y: 0.0},
		}},
		{Runner: "nihal1", Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 4.0},
			{X: 4.0, Y: 2.0},
			{X: 6.0, Y: 0.0},
			{X: 8.0, Y: 0.0},
			{X: 10.0, Y: 2.0},
			{X: 10.0, Y: 4.0},
			{X: 8.0, Y: 6.0},
			{X: 6.0, Y: 6.0},
		}},
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: -8.0, Y: 0.0},
			{X: -10.0, Y: -2.0},
			{X: -10.0, Y: -4.0},
			{X: -8.0, Y: -6.0},
		}},
	}

	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Both runners have a polygon and a live path.
// The polygons share a border. Saved polygons never overlap, because each new loop cuts the older ones
// The live paths intersect
func TestEatPolygon5(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")

	addToLiveLinesData(&liveLinesData, 4.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 10.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 10.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")

	polygonData := []dtoschema.PolygonData{}
	p1 := dtoschema.PolygonData{
		Runner: "nihal",
		Coords: []dtoschema.CoordinateStruct{
			{X: 12.0, Y: 2.0},
			{X: 14.0, Y: 2.0},
			{X: 16.0, Y: 2.0},
			{X: 16.0, Y: 4.0},
			{X: 14.0, Y: 4.0},
			{X: 14.0, Y: 6.0},
			{X: 12.0, Y: 6.0},
			{X: 10.0, Y: 6.0},
		},
		Time: time.Now().Add(time.Second * -1),
	}

	p2 := dtoschema.PolygonData{
		Runner: "nihal1",
		Coords: []dtoschema.CoordinateStruct{
			{X: 14.0, Y: 4.0},
			{X: 16.0, Y: 4.0},
			{X: 18.0, Y: 4.0},
			{X: 18.0, Y: 6.0},
			{X: 18.0, Y: 8.0},
			{X: 16.0, Y: 8.0},
			{X: 14.0, Y: 8.0},
			{X: 14.0, Y: 6.0},
		},
		Time: time.Now(),
	}
	polygonData = append(polygonData, p1, p2)

	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 0.0},
			{X: 5.0, Y: 1.0},
			{X: 4.0, Y: 2.0},
			{X: 4.0, Y: 4.0},
			{X: 5.0, Y: 5.0},
			{X: 4.0, Y: 6.0},
			{X: 2.0, Y: 6.0},
			{X: 0.0, Y: 4.0},
			{X: 0.0, Y: 2.0},
			{X: 2.0, Y: 0.0},
		}},
		{Runner: "nihal1", Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 4.0},
			{X: 4.0, Y: 2.0},
			{X: 6.0, Y: 0.0},
			{X: 8.0, Y: 0.0},
			{X: 10.0, Y: 2.0},
			{X: 10.0, Y: 4.0},
			{X: 8.0, Y: 6.0},
			{X: 6.0, Y: 6.0},
		}},
		{Runner: "nihal1", Coords: []dtoschema.CoordinateStruct{
			{X: 14.0, Y: 4.0},
			{X: 16.0, Y: 4.0},
			{X: 18.0, Y: 4.0},
			{X: 18.0, Y: 6.0},
			{X: 18.0, Y: 8.0},
			{X: 16.0, Y: 8.0},
			{X: 14.0, Y: 8.0},
			{X: 14.0, Y: 6.0},
		}},
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: 12.0, Y: 2.0},
			{X: 14.0, Y: 2.0},
			{X: 16.0, Y: 2.0},
			{X: 16.0, Y: 4.0},
			{X: 14.0, Y: 4.0},
			{X: 14.0, Y: 6.0},
			{X: 12.0, Y: 6.0},
			{X: 10.0, Y: 6.0},
		}},
	}

	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// One runner, no polygon, one live path that does not form a polygon
func TestEatPolygon6(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")

	polygonData := []dtoschema.PolygonData{}
	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{}
	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Three runners
// Live path 1 intersects with live path 2
// Live path 2 intersects with live path 3
func TestEatPolygon7(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}

	addToLiveLinesData(&liveLinesData, 1.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 1.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 1.0, "nihal")

	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 1.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 5.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 1.0, "nihal1")

	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 10.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 11.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 12.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 1.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 2.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 3.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 4.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 5.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 12.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 11.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 10.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 5.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 4.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 3.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 2.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 1.0, "nihal2")

	polygonData := []dtoschema.PolygonData{}
	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{
			Runner: "nihal2",
			Coords: []dtoschema.CoordinateStruct{
				{X: 8.0, Y: 0.0},
				{X: 9.0, Y: 0.0},
				{X: 10.0, Y: 0.0},
				{X: 11.0, Y: 0.0},
				{X: 12.0, Y: 0.0},
				{X: 13.0, Y: 0.0},
				{X: 13.0, Y: 1.0},
				{X: 13.0, Y: 2.0},
				{X: 13.0, Y: 3.0},
				{X: 13.0, Y: 4.0},
				{X: 13.0, Y: 5.0},
				{X: 13.0, Y: 6.0},
				{X: 12.0, Y: 6.0},
				{X: 11.0, Y: 6.0},
				{X: 10.0, Y: 6.0},
				{X: 9.0, Y: 6.0},
				{X: 8.0, Y: 6.0},
				{X: 8.0, Y: 5.0},
				{X: 8.0, Y: 4.0},
				{X: 8.0, Y: 3.0},
				{X: 8.0, Y: 2.0},
				{X: 8.0, Y: 1.0},
			},
		},
		{
			Runner: "nihal1",
			Coords: []dtoschema.CoordinateStruct{
				{X: 4.0, Y: 0.0},
				{X: 5.0, Y: 0.0},
				{X: 6.0, Y: 0.0},
				{X: 7.0, Y: 0.0},
				{X: 8.0, Y: 0.0},
				{X: 8.0, Y: 1.0},
				{X: 8.0, Y: 2.0},
				{X: 8.0, Y: 3.0},
				{X: 8.0, Y: 4.0},
				{X: 8.0, Y: 5.0},
				{X: 8.0, Y: 6.0},
				{X: 7.0, Y: 6.0},
				{X: 6.0, Y: 6.0},
				{X: 5.0, Y: 6.0},
				{X: 4.0, Y: 6.0},
				{X: 4.0, Y: 5.0},
				{X: 4.0, Y: 4.0},
				{X: 4.0, Y: 3.0},
				{X: 4.0, Y: 2.0},
				{X: 4.0, Y: 1.0},
			},
		},
		{
			Runner: "nihal",
			Coords: []dtoschema.CoordinateStruct{
				{X: 1.0, Y: 0.0},
				{X: 2.0, Y: 0.0},
				{X: 3.0, Y: 0.0},
				{X: 4.0, Y: 0.0},
				{X: 4.0, Y: 1.0},
				{X: 4.0, Y: 2.0},
				{X: 4.0, Y: 3.0},
				{X: 4.0, Y: 4.0},
				{X: 4.0, Y: 5.0},
				{X: 4.0, Y: 6.0},
				{X: 3.0, Y: 6.0},
				{X: 2.0, Y: 6.0},
				{X: 1.0, Y: 6.0},
				{X: 1.0, Y: 5.0},
				{X: 1.0, Y: 4.0},
				{X: 1.0, Y: 3.0},
				{X: 1.0, Y: 2.0},
				{X: 1.0, Y: 1.0},
			},
		},
	}
	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Three runner
// Two overlapping live paths, one does not
// No polygons
func TestEatPolygon8(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}

	addToLiveLinesData(&liveLinesData, -1.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, -2.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, -3.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, -4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, -5.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, -6.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, -6.0, 1.0, "nihal")
	addToLiveLinesData(&liveLinesData, -6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, -6.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, -6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, -6.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, -6.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, -5.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, -4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, -3.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, -2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, -1.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, -1.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, -1.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, -1.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, -1.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, -1.0, 1.0, "nihal")

	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 1.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 5.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 1.0, "nihal1")

	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 10.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 11.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 12.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 1.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 2.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 3.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 4.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 5.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 12.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 11.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 10.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 5.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 4.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 3.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 2.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 1.0, "nihal2")

	polygonData := []dtoschema.PolygonData{}
	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{
			Runner: "nihal2",
			Coords: []dtoschema.CoordinateStruct{
				{X: 8.0, Y: 0.0},
				{X: 9.0, Y: 0.0},
				{X: 10.0, Y: 0.0},
				{X: 11.0, Y: 0.0},
				{X: 12.0, Y: 0.0},
				{X: 13.0, Y: 0.0},
				{X: 13.0, Y: 1.0},
				{X: 13.0, Y: 2.0},
				{X: 13.0, Y: 3.0},
				{X: 13.0, Y: 4.0},
				{X: 13.0, Y: 5.0},
				{X: 13.0, Y: 6.0},
				{X: 12.0, Y: 6.0},
				{X: 11.0, Y: 6.0},
				{X: 10.0, Y: 6.0},
				{X: 9.0, Y: 6.0},
				{X: 8.0, Y: 6.0},
				{X: 8.0, Y: 5.0},
				{X: 8.0, Y: 4.0},
				{X: 8.0, Y: 3.0},
				{X: 8.0, Y: 2.0},
				{X: 8.0, Y: 1.0},
			},
		},
		{
			Runner: "nihal1",
			Coords: []dtoschema.CoordinateStruct{
				{X: 4.0, Y: 0.0},
				{X: 5.0, Y: 0.0},
				{X: 6.0, Y: 0.0},
				{X: 7.0, Y: 0.0},
				{X: 8.0, Y: 0.0},
				{X: 8.0, Y: 1.0},
				{X: 8.0, Y: 2.0},
				{X: 8.0, Y: 3.0},
				{X: 8.0, Y: 4.0},
				{X: 8.0, Y: 5.0},
				{X: 8.0, Y: 6.0},
				{X: 7.0, Y: 6.0},
				{X: 6.0, Y: 6.0},
				{X: 5.0, Y: 6.0},
				{X: 4.0, Y: 6.0},
				{X: 4.0, Y: 5.0},
				{X: 4.0, Y: 4.0},
				{X: 4.0, Y: 3.0},
				{X: 4.0, Y: 2.0},
				{X: 4.0, Y: 1.0},
			},
		},
		{
			Runner: "nihal",
			Coords: []dtoschema.CoordinateStruct{
				{X: -1.0, Y: 0.0},
				{X: -2.0, Y: 0.0},
				{X: -3.0, Y: 0.0},
				{X: -4.0, Y: 0.0},
				{X: -5.0, Y: 0.0},
				{X: -6.0, Y: 0.0},
				{X: -6.0, Y: 1.0},
				{X: -6.0, Y: 2.0},
				{X: -6.0, Y: 3.0},
				{X: -6.0, Y: 4.0},
				{X: -6.0, Y: 5.0},
				{X: -6.0, Y: 6.0},
				{X: -5.0, Y: 6.0},
				{X: -4.0, Y: 6.0},
				{X: -3.0, Y: 6.0},
				{X: -2.0, Y: 6.0},
				{X: -1.0, Y: 6.0},
				{X: -1.0, Y: 5.0},
				{X: -1.0, Y: 4.0},
				{X: -1.0, Y: 3.0},
				{X: -1.0, Y: 2.0},
				{X: -1.0, Y: 1.0},
			},
		},
	}
	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Same as TestEatPolygon8, but with a different order of runners
func TestEatPolygon9(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}

	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 1.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 5.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 1.0, "nihal1")

	addToLiveLinesData(&liveLinesData, 1.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 1.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 1.0, "nihal")

	polygonData := []dtoschema.PolygonData{}
	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{
			Runner: "nihal1",
			Coords: []dtoschema.CoordinateStruct{
				{X: 6.0, Y: 0.0},
				{X: 7.0, Y: 0.0},
				{X: 8.0, Y: 0.0},
				{X: 9.0, Y: 0.0},
				{X: 9.0, Y: 1.0},
				{X: 9.0, Y: 2.0},
				{X: 9.0, Y: 3.0},
				{X: 9.0, Y: 4.0},
				{X: 9.0, Y: 5.0},
				{X: 9.0, Y: 6.0},
				{X: 8.0, Y: 6.0},
				{X: 7.0, Y: 6.0},
				{X: 6.0, Y: 6.0},
				{X: 6.0, Y: 5.0},
				{X: 6.0, Y: 4.0},
				{X: 6.0, Y: 3.0},
				{X: 6.0, Y: 2.0},
				{X: 6.0, Y: 1.0},
			},
		},
		{
			Runner: "nihal",
			Coords: []dtoschema.CoordinateStruct{
				{X: 1.0, Y: 0.0},
				{X: 2.0, Y: 0.0},
				{X: 3.0, Y: 0.0},
				{X: 4.0, Y: 0.0},
				{X: 5.0, Y: 0.0},
				{X: 6.0, Y: 0.0},
				{X: 6.0, Y: 1.0},
				{X: 6.0, Y: 2.0},
				{X: 6.0, Y: 3.0},
				{X: 6.0, Y: 4.0},
				{X: 6.0, Y: 5.0},
				{X: 6.0, Y: 6.0},
				{X: 5.0, Y: 6.0},
				{X: 4.0, Y: 6.0},
				{X: 3.0, Y: 6.0},
				{X: 2.0, Y: 6.0},
				{X: 1.0, Y: 6.0},
				{X: 1.0, Y: 5.0},
				{X: 1.0, Y: 4.0},
				{X: 1.0, Y: 3.0},
				{X: 1.0, Y: 2.0},
				{X: 1.0, Y: 1.0},
			},
		},
	}
	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Three runners
// Two runners overlap the same runner
func TestEatPolygon10(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}

	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 1.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 5.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 4.0, 1.0, "nihal1")

	addToLiveLinesData(&liveLinesData, 1.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 1.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 1.0, "nihal")

	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 10.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 11.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 12.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 0.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 1.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 2.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 3.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 4.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 5.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 13.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 12.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 11.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 10.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 5.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 4.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 3.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 2.0, "nihal2")
	addToLiveLinesData(&liveLinesData, 8.0, 1.0, "nihal2")

	polygonData := []dtoschema.PolygonData{}
	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{
			Runner: "nihal2",
			Coords: []dtoschema.CoordinateStruct{
				{X: 8.0, Y: 0.0},
				{X: 9.0, Y: 0.0},
				{X: 10.0, Y: 0.0},
				{X: 11.0, Y: 0.0},
				{X: 12.0, Y: 0.0},
				{X: 13.0, Y: 0.0},
				{X: 13.0, Y: 1.0},
				{X: 13.0, Y: 2.0},
				{X: 13.0, Y: 3.0},
				{X: 13.0, Y: 4.0},
				{X: 13.0, Y: 5.0},
				{X: 13.0, Y: 6.0},
				{X: 12.0, Y: 6.0},
				{X: 11.0, Y: 6.0},
				{X: 10.0, Y: 6.0},
				{X: 9.0, Y: 6.0},
				{X: 8.0, Y: 6.0},
				{X: 8.0, Y: 5.0},
				{X: 8.0, Y: 4.0},
				{X: 8.0, Y: 3.0},
				{X: 8.0, Y: 2.0},
				{X: 8.0, Y: 1.0},
			},
		},
		{
			Runner: "nihal1",
			Coords: []dtoschema.CoordinateStruct{
				{X: 6.0, Y: 0.0},
				{X: 7.0, Y: 0.0},
				{X: 8.0, Y: 0.0},
				{X: 8.0, Y: 1.0},
				{X: 8.0, Y: 2.0},
				{X: 8.0, Y: 3.0},
				{X: 8.0, Y: 4.0},
				{X: 8.0, Y: 5.0},
				{X: 8.0, Y: 6.0},
				{X: 7.0, Y: 6.0},
				{X: 6.0, Y: 6.0},
				{X: 6.0, Y: 5.0},
				{X: 6.0, Y: 4.0},
				{X: 6.0, Y: 3.0},
				{X: 6.0, Y: 2.0},
				{X: 6.0, Y: 1.0},
			},
		},
		{
			Runner: "nihal",
			Coords: []dtoschema.CoordinateStruct{
				{X: 1.0, Y: 0.0},
				{X: 2.0, Y: 0.0},
				{X: 3.0, Y: 0.0},
				{X: 4.0, Y: 0.0},
				{X: 5.0, Y: 0.0},
				{X: 6.0, Y: 0.0},
				{X: 6.0, Y: 1.0},
				{X: 6.0, Y: 2.0},
				{X: 6.0, Y: 3.0},
				{X: 6.0, Y: 4.0},
				{X: 6.0, Y: 5.0},
				{X: 6.0, Y: 6.0},
				{X: 5.0, Y: 6.0},
				{X: 4.0, Y: 6.0},
				{X: 3.0, Y: 6.0},
				{X: 2.0, Y: 6.0},
				{X: 1.0, Y: 6.0},
				{X: 1.0, Y: 5.0},
				{X: 1.0, Y: 4.0},
				{X: 1.0, Y: 3.0},
				{X: 1.0, Y: 2.0},
				{X: 1.0, Y: 1.0},
			},
		},
	}
	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Two runners
// Only overlap one a line
func TestEatPolygon11(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}

	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 1.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 1.0, "nihal1")

	addToLiveLinesData(&liveLinesData, 1.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 1.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 5.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 3.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 1.0, 1.0, "nihal")

	polygonData := []dtoschema.PolygonData{}
	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{
			Runner: "nihal1",
			Coords: []dtoschema.CoordinateStruct{
				{X: 6.0, Y: 0.0},
				{X: 7.0, Y: 0.0},
				{X: 8.0, Y: 0.0},
				{X: 9.0, Y: 0.0},
				{X: 9.0, Y: 1.0},
				{X: 9.0, Y: 2.0},
				{X: 9.0, Y: 3.0},
				{X: 9.0, Y: 4.0},
				{X: 9.0, Y: 5.0},
				{X: 9.0, Y: 6.0},
				{X: 8.0, Y: 6.0},
				{X: 7.0, Y: 6.0},
				{X: 6.0, Y: 6.0},
			},
		},
		{
			Runner: "nihal",
			Coords: []dtoschema.CoordinateStruct{
				{X: 1.0, Y: 0.0},
				{X: 2.0, Y: 0.0},
				{X: 3.0, Y: 0.0},
				{X: 4.0, Y: 0.0},
				{X: 5.0, Y: 0.0},
				{X: 6.0, Y: 0.0},
				{X: 6.0, Y: 1.0},
				{X: 6.0, Y: 2.0},
				{X: 6.0, Y: 3.0},
				{X: 6.0, Y: 4.0},
				{X: 6.0, Y: 5.0},
				{X: 6.0, Y: 6.0},
				{X: 5.0, Y: 6.0},
				{X: 4.0, Y: 6.0},
				{X: 3.0, Y: 6.0},
				{X: 2.0, Y: 6.0},
				{X: 1.0, Y: 6.0},
				{X: 1.0, Y: 5.0},
				{X: 1.0, Y: 4.0},
				{X: 1.0, Y: 3.0},
				{X: 1.0, Y: 2.0},
				{X: 1.0, Y: 1.0},
			},
		},
	}
	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Two runners
// Only overlap one a point
func TestEatPolygon12(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}

	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 10.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 11.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 12.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 12.0, 7.0, "nihal")
	addToLiveLinesData(&liveLinesData, 12.0, 8.0, "nihal")
	addToLiveLinesData(&liveLinesData, 12.0, 9.0, "nihal")
	addToLiveLinesData(&liveLinesData, 12.0, 10.0, "nihal")
	addToLiveLinesData(&liveLinesData, 12.0, 11.0, "nihal")
	addToLiveLinesData(&liveLinesData, 12.0, 12.0, "nihal")
	addToLiveLinesData(&liveLinesData, 11.0, 12.0, "nihal")
	addToLiveLinesData(&liveLinesData, 10.0, 12.0, "nihal")
	addToLiveLinesData(&liveLinesData, 9.0, 12.0, "nihal")
	addToLiveLinesData(&liveLinesData, 9.0, 11.0, "nihal")
	addToLiveLinesData(&liveLinesData, 9.0, 10.0, "nihal")
	addToLiveLinesData(&liveLinesData, 9.0, 9.0, "nihal")
	addToLiveLinesData(&liveLinesData, 9.0, 8.0, "nihal")
	addToLiveLinesData(&liveLinesData, 9.0, 7.0, "nihal")

	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 1.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 9.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 8.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 7.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 6.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 5.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 3.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal1")
	addToLiveLinesData(&liveLinesData, 6.0, 1.0, "nihal1")

	polygonData := []dtoschema.PolygonData{}
	_, result, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expected := []dtoschema.PolygonData{
		{
			Runner: "nihal1",
			Coords: []dtoschema.CoordinateStruct{
				{X: 6.0, Y: 0.0},
				{X: 7.0, Y: 0.0},
				{X: 8.0, Y: 0.0},
				{X: 9.0, Y: 0.0},
				{X: 9.0, Y: 1.0},
				{X: 9.0, Y: 2.0},
				{X: 9.0, Y: 3.0},
				{X: 9.0, Y: 4.0},
				{X: 9.0, Y: 5.0},
				{X: 9.0, Y: 6.0},
				{X: 8.0, Y: 6.0},
				{X: 7.0, Y: 6.0},
				{X: 6.0, Y: 6.0},
				{X: 6.0, Y: 5.0},
				{X: 6.0, Y: 4.0},
				{X: 6.0, Y: 3.0},
				{X: 6.0, Y: 2.0},
				{X: 6.0, Y: 1.0},
			},
		},
		{
			Runner: "nihal",
			Coords: []dtoschema.CoordinateStruct{
				{X: 9.0, Y: 6.0},
				{X: 10.0, Y: 6.0},
				{X: 11.0, Y: 6.0},
				{X: 12.0, Y: 6.0},
				{X: 12.0, Y: 7.0},
				{X: 12.0, Y: 8.0},
				{X: 12.0, Y: 9.0},
				{X: 12.0, Y: 10.0},
				{X: 12.0, Y: 11.0},
				{X: 12.0, Y: 12.0},
				{X: 11.0, Y: 12.0},
				{X: 10.0, Y: 12.0},
				{X: 9.0, Y: 12.0},
				{X: 9.0, Y: 11.0},
				{X: 9.0, Y: 10.0},
				{X: 9.0, Y: 9.0},
				{X: 9.0, Y: 8.0},
				{X: 9.0, Y: 7.0},
			},
		},
	}
	if !checkIfEqualPolygonData(result, expected) {
		prettyPrint("Expected: ", expected)
		prettyPrint("Got: ", result)
		t.Errorf("Expected %v, got %v", expected, result)
	}
}

// Two runners
// One has polygon, the other has a live path partially overlapping the polygon
func TestEatPolygon13(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 10.0, 0.0, "nihal")

	polygonData := []dtoschema.PolygonData{}

	p1 := dtoschema.PolygonData{
		Runner: "nihal1",
		Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 6.0},
			{X: 5.0, Y: 6.0},
			{X: 7.0, Y: 6.0},
			{X: 7.0, Y: 5.0},
			{X: 7.0, Y: 4.0},
			{X: 7.0, Y: 3.0},
			{X: 7.0, Y: 2.0},
			{X: 7.0, Y: 1.0},
			{X: 7.0, Y: 0.0},
			{X: 7.0, Y: -1.0},
			{X: 7.0, Y: -2.0},
			{X: 7.0, Y: -3.0},
			{X: 6.0, Y: -3.0},
			{X: 5.0, Y: -3.0},
			{X: 4.0, Y: -3.0},
			{X: 4.0, Y: -2.0},
			{X: 4.0, Y: -1.0},
			{X: 4.0, Y: 0.0},
			{X: 4.0, Y: 1.0},
			{X: 4.0, Y: 2.0},
			{X: 4.0, Y: 3.0},
			{X: 4.0, Y: 4.0},
			{X: 4.0, Y: 5.0},
		},
	}
	polygonData = append(polygonData, p1)
	actualLiveLineData, actualPolygonData, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}
	expectedPolygonData := []dtoschema.PolygonData{
		{
			Runner: "nihal1",
			Coords: []dtoschema.CoordinateStruct{
				{X: 4.0, Y: 6.0},
				{X: 5.0, Y: 6.0},
				{X: 7.0, Y: 6.0},
				{X: 7.0, Y: 5.0},
				{X: 7.0, Y: 4.0},
				{X: 7.0, Y: 3.0},
				{X: 7.0, Y: 2.0},
				{X: 7.0, Y: 1.0},
				{X: 7.0, Y: 0.0},
				{X: 7.0, Y: -1.0},
				{X: 7.0, Y: -2.0},
				{X: 7.0, Y: -3.0},
				{X: 6.0, Y: -3.0},
				{X: 5.0, Y: -3.0},
				{X: 4.0, Y: -3.0},
				{X: 4.0, Y: -2.0},
				{X: 4.0, Y: -1.0},
				{X: 4.0, Y: 0.0},
				{X: 4.0, Y: 1.0},
				{X: 4.0, Y: 2.0},
				{X: 4.0, Y: 3.0},
				{X: 4.0, Y: 4.0},
				{X: 4.0, Y: 5.0},
			},
		},
	}
	expectedLiveLineData := []dtoschema.LiveLinesData{
		{X: 8.0, Y: 0.0, Sender: "nihal"},
		{X: 9.0, Y: 0.0, Sender: "nihal"},
		{X: 10.0, Y: 0.0, Sender: "nihal"},
	}

	if !checkIfEqualPolygonData(actualPolygonData, expectedPolygonData) {
		prettyPrint("Expected: ", expectedPolygonData)
		prettyPrint("Got: ", actualPolygonData)
		t.Errorf("Expected %v, got %v", expectedPolygonData, actualPolygonData)
	}

	if !checkIfEqualLiveLinesData(actualLiveLineData, expectedLiveLineData) {
		prettyPrint2("Expected: ", expectedLiveLineData)
		prettyPrint2("Got: ", actualLiveLineData)
		t.Errorf("Expected %v, got %v", expectedLiveLineData, actualLiveLineData)
	}
}

// Two runners
// One has polygon, the other has a live path partially overlapping the polygon
func TestEatPolygon14(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 1.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 3.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 9.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 10.0, 0.0, "nihal")

	polygonData := []dtoschema.PolygonData{}

	p1 := dtoschema.PolygonData{
		Runner: "nihal1",
		Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 6.0},
			{X: 5.0, Y: 6.0},
			{X: 7.0, Y: 6.0},
			{X: 7.0, Y: 5.0},
			{X: 7.0, Y: 4.0},
			{X: 7.0, Y: 3.0},
			{X: 7.0, Y: 2.0},
			{X: 7.0, Y: 1.0},
			{X: 7.0, Y: 0.0},
			{X: 7.0, Y: -1.0},
			{X: 7.0, Y: -2.0},
			{X: 7.0, Y: -3.0},
			{X: 6.0, Y: -3.0},
			{X: 5.0, Y: -3.0},
			{X: 4.0, Y: -3.0},
			{X: 4.0, Y: -2.0},
			{X: 4.0, Y: -1.0},
			{X: 4.0, Y: 0.0},
			{X: 4.0, Y: 1.0},
			{X: 4.0, Y: 2.0},
			{X: 4.0, Y: 3.0},
			{X: 4.0, Y: 4.0},
			{X: 4.0, Y: 5.0},
		},
	}
	polygonData = append(polygonData, p1)
	actualLiveLineData, actualPolygonData, err := processData(liveLinesData, polygonData, getRunProcessorConfig())

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}
	expectedPolygonData := []dtoschema.PolygonData{
		{
			Runner: "nihal1",
			Coords: []dtoschema.CoordinateStruct{
				{X: 4.0, Y: 6.0},
				{X: 5.0, Y: 6.0},
				{X: 7.0, Y: 6.0},
				{X: 7.0, Y: 5.0},
				{X: 7.0, Y: 4.0},
				{X: 7.0, Y: 3.0},
				{X: 7.0, Y: 2.0},
				{X: 7.0, Y: 1.0},
				{X: 7.0, Y: 0.0},
				{X: 7.0, Y: -1.0},
				{X: 7.0, Y: -2.0},
				{X: 7.0, Y: -3.0},
				{X: 6.0, Y: -3.0},
				{X: 5.0, Y: -3.0},
				{X: 4.0, Y: -3.0},
				{X: 4.0, Y: -2.0},
				{X: 4.0, Y: -1.0},
				{X: 4.0, Y: 0.0},
				{X: 4.0, Y: 1.0},
				{X: 4.0, Y: 2.0},
				{X: 4.0, Y: 3.0},
				{X: 4.0, Y: 4.0},
				{X: 4.0, Y: 5.0},
			},
		},
	}
	expectedLiveLineData := []dtoschema.LiveLinesData{
		{X: 8.0, Y: 0.0, Sender: "nihal"},
		{X: 9.0, Y: 0.0, Sender: "nihal"},
		{X: 10.0, Y: 0.0, Sender: "nihal"},
	}

	if !checkIfEqualPolygonData(actualPolygonData, expectedPolygonData) {
		prettyPrint("Expected: ", expectedPolygonData)
		prettyPrint("Got: ", actualPolygonData)
		t.Errorf("Expected %v, got %v", expectedPolygonData, actualPolygonData)
	}

	if !checkIfEqualLiveLinesData(actualLiveLineData, expectedLiveLineData) {
		prettyPrint2("Expected: ", expectedLiveLineData)
		prettyPrint2("Got: ", actualLiveLineData)
		t.Errorf("Expected %v, got %v", expectedLiveLineData, actualLiveLineData)
	}
}

// Test if IsCycle check returns false if timestamp of first and last point is less than threshold
func TestIsCycleNumSecondsForCycleGreaterThanPolygon(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")

	polygonData := []dtoschema.PolygonData{}

	runnerConfig := NewRunProcessorConfig(distanceForTest, true, 3, 3)

	_, actualPolygonData, err := processData(liveLinesData, polygonData, runnerConfig)

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expectedPolygonData := []dtoschema.PolygonData{}

	if !checkIfEqualPolygonData(actualPolygonData, expectedPolygonData) {
		prettyPrint("Expected: ", expectedPolygonData)
		prettyPrint("Got: ", actualPolygonData)
		t.Errorf("Expected %v, got %v", expectedPolygonData, actualPolygonData)
	}

}

// Test if IsCycle check returns true if timestamp of first and last point is more than threshold
func TestIsCycleNumSecondsForCycleLessThanPolygon(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 4.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 6.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 4.0, "nihal")
	addToLiveLinesData(&liveLinesData, 0.0, 2.0, "nihal")
	addToLiveLinesData(&liveLinesData, 2.0, 0.0, "nihal")

	for i := range liveLinesData {
		liveLinesData[i].Time = liveLinesData[0].Time.Add(time.Duration(i) * time.Second)
	}

	polygonData := []dtoschema.PolygonData{}

	runnerConfig := NewRunProcessorConfig(distanceForTest, true, 3, 3)

	_, actualPolygonData, err := processData(liveLinesData, polygonData, runnerConfig)

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expectedPolygonData := []dtoschema.PolygonData{
		{Runner: "nihal", Coords: []dtoschema.CoordinateStruct{
			{X: 4.0, Y: 0.0},
			{X: 6.0, Y: 2.0},
			{X: 6.0, Y: 4.0},
			{X: 4.0, Y: 6.0},
			{X: 2.0, Y: 6.0},
			{X: 0.0, Y: 4.0},
			{X: 0.0, Y: 2.0},
			{X: 2.0, Y: 0.0},
		}},
	}

	if !checkIfEqualPolygonData(actualPolygonData, expectedPolygonData) {
		prettyPrint("Expected: ", expectedPolygonData)
		prettyPrint("Got: ", actualPolygonData)
		t.Errorf("Expected %v, got %v", expectedPolygonData, actualPolygonData)
	}
}

// Test if isCycle returns false for single point
func TestIsCycleSinglePoint(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")

	polygonData := []dtoschema.PolygonData{}

	runnerConfig := NewRunProcessorConfig(distanceForTest, true, 0, 3)

	_, actualPolygonData, err := processData(liveLinesData, polygonData, runnerConfig)

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expectedPolygonData := []dtoschema.PolygonData{}

	if !checkIfEqualPolygonData(actualPolygonData, expectedPolygonData) {
		prettyPrint("Expected: ", expectedPolygonData)
		prettyPrint("Got: ", actualPolygonData)
		t.Errorf("Expected %v, got %v", expectedPolygonData, actualPolygonData)
	}

}

// Test if isCycle returns false for a non closed loop crossing time threshold
func TestIsCycleNoLoopCrossingThreshold(t *testing.T) {
	liveLinesData := []dtoschema.LiveLinesData{}
	addToLiveLinesData(&liveLinesData, 4.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 5.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 6.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 7.0, 0.0, "nihal")
	addToLiveLinesData(&liveLinesData, 8.0, 0.0, "nihal")

	for i := range liveLinesData {
		liveLinesData[i].Time = liveLinesData[0].Time.Add(time.Duration(i) * time.Second)
	}

	polygonData := []dtoschema.PolygonData{}

	runnerConfig := NewRunProcessorConfig(distanceForTest, true, 3, 3)

	_, actualPolygonData, err := processData(liveLinesData, polygonData, runnerConfig)

	if err != nil {
		t.Errorf("Failed to process data: %s", err)
	}

	expectedPolygonData := []dtoschema.PolygonData{}

	if !checkIfEqualPolygonData(actualPolygonData, expectedPolygonData) {
		prettyPrint("Expected: ", expectedPolygonData)
		prettyPrint("Got: ", actualPolygonData)
		t.Errorf("Expected %v, got %v", expectedPolygonData, actualPolygonData)
	}

}
