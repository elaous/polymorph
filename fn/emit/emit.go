package emit

import (
	"errors"
	"fmt"
	"slices"
	"strings"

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

// RejectRestricted is for backends without hosts, calls and string operations.
func RejectRestricted(f *ir.File) error {
	if len(f.Hosts) > 0 {
		return errors.New("host methods are not supported yet")
	}
	if len(f.Restricted) > 0 {
		return fmt.Errorf("not supported yet: %s", strings.Join(f.Restricted, ", "))
	}
	return nil
}
