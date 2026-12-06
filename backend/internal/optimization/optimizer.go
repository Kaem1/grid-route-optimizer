package optimization

import "sort"

// Algorithm computes a Solution for a given Problem.
type Algorithm interface {
	Name() string
	Solve(problem Problem) (Solution, error)
}

// Registry looks up algorithms by name.
type Registry struct {
	algorithms map[string]Algorithm
}

// NewRegistry builds a registry from the given algorithms, keyed by Name().
func NewRegistry(algorithms ...Algorithm) *Registry {
	r := &Registry{algorithms: make(map[string]Algorithm, len(algorithms))}
	for _, a := range algorithms {
		r.algorithms[a.Name()] = a
	}
	return r
}

// NewDefaultRegistry returns the algorithms exposed by the backend and the
// standalone scenario runner.
func NewDefaultRegistry() *Registry {
	return NewRegistry(STCBalancedCuts{}, DisjointOptimizer{}, OverlapOptimizer{})
}

// Get looks up an algorithm by name.
func (r *Registry) Get(name string) (Algorithm, bool) {
	a, ok := r.algorithms[name]
	return a, ok
}

// Names lists all registered algorithm names, sorted for stable output.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.algorithms))
	for name := range r.algorithms {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
