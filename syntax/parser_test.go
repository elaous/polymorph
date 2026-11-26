package syntax_test

import (
	"strings"
	"testing"

	"github.com/elaous/polymorph/syntax"
)

func TestParseAccepts(t *testing.T) {
	sources := map[string]string{
		"else on the next line":       "project \"p\"\nif true {\n}\nelse {\n}",
		"nested quotes in ${}":        `project "p"` + "\n" + `let x = "a${join(["b", "c"], "-")}d"`,
		"multi-line list":             "project \"p\"\nlet x = [\n  1,\n  2,\n]",
		"multi-line call":             "project \"p\"\nlet x = join(\n  [\"a\"],\n  \",\"\n)",
		"operator ends the line":      "project \"p\"\nlet x = 1 +\n  2",
		"multi-line map":              "project \"p\"\nlet x = {\n  a: 1\n  \"b\": 2,\n}",
		"comments":                    "// first\nproject \"p\" // trailing\n",
		"semicolons":                  "project \"p\"; let x = 1; let y = 2",
		"const group with newlines":   "const (\n  A = iota\n  B\n)\nproject \"p\"",
		"for with two variables":      "project \"p\"\nfor i, v in [1] {\n}",
		"resource with a string name": "project \"p\"\ncache \"a-${1}\" {\n}",
	}
	for name, src := range sources {
		if _, err := syntax.Parse(src); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseRejectsWithPosition(t *testing.T) {
	cases := []struct{ src, want string }{
		{"project \"p\"\ncache {\n}", `2:7: expected the name of the cache`},
		{"project \"p\"\nlet = 1", `2:5: expected a name`},
		{"project \"p\"\nlet x = ", `expected an expression, found end of line`},
		{"project \"p\"\ncache c {\n  size \"x\"\n}", `3:8: expected "=" or "{" after size`},
		{"project \"p\"\ncache c {\n  size = 1", `expected "}", found end of file`},
		{"project \"p\"\nlet x = \"abc", `2:9: unterminated string`},
		{"project \"p\"\nlet x = \"${1\"", `unterminated string`},
		{"project \"p\"\nlet x = @", `2:9: unexpected character "@"`},
		{"project \"p\"\nlet x = \"\\q\"", `unknown escape`},
		{"cache c {\n  project \"p\"\n}", `project cannot be declared inside a resource`},
		{"project \"p\" extra", `unexpected "extra" after statement`},
	}
	for _, c := range cases {
		_, err := syntax.Parse(c.src)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("source %q: want error containing %q, got %v", c.src, c.want, err)
		}
	}
}

func TestExtensions(t *testing.T) {
	for path, want := range map[string]bool{"a.polymorph": true, "dir/B.POLYMORPH": true, "a.ts": false, "polymorph": false} {
		if got := syntax.HasExtension(path); got != want {
			t.Errorf("%s: got %v", path, got)
		}
	}
}
