package diff

import (
	"fmt"
	"sync"
)

// DiffAlgorithm generates an EdDiff from two line slices.
type DiffAlgorithm func(from []string, to []string) (EdDiff, error)

var (
	registryMu  sync.RWMutex
	registry    = make(map[string]DiffAlgorithm)
	defaultAlgo string
)

// Register registers a diff algorithm with a name.
func Register(name string, algo DiffAlgorithm) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[name] = algo
}

// GetAlgorithm returns the registered algorithm by name.
func GetAlgorithm(name string) (DiffAlgorithm, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return getAlgorithm(name)
}

func getAlgorithm(name string) (DiffAlgorithm, error) {
	if algo, ok := registry[name]; ok {
		return algo, nil
	}
	return nil, fmt.Errorf("diff algorithm %q not found", name)
}

// DefaultAlgorithm returns the algorithm selected by SetDefaultAlgorithm.
func DefaultAlgorithm() (DiffAlgorithm, error) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	if defaultAlgo == "" {
		return nil, fmt.Errorf("no diff algorithms registered")
	}
	return getAlgorithm(defaultAlgo)
}

// SetDefaultAlgorithm sets the default algorithm by name.
func SetDefaultAlgorithm(name string) error {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, ok := registry[name]; !ok {
		return fmt.Errorf("diff algorithm %q not found", name)
	}
	defaultAlgo = name
	return nil
}

// ListAlgorithms returns a list of registered algorithm names.
func ListAlgorithms() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	var keys []string
	for k := range registry {
		keys = append(keys, k)
	}
	return keys
}
