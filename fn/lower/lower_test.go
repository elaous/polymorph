package lower_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

const header = `syntax = "proto3";
package t.v1;
import "polymorph/v1/function.proto";
`

const request = `message Point { double x = 1; }
message Req {
  repeated double a = 1;
  repeated double b = 2;
  int64 n = 3;
  int32 m = 4;
  uint32 u = 5;
  string s = 6;
  bytes raw = 7;
  Point p = 8;
  repeated Point ps = 9;
}
`

func compile(t *testing.T, source string) (*ir.File, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.proto")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := load.Load(path)
	if err != nil {
		return nil, err
	}
	return lower.File(loaded)
}

func quoted(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// function declares one rpc returning result, with the given requires and body.
func function(result, body string, requires ...string) string {
	out := header + "service S {\n  rpc F(Req) returns (Res) {\n    option (polymorph.v1.function) = {\n"
	for _, r := range requires {
		out += "      require: { cel: " + quoted(r) + " }\n"
	}
	return out + "      body: " + quoted(body) + "\n    };\n  }\n}\nmessage Res { " + result + " value = 1; }\n" + request
}

func TestRejectedBodies(t *testing.T) {
	for _, c := range []struct{ result, body, want string }{
		{"double", "n", "body has type int64, the response field is float64"},
		{"double", "n + 1.5", "no matching overload"},
		{"int64", "n + m", "(int64, int32)"},
		{"int32", "m + 1", "(int32, int64)"},
		{"uint32", "-u", "no matching overload"},
		{"int64", "int(1.5)", "int() is not supported, use int64()"},
		{"int64", "int(n)", "int() is not supported, use int64()"},
		{"double", "double(n)", "double() is not supported, use float64()"},
		{"uint64", "uint(n)", "uint() is not supported, use uint64()"},
		{"uint32", "raw[0]", "use b.at(i)"},
		{"bool", "s.startsWith('a')", "function startsWith is not supported"},
		{"bool", "s.matches('a')", "function matches is not supported"},
		{"bool", "n in [1, 2]", "operator in is not supported"},
		{"string", "string(n)", "function string on int64 is not supported"},
		{"string", "s + s", "arithmetic on string is not supported"},
		{"int64", "size([1, 2])", "list literals are not supported"},
		{"int64", "size({1: 2})", "map literals are not supported"},
		{"double", "t.v1.Point{x: 1.0}.x", "cannot construct a message"},
		{"bool", "has(p.x)", "function has is not supported"},
		{"bool", "a == b", "comparing list(float64) values is not supported"},
		{"bool", "p == p", "comparing t.v1.Point values is not supported"},
		{"bool", "true < false", "comparing bool values is not supported"},
		{"bool", "a.exists_one(x, x > 0.0)", "exists_one is not supported"},
		{"bool", "type(n) == type(n)", "not supported"},
		{"double", "math.ceil(1.5)", "function math.ceil is not supported"},
		{"int64", "math.sign(n)", "function math.sign is not supported"},
		{"double", "a[5] + missing", "undeclared reference"},
		{"bool", "a[0] > 0.0 && n > 0", "the left side of && can fail"},
		{"bool", "n / n > 0 || true", "the left side of || can fail"},
		{"bool", "a.exists(x, x > 0.0) || n > 0 || a[0] > 0.0 || true", "the left side of || can fail"},
		{"bool", "a.all(x, n / n > 0)", "the predicate of all() can fail"},
		{"bool", "a.exists(x, a[0] > x)", "the predicate of exists() can fail"},
		{"int64", "reduce(lists.range(n), i, acc, 0, 10 / i)", "its step does not always use acc"},
		{"int64", "reduce(a, x, acc, 1 / n, 2)", "its step does not always use acc"},
		{"double", "reduce(a, x, acc, 0.0, x > 0.0 ? acc : a[0])", "its step does not always use acc"},
		{"int64", "cel.bind(q, 1 / n, 5)", "does not always use it"},
		{"int64", "cel.bind(q, 1 / n, n > 0 ? q : 0)", "does not always use it"},
		{"bool", "cel.bind(q, 1 / n, q > 0 && false)", "does not always use it"},
		{"int64", "1 / 0", "constant expression always fails: division by zero"},
		{"int64", "9223372036854775807 + 1", "constant expression always fails"},
		{"int32", "int32(2147483648)", "value out of range for conversion"},
		{"uint32", "uint32(-1)", "value out of range for conversion"},
		{"string", `string(b'\xff')`, "invalid UTF-8"},
		{"int64", "size(lists.range(-1))", "range size out of bounds"},
		{"int64", "reduce(a, x, x, 0, x)", "two different names"},
		{"int64", "reduce(a, 1, acc, 0, acc)", "simple name"},
		{"int64", "size(a.map(x, [x]))", "list literals are not supported"},
		{"int64", "", "body is empty"},
	} {
		_, err := compile(t, function(c.result, c.body))
		switch {
		case err == nil:
			t.Errorf("%s: accepted", c.body)
		case !strings.Contains(err.Error(), c.want):
			t.Errorf("%s: got %v, want %q", c.body, err, c.want)
		}
	}
}

func TestRejectedRequires(t *testing.T) {
	for _, c := range []struct{ require, want string }{
		{"n", "require 1 has type int64, not bool"},
		{"a[0] > 0.0 && n > 0", "the left side of && can fail"},
		{"a.all(x, n / n > 0)", "the predicate of all() can fail"},
		{"missing", "undeclared reference"},
	} {
		if _, err := compile(t, function("int64", "n", c.require)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", c.require, err)
		}
	}
}

func TestRejectedDeclarations(t *testing.T) {
	declare := func(rpc, messages string) string {
		return header + "service S {\n  " + rpc + "\n}\n" + messages
	}
	plain := "rpc F(Req) returns (Res) { option (polymorph.v1.function) = { body: \"n\" }; }"
	res := "message Res { int64 value = 1; }\n"
	field := func(decl, extra string) string {
		return declare(plain, res+"message Req { int64 n = 1; "+decl+" }\n"+extra)
	}
	for name, c := range map[string]struct{ source, want string }{
		"client stream": {declare("rpc F(stream Req) returns (Res) { option (polymorph.v1.function) = { body: \"n\" }; }", res+request), "cannot stream"},
		"server stream": {declare("rpc F(Req) returns (stream Res) { option (polymorph.v1.function) = { body: \"n\" }; }", res+request), "cannot stream"},
		"two results":   {declare(plain, "message Res { int64 value = 1; int64 other = 2; }\n"+request), "exactly one field, it has 2"},
		"no result":     {declare(plain, "message Res {}\n"+request), "exactly one field, it has 0"},
		"sint32":        {field("sint32 x = 2;", ""), "type sint32 is not supported"},
		"sint64":        {field("sint64 x = 2;", ""), "type sint64 is not supported"},
		"fixed32":       {field("fixed32 x = 2;", ""), "type fixed32 is not supported"},
		"sfixed64":      {field("sfixed64 x = 2;", ""), "type sfixed64 is not supported"},
		"enum":          {field("E x = 2;", "enum E { E_UNSPECIFIED = 0; }\n"), "type enum is not supported"},
		"map":           {field("map<string, int64> x = 2;", ""), "a map is not supported"},
		"optional":      {field("optional int64 x = 2;", ""), "an optional field is not supported"},
		"oneof":         {field("oneof o { int64 x = 2; }", ""), "a oneof is not supported"},
		"recursive":     {field("Node x = 2;", "message Node { repeated Node next = 1; }\n"), "recursive message"},
		"nested type":   {field("Node x = 2;", "message Node { sint32 v = 1; }\n"), "type sint32 is not supported"},
		"well known":    {strings.Replace(field("google.protobuf.Timestamp x = 2;", ""), header, header+"import \"google/protobuf/timestamp.proto\";\n", 1), "well-known type"},
		"narrow int64":  {field("int64 x = 2 [(polymorph.v1.type) = INT8];", ""), "(polymorph.v1.type) takes"},
		"wrong sign":    {field("uint32 x = 2 [(polymorph.v1.type) = INT8];", ""), "(polymorph.v1.type) takes"},
		"no function":   {declare("rpc F(Req) returns (Res);", res+request), "no method has"},
		"syntax":        {header + "message {", "syntax error"},
	} {
		if _, err := compile(t, c.source); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestEveryProblemIsReportedWithItsPosition(t *testing.T) {
	_, err := compile(t, header+`service S {
  rpc F(Req) returns (Res) { option (polymorph.v1.function) = { body: "n + 1.0" }; }
  rpc G(Req) returns (Res) { option (polymorph.v1.function) = { body: "cel.bind(q, 1 / n, 2)" }; }
}
message Res { int64 value = 1; }
`+request)
	if err == nil {
		t.Fatal("accepted")
	}
	for _, want := range []string{"t.proto:5:3: F: body:1:3: ", "t.proto:6:3: G: body:1:"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func lowered(t *testing.T, result, body string, requires ...string) *ir.Function {
	t.Helper()
	file, err := compile(t, function(result, body, requires...))
	if err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return file.Functions[0]
}

func checkedIndexes(f *ir.Function) int {
	n := 0
	ir.Walk(f.Body, func(ir.Stmt) {}, func(e ir.Expr) {
		if _, ok := e.(*ir.CheckedAt); ok {
			n++
		}
	})
	return n
}

func TestIndexProofs(t *testing.T) {
	const dot = "reduce(lists.range(size(a)), i, acc, 0.0, acc + a[i] * b[i])"
	for _, c := range []struct {
		body     string
		requires []string
		checked  int
	}{
		{dot, []string{"size(a) == size(b)"}, 0},
		{dot, []string{"size(a) == size(b) && n > 0"}, 0},
		{dot, nil, 1},
		{dot, []string{"size(a) == size(b) || n > 0"}, 1},
		{dot, []string{"size(a) >= size(b)"}, 1},
		{"cel.bind(k, size(a), reduce(lists.range(k), i, acc, 0.0, acc + a[i]))", nil, 0},
		{"cel.bind(c, a.map(x, x * 2.0), reduce(lists.range(size(a)), i, acc, 0.0, acc + c[i]))", nil, 0},
		{"cel.bind(c, a.filter(x, x > 0.0), reduce(lists.range(size(a)), i, acc, 0.0, acc + c[i]))", nil, 1},
		{"reduce(lists.range(size(a) - 1), i, acc, 0.0, acc + a[i])", nil, 1},
		{"reduce(lists.range(size(a)), i, acc, 0.0, acc + a[i + 1])", nil, 1},
		{"reduce(lists.range(size(p.x > 0.0 ? a : b)), i, acc, 0.0, acc + a[i])", nil, 1},
	} {
		if got := checkedIndexes(lowered(t, "double", c.body, c.requires...)); got != c.checked {
			t.Errorf("%s %v: %d checked indexes, want %d", c.body, c.requires, got, c.checked)
		}
	}
}

func TestOnlyFallibleFunctionsFail(t *testing.T) {
	for body, fails := range map[string]bool{
		"size(a) - 1":                false,
		"int64(m) + int64(m)":        false,
		"int64(m) * int64(m)":        false,
		"n % 7 + 0":                  false,
		"size(s) + size(raw)":        false,
		"n + 1":                      true,
		"n - 1":                      true,
		"n / -1":                     true,
		"n % 0":                      true,
		"int64(m + m)":               true,
		"size(lists.range(n))":       true,
		"size(lists.range(size(a)))": false,
		"a.all(x, x > 0.0) ? 1 : 0":  false,
	} {
		if got := lowered(t, "int64", body).Fails; got != fails {
			t.Errorf("%s: Fails = %v", body, got)
		}
	}
}

// The rules above exist because cel-go hides these failures, and only these.
func TestCELStillFailsWhereCompilingIsAllowed(t *testing.T) {
	for body, fails := range map[string]bool{
		"size([0, 1].filter(x, 1 / x > 0))":                    true,
		"size([0, 1].map(x, 1 / x))":                           true,
		"reduce([0, 1], x, acc, 0, acc + 1 / x)":               true,
		"reduce([0, 1], x, acc, 0, 1 / x)":                     false,
		"reduce([1], x, acc, 1 / 0, x > 0 ? acc : 0)":          true,
		"reduce([0, 1], x, acc, 0, 1 / x > 0 ? acc + 1 : acc)": true,
		"cel.bind(q, 1 / 0, q > 0 && false) ? 1 : 0":           false,
		"[0, 1].all(x, 1 / x < 0) ? 1 : 0":                     false,
	} {
		env, err := cel.NewEnv(ext.Bindings(), cel.Macros(load.ReduceMacro()))
		if err != nil {
			t.Fatal(err)
		}
		ast, issues := env.Compile(body)
		if issues.Err() != nil {
			t.Fatal(issues.Err())
		}
		program, err := env.Program(ast)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := program.Eval(map[string]any{}); (err != nil) != fails {
			t.Errorf("%s: %v", body, err)
		}
	}
}
