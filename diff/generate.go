package diff

import "fmt"

// Generate generates an EdDiff using the registered default algorithm.
func Generate(from []string, to []string) (EdDiff, error) {
	registryMu.RLock()
	var algorithm DiffAlgorithm
	if defaultAlgo != "" {
		algorithm = registry[defaultAlgo]
	} else {
		algorithm = registry["znkr"]
	}
	registryMu.RUnlock()
	if algorithm == nil {
		algorithm = GenerateEdDiffFromLines
	}
	return algorithm(from, to)
}

// WithAlgorithm selects a registered diff algorithm for one call.
type WithAlgorithm string

// GenerateWithOptions generates an EdDiff using the last WithAlgorithm or
// DiffAlgorithm supplied. Without a selection it behaves like Generate.
func GenerateWithOptions(from, to []string, ops ...any) (EdDiff, error) {
	var choice any
	for _, op := range ops {
		switch op := op.(type) {
		case WithAlgorithm, DiffAlgorithm:
			choice = op
		default:
			return nil, fmt.Errorf("unsupported diff generation option %T", op)
		}
	}
	switch choice := choice.(type) {
	case WithAlgorithm:
		algorithm, err := GetAlgorithm(string(choice))
		if err != nil {
			return nil, err
		}
		if algorithm == nil {
			return nil, fmt.Errorf("diff algorithm %q is nil", choice)
		}
		return algorithm(from, to)
	case DiffAlgorithm:
		if choice == nil {
			return nil, fmt.Errorf("nil diff algorithm")
		}
		return choice(from, to)
	default:
		return Generate(from, to)
	}
}
