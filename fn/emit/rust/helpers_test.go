package rust

import (
	"slices"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
)

func TestEveryHelperNameIsRejected(t *testing.T) {
	for _, name := range helperNames() {
		if !slices.Contains(emit.RustHelpers(), name) {
			t.Errorf("emit.RustHelpers lacks %s", name)
		}
	}
}
