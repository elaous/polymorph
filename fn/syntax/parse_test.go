package syntax_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/elaous/polymorph/fn/syntax"
)

const every = `// A file with every production.
package vector.v1

import "money.poly"

// One product in an order.
struct Line {
  name: string
  // Price of one unit in cents.
  unit_cents: int64, // not a doc comment
  note?: string
  tags: list<string>
}

struct Order { lines: list<Line>, }

struct Empty {}

host EventBus {
  // Sends one event.
  function put_event(bus: string, detail: string) -> string
  function ping() -> bool
}

// dot returns the dot product.
function dot(
  a: list<float64>,
  b: list<float64>,
) -> float64
{
  require size(a) == size(b), "a, and } must match"
  require size(a) > 0 ||
    size(b) > 0
  require a != b,
    'differ: ' +
    "}, " + r"\" + """
}"""
  let n =
    size(a)
  let total = reduce(a, x, acc, 0.0,
    acc + x)
  let last = total // a comment
  total +
    float64(n)
}

private function pick(line: Line) -> Line { Line{name: line.name, unit_cents: 1, tags: ["}"]} }
`

func TestEveryProduction(t *testing.T) {
	for _, source := range []string{every, strings.ReplaceAll(every, "\n", "\r\n")} {
		f, err := syntax.Parse(source)
		if err != nil {
			t.Fatal(err)
		}
		if f.Package != "vector.v1" || len(f.Imports) != 1 || f.Imports[0].Path != "money.poly" {
			t.Errorf("package %q imports %v", f.Package, f.Imports)
		}
		if len(f.Structs) != 3 || len(f.Hosts) != 1 || len(f.Functions) != 2 {
			t.Fatalf("got %d structs, %d hosts, %d functions", len(f.Structs), len(f.Hosts), len(f.Functions))
		}
		line := f.Structs[0]
		if line.Doc != "One product in an order." || len(line.Fields) != 4 {
			t.Errorf("struct %q with %d fields", line.Doc, len(line.Fields))
		}
		if line.Fields[1].Doc != "Price of one unit in cents." || line.Fields[2].Doc != "" || !line.Fields[2].Optional {
			t.Errorf("field docs %q, %q", line.Fields[1].Doc, line.Fields[2].Doc)
		}
		if tags := line.Fields[3].Type; tags.Name != "list" || tags.Elem.Name != "string" {
			t.Errorf("type %v", tags)
		}
		if m := f.Hosts[0].Methods; len(m) != 2 || m[0].Doc != "Sends one event." || len(m[0].Params) != 2 {
			t.Errorf("host methods %v", m)
		}
		dot, pick := f.Functions[0], f.Functions[1]
		if dot.Private || !pick.Private || dot.Doc != "dot returns the dot product." || dot.Result.Name != "float64" {
			t.Errorf("dot %+v", dot.Signature)
		}
		var got []string
		for _, s := range dot.Statements {
			part := s.Name + "|" + f.Text(s.Value)
			if s.Message != nil {
				part += "|" + f.Text(*s.Message)
			}
			got = append(got, strings.Join(strings.Fields(part), " "))
		}
		want := []string{
			`|size(a) == size(b)|"a, and } must match"`,
			`|size(a) > 0 || size(b) > 0`,
			`|a != b|'differ: ' + "}, " + r"\" + """ }"""`,
			`n|size(a)`,
			`total|reduce(a, x, acc, 0.0, acc + x)`,
			`last|total`,
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("statements:\n%s", strings.Join(got, "\n"))
		}
		if result := strings.Join(strings.Fields(f.Text(dot.Body)), " "); result != "total + float64(n)" {
			t.Errorf("result %q", result)
		}
		if result := f.Text(pick.Body); !strings.HasPrefix(result, "Line{") || !strings.HasSuffix(result, `["}"]}`) {
			t.Errorf("result %q", result)
		}
	}
}

func TestPaddedKeepsPositions(t *testing.T) {
	f, err := syntax.Parse("package t\nfunction f() -> int64 {\n\tlet s = 'é'\n  size(s) }\n")
	if err != nil {
		t.Fatal(err)
	}
	result := f.Functions[0].Body
	if result.Start.Line != 4 || result.Start.Column != 3 {
		t.Errorf("result at %+v", result.Start)
	}
	lines := strings.Split(f.Padded(result), "\n")
	if len(lines) != 4 || lines[3] != "  size(s)" || lines[2] != "\t"+strings.Repeat(" ", 11) {
		t.Errorf("padded %q", lines)
	}
}

