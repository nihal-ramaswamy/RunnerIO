package services

import (
	"math"
	"slices"

	"github.com/nihal-ramaswamy/RunnerIO/internal/constants"
	dtoschema "github.com/nihal-ramaswamy/RunnerIO/internal/dto/schema"
	"github.com/peterstace/simplefeatures/geom"
)

const metresPerDegree = earthRadius * math.Pi / 180

/*
lineGrid finds the places where a line comes back to itself without looking at the whole line.
The map is divided into squares, and the grid remembers which points of the line are in each one.
Points close to the newest one are always in its own square or in the 8 around it.

It also keeps running totals of the length and the area along the line. With those, a loop that is too narrow
to count is skipped at once, however many points it has. A runner going up and down one street makes thousands.
*/
type lineGrid struct {
	config   RunProcessorConfig
	rowSize  float64 // degrees of latitude
	colSize  float64 // degrees of longitude
	cols     int     // around the whole earth
	squares  map[square][]int
	last     dtoschema.LiveLinesData
	first    geom.XY   // of the line, in metres on a flat map where areas are right
	flat     []geom.XY // the points on that map, from the first one
	length   []float64 // metres from the start of the line to each point
	twoAreas []float64 // the sum of the cross products up to each point, which is twice the area
}

type square struct{ row, col int }

func newLineGrid(line []dtoschema.LiveLinesData, config RunProcessorConfig) *lineGrid {
	// Squares are larger than the closing distance, also a bit further north where they are narrower
	size := max(constants.GRID_SQUARE_METERS, 2*config.MetersThresholdForCycle)
	g := &lineGrid{config: config, rowSize: size / metresPerDegree, cols: 1, squares: map[square][]int{}}
	if shrink := math.Cos(line[0].X * math.Pi / 180); shrink > 0.1 {
		// A whole number of squares fits around the earth, so the last one is next to the first
		g.cols = int(360 / (g.rowSize / shrink))
	} // else it is close to a pole, where one long square for each row is good enough
	g.colSize = 360 / float64(g.cols)
	for _, p := range line {
		g.add(p)
	}
	return g
}

// add puts the newest point of the line on the grid.
func (g *lineGrid) add(p dtoschema.LiveLinesData) {
	i := len(g.flat)
	at := equalArea(toXY(p))
	if i == 0 {
		g.first = at
	}
	at = at.Sub(g.first)
	length, twoArea := 0.0, 0.0
	if i > 0 {
		length = g.length[i-1] + g.config.DistanceFunc(g.last.X, g.last.Y, p.X, p.Y)
		twoArea = g.twoAreas[i-1] + g.flat[i-1].Cross(at)
	}
	g.flat = append(g.flat, at)
	g.length = append(g.length, length)
	g.twoAreas = append(g.twoAreas, twoArea)
	g.last = p

	s := g.squareOf(p)
	g.squares[s] = append(g.squares[s], i)
}

func (g *lineGrid) squareOf(p dtoschema.LiveLinesData) square {
	return square{
		row: int(math.Floor(p.X / g.rowSize)),
		col: g.wrap(int(math.Floor((p.Y + 180) / g.colSize))),
	}
}

func (g *lineGrid) wrap(col int) int {
	return (col + g.cols) % g.cols
}

// loopStarts returns the points where a loop that ends at the newest point can start, oldest first.
// It leaves out points that are too far away and loops that are too narrow. The others still need a real check.
func (g *lineGrid) loopStarts() []int {
	at := g.squareOf(g.last)
	cols := []int{at.col}
	for _, col := range []int{g.wrap(at.col - 1), g.wrap(at.col + 1)} {
		if !slices.Contains(cols, col) {
			cols = append(cols, col)
		}
	}
	starts := []int{}
	for row := at.row - 1; row <= at.row+1; row++ {
		for _, col := range cols {
			for _, i := range g.squares[square{row, col}] {
				if i < len(g.flat)-1 && !g.isTooNarrow(i) {
					starts = append(starts, i)
				}
			}
		}
	}
	slices.Sort(starts)
	return starts
}

// isTooNarrow is only true if isWide is surely false for the loop from this point to the newest one.
// Running totals are rounded a little differently, so isWide decides about the loops that are close to the limit.
func (g *lineGrid) isTooNarrow(start int) bool {
	end := len(g.flat) - 1
	area := math.Abs(g.twoAreas[end]-g.twoAreas[start]+g.flat[end].Cross(g.flat[start])) / 2
	length := g.length[end] - g.length[start] // without the step that closes the loop, so never too long
	return area*1.001+1 < length/2*g.config.MetersThresholdForCycle
}
