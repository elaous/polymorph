package emit

import (
	"errors"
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

// RejectHosts is for backends that cannot yet emit host interfaces.
func RejectHosts(f *ir.File) error {
	if len(f.Hosts) > 0 {
		return errors.New("host methods are not supported yet")
	}
	return nil
}
