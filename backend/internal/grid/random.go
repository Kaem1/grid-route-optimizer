package grid

import (
	"fmt"
	"math/rand"
	"sort"
	"time"
)

// MaxRandomBoardSize matches the board editor's maximum grid dimension.
const MaxRandomBoardSize = 300

// GenerateRandomBoard creates a connected square board, random start points,
// roomy rectangular holes, and sparse walls.
func GenerateRandomBoard(size int) (GridSpec, []string, error) {
	return GenerateRandomBoardWithSeed(size, time.Now().UnixNano())
}

// GenerateRandomBoardWithSeed is deterministic for a given size and seed.
func GenerateRandomBoardWithSeed(size int, seed int64) (GridSpec, []string, error) {
	if size < 2 || size > MaxRandomBoardSize {
		return GridSpec{}, nil, fmt.Errorf("board size must be between 2 and %d", MaxRandomBoardSize)
	}

	random := rand.New(rand.NewSource(seed))
	total := size * size
	active := make([]bool, total)
	for i := range active {
		active[i] = true
	}
	walls := make(map[int64]struct{})
	removed := 0
	holeTarget := total * 15 / 100
	holeBudget := total * 18 / 100

	if size >= 6 {
		maxSide := size / 8
		if maxSide < 2 {
			maxSide = 2
		}
		if maxSide > 10 {
			maxSide = 10
		}
		attempts := holeTarget*40 + 100
		for attempt := 0; attempt < attempts && removed < holeTarget; attempt++ {
			width := 2 + random.Intn(maxSide-1)
			height := 2 + random.Intn(maxSide-1)
			x := 1 + random.Intn(size-width-1)
			y := 1 + random.Intn(size-height-1)

			indices := make([]int, 0, width*height)
			for row := y; row < y+height; row++ {
				for col := x; col < x+width; col++ {
					indices = append(indices, row*size+col)
				}
			}
			if removed+len(indices) > holeBudget {
				continue
			}
			if removeCellsIfConnected(active, indices, walls, size, total-removed) {
				removed += len(indices)
			}
		}

		smallHoleTarget := total / 250
		if smallHoleTarget < 1 {
			smallHoleTarget = 1
		}
		if smallHoleTarget > 8 {
			smallHoleTarget = 8
		}
		for added, attempt := 0, 0; added < smallHoleTarget && attempt < smallHoleTarget*30 && removed < holeBudget; attempt++ {
			x := 1 + random.Intn(size-2)
			y := 1 + random.Intn(size-2)
			if removeCellsIfConnected(active, []int{y*size + x}, walls, size, total-removed) {
				removed++
				added++
			}
		}
	}

	wallTarget := total / 180
	if wallTarget < 1 {
		wallTarget = 1
	}
	if wallTarget > 24 {
		wallTarget = 24
	}
	for added, attempt := 0, 0; added < wallTarget && attempt < wallTarget*30; attempt++ {
		cell := random.Intn(total)
		if !active[cell] {
			continue
		}
		x, y := cell%size, cell/size
		directions := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
		direction := directions[random.Intn(len(directions))]
		nx, ny := x+direction[0], y+direction[1]
		if nx < 0 || nx >= size || ny < 0 || ny >= size {
			continue
		}
		neighbor := ny*size + nx
		if !active[neighbor] {
			continue
		}
		key := edgeCode(cell, neighbor, total)
		if _, exists := walls[key]; exists {
			continue
		}
		walls[key] = struct{}{}
		if connected(active, walls, size, total-removed) {
			added++
		} else {
			delete(walls, key)
		}
	}

	spec := GridSpec{Cols: size, Rows: size}
	spec.ActiveVertices = make([]string, 0, total-removed)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if active[y*size+x] {
				spec.ActiveVertices = append(spec.ActiveVertices, VertexID(x, y))
			}
		}
	}
	spec.Walls = make([]string, 0, len(walls))
	for key := range walls {
		a, b := int(key/int64(total)), int(key%int64(total))
		spec.Walls = append(spec.Walls, EdgeKey(
			VertexID(a%size, a/size),
			VertexID(b%size, b/size),
		))
	}
	sort.Strings(spec.Walls)
	return spec, randomStartPoints(spec, random), nil
}

func randomStartPoints(spec GridSpec, random *rand.Rand) []string {
	// Use one start per five columns, rounded up, and sample without replacement.
	count := (spec.Cols + 4) / 5
	if count > len(spec.ActiveVertices) {
		count = len(spec.ActiveVertices)
	}
	order := random.Perm(len(spec.ActiveVertices))
	startPoints := make([]string, count)
	for i := range startPoints {
		startPoints[i] = spec.ActiveVertices[order[i]]
	}
	return startPoints
}

func removeCellsIfConnected(active []bool, indices []int, walls map[int64]struct{}, size, activeCount int) bool {
	for _, index := range indices {
		if !active[index] {
			return false
		}
	}
	for _, index := range indices {
		active[index] = false
	}
	if connected(active, walls, size, activeCount-len(indices)) {
		return true
	}
	for _, index := range indices {
		active[index] = true
	}
	return false
}

func connected(active []bool, walls map[int64]struct{}, size, activeCount int) bool {
	start := 0
	for start < len(active) && !active[start] {
		start++
	}
	if start == len(active) {
		return false
	}

	visited := make([]bool, len(active))
	visited[start] = true
	queue := []int{start}
	for head := 0; head < len(queue); head++ {
		cell := queue[head]
		x, y := cell%size, cell/size
		for _, direction := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+direction[0], y+direction[1]
			if nx < 0 || nx >= size || ny < 0 || ny >= size {
				continue
			}
			neighbor := ny*size + nx
			if !active[neighbor] || visited[neighbor] {
				continue
			}
			if _, blocked := walls[edgeCode(cell, neighbor, len(active))]; blocked {
				continue
			}
			visited[neighbor] = true
			queue = append(queue, neighbor)
		}
	}
	return len(queue) == activeCount
}

func edgeCode(a, b, total int) int64 {
	if a > b {
		a, b = b, a
	}
	return int64(a)*int64(total) + int64(b)
}
