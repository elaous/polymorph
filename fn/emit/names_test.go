package emit_test

import (
	"testing"

	"github.com/elaous/polymorph/fn/emit"
)

func TestDocWritesTheGeneratedName(t *testing.T) {
	for doc, want := range map[string]string{
		"dot returns.":     "Dot returns.",
		"dot":              "Dot",
		"dot's result.":    "Dot's result.",
		"dot-product.":     "dot-product.",
		"dots are summed.": "dots are summed.",
		"The dot.":         "The dot.",
	} {
		if got := emit.Doc(doc, "dot", "Dot"); got != want {
			t.Errorf("%q: got %q, want %q", doc, got, want)
		}
	}
}
