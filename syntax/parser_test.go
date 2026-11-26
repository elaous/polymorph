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
		"params":                      "project \"p\"\nparam a = 1\nparam b int\nparam c string = \"x\"\nparam d bool = true",
		"env declarations":            "project \"p\"\nenv A\nenv B = \"x\"",
		"param as a field and name":   "project \"p\"\nlet param = 1\ncache c {\n  param = param\n}",
		"resource bound with let":     "project \"p\"\nlet d = dns \"x\" {\n}\nlet e = dns name {\n}",
		"env read":                    "project \"p\"\nlet a = A + \"x\"",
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
		{"project \"p\"\nlet d = dns \"x\"", `expected "{"`},
		{"project \"p\"\ncache c {\n  if false {\n    let d = dns \"x\" {\n    }\n  }\n}", `a resource cannot be declared inside another resource`},
		{"project \"p\"\nparam a", `param a needs a type`},
		{"project \"p\"\ncache c {\n  param a = 1\n}", `param cannot be declared inside a resource`},
		{"project \"p\"\nenv = 1", `expected the name of the env`},
		{"project \"p\"\ncache c {\n  env X\n}", `env cannot be declared inside a resource`},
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

func TestParseBoundsNesting(t *testing.T) {
	deep := strings.Repeat("(", 100000) + "1"
	cases := map[string]string{
		"parens":     "project \"p\"\nlet x = " + deep,
		"unary":      "project \"p\"\nlet x = " + strings.Repeat("-", 100000) + "1",
		"lists":      "project \"p\"\nlet x = " + strings.Repeat("[", 100000),
		"blocks":     "project \"p\"\n" + strings.Repeat("if true {\n", 100000),
		"operators":  "project \"p\"\nlet x = 1" + strings.Repeat("+1", 5000),
		"selections": "project \"p\"\nlet x = a" + strings.Repeat(".b", 5000),
	}
	for name, src := range cases {
		if _, err := syntax.Parse(src); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if _, err := syntax.Parse("project \"p\"\nlet x = " + strings.Repeat("(", 50) + "1" + strings.Repeat(")", 50)); err != nil {
		t.Errorf("50 levels must parse: %v", err)
	}
}

func TestInterpolationPositions(t *testing.T) {
	check := func(src string, wantPrefix string) {
		t.Helper()
		_, err := syntax.Parse(src)
		if err == nil || !strings.HasPrefix(err.Error(), wantPrefix) {
			t.Errorf("source %q: want prefix %q, got %v", src, wantPrefix, err)
		}
	}
	check("project \"p\"\nlet v = \"${1 +}\"", "2:15:")
	check("project \"p\"\nlet v = \"ab${1 +}\"", "2:17:")
	check("project \"p\"\nlet v = \"${1\n+ }\"", "3:1:")
}

func TestParseLexingDetails(t *testing.T) {
	accepted := map[string]string{
		"map inside a list":  "project \"p\"\nlet v = [{a: 1\n b: 2}]",
		"unicode identifier": "project \"p\"\nlet é = 1",
		"logical operators":  "project \"p\"\nlet v = true && false || true",
	}
	for name, src := range accepted {
		if _, err := syntax.Parse(src); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	rejected := []struct{ src, want string }{
		{"project \"p\"\nlet v = \"a\\\nb\"", "unterminated string"},
		{"project \"p\"\nif true { let a = 1 } let b = 2", `unexpected "let" after statement`},
		{"project \"p\"\nlet v = ©", `unexpected character "©"`},
	}
	for _, c := range rejected {
		if _, err := syntax.Parse(c.src); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("source %q: want %q, got %v", c.src, c.want, err)
		}
	}
}
