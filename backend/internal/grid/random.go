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

	spec := GridSpec{Cols: size, Rows: size}
	spec.ActiveVertices = make([]string, 0, total-removed)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if active[y*size+x] {
				spec.ActiveVertices = append(spec.ActiveVertices, VertexID(x, y))
			}
		}
	}
	spec.Walls = generateRandomWalls(active, size, total-removed, walls, random)
	return spec, randomStartPoints(spec, random), nil
}

func generateRandomWalls(active []bool, size, activeCount int, walls map[int64]struct{}, random *rand.Rand) []string {
	return generateRandomWallsRect(active, size, size, activeCount, walls, random)
}

func generateRandomWallsRect(active []bool, cols, rows, activeCount int, walls map[int64]struct{}, random *rand.Rand) []string {
	total := cols * rows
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
		x, y := cell%cols, cell/cols
		directions := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
		direction := directions[random.Intn(len(directions))]
		nx, ny := x+direction[0], y+direction[1]
		if nx < 0 || nx >= cols || ny < 0 || ny >= rows {
			continue
		}
		neighbor := ny*cols + nx
		if !active[neighbor] {
			continue
		}
		key := edgeCode(cell, neighbor, total)
		if _, exists := walls[key]; exists {
			continue
		}
		walls[key] = struct{}{}
		if wallHasSquareDetour(active, walls, cols, rows, cell, neighbor) || connectedRect(active, walls, cols, rows, activeCount) {
			added++
		} else {
			delete(walls, key)
		}
	}

	result := make([]string, 0, len(walls))
	for key := range walls {
		a, b := int(key/int64(total)), int(key%int64(total))
		result = append(result, EdgeKey(
			VertexID(a%cols, a/cols),
			VertexID(b%cols, b/cols),
		))
	}
	sort.Strings(result)
	return result
}

func wallHasSquareDetour(active []bool, walls map[int64]struct{}, cols, rows, a, b int) bool {
	ax, ay, bx, by := a%cols, a/cols, b%cols, b/cols
	for _, step := range []int{-1, 1} {
		dx, dy := 0, step
		if ax == bx {
			dx, dy = step, 0
		}
		cx, cy, dx2, dy2 := ax+dx, ay+dy, bx+dx, by+dy
		if cx < 0 || cx >= cols || dx2 < 0 || dx2 >= cols || cy < 0 || cy >= rows || dy2 < 0 || dy2 >= rows {
			continue
		}
		c, d := cy*cols+cx, dy2*cols+dx2
		if !active[c] || !active[d] {
			continue
		}
		_, acBlocked := walls[edgeCode(a, c, len(active))]
		_, cdBlocked := walls[edgeCode(c, d, len(active))]
		_, dbBlocked := walls[edgeCode(d, b, len(active))]
		if !acBlocked && !cdBlocked && !dbBlocked {
			return true
		}
	}
	return false
}