func TestErrors(t *testing.T) {
	const head = "package t\n"
	body := func(s string) string { return head + "function f() -> int64 {\n" + s + "\n}\n" }
	for source, want := range map[string]string{
		"":                                      "1:1: a file starts with its package",
		"package T\n":                           `1:9: expected a lower-case package name`,
		"package t x\n":                         `1:11: expected a new line`,
		head + "import money\n":                 "2:8: expected a file name",
		head + `import "a\b"`:                   "2:8: expected a file name",
		head + "struct A {}\nimport \"b.poly\"": "3:1: imports come before declarations",
		head + "enum A {}":                      "2:1: expected struct, host, function or const",
		head + "struct a {}":                    "2:8: a struct name is PascalCase",
		head + "struct A { X: int64 }":          "2:12: a field name is snake_case",
		head + "function f(require: int64) -> int64 { 1 }":              `2:12: "require" cannot name a parameter`,
		head + "struct A { x int64 }":                                   `2:14: expected ":"`,
		head + "struct A { x: int64 y: bool }":                          "2:21: expected a comma or a new line",
		head + "struct A { x: int }":                                    "2:15: there is no int, use int64",
		head + "struct A { x: double }":                                 "2:15: there is no double, use float64",
		head + "struct A { x: optional<bool> }":                         "2:15: there is no optional<T>",
		head + "struct A { x: stream<bool> }":                           "2:15: only a function's result can be a stream",
		head + "function f() -> stream<list<bool>> { [] }":              "a list of lists is not supported yet",
		head + "host Bus { function a() -> stream<bool> }":              "a: a host method cannot return a stream",
		head + "struct A { x: map<bool, int64> }":                       "2:19: a map key is a string or an integer, not bool",
		head + "struct A { x: float16 }":                                "2:15: float16 is not supported yet",
		head + "struct A { x: list<list<bool>> }":                       "2:15: a list of lists is not supported yet",
		head + "struct A { x: thing }":                                  "2:15: expected a type",
		head + "host Bus {}":                                            `2:11: expected "function"`,
		head + "host Bus { function a() -> bool function b() -> bool }": "2:33: expected a new line",
		head + "function Total() -> int64 { 1 }":                        "2:10: a function name is snake_case",
		head + "function f<T>() -> int64 { 1 }":                         "2:11: type parameters are not supported yet",
		head + "function f(a int64) -> int64 { 1 }":                     `2:14: expected ":"`,
		head + "function f() { 1 }":                                     `2:14: expected "->"`,
		head + "private struct A {}":                                    `2:9: expected "function"`,
		body("  let X = 1\n  X"):                                        "3:7: a let name is snake_case",
		body("  let x 1\n  x"):                                          `3:9: expected "="`,
		body("  let x = 1"):                                             "4:1: the function has no result",
		body("  require\n}"):                                            "4:1: expected an expression",
		body("  f(1]"):                                                  `3:6: expected ")", found "]"`,
		body("  1)"):                                                    `3:4: unexpected ")"`,
		body("  'open"):                                                 "3:3: unterminated string",
		head + "function f() -> int64 { (1":                             `2:25: "(" is not closed`,
		head + "function f() -> int64 { 1":                              `2:23: "{" is not closed`,
		body("  let x = 1\nfunction g() -> int64 { 1 }"):                `2:23: "{" is not closed`,
		head + "package u":                                              "2:1: the package comes first",
		head + "}":                                                      "2:1: expected struct, host, function or const",
		head + "\xff":                                                   "2:1: the file is not valid UTF-8",
		head + strings.Repeat(" ", syntax.MaxSize):                      "larger than 1 MiB",
	} {
		_, err := syntax.Parse(source)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.80q: got %v, want %q", source, err, want)
		}
	}
}

