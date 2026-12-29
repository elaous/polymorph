package emit

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

// Emit keys sources by slash path under the language directory.
type Emitter interface {
	Emit(f *ir.File) (map[string]string, error)
}

type backend struct {
	emitter  Emitter
	features []ir.Feature
}

var backends = map[string]backend{}

// Register is called from the init function of a backend.
func Register(language string, e Emitter, features ...ir.Feature) {
	backends[language] = backend{e, features}
}

// Alias returns the first named results with the signature of m.
func Alias(messages []*ir.Message, m *ir.Message) *ir.Message {
	for _, first := range messages {
		if first.Results && first.FullName == m.FullName {
			return first
		}
	}
	return m
}

func Lookup(language string) (Emitter, bool) {
	b, ok := backends[language]
	return b.emitter, ok
}

// Missing returns a feature of f that the backend lacks, or "".
func Missing(language string, f *ir.File) ir.Feature {
	for _, feature := range f.Features {
		if !slices.Contains(backends[language].features, feature) {
			return feature
		}
	}
	return ""
}

// Translate emits f, or rejects a feature that the backend lacks.
func Translate(language string, f *ir.File) (map[string]string, error) {
	b, ok := backends[language]
	if !ok {
		return nil, fmt.Errorf("unknown language %q; choose from %s", language, strings.Join(Languages(), ", "))
	}
	natives := Natives(f, language)
	if feature := Missing(language, f); feature != "" {
		return nil, fmt.Errorf("%s: %s is not supported yet", language, feature)
	}
	if writesNatives(f, language) && !slices.Contains(b.features, NativeBlocks) {
		return nil, fmt.Errorf("%s: %s is not supported yet", language, NativeBlocks)
	}
	if err := complete(natives, language); err != nil {
		return nil, fmt.Errorf("%s: %w", language, err)
	}
	defer guarded(f, language)()
	files, err := b.emitter.Emit(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", language, err)
	}
	return files, nil
}

func Languages() []string {
	var names []string
	for name := range backends {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// SameRead reports whether x and y read one variable or field.
func SameRead(x, y ir.Expr) bool {
	switch x := x.(type) {
	case *ir.Ref:
		y, ok := y.(*ir.Ref)
		return ok && x.Var == y.Var
	case *ir.Select:
		y, ok := y.(*ir.Select)
		return ok && x.Field == y.Field && SameRead(x.X, y.X)
	}
	return false
}

// Repeats reports whether x and y are one comparison written twice.
func Repeats(x, y ir.Expr) bool {
	a, aok := x.(*ir.Binary)
	b, bok := y.(*ir.Binary)
	if !aok || !bok || a.Op != b.Op || !a.Op.Comparison() {
		return false
	}
	same := func(x, y ir.Expr) bool {
		c, cok := x.(*ir.Const)
		d, dok := y.(*ir.Const)
		return cok && dok && c.Value == d.Value || SameRead(x, y) || Repeats(x, y)
	}
	return same(a.X, b.X) && same(a.Y, b.Y)
}
