// Package grid builds the domain graph for a rectangular 2D board out of a
// wire-friendly GridSpec. It is the "Krata 2D" from project instructions
// section 16, and doubles as the Subgraph builder from section 6/34: the
// frontend already resolved which cells are selected, so ActiveVertices here
// plays the role of the target subgraph's vertex set.
package grid

import (
	"fmt"
	"strconv"
	"strings"

	"grid-route-optimizer/internal/graph"
)

// GridSpec is the wire-friendly definition of a grid board sent by the
// frontend: its dimensions, which cells are part of the board, and which
// adjacent cell pairs have a wall between them. IDs use the same "x,y"
// (2D) / "x,y,z" (3D) and "a|b" string formats produced by
// frontend/src/graph/grid.ts, so the API layer can pass request data
// through unchanged.
//
// Dimensions is 2 (or 0, meaning the default 2) or 3. Depth is the number of
// layers and is only used when Dimensions == 3.
type GridSpec struct {
	Dimensions     int
	Cols           int
	Rows           int
	Depth          int
	ActiveVertices []string
	Walls          []string
}

// Only "positive" directions are checked while connecting vertices; walking
// every active cell and looking right/down/up-a-layer still visits every
// adjacent pair exactly once.
var (
	neighborOffsets2D = [][3]int{{1, 0, 0}, {0, 1, 0}}
	neighborOffsets3D = [][3]int{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
)

// VertexID formats 2D grid coordinates into the canonical vertex identifier.
func VertexID(x, y int) string {
	return fmt.Sprintf("%d,%d", x, y)
}

// VertexID3D formats 3D grid coordinates into the canonical vertex identifier.
func VertexID3D(x, y, z int) string {
	return fmt.Sprintf("%d,%d,%d", x, y, z)
}

// ParseVertexID parses a canonical 2D vertex identifier back into coordinates.
func ParseVertexID(id string) (x, y int, err error) {
	c, err := parseCoords(id, 2)
	return c[0], c[1], err
}

// ParseVertexID3D parses a canonical 3D vertex identifier back into coordinates.
func ParseVertexID3D(id string) (x, y, z int, err error) {
	c, err := parseCoords(id, 3)
	return c[0], c[1], c[2], err
}

func parseCoords(id string, dims int) (c [3]int, err error) {
	parts := strings.Split(id, ",")
	if len(parts) != dims {
		return c, fmt.Errorf("invalid vertex id %q: expected %d coordinates", id, dims)
	}
	for i, part := range parts {
		c[i], err = strconv.Atoi(part)
		if err != nil {
			return c, fmt.Errorf("invalid vertex id %q: %w", id, err)
		}
	}
	return c, nil
}

// EdgeKey builds the canonical, direction-independent key for the edge
// between two adjacent vertices (matches frontend/src/graph/grid.ts).
func EdgeKey(a, b string) string {
	if a < b {
		return a + "|" + b
	}
	return b + "|" + a
}

// ParseEdgeKey splits a canonical edge key into its two endpoint IDs.
func ParseEdgeKey(key string) (a, b string, err error) {
	parts := strings.SplitN(key, "|", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid edge key %q", key)
	}
	return parts[0], parts[1], nil
}

// Build converts a GridSpec into a domain graph: every active vertex
// becomes a graph.Vertex, and every pair of orthogonally adjacent active
// vertices is connected unless a wall blocks the passage between them (see
// project instructions, sections 8-14). 3D boards add the two vertical
// neighbors (6-neighborhood). The backend re-validates everything
// instead of trusting the frontend (section 47).
func Build(spec GridSpec) (*graph.Graph, error) {
	dims := spec.Dimensions
	if dims == 0 {
		dims = 2
	}
	if dims != 2 && dims != 3 {
		return nil, fmt.Errorf("dimensions must be 2 or 3, got %d", dims)
	}
	if spec.Cols <= 0 || spec.Rows <= 0 {
		return nil, fmt.Errorf("grid dimensions must be positive, got %dx%d", spec.Cols, spec.Rows)
	}
	depth := 1
	if dims == 3 {
		if spec.Depth <= 0 {
			return nil, fmt.Errorf("grid depth must be positive, got %d", spec.Depth)
		}
		depth = spec.Depth
	}

	formatID := func(x, y, z int) string {
		if dims == 3 {
			return VertexID3D(x, y, z)
		}
		return VertexID(x, y)
	}

	active := make(map[string]bool, len(spec.ActiveVertices))
	g := graph.New()

	for _, id := range spec.ActiveVertices {
		c, err := parseCoords(id, dims)
		if err != nil {
			return nil, err
		}
		x, y, z := c[0], c[1], c[2]
		if x < 0 || y < 0 || z < 0 || x >= spec.Cols || y >= spec.Rows || z >= depth {
			return nil, fmt.Errorf("vertex %q is outside the %dx%dx%d grid", id, spec.Cols, spec.Rows, depth)
		}
		if active[id] {
			continue
		}
		active[id] = true
		g.AddVertex(graph.Vertex{ID: graph.VertexID(id), X: x, Y: y, Z: z})
	}

	walls := make(map[string]bool, len(spec.Walls))
	for _, key := range spec.Walls {
		a, b, err := ParseEdgeKey(key)
		if err != nil {
			return nil, err
		}
		if !active[a] || !active[b] {
			return nil, fmt.Errorf("wall %q references a cell that is not part of the board", key)
		}
		walls[EdgeKey(a, b)] = true
	}

	offsets := neighborOffsets2D
	if dims == 3 {
		offsets = neighborOffsets3D
	}

	for _, v := range g.Vertices() {
		id := string(v.ID)
		for _, offset := range offsets {
			neighborID := formatID(v.X+offset[0], v.Y+offset[1], v.Z+offset[2])
			if !active[neighborID] {
				continue
			}
			if walls[EdgeKey(id, neighborID)] {
				continue
			}
			g.AddEdge(v.ID, graph.VertexID(neighborID))
		}
	}

	return g, nil
}