func TestEveryBrokenDeclarationIsReportedOnce(t *testing.T) {
	_, err := syntax.Parse(`package t
struct A {
  x: int
  y: uint
}
function f() -> int64 { 1) }
struct B {
  x: int64
function g( -> int64 { 1 }
}
function H() -> int64 { 1 }
`)
	var errs syntax.Errors
	if !errors.As(err, &errs) {
		t.Fatal(err)
	}
	var lines []int
	for _, e := range errs {
		lines = append(lines, e.Line)
	}
	if len(lines) < 4 || lines[0] != 3 || lines[1] != 6 || lines[len(lines)-1] != 11 {
		t.Errorf("errors on lines %v:\n%v", lines, err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(every)
	f.Add("package t\nfunction f() -> int64 { (\"")
	f.Add("}}}{{{ struct host function private import")
	f.Fuzz(func(t *testing.T, source string) {
		file, err := syntax.Parse(source)
		if err != nil {
			return
		}
		for _, fn := range file.Functions {
			if !strings.HasSuffix(file.Padded(fn.Body), file.Text(fn.Body)) {
				t.Errorf("padding lost the expression of %s", fn.Name)
			}
		}
	})
}

func TestOneMistakeIsOneError(t *testing.T) {
	for source, want := range map[string]string{
		"Package t\nfunction f() -> int64 { 1 }":                                         "1:1",
		"import \"a.poly\"\npackage t":                                                   "1:1",
		"package t\nhost H {\nfunction a(x: int) -> string\nfunction b() -> string\n}\n": "3:15",
		"package t\nstruct A {\na: int\nhost: string\n}\n":                               "3:4",
		"package t\n}\n  struct B {}\n":                                                  "2:1",
		"package t\nfunction f(\n  a: int,\n  b: bool,\n) -> bool { b }\n":               "3:6",
	} {
		_, err := syntax.Parse(source)
		var errs syntax.Errors
		if !errors.As(err, &errs) || len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), want+": ") {
			t.Errorf("%q: got %v, want one error at %s", source, err, want)
		}
	}
}

func TestIndentedDeclarationAfterABadLineIsReported(t *testing.T) {
	_, err := syntax.Parse("  import foo\n  struct a {}\n")
	if err == nil || !strings.Contains(err.Error(), "2:10: a struct name is PascalCase") {
		t.Errorf("got %v", err)
	}
}

func TestLineBreaksAndKeywordsAsNames(t *testing.T) {
	f, err := syntax.Parse("package\nt\nimport\n\"a.poly\"\nstruct A { require: bool }\n" +
		"function f(host: string, private: list<string>) -> bool {\n  host != '' &&\nhost in private\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Text(f.Functions[0].Body); !strings.HasSuffix(got, "host in private") {
		t.Errorf("body %q", got)
	}
}

func TestLargeFilesStayLinear(t *testing.T) {
	for _, source := range []string{
		"package t\n" + strings.Repeat("//\n", 80000) + "struct A {}\n",
		"package t\n" + strings.Repeat("function f()->int8{(\n", 20000),
		"package t\n" + strings.Repeat("struct A {(\n", 20000),
	} {
		start := time.Now()
		_, _ = syntax.Parse(source)
		if took := time.Since(start); took > 5*time.Second {
			t.Errorf("%.30q took %v", source, took)
		}
	}
}

func TestConstants(t *testing.T) {
	f, err := syntax.Parse("package t\n// A is one.\nconst A = 1\nprivate const B: int8 = A +\n  2\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Constants) != 2 {
		t.Fatalf("got %d constants", len(f.Constants))
	}
	a, b := f.Constants[0], f.Constants[1]
	if a.Name != "A" || a.Doc != "A is one." || a.Private || a.Type != nil || f.Text(a.Value) != "1" {
		t.Errorf("A %+v", a)
	}
	if b.Name != "B" || !b.Private || b.Type.Name != "int8" || f.Text(b.Value) != "A +\n  2" {
		t.Errorf("B %+v", b)
	}
}

func TestBraced(t *testing.T) {
	for src, want := range map[string]string{
		"(a: 1, b: (c))":             "{a: 1, b: (c)}",
		"x ? (a: 1, b: 2) : f(x)":    "x ? {a: 1, b: 2} : f(x)",
		"( // c\n a\n : (b: 1) )":    "{ // c\n a\n : {b: 1} }",
		`"(a: 1)" + (x ? (a) : "")`:  `"(a: 1)" + (x ? (a) : "")`,
		"(a ? b : c) + {'(': d}[e]":  "(a ? b : c) + {'(': d}[e]",
		"(a: [1, (b)], c: {d: (e)})": "{a: [1, (b)], c: {d: (e)}}",
		"(a: 1":                      "{a: 1",
	} {
		got, opens := syntax.Braced(src)
		if got != want || len(opens) != strings.Count(got, "{")-strings.Count(src, "{") {
			t.Errorf("%q: got %q %v, want %q", src, got, opens, want)
		}
	}
}
