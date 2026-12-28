package emit_test

import (
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

type fake struct{}

func (fake) Emit(*ir.File) (map[string]string, error) { return map[string]string{"a": ""}, nil }

func TestTranslateGatesFeatures(t *testing.T) {
	emit.Register("some", fake{}, "streams")
	emit.Register("none", fake{})
	for _, c := range []struct {
		language string
		features []ir.Feature
		want     string
	}{
		{"none", nil, ""},
		{"some", []ir.Feature{"streams"}, ""},
		{"none", []ir.Feature{"streams"}, "none: streams is not supported yet"},
		{"some", []ir.Feature{"maps", "streams"}, "some: maps is not supported yet"},
		{"other", nil, `unknown language "other"; choose from none, some`},
	} {
		files, err := emit.Translate(c.language, &ir.File{Features: c.features})
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want || (err == nil) != (len(files) == 1) {
			t.Errorf("%s %v: got %q, want %q", c.language, c.features, got, c.want)
		}
	}
}
