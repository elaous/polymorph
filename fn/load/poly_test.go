package load_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

// build writes files and compiles those named, in order.
func build(t *testing.T, files map[string]string, names ...string) (*ir.File, error) {
	t.Helper()
	dir := t.TempDir()
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var paths []string
	for _, name := range names {
		paths = append(paths, filepath.Join(dir, name))
	}
	loaded, err := load.Load(paths...)
	if err != nil {
		return nil, err
	}
	return lower.File(loaded)
}

func one(t *testing.T, source string) (*ir.File, error) {
	t.Helper()
	return build(t, map[string]string{"t.poly": "package t.v1\n" + source}, "t.poly")
}

func messageNames(f *ir.File) []string {
	var out []string
	for _, m := range f.Messages {
		out = append(out, m.Name)
	}
	return out
}

func TestPolyStructsAndFunctions(t *testing.T) {
	f, err := one(t, `struct Unused { a: int8 }
struct Order { lines: list<Line>, note?: string }
struct Line { quantity: int32 }
struct Total { count: int64 }

// count returns how many lines there are.
function count(order: Order) -> Total {
  require size(order.lines) > 0, "no lines"
  require !has(order.note) || order.note != "",
    "empty note: " + order.note
  require size(order.lines) < 100
  Total{count: int64(size(order.lines))}
}

function first(order: Order) -> int32 {
  size(order.lines) > 0 ? head(order) : int32(0)
}

function head(order: Order) -> int32 { order.lines[0].quantity }
`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := messageNames(f), []string{"Line", "Order", "Total", "Unused"}; !slices.Equal(got, want) {
		t.Errorf("structs %v, want %v", got, want)
	}
	if len(f.Functions) != 3 || f.Name != "t" || f.Source != "t.poly" || f.Package != "t.v1" {
		t.Errorf("%d functions in %q from %q", len(f.Functions), f.Name, f.Source)
	}
	if f.Functions[0].Doc != "count returns how many lines there are." || f.Functions[0].Service != "t" {
		t.Errorf("doc %q, class %q", f.Functions[0].Doc, f.Functions[0].Service)
	}
}

func TestPolyClassAvoidsAStruct(t *testing.T) {
	f, err := one(t, "struct T { a: int8 }\nfunction f(t: T) -> int8 { t.a }\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Functions[0].Service; got != "t_functions" {
		t.Errorf("class %q", got)
	}
}

func TestPolyHosts(t *testing.T) {
	f, err := one(t, `host Bus {
  function send(detail: string) -> string
}
function direct(detail: string) -> string { send(detail) }
function through(detail: string) -> string { direct(detail) }
function none(detail: string) -> string { detail }
`)
	if err != nil {
		t.Fatal(err)
	}
	var got []bool
	for _, fn := range f.Functions {
		got = append(got, fn.Host != nil)
	}
	if !slices.Equal(got, []bool{true, true, false}) || len(f.Hosts) != 1 || f.Hosts[0].Service != "Bus" {
		t.Errorf("hosts %v %v", got, f.Hosts)
	}
}

func TestPolySeveralFilesAndImports(t *testing.T) {
	files := map[string]string{
		"money.poly": "package money.v1\nstruct Money { cents: int64 }\nstruct Rate { r: int8 }\n",
		"b.poly":     "package shop.v1\nimport \"money.poly\"\nfunction b(m: Money) -> int64 { m.cents }\n",
		"a.poly":     "package shop.v1\nimport \"money.poly\"\nstruct A { m: Money }\nfunction first(x: A) -> int64 { x.m.cents }\n",
	}
	f, err := build(t, files, "b.poly", "a.poly")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := messageNames(f), []string{"Money", "A"}; !slices.Equal(got, want) {
		t.Errorf("structs %v, want %v", got, want)
	}
	built := map[string]string{
		"money.poly": files["money.poly"],
		"t.poly":     "package shop.v1\nimport \"money.poly\"\nfunction f() -> int64 { Money{cents: 1}.cents }\n",
	}
	g, err := build(t, built, "t.poly")
	if err != nil {
		t.Fatal(err)
	}
	if got := messageNames(g); !slices.Equal(got, []string{"Money"}) {
		t.Errorf("structs %v, want the built one", got)
	}
	if f.Name != "shop" || f.Source != "a.poly, b.poly" || f.Functions[0].Name != "first" {
		t.Errorf("name %q source %q", f.Name, f.Source)
	}
}

func TestPolyExtensionIgnoresCase(t *testing.T) {
	files := map[string]string{
		"Lib.POLY": "package t.v1\nstruct S { a: int64 }\n",
		"T.Poly":   "package t.v1\nimport \"Lib.POLY\"\nfunction f(s: S) -> int64 { s.a }\n",
	}
	file, err := build(t, files, "T.Poly")
	if err != nil {
		t.Fatal(err)
	}
	if file.Base() != "T" {
		t.Fatalf("the output is named %q", file.Base())
	}
}

func TestPolyProblems(t *testing.T) {
	const f = "function f() -> int64 { 1 }\n"
	for source, want := range map[string]string{
		"function f() -> int64 {\n  missing }":                       "t.poly:3:3: f: undeclared reference",
		"function f() -> int64 {\n  true }":                          "t.poly:3:3: f: body has type bool, not int64",
		"function f(a: int64) -> int64 {\n  a +\n\t\tmissing }":      "t.poly:4:3: f: undeclared reference",
		"function f(a: string) -> int64 {\n  size('é') + size(b) }":  "t.poly:3:20: f: undeclared reference",
		"function f(a: int64) -> int64 {\n  require a\n  a }":        "t.poly:3:11: f: require 1 has type int64, not bool",
		"function f(a: int64) -> int64 {\n  require a > 0, a\n  a }": "t.poly:3:18: f: require 1 message_cel has type int64, not string",
		"function f(a: int8) -> int8 { a + int8(1) }\n" +
			"function g() -> int8 { cel.bind(q, f(1), int8(0)) }": "t.poly:3:",
		"function f(x: Thing) -> int64 { 1 }":        "t.poly:2:15: there is no struct Thing here",
		"struct A { b: B }\nstruct B { a: A }\n" + f: "a struct cannot contain itself",
		"struct A { x: int8, x: int8 }\n" + f:        "field x is declared twice",
		"struct A { x?: list<int8> }\n" + f:          "only a number, bool or string field can be optional",
		"struct A { x?: bytes }\n" + f:               "only a number, bool or string field can be optional",
		"struct A {}\nstruct A {}\n" + f:             "a struct of this name is already declared",
		"function f(a: int8, a: int8) -> int8 { a }": "parameter a is declared twice",
		f + f:                                   "this name is already declared",
		"host H { function f() -> bool }\n" + f: "this name is already declared",
		"host H { function a() -> bool }\nhost H { function b() -> bool }\n" + f: "H: this name is already declared",
		"host H { function size() -> bool }\n" + f:                               "cannot take the name of a CEL function, macro or reserved word",
		"function size() -> bool { true }":                                       "cannot take the name of a CEL function, macro or reserved word",
		"host A { function a() -> bool }\nhost B { function b() -> bool }\n" +
			"function f(x: bool) -> bool { x ? a() : b() }": "calls two hosts, A and B",
		"host A { function a() -> bool }\nhost B { function b() -> bool }\n" +
			"function g() -> bool { a() }\nfunction f(x: bool) -> bool { x ? g() : b() }": "f: calls two hosts, B and A",
		"const LIMIT = 1\nfunction f(a: list<int64>) -> list<int64> {\n" +
			"  a.map(x, x).map(LIMIT, 1) }": "t.poly:4:18: f: LIMIT is a constant",
		"struct S { x: int8 }":          "the files declare no function",
		"function f() -> int64 { 1 ) }": "t.poly:2:27: ",
		"import \"other.proto\"\n" + f:  "only .poly files can be imported",
		"import \"../x.poly\"\n" + f:    "an import is a relative path without ..",
		"import \"gone.poly\"\n" + f:    "gone.poly: file not found",
		"import \"t.poly\"\n" + f:       "t.poly: import cycle",
	} {
		_, err := one(t, source)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", source, err, want)
		}
	}
}

