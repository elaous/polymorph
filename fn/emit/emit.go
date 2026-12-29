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

// Translate emits f, or rejects a feature that the backend lacks.
func Translate(language string, f *ir.File) (map[string]string, error) {
	b, ok := backends[language]
	if !ok {
		return nil, fmt.Errorf("unknown language %q; choose from %s", language, strings.Join(Languages(), ", "))
	}
	natives := Natives(f, language)
	used := f.Features
	if len(natives) > 0 {
		used = append(slices.Clone(used), NativeBlocks)
	}
	for _, feature := range used {
		if !slices.Contains(b.features, feature) {
			return nil, fmt.Errorf("%s: %s is not supported yet", language, feature)
		}
	}
	if err := complete(natives, language); err != nil {
		return nil, fmt.Errorf("%s: %w", language, err)
	}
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
