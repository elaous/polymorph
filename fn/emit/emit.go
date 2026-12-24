package emit

import (
	"fmt"
	"slices"

	"github.com/elaous/polymorph/fn/ir"
)

// Emit keys sources by slash path under the language directory.
type Emitter interface {
	Emit(f *ir.File) (map[string]string, error)
}

var emitters = map[string]Emitter{}

// Register is called from the init function of a backend.
func Register(language string, e Emitter) { emitters[language] = e }

func Lookup(language string) (Emitter, bool) {
	e, ok := emitters[language]
	return e, ok
}

func Languages() []string {
	var names []string
	for name := range emitters {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Unimplemented is the emitter of a backend not written yet.
type Unimplemented string

func (u Unimplemented) Emit(*ir.File) (map[string]string, error) {
	return nil, fmt.Errorf("the %s backend is not implemented", string(u))
}
