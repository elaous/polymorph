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

func TestSharedSpellings(t *testing.T) {
	for name, want := range map[string][3]string{
		"user_id":  {"user_id", "UserId", "user_id"},
		"HTTPCode": {"http_code", "HttpCode", "HTTPCode"},
		"3d":       {"3d", "3d", "v3d"},
		"":         {"", "", "v"},
	} {
		got := [3]string{emit.Snake(name), emit.Pascal(name), emit.Identifier(name, "v")}
		if got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}