func TestPolyLet(t *testing.T) {
	const head = "function g(a: int64) -> int64 { a }\nfunction f(a: int64) -> int64 {\n"
	for body, want := range map[string]string{
		"let a = 1\n a":                 "t.poly:4:1: f: let a: a parameter already has this name",
		"let b = a\n let b = a\n b":     "t.poly:5:2: f: let b: a let already has this name",
		"let b = a\n a":                 "t.poly:4:9: f: b is not used",
		"let b = 1\n let c = b\n a":     "c is not used",
		"let b = [a].map(b, b)\n a":     "b is not used",
		"let loop = a\n loop":           "t.poly:4:1: f: loop is a CEL reserved word",
		"let b = c\n let c = a\n b + c": "undeclared reference to 'c'",
		"let b = b\n b":                 "undeclared reference to 'b'",
		"let b = []\n a + size(b)":      "f: let b has no single type",
		"let b = a / a\n true ? 0 : b":  "b can fail, and nothing reads it once constants are folded",
		"let b = a > 0\n a":             "b is not used",
		"let b = a > 0\n require b\n b": "body has type bool, not int64",
	} {
		_, err := one(t, head+body+"\n}\n")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", body, err, want)
		}
	}
}

func TestPolyLetNamesMayMatchFunctionsAndTypes(t *testing.T) {
	_, err := one(t, `function total(a: int64) -> int64 { a }
function f(a: int64) -> int64 {
  let total = a + 1
  total(total)
}
function g(a: list<int64>) -> int64 {
  let size = int64(size(a))
  size
}
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPolyPrivate(t *testing.T) {
	const helper = "private function h(a: int64) -> int64 { a }\n"
	for source, want := range map[string]string{
		helper + "function f(a: int64) -> int64 { a }\n":                                                                "t.poly:2:1: h: a private function that nothing calls",
		helper + "function f(a: int64) -> bool { false && g(a) }\n" + "private function g(a: int64) -> bool { true }\n": "g: a private function that nothing calls",
		"private function f() -> int64 { 1 }\n":                                                                         "f: a private function that nothing calls",
		helper + "function H() -> int64 { 1 }\n":                                                                        "snake_case",
	} {
		_, err := one(t, source)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", source, err, want)
		}
	}
	f, err := one(t, helper+"function f(a: int64) -> int64 { h(a) }\n")
	if err != nil {
		t.Fatal(err)
	}
	if !f.Functions[0].Private || f.Functions[1].Private {
		t.Errorf("private %v %v", f.Functions[0].Private, f.Functions[1].Private)
	}
}

func TestPolyFileSets(t *testing.T) {
	const f = "function f() -> int64 { 1 }\n"
	for want, files := range map[string]map[string]string{
		"must share one package":         {"a.poly": "package a\n" + f, "b.poly": "package b\n"},
		"all be .poly or all .proto":     {"a.poly": "package a\n" + f, "b.proto": ""},
		"a.poly: import cycle":           {"a.poly": "package a\nimport \"b.poly\"\n" + f, "b.poly": "package a\nimport \"a.poly\"\n"},
		"b.poly:1:1: a file starts with": {"a.poly": "package a\n" + f, "b.poly": "struct S {}\n"},
	} {
		var names []string
		for name := range files {
			names = append(names, name)
		}
		_, err := build(t, files, names...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestPolyClassIsAnIdentifier(t *testing.T) {
	for name, want := range map[string]string{
		"my-file.poly": "my_file_functions",
		"a b.poly":     "a_b",
		"+.poly":       "functions",
	} {
		source := "package t\nstruct MyFile { a: int8 }\nfunction f(m: MyFile) -> int8 { m.a }\n"
		f, err := build(t, map[string]string{name: source}, name)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Functions[0].Service; got != want {
			t.Errorf("%s: class %q, want %q", name, got, want)
		}
	}
}

func TestPolyImportsAreNotTransitive(t *testing.T) {
	files := map[string]string{
		"w.poly": "package w\nstruct C { x: int64 }\n",
		"u.poly": "package u\nimport \"w.poly\"\nstruct B { c: C }\n",
		"t.poly": "package t\nimport \"u.poly\"\nfunction f(b: B) -> int64 { C{x: 1}.x }\n",
	}
	_, err := build(t, files, "t.poly")
	if err == nil || !strings.Contains(err.Error(), "t.poly:3:30: f: there is no struct C here") {
		t.Errorf("got %v", err)
	}
	files["w.poly"] = "package w\nstruct C { x: int64 }\nstruct D { y: Nope }\n"
	_, err = build(t, files, "t.poly")
	if err == nil || !strings.Contains(err.Error(), "w.poly:3:15: there is no struct Nope here") {
		t.Errorf("got %v", err)
	}
}

func TestPolyLineEndingsDoNotReachMessages(t *testing.T) {
	f, err := one(t, "function f(a: int8) -> int8 {\r\n  require a > int8(0) &&\r\n    a < int8(5)\r\n  a\r\n}\r\n")
	if err != nil {
		t.Fatal(err)
	}
	var message string
	ir.Walk(f.Functions[0].Body, func(s ir.Stmt) {
		if fail, ok := s.(*ir.Fail); ok && fail.Message != "" {
			message = fail.Message
		}
	}, func(ir.Expr) {})
	if message != "requirement failed: a > int8(0) &&\n    a < int8(5)" {
		t.Errorf("message %q", message)
	}
}

func TestPolyNamingRules(t *testing.T) {
	const f = "function f() -> int64 { 1 }\n"
	for source, want := range map[string]string{
		"struct Total { a: int8 }\nfunction total() -> int8 { int8(1) }\n":         "function total: the same name as struct Total",
		"struct ABc { a: int8 }\nstruct Abc { a: int8 }\n" + f:                     "struct Abc: the same name as struct ABc",
		"struct BusHost { a: int8 }\nhost Bus { function g() -> bool }\n" + f:      "host interface BusHost: the same name as struct BusHost",
		"host H {\n  function put_1() -> bool\n  function put1() -> bool\n}\n" + f: "put1: this name is already declared",
		"struct A { x_y: int8, xy: int8 }\n" + f:                                   "field xy is declared twice",
		"struct A { null: int8 }\n" + f:                                            "a field cannot be named null",
		"function f(loop: int8) -> int8 { int8(1) }":                               "loop is a CEL reserved word",
		"function var() -> int8 { int8(1) }":                                       "reserved word",
		"function has() -> bool { true }":                                          "cannot take the name of a CEL function",
		"function string() -> bool { true }":                                       "cannot take the name of a CEL function",
	} {
		_, err := one(t, source)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", source, err, want)
		}
	}
}

func TestPolyFunctionsMayShareNamesWithMethods(t *testing.T) {
	_, err := one(t, `function trim(s: string) -> string { s.strip(" ") }
function split(s: string) -> string { s }
function join(s: string) -> string { trim(s) }
function exists(s: list<string>) -> bool { s.exists(x, x != "") }
function parts(s: string) -> int64 { int64(size(s.split(","))) }
function caller(s: string) -> string { split(s) }
`)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPolyNamedCallsHideMethods(t *testing.T) {
	const strip = "function strip(a: string, b: string) -> string { \"mine\" }\n"
	for source, want := range map[string]string{
		strip + "function use(s: string) -> string { strip(s, \" \") + \"!\" }\n":                           "the function strip can only be the whole result",
		"function contains(a: string) -> bool { true }\nfunction use(s: string) -> bool { !contains(s) }\n": "the function contains can only be the whole result",
		"host H { function replace(a: string, b: string, c: string) -> string }\n" +
			"function use(s: string) -> string { replace(s, \"a\", \"b\") + \"!\" }\n": "the host method replace can only be the whole result",
	} {
		_, err := one(t, source)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", source, err, want)
		}
	}
	if _, err := one(t, strip+"function use(s: string) -> string { s.strip(\" \") + \"!\" }\n"); err != nil {
		t.Error(err)
	}
}

func TestPolyClassAvoidsAFunction(t *testing.T) {
	f, err := one(t, "function t() -> int8 { int8(1) }\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Functions[0].Service; got != "t_functions" {
		t.Errorf("class %q", got)
	}
}

func TestPolyReservedWords(t *testing.T) {
	const f = "function f() -> int64 { 1 }\n"
	for _, word := range strings.Fields("await case catch defer guard match mut switch throw try yield") {
		for source, want := range map[string]string{
			"function " + word + "() -> int64 { 1 }":                                                   "a function cannot take a reserved word",
			"private function " + word + "() -> int64 { 1 }\n" + f:                                     "a function cannot take a reserved word",
			"host H { function " + word + "() -> bool }\n" + f:                                         "a host method cannot take a reserved word",
			"host H { function g(" + word + ": int8) -> bool }\n" + f:                                  word + " is a reserved word",
			"function g(" + word + ": int8) -> int8 { int8(1) }":                                       "t.poly:2:12: g: " + word + " is a reserved word",
			"function g() -> int64 {\n  let " + word + " = 1\n  " + word + "\n}":                       "g: " + word + " is a reserved word",
			"function g(a: list<int64>) -> list<int64> { a.map(" + word + ", 1) }":                     word + " is a reserved word",
			"function g(a: list<int64>) -> list<int64> { a.filter(" + word + ", true) }":               word + " is a reserved word",
			"function g(a: list<int64>) -> bool { a.all(" + word + ", true) }":                         word + " is a reserved word",
			"function g(a: list<int64>) -> bool { a.exists(" + word + ", true) }":                      word + " is a reserved word",
			"function g(a: list<int64>) -> int64 { reduce(a, " + word + ", acc, 0, acc) }":             word + " is a reserved word",
			"function g(a: list<int64>) -> int64 { reduce(a, x, " + word + ", 0, x) }":                 word + " is a reserved word",
			"function g() -> int64 { cel.bind(" + word + ", 1, " + word + " + " + word + ") }":         word + " is a reserved word",
			"function g(a: list<int64>) -> int64 {\n  require a.all(" + word + ", true)\n  1\n}":       word + " is a reserved word",
			"function g(a: bool) -> int64 {\n  require a, [\"x\"].map(" + word + ", \"y\")[0]\n  1\n}": word + " is a reserved word",
		} {
			_, err := one(t, source)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%q: got %v, want %q", source, err, want)
			}
		}
	}
	for _, name := range []string{"set", "list"} {
		for _, source := range []string{
			"function " + name + "() -> int64 { 1 }",
			"host H { function " + name + "() -> bool }\n" + f,
		} {
			if _, err := one(t, source); err == nil || !strings.Contains(err.Error(), "reserved word") {
				t.Errorf("%q: got %v", source, err)
			}
		}
	}
	if _, err := one(t, "struct S { match: int8 }\nfunction g(s: S, n: int8) -> int8 {\n  let yields = s.match\n  yields + n\n}\n"); err != nil {
		t.Error(err)
	}
}

func TestPolyConstantErrors(t *testing.T) {
	const f = "function f() -> int64 { 1 }\n"
	for source, want := range map[string]string{
		"const bad = 1":                                                "a constant name is UPPER_SNAKE_CASE",
		"const A = 1\nconst A = 1":                                     "this name is already declared",
		"const A = B\nconst B = 1":                                     "undeclared reference to 'B'",
		"const A_B = 1\nconst AB = 2":                                  "the same name as constant A_B",
		"const MAX_F = 1\nfunction max_f() -> int64 { 1 }":             "the same name as function max_f",
		"struct S { a: int8 }\nconst S = 1":                            "the same name as struct S",
		"private const A = 1\n" + f:                                    "a private constant that nothing reads",
		"const A = [1]":                                                "a constant cannot build a list, map or struct",
		"const A = lists.range(1)":                                     "a constant cannot build a list, map or struct",
		"const A: bytes = b\"x\"":                                      "a constant is a number, bool or string",
		"const A = b\"x\"":                                             "a constant is a number, bool or string",
		"const A: float64 = 1":                                         "an integer literal is not a float: write 1.0",
		"const A: uint32 = -1":                                         "uint32 does not hold the value",
		"const A: int8 = 128":                                          "int8 does not hold the value",
		"const A: int32 = int64(1)":                                    "the value has type int64, not int32",
		"const A = 0.0\nconst B = -A":                                  "a constant cannot be NaN, infinite or -0.0",
		"const A = 1.0 / 0.0":                                          "a constant cannot be NaN, infinite or -0.0",
		"const A = 1 / 0":                                              "constant expression always fails",
		"const A: int8 = 100\nconst B = A * A":                         "constant expression always fails",
		"const A: int8 = 100\nfunction g() -> int8 { A * A }":          "constant expression always fails",
		"const A = 1\nfunction g(a: int32) -> int32 { a + A }":         "no matching overload",
		"const A = -1\nfunction g() -> list<int64> { lists.range(A) }": "range size out of bounds",
		"const X = 1\nfunction g(a: list<int64>) -> list<int64> { a.map(X, X) }": "X is a constant",
		"const A = \"a\"\nfunction g(s: string) -> bool { s.matches(A) }":        "the pattern of matches must start with ^",
	} {
		_, err := one(t, source)
		if err == nil {
			_, err = one(t, source+"\n"+f)
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", source, err, want)
		}
	}
}

func TestPolyConstantsAlone(t *testing.T) {
	f, err := one(t, "private const A = 5u\nconst B = A\nconst C = 18446744073709551615u\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range f.Constants {
		got = append(got, fmt.Sprintf("%s %s %v", c.Name, c.Type, c.Value))
	}
	if want := "A int64 5, B int64 5, C uint64 18446744073709551615"; strings.Join(got, ", ") != want {
		t.Errorf("got %q", got)
	}
}

func TestPolyLetResults(t *testing.T) {
	const head = "function g(a: int64) -> (x: int64, y: int64) { (x: a, y: a) }\n"
	const f = "function f(a: int64) -> int64 {\n"
	for source, want := range map[string]string{
		f + "let (y, x: z) = g(a)\n y + z\n}":           "",
		f + "let (\n  x,\n  y: b,\n) = g(a)\n x + b\n}": "",
		f + "let (z) = g(a)\n z\n}":                     "there is no result z in (x: int64, y: int64)",
		f + "let (x, x: b) = g(a)\n x + b\n}":           "result x is bound twice",
		f + "let (x, y: x) = g(a)\n x\n}":               "let x: a let already has this name",
		f + "let (x: a) = g(a)\n a\n}":                  "let a: a parameter already has this name",
		f + "let (x: loop) = g(a)\n a\n}":               "loop is a CEL reserved word",
		f + "let (x: B) = g(a)\n a\n}":                  "a let name is snake_case",
		f + "let () = g(a)\n a\n}":                      "a result name is snake_case",
		f + "let (x) = a\n x\n}":                        "needs a call to a function with named results",
		f + "let (x) = a > 0 ? g(a) : g(a)\n x\n}":      "needs a call to a function with named results",
		f + "let (x) = (x: a, y: a)\n x\n}":             "(name: value) needs a function with named results",
	} {
		_, err := one(t, head+source+"\n")
		got := ""
		if err != nil {
			got = err.Error()
		}
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}

func TestPolyNamedResults(t *testing.T) {
	const head = "struct Pair { a: int64 }\nfunction g(a: int64) -> (x: int64, y: int64) { (x: a, y: a) }\n"
	const f = "function f(a: int64) -> (x: int64, y: int64) {\n"
	for source, want := range map[string]string{
		f + "(x: a, y: a)\n}": "",
		f + "a > 0 ? g(a) : (x: a,\n  // why\n  y: (a > 0 ? a : 0))\n}": "",
		f + "(y: a, x: a)\n}":                                               "name each result once, in the order x, y",
		f + "(x: a)\n}":                                                     "name each result once, in the order x, y",
		f + "(x: a, y: a, z: a)\n}":                                         "name each result once",
		f + "size([(x: a, y: a)]) > 0 ? g(a) : g(a)\n}":                     "can only be the whole result or a branch of ?:",
		f + "cel.bind(q, a, (x: q, y: q))\n}":                               "can only be the whole result or a branch of ?:",
		f + "let p = (x: a, y: a)\n g(p)\n}":                                "(name: value) can only be the result",
		f + "(x: 1.0, y: a)\n}":                                             "expected type of field 'x' is 'int' but provided type is 'double'",
		"function f(a: int64) -> int64 { (x: a, y: a) }":                    "(name: value) needs a function with named results",
		f + "{x: a, y: a}\n}":                                               "undeclared reference to 'x'",
		f + "a\n}":                                                          "body has type int64, not (x: int64, y: int64)",
		"function h(a: int64) -> (y: int64, x: int64) { g(a) }":             "body has type (x: int64, y: int64), not (y: int64, x: int64)",
		"function f(a: int64) -> (x: int64) { (x: a) }":                     "name two or more results",
		"function f(a: int64) -> (x: int64, x: int64) { (x: a, x: a) }":     "result x is declared twice",
		"function f(a: int64) -> (x: int64, loop: int64) { g(a) }":          "loop is a CEL reserved word",
		"function f(a: int64) -> (x: int64, match: int64) { g(a) }":         "match is a reserved word",
		"function f(a: int64) -> (X: int64, y: int64) { g(a) }":             "a result name is snake_case",
		"host H { function h() -> (x: int64, y: int64) }\n" + f + "g(a)\n}": "h: a host method returns one value",
		"struct FResult { a: int64 }\n" + f + "g(a)\n}":                     "the same name as struct FResult",
	} {
		_, err := one(t, head+source+"\n")
		got := ""
		if err != nil {
			got = err.Error()
		}
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%q: got %q, want %q", source, got, want)
		}
	}
}

func TestPolyLoadsFunctionBlocks(t *testing.T) {
	file, err := one(t, `native go imports {
  import "strings"
}

function f() -> bool {
  native go {
    return true
  }
  true
}
`)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.NativeImports["go"]) != 1 || file.Functions[0].Natives["go"].Text != "return true" {
		t.Errorf("got %v and %v", file.NativeImports, file.Functions[0].Natives)
	}
}