// GenerateConfiguredRandomBoard creates the same seeded, connected board for
// editing and benchmarking.
func GenerateConfiguredRandomBoard(cols, rows, obstaclePercent, robotCount int, seed int64) (GridSpec, []string, error) {
	if cols < 2 || cols > MaxRandomBoardSize || rows < 2 || rows > MaxRandomBoardSize {
		return GridSpec{}, nil, fmt.Errorf("board dimensions must be between 2 and %d", MaxRandomBoardSize)
	}
	if obstaclePercent < 0 || obstaclePercent > 90 {
		return GridSpec{}, nil, fmt.Errorf("obstacle percentage must be between 0 and 90")
	}

	total := cols * rows
	target := total * obstaclePercent / 100
	activeCount := total - target
	if robotCount < 1 || robotCount > activeCount {
		return GridSpec{}, nil, fmt.Errorf("robot count must be between 1 and %d for this board", activeCount)
	}
	random := rand.New(rand.NewSource(seed))
	active := make([]bool, total)
	for i := range active {
		active[i] = true
	}
	checker := newConnectivityChecker(cols, rows)
	removed := 0
	for removed < target {
		order := random.Perm(total)
		progress := 0
		for i := 0; i < len(order) && removed < target; {
			batch := make([]int, 0, min(10, target-removed))
			for i < len(order) && len(batch) < cap(batch) {
				cell := order[i]
				i++
				if active[cell] {
					active[cell] = false
					batch = append(batch, cell)
				}
			}
			if len(batch) == 0 {
				continue
			}
			if checker.connected(active, nil, total-removed-len(batch)) {
				removed += len(batch)
				progress += len(batch)
				continue
			}
			for _, cell := range batch {
				active[cell] = true
			}
			for _, cell := range batch {
				active[cell] = false
				if checker.connected(active, nil, total-removed-1) {
					removed++
					progress++
				} else {
					active[cell] = true
				}
			}
		}
		if progress == 0 {
			return GridSpec{}, nil, fmt.Errorf("cannot remove %d obstacles while preserving connectivity (removed %d)", target, removed)
		}
	}

	walls := make(map[int64]struct{})
	edges := make([]int64, 0, 2*activeCount)
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			cell := y*cols + x
			if active[cell] {
				if x+1 < cols && active[cell+1] {
					edges = append(edges, edgeCode(cell, cell+1, total))
				}
				if y+1 < rows && active[cell+cols] {
					edges = append(edges, edgeCode(cell, cell+cols, total))
				}
			}
		}
	}
	// A connected graph must retain at least activeCount-1 edges.
	wallTarget := min(len(edges)*5/100, len(edges)-activeCount+1)
	random.Shuffle(len(edges), func(i, j int) { edges[i], edges[j] = edges[j], edges[i] })
	for _, edge := range edges {
		if len(walls) == wallTarget {
			break
		}
		a, b := int(edge/int64(total)), int(edge%int64(total))
		walls[edge] = struct{}{}
		if !wallHasSquareDetour(active, walls, cols, rows, a, b) && !checker.connected(active, walls, activeCount) {
			delete(walls, edge)
		}
	}
	if len(walls) != wallTarget {
		return GridSpec{}, nil, fmt.Errorf("cannot place %d walls while preserving connectivity (placed %d)", wallTarget, len(walls))
	}

	spec := GridSpec{Cols: cols, Rows: rows, ActiveVertices: make([]string, 0, activeCount)}
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if active[y*cols+x] {
				spec.ActiveVertices = append(spec.ActiveVertices, VertexID(x, y))
			}
		}
	}
	spec.Walls = make([]string, 0, len(walls))
	for edge := range walls {
		a, b := int(edge/int64(total)), int(edge%int64(total))
		spec.Walls = append(spec.Walls, EdgeKey(VertexID(a%cols, a/cols), VertexID(b%cols, b/cols)))
	}
	sort.Strings(spec.Walls)
	order := random.Perm(len(spec.ActiveVertices))
	startPoints := make([]string, robotCount)
	for i := range startPoints {
		startPoints[i] = spec.ActiveVertices[order[i]]
	}
	return spec, startPoints, nil
}

type connectivityChecker struct {
	cols, rows int
	seen       []uint32
	queue      []int
	generation uint32
}

func newConnectivityChecker(cols, rows int) *connectivityChecker {
	return &connectivityChecker{cols: cols, rows: rows, seen: make([]uint32, cols*rows), queue: make([]int, cols*rows)}
}

func (c *connectivityChecker) connected(active []bool, walls map[int64]struct{}, activeCount int) bool {
	start := 0
	for start < len(active) && !active[start] {
		start++
	}
	if start == len(active) {
		return false
	}
	c.generation++
	if c.generation == 0 {
		clear(c.seen)
		c.generation = 1
	}
	c.seen[start] = c.generation
	c.queue[0] = start
	tail := 1
	for head := 0; head < tail; head++ {
		cell := c.queue[head]
		x, y := cell%c.cols, cell/c.cols
		for _, direction := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+direction[0], y+direction[1]
			if nx < 0 || nx >= c.cols || ny < 0 || ny >= c.rows {
				continue
			}
			next := ny*c.cols + nx
			if !active[next] || c.seen[next] == c.generation {
				continue
			}
			if len(walls) > 0 {
				if _, blocked := walls[edgeCode(cell, next, len(active))]; blocked {
					continue
				}
			}
			c.seen[next] = c.generation
			c.queue[tail] = next
			tail++
		}
	}
	return tail == activeCount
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
	return connectedRect(active, walls, size, size, activeCount)
}

func connectedRect(active []bool, walls map[int64]struct{}, cols, rows, activeCount int) bool {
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
		x, y := cell%cols, cell/cols
		for _, direction := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			nx, ny := x+direction[0], y+direction[1]
			if nx < 0 || nx >= cols || ny < 0 || ny >= rows {
				continue
			}
			neighbor := ny*cols + nx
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
