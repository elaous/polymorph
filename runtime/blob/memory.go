package blob

import (
	"context"
	"sort"
	"strings"
	"sync"
)

var (
	memoryMu     sync.Mutex
	memoryStores = map[string]*memory{}
)

type memory struct {
	mu      sync.Mutex
	objects map[string][]byte
}

// NewMemory returns the in-memory driver for a bucket; the same bucket shares its objects.
func NewMemory(bucket string) Driver {
	memoryMu.Lock()
	defer memoryMu.Unlock()
	m, ok := memoryStores[bucket]
	if !ok {
		m = &memory{objects: map[string][]byte{}}
		memoryStores[bucket] = m
	}
	return m
}

func (m *memory) Get(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.objects[key]
	if !ok {
		return nil, ErrNotFound
	}
	return append([]byte(nil), data...), nil
}

func (m *memory) Put(_ context.Context, key string, data []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[key] = append([]byte(nil), data...)
	return nil
}

func (m *memory) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	return nil
}

func (m *memory) List(_ context.Context, prefix string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := []string{}
	for key := range m.objects {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys, nil
}

func (m *memory) Exists(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.objects[key]
	return ok, nil
}

// MemoryOpener opens in-memory buckets for any provider name; for tests.
func MemoryOpener(provider string) Opener { return memoryOpener(provider) }

type memoryOpener string

func (o memoryOpener) Provider() string { return string(o) }
func (o memoryOpener) OpenBucket(_ context.Context, bucket, _ string) (Driver, error) {
	return NewMemory(bucket), nil
}
