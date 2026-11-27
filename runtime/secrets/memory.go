package secrets

import (
	"context"
	"sort"
	"strings"
	"sync"
)

var (
	memoryMu     sync.Mutex
	memoryValues = map[string]string{}
)

type memory struct{}

// NewMemory returns the in-memory driver; every call shares the same secrets, for tests.
func NewMemory() Driver { return memory{} }

// ResetMemory forgets every in-memory secret.
func ResetMemory() {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	memoryValues = map[string]string{}
}

func (memory) Get(_ context.Context, name string) (string, error) {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	value, ok := memoryValues[name]
	if !ok {
		return "", ErrNotFound
	}
	return value, nil
}

func (memory) GetMany(_ context.Context, names []string) (map[string]string, error) {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	out := map[string]string{}
	for _, name := range names {
		if value, ok := memoryValues[name]; ok {
			out[name] = value
		}
	}
	return out, nil
}

func directChild(name, prefix string) bool {
	return strings.HasPrefix(name, prefix+"/") && !strings.Contains(name[len(prefix)+1:], "/")
}

func (memory) List(_ context.Context, prefix string) (map[string]string, error) {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	out := map[string]string{}
	for name, value := range memoryValues {
		if directChild(name, prefix) {
			out[name] = value
		}
	}
	return out, nil
}

func (memory) Names(_ context.Context, prefix string) ([]string, error) {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	out := []string{}
	for name := range memoryValues {
		if directChild(name, prefix) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (memory) Put(_ context.Context, name, value string) error {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	memoryValues[name] = value
	return nil
}

// MemoryOpener opens the in-memory store for a provider name; for tests.
func MemoryOpener(provider string) Opener { return memoryOpener(provider) }

type memoryOpener string

func (o memoryOpener) Provider() string { return string(o) }
func (o memoryOpener) OpenStore(context.Context, string, string, string) (Driver, error) {
	return NewMemory(), nil
}
