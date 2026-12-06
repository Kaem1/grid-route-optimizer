package optimization

// Legacy identifiers remain accepted for existing API clients and experiment
// files. New code should use the descriptive names instead.
var legacyAlgorithmNames = map[string]string{
	"ls-mcpp":              DisjointAlgorithm,
	"ls-mcpp-overlap-pure": PureOverlapAlgorithm,
	"ls-mcpp-overlap":      HybridAlgorithm,
}

// NormalizeAlgorithmName translates a legacy identifier to its current name.
func NormalizeAlgorithmName(name string) string {
	if canonical, ok := legacyAlgorithmNames[name]; ok {
		return canonical
	}
	return name
}
