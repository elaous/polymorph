package eval

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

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
	Kind   string
	Name   string
	Fields *Map
	Pos    syntax.Pos
}

// MarshalJSON writes a resource used as a value as a reference; Result lists them in full.
func (r *Resource) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]string{"$ref": r.Name})
}

type resourceJSON struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Fields *Map   `json:"fields"`
}

// EnvVar is an environment variable the generated code reads; Default is nil when required.
type EnvVar struct {
	Name    string  `json:"name"`
	Default *string `json:"default,omitempty"`
}

type Result struct {
	Project   string
	Env       []EnvVar
	Resources []*Resource
}

func (r Result) MarshalJSON() ([]byte, error) {
	resources := make([]resourceJSON, len(r.Resources))
	for i, res := range r.Resources {
		resources[i] = resourceJSON{Kind: res.Kind, Name: res.Name, Fields: res.Fields}
	}
	return json.Marshal(struct {
		Project   string         `json:"project"`
		Env       []EnvVar       `json:"env"`
		Resources []resourceJSON `json:"resources"`
	}{r.Project, r.Env, resources})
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
	case *Template:
		return "env value"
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

// EnvRef reads an environment variable in the generated code, not when polymorph runs.
type EnvRef struct {
	Name    string
	Default *string
}

// Template is a string that contains environment references; it has at least one.
// Parts are strings and EnvRefs.
type Template struct{ Parts []any }

func (t *Template) MarshalJSON() ([]byte, error) {
	encode := func(part any) any {
		switch p := part.(type) {
		case EnvRef:
			out := map[string]any{"$env": p.Name}
			if p.Default != nil {
				out["default"] = *p.Default
			}
			return out
		}
		return part
	}
	if len(t.Parts) == 1 {
		return json.Marshal(encode(t.Parts[0]))
	}
	parts := make([]any, len(t.Parts))
	for i, p := range t.Parts {
		parts[i] = encode(p)
	}
	return json.Marshal(map[string]any{"$template": parts})
}

func (t *Template) names() string {
	var names []string
	for _, p := range t.Parts {
		if ref, ok := p.(EnvRef); ok {
			names = append(names, "env "+ref.Name)
		}
	}
	return strings.Join(names, ", ")
}

// newTemplate joins adjacent strings and returns a plain string when no EnvRef is left.
func newTemplate(parts []any) any {
	var merged []any
	hasEnv := false
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			if v == "" {
				continue
			}
			if n := len(merged); n > 0 {
				if prev, ok := merged[n-1].(string); ok {
					merged[n-1] = prev + v
					continue
				}
			}
		case EnvRef:
			hasEnv = true
		}
		merged = append(merged, p)
	}
	if !hasEnv {
		s := ""
		for _, p := range merged {
			s += p.(string)
		}
		return s
	}
	return &Template{Parts: merged}
}
