package eval

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/elaous/polymorph/syntax"
)

// Values are bool, int64, string, []any, *Map or *Resource.

type Map struct {
	Keys   []string
	Values map[string]any
	// Positions holds where each key was written, when it came from source.
	Positions map[string]syntax.Pos
}

func NewMap() *Map { return &Map{Values: map[string]any{}, Positions: map[string]syntax.Pos{}} }

func (m *Map) SetAt(key string, v any, pos syntax.Pos) {
	m.Set(key, v)
	m.Positions[key] = pos
}

func (m *Map) Set(key string, v any) {
	if _, ok := m.Values[key]; !ok {
		m.Keys = append(m.Keys, key)
	}
	m.Values[key] = v
}

func (m *Map) Get(key string) (any, bool) {
	v, ok := m.Values[key]
	return v, ok
}

func (m *Map) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, k := range m.Keys {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, _ := json.Marshal(k)
		val, err := json.Marshal(m.Values[k])
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(val)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

type Resource struct {
	Kind   string     `json:"kind"`
	Name   string     `json:"name"`
	Fields *Map       `json:"fields"`
	Pos    syntax.Pos `json:"-"`
}

type Result struct {
	Project   string      `json:"project"`
	Resources []*Resource `json:"resources"`
}

func typeName(v any) string {
	switch v.(type) {
	case bool:
		return "bool"
	case int64:
		return "int"
	case string:
		return "string"
	case []any:
		return "list"
	case *Map:
		return "map"
	case *Resource:
		return "resource"
	}
	return fmt.Sprintf("%T", v)
}

func equal(a, b any) bool {
	switch x := a.(type) {
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case *Map:
		y, ok := b.(*Map)
		if !ok || len(x.Keys) != len(y.Keys) {
			return false
		}
		for _, k := range x.Keys {
			other, ok := y.Get(k)
			if !ok || !equal(x.Values[k], other) {
				return false
			}
		}
		return true
	case *Resource:
		y, ok := b.(*Resource)
		return ok && x == y
	}
	return a == b
}
