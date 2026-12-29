package lower_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
  repeated int32 q = 10 [(polymorph.v1.type) = INT8];
  repeated uint32 r = 11 [(polymorph.v1.type) = UINT8];
  repeated int64 wide = 12;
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
		{"string", "s.substring(1)", "function substring is not supported"},
		{"string", "s.replace('', 'b')", "replace takes two string literals or constants, the first not empty"},
		{"string", "s.replace('a', s)", "replace takes two string literals or constants, the first not empty"},
		{"string", "s.replace('a', 'b', 1)", "replace with a limit is not supported"},
		{"bool", "s.matches('a')", "the pattern of matches must start with ^"},
		{"bool", "s.matches(s)", "the pattern of matches must be a non-empty string literal"},
		{"bool", "s.matches('^' + 'a$')", "must be a non-empty string literal"},
		{"int64", "size(s.split(''))", "the separator of split must be a non-empty string literal"},
		{"int64", "size(s.split(s))", "the separator of split must be a non-empty string literal"},
		{"int64", "size(s.split(',', 2))", "split with a limit is not supported"},
		{"string", "s.strip('')", "the cutset of strip must be a non-empty string literal"},
		{"string", "s.strip(s)", "the cutset of strip must be a non-empty string literal"},
		{"bool", "n in [1, 2]", "in needs a map or a set, not list(int64)"},
		{"string", "string(n)", "function string on int64 is not supported"},
		{"string", "s - s", "no matching overload"},
		{"int64", "size([1, 2.0])", "the elements of a list must have one type, found int64 and float64"},
		{"int64", "size([n, int32(1)])", "the elements of a list must have one type"},
		{"int64", "size([])", "the type of this empty list cannot be told"},
		{"int64", "size([].map(x, x))", "the type of this empty list cannot be told"},
		{"int64", "size([[1]])", "a list of lists is not supported yet"},
		{"int64", "size([?n])", "unsupported syntax"},
		{"int64", "size(a + [n])", "no matching overload"},
		{"int64", "size([n] + [1.0])", "no matching overload"},
		{"int64", "size(a.map(x, a + a))", "a list of lists is not supported yet"},
		{"int64", "size(reduce(a, x, acc, a, acc + [x]))", "the step of reduce cannot use + on a list"},
		{"int64", "size(reduce(a, x, acc, a, x > 0.0 ? [x] + acc : acc))", "the step of reduce cannot use + on a list"},
		{"int64", "size(reduce(a, x, acc, a, cel.bind(q, acc, q + [x])))", "the step of reduce cannot use + on a list"},
		{"int64", "size(reduce(a, x, acc, a, acc.map(y, y) + [x]))", "the step of reduce cannot use + on a list"},
		{"double", "t.v1.Point{}.x", "Point needs the field x"},
		{"bool", "has(p.x)", "has needs an optional field"},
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
		{"int64", "reduce(a, x, acc, 1 / n, 1 % n + acc)", "the initial value of reduce can fail"},
		{"int64", `reduce([s], x, acc, {s: 1, "": 2}["q"], {"a": 1}[x] + acc)`, "the initial value of reduce can fail"},
		{"int64", "reduce(a, x, acc, 1 / n, cel.bind(t, acc * 2, 1 % n + t))", "can its body before it reads t"},
		{"int64", "reduce(a, x, acc, 1 / n, cel.bind(t, acc > 0, 1 % n + (t ? 1 : 0)))", "the initial value of reduce can fail"},
		{"int64", "reduce(a, x, acc, 1 / n, (acc > 0 && n > 0 ? 1 : 1 % n) + acc)", "the initial value of reduce can fail"},
		{"int64", "cel.bind(q, 1 / n, int64(a[n]) + q)", "can its body before it reads q"},
		{"int64", "cel.bind(q, 1 / n, cel.bind(r, int64(a[n]), r + q))", "can its body before it reads q"},
		{"int64", "cel.bind(q, 1 / n, cel.bind(r, q, int64(a[n]) + r))", "can its body before it reads q"},
		{"int64", "cel.bind(q, 1 / n, [int64(a[n]), q][0])", "can its body before it reads q"},
		{"int64", "cel.bind(q, int64(a[n]), size(a.map(x, 1 / n)) + q)", "can its body before it reads q"},
		{"int64", "cel.bind(q, 1 / n, cel.bind(r, q > 0 ? 1 : 2, int64(a[n]) + r))", "can its body before it reads q"},
		{"int64", "cel.bind(q, 1 / n, reduce([1], x, acc, q, int64(a[x]) + acc))", "can its body before it reads q"},
		{"int64", "cel.bind(q, 1 / n, int64(a[n]) + size([q]))", "can its body before it reads q"},
		{"int64", "cel.bind(q, 1 / n, size([q > 0 && n > 0, int64(a[n]) > q]))", "can its body before it reads q"},
		{"int64", "reduce(a, x, acc, 0, 100 / n + acc)", "a later item replace the failure"},
		{"int64", "size(a.map(x, 100 / n > 0, n + 1))", "can fail in different ways"},
		{"int64", "reduce(a, x, acc, 1 / n, [a[n] > 0.0 ? 1 : 2, size([acc])][1])", "the initial value of reduce can fail"},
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
		{"int64", "size(a.map(x, [x]))", "a list of lists is not supported yet"},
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

func TestAcceptedBindOrders(t *testing.T) {
	for _, body := range []string{
		"cel.bind(q, 1 / n, q + int64(a[n]))",
		"cel.bind(q, 1 / n, 1 / n + q)",
		"cel.bind(q, 1 / n, cel.bind(r, int64(a[n]), q + r))",
		"cel.bind(q, int64(a[n]), cel.bind(r, 1 / q, r))",
		"cel.bind(q, n, int64(a[n]) + q)",
		"reduce(a, x, acc, 0, acc + 100 / n)",
		"size(a.filter(x, 100 / n > 0).map(x, n + 1))",
		"size(a.map(x, x > 0.0, 100 / n))",
		"size(lists.range(size(a)).filter(i, a[i] > 0.0))",
		"cel.bind(q, int64(a[0]), q + reduce(a, x, acc, 0, acc + int64(x)))",
		"cel.bind(q, 1 / n, q + (n > 0 ? int64(a[n]) : 0))",
		"cel.bind(q, 1 / n, q + size(a.map(x, 1 % n)))",
		"cel.bind(q, int64(a[0]), cel.bind(r, q + 1, n > 0 ? r : r + 1 / n))",
		"cel.bind(q, 1 / n, q > 0 ? int64(a[q]) : q)",
	} {
		if _, err := compile(t, function("int64", body)); err != nil {
			t.Errorf("%s: %v", body, err)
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
		"client stream":    {declare("rpc F(stream Req) returns (Res) { option (polymorph.v1.function) = { body: \"n\" }; }", res+request), "cannot stream"},
		"stream of two":    {declare("rpc F(Req) returns (stream Res) { option (polymorph.v1.function) = { body: \"[n]\" }; }", "message Res { int64 value = 1; int64 other = 2; }\n"+request), "the response message of a stream has one field"},
		"stream of lists":  {declare("rpc F(Req) returns (stream Res) { option (polymorph.v1.function) = { body: \"[n]\" }; }", "message Res { repeated int64 value = 1; }\n"+request), "a stream of lists is not supported"},
		"two results":      {declare(plain, "message Res { int64 value = 1; int64 other = 2; }\n"+request), "body has type int64, the response is Res"},
		"no result":        {declare(plain, "message Res {}\n"+request), "has no field"},
		"sint32":           {field("sint32 x = 2;", ""), "type sint32 is not supported"},
		"sint64":           {field("sint64 x = 2;", ""), "type sint64 is not supported"},
		"fixed32":          {field("fixed32 x = 2;", ""), "type fixed32 is not supported"},
		"sfixed64":         {field("sfixed64 x = 2;", ""), "type sfixed64 is not supported"},
		"enum":             {field("E x = 2;", "enum E { E_UNSPECIFIED = 0; }\n"), "type enum is not supported"},
		"map":              {field("map<bool, int64> x = 2;", ""), "a map with bool keys is not supported"},
		"optional":         {field("optional int64 x = 2;", ""), "an optional field is not supported"},
		"oneof":            {field("oneof o { int64 x = 2; }", ""), "a oneof is not supported"},
		"optional result":  {declare(plain, "message Res { optional int64 value = 1; }\n"+request), "an optional field is not supported"},
		"optional message": {field("Node x = 2;", "message Node { optional Leaf leaf = 1; }\nmessage Leaf { int64 v = 1; }\n"), "an optional message is not supported"},
		"optional bytes":   {field("Node x = 2;", "message Node { optional bytes v = 1; }\n"), "an optional bytes is not supported"},
		"recursive":        {field("Node x = 2;", "message Node { repeated Node next = 1; }\n"), "recursive message"},
		"nested type":      {field("Node x = 2;", "message Node { sint32 v = 1; }\n"), "type sint32 is not supported"},
		"well known":       {strings.Replace(field("google.protobuf.Timestamp x = 2;", ""), header, header+"import \"google/protobuf/timestamp.proto\";\n", 1), "well-known type"},
		"narrow int64":     {field("int64 x = 2 [(polymorph.v1.type) = INT8];", ""), "(polymorph.v1.type) takes"},
		"wrong sign":       {field("uint32 x = 2 [(polymorph.v1.type) = INT8];", ""), "(polymorph.v1.type) takes"},
		"no function":      {declare("rpc F(Req) returns (Res);", res+request), "no method has"},
		"syntax":           {header + "message {", "syntax error"},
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

func checkedArithmetic(f *ir.Function) int {
	n := 0
	ir.Walk(f.Body, func(ir.Stmt) {}, func(e ir.Expr) {
		if b, ok := e.(*ir.Binary); ok && b.Checked {
			n++
		}
	})
	return n
}

func TestFoldProofs(t *testing.T) {
	sum := func(list, init, step string) string {
		return "reduce(" + list + ", x, acc, " + init + ", " + step + ")"
	}
	const zero, wide = "0", "int64(x)"
	for _, c := range []struct {
		result, body string
		checked      int
	}{
		{"int64", sum("q", zero, "acc + int64(x)"), 0},
		{"int64", sum("q", zero, "int64(x) + acc"), 0},
		{"int64", sum("q", zero, "acc - int64(x)"), 0},
		{"int64", sum("q", zero, "acc + int64(x) * int64(x)"), 0},
		{"int64", sum("q", zero, "x > int8(0) ? acc + int64(x) : acc"), 0},
		{"int64", sum("q", zero, "x > int8(0) ? acc : acc - int64(x)"), 0},
		{"int64", sum("q", zero, "x > int8(0) ? acc + int64(x) : (x < int8(0) ? acc - 1 : acc)"), 0},
		{"uint64", sum("r", "0u", "acc + uint64(x)"), 0},
		{"int64", sum("q.map(v, int64(v) * int64(v))", zero, "acc + x"), 0},
		{"int64", sum("q.filter(v, v > int8(0))", zero, "acc + int64(x)"), 0},
		{"int64", sum("q", zero, "acc + "+"reduce(lists.range(100), j, s, 0, s + 1)"), 0},
		{"int64", sum("q", zero, "acc + reduce(lists.range(100), j, acc, 0, acc + 1)"), 0},
		{"int64", sum("q", zero, "acc + cel.bind(acc, int64(x), acc)"), 0},
		{"int64", sum("q", zero, "acc + int64(x)") + " * 2", 0},
		{"int64", "cel.bind(s, " + sum("q", zero, "acc + int64(x)") + ", s + s)", 0},

		// Each pair sits on both sides of a limit.
		{"int64", sum("q", "9187624714812522495", "acc + int64(x)"), 0},
		{"int64", sum("q", "9187624714812522496", "acc + int64(x)"), 1},
		{"int64", sum("q", "-9187343239835811840", "acc + int64(x)"), 0},
		{"int64", sum("q", "-9187343239835811841", "acc + int64(x)"), 1},
		{"int64", sum("q", "9187343239835811839", "acc - int64(x)"), 0},
		{"int64", sum("q", "9187343239835811840", "acc - int64(x)"), 1},
		{"int32", sum("lists.range(n)", "int32(0)", "acc + int32(1)"), 0},
		{"int32", sum("lists.range(n)", "int32(1)", "acc + int32(1)"), 1},
		{"int32", sum("lists.range(n)", "int32(0)", "acc + int32(2)"), 1},
		{"int32", sum("lists.range(n)", "int32(-1)", "acc - int32(1)"), 0},
		{"int32", sum("lists.range(n)", "int32(-2)", "acc - int32(1)"), 1},
		{"int32", sum("lists.range(size(a))", "int32(0)", "acc + int32(1)"), 1},

		{"int32", sum("q", "int32(0)", "acc + int32(x)"), 1},
		{"int64", sum("wide", zero, "acc + x"), 1},
		{"int64", sum("q", "n", "acc + int64(x)"), 1},
		{"int64", sum("q", zero, "acc + acc"), 1},
		{"int64", sum("q", zero, "acc - acc"), 1},
		{"int64", sum("q", "1", "acc * 2"), 1},
		{"int64", sum("q", zero, "int64(x) - acc"), 1},
		{"int64", sum("q", zero, "acc + int64(x) + 1"), 2},
		{"int64", sum("q", zero, "x > int8(0) ? acc + int64(x) : acc * 2"), 2},
		{"int64", sum("q", zero, "cel.bind(y, acc, y + "+wide+")"), 1},
		{"int64", sum("q", zero, "acc + cel.bind(y, acc, y)"), 1},
		{"uint64", sum("r", "0u", "acc - uint64(x)"), 1},
		{"int64", sum("q", zero, "acc + reduce(q, y, acc, 0, acc + int64(y))"), 1},
		{"int64", sum("q", zero, "reduce(q, y, s, acc, s + int64(y))"), 1},
		{"int64", sum("q", zero, "acc + int64(x)") + " * 1000", 1},
	} {
		if got := checkedArithmetic(lowered(t, c.result, c.body)); got != c.checked {
			t.Errorf("%s: %d checked operations, want %d", c.body, got, c.checked)
		}
	}
}

func TestDeadCode(t *testing.T) {
	for _, c := range []struct {
		result, body string
		loops, ifs   int
	}{
		{"bool", "a.all(x, true)", 0, 0},
		{"bool", "a.exists(x, false)", 0, 0},
		{"bool", "a.exists(x, true)", 0, 1},
		{"bool", "a.all(x, cel.bind(y, x, false))", 0, 1},
		{"bool", "a.all(x, x > 0.0 || true)", 0, 0},
		{"bool", "a.exists(x, x > 0.0 && false) || n > 0", 0, 0},
		{"int64", "size(a.filter(x, true))", 1, 0},
		{"int64", "true ? n : n / 0", 0, 0},
		{"int64", "reduce(a, x, acc, n, acc)", 0, 0},
	} {
		loops, ifs := 0, 0
		f := lowered(t, c.result, c.body)
		ir.Walk(f.Body, func(s ir.Stmt) {
			switch s.(type) {
			case *ir.ForEach, *ir.ForRange:
				loops++
			case *ir.If:
				ifs++
			}
		}, func(ir.Expr) {})
		if loops != c.loops || ifs != c.ifs {
			t.Errorf("%s: %d loops and %d ifs", c.body, loops, ifs)
		}
	}
	if !lowered(t, "int64", "cel.bind(y, 1 / n, true ? y : y)").Fails {
		t.Error("a failing value was removed")
	}
}

func TestRejectedHostCalls(t *testing.T) {
	const source = header + `message M { int64 value = 1; }
service S {
  rpc Put(M) returns (M) { option (polymorph.v1.host) = {}; }
  rpc F(M) returns (M) { option (polymorph.v1.function) = { BODY }; }
}
`
	for body, want := range map[string]string{
		`body: "Put(value) + 1"`:                            "can only be the whole result",
		`require: { cel: "Put(value) == 0" } body: "value"`: "can only be the whole result",
		`body: "Put(Put(value))"`:                           "can only be the whole result",
		`body: "value == 0 ? value : Put(value) + value"`:   "can only be the whole result",
	} {
		_, err := compile(t, strings.Replace(source, "BODY", body, 1))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", body, err)
		}
	}
	both := header + `message M { int64 value = 1; }
service S {
  rpc F(M) returns (M) {
    option (polymorph.v1.host) = {};
    option (polymorph.v1.function) = { body: "value" };
  }
  rpc G(M) returns (M) { option (polymorph.v1.function) = { body: "value" }; }
}
`
	if _, err := compile(t, both); err == nil || !strings.Contains(err.Error(), "cannot also be a function") {
		t.Errorf("got %v", err)
	}
}

func TestHostMethodNamesThatAreBuiltins(t *testing.T) {
	for _, name := range []string{"size", "at", "string", "int64", "has", "reduce", "dyn"} {
		source := header + `message M { int64 value = 1; }
service S {
  rpc ` + name + `(M) returns (M) { option (polymorph.v1.host) = {}; }
  rpc F(M) returns (M) { option (polymorph.v1.function) = { body: "value" }; }
}
`
		if _, err := compile(t, source); err == nil || !strings.Contains(err.Error(), "CEL function or macro") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestHostCallFoldedAwayNeedsNoHost(t *testing.T) {
	file, err := compile(t, header+`message M { int64 value = 1; }
service S {
  rpc Put(M) returns (M) { option (polymorph.v1.host) = {}; }
  rpc F(M) returns (M) { option (polymorph.v1.function) = { body: "false ? Put(value) : value" }; }
}
`)
	if err != nil {
		t.Fatal(err)
	}
	if file.Functions[0].Host != nil {
		t.Error("the function still takes a host")
	}
}

func TestSplitIndexProofs(t *testing.T) {
	for body, checked := range map[string]int{
		"s.split(',')[0]": 0,
		"cel.bind(parts, s.split(','), parts[0] + parts[0])":                                          0,
		"cel.bind(parts, s.split(','), reduce(lists.range(size(parts)), i, acc, '', acc + parts[i]))": 0,
		"s.split(',')[1]":                          1,
		"s.split(',').filter(p, p != '')[0]":       1,
		"(n > 0 ? s.split(',') : s.split(';'))[0]": 1,
	} {
		if got := checkedIndexes(lowered(t, "string", body)); got != checked {
			t.Errorf("%s: %d checked indexes, want %d", body, got, checked)
		}
	}
}

func messageCEL(require, message string) string {
	return strings.Replace(function("int64", "n", require), quoted(require)+" }", quoted(require)+" "+message+" }", 1)
}

func TestRejectedMessages(t *testing.T) {
	for message, want := range map[string]string{
		`message_cel: "n"`:                     "require 1 message_cel has type int64, not string",
		`message_cel: "s.split(',')[1]"`:       "a failure message cannot fail itself",
		`message_cel: "string(raw)"`:           "a failure message cannot fail itself",
		`message_cel: "n / n > 0 ? 'a' : 'b'"`: "a failure message cannot fail itself",
		`message_cel: "missing"`:               "require 1 message_cel:1:1: undeclared reference",
		`message: "a" message_cel: "s"`:        "has both message and message_cel",
	} {
		if _, err := compile(t, messageCEL("n > 0", message)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", message, err)
		}
	}
}

func TestMessageCELKeepsSizeProofs(t *testing.T) {
	source := strings.Replace(function("double", "reduce(lists.range(size(a)), i, acc, 0.0, acc + b[i])", "n > 0 && size(a) == size(b)"),
		"size(b)\" }", "size(b)\" message_cel: \"s\" }", 1)
	file, err := compile(t, source)
	if err != nil {
		t.Fatal(err)
	}
	if n := checkedIndexes(file.Functions[0]); n != 0 {
		t.Errorf("%d checked indexes", n)
	}
}

func TestRejectedCalls(t *testing.T) {
	for name, c := range map[string]struct{ rpcs, want string }{
		"operand":       {`rpc F(M) returns (M) { BODY "G(value) + 1" } rpc G(M) returns (M) { BODY "value" }`, "F: body:1:2: the function G can only be the whole result"},
		"argument":      {`rpc F(M) returns (M) { BODY "G(G(value))" } rpc G(M) returns (M) { BODY "value" }`, "the function G can only be the whole result"},
		"bound value":   {`rpc F(M) returns (M) { BODY "cel.bind(x, G(value), x)" } rpc G(M) returns (M) { BODY "value" }`, "the function G can only be the whole result"},
		"arguments":     {`rpc F(M) returns (M) { BODY "G(1.0)" } rpc G(M) returns (M) { BODY "value" }`, "no matching overload"},
		"itself":        {`rpc F(M) returns (M) { BODY "value > 0 ? F(value - 1) : 0" }`, "F: recursion is not supported: F calls F"},
		"dead branch":   {`rpc F(M) returns (M) { BODY "false ? F(value) : 0" }`, "recursion is not supported"},
		"cycle":         {`rpc F(M) returns (M) { BODY "G(value)" } rpc G(M) returns (M) { BODY "H(value)" } rpc H(M) returns (M) { BODY "G(value)" }`, "G: recursion is not supported: G calls H calls G"},
		"built in":      {`rpc size(M) returns (M) { BODY "value" }`, "size: a function cannot take the name of a CEL function or macro"},
		"strip":         {`rpc strip(M) returns (M) { BODY "value" }`, "a function cannot take the name of a CEL function or macro"},
		"other service": {`rpc F(M) returns (M) { BODY "G(value)" } } service T { rpc G(M) returns (M) { BODY "value" }`, "undeclared reference to 'G'"},
	} {
		body := regexp.MustCompile(`BODY ("[^"]*")`).ReplaceAllString(c.rpcs, `option (polymorph.v1.function) = { body: $1 };`)
		_, err := compile(t, header+"message M { int64 value = 1; }\nservice S { "+body+" }\n")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	require := header + `message M { int64 value = 1; }
message B { bool value = 1; }
service S {
  rpc F(M) returns (M) { option (polymorph.v1.function) = { require: { cel: "G(value)" } body: "value" }; }
  rpc G(M) returns (B) { option (polymorph.v1.function) = { body: "value > 0" }; }
}
`
	if _, err := compile(t, require); err == nil || !strings.Contains(err.Error(), "require 1:1:2: the function G can only be the whole result") {
		t.Errorf("require: got %v", err)
	}
}

func TestCallersInheritFailureAndHost(t *testing.T) {
	file, err := compile(t, header+`message M { int64 value = 1; }
service S {
  rpc Outer(M) returns (M) { option (polymorph.v1.function) = { body: "Middle(value)" }; }
  rpc Middle(M) returns (M) { option (polymorph.v1.function) = { body: "Put(value)" }; }
  rpc Plain(M) returns (M) { option (polymorph.v1.function) = { body: "Same(value)" }; }
  rpc Same(M) returns (M) { option (polymorph.v1.function) = { body: "value" }; }
  rpc Put(M) returns (M) { option (polymorph.v1.host) = {}; }
}
`)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, true, false, false} {
		if f := file.Functions[i]; f.Fails != want || (f.Host != nil) != want {
			t.Errorf("%s: Fails = %v, Host = %v", f.Name, f.Fails, f.Host)
		}
	}
}

func TestRejectedConstructionAndPresence(t *testing.T) {
	source := func(body string) string {
		return header + "service S {\n  rpc F(Req) returns (Res) { option (polymorph.v1.function) = { body: " + quoted(body) +
			" }; }\n}\nmessage Res { int64 a = 1; optional int64 b = 2; }\nmessage Req { int64 n = 1; Res r = 2; }\n"
	}
	for body, want := range map[string]string{
		"Res{b: n}":                "Res needs the field a",
		"Res{a: n, a: n}":          "field a is unknown or repeated",
		"has(r.a) ? r : Res{a: 1}": "has needs an optional field, a is not one",
		"Res{a: n, c: n}":          "undefined field",
	} {
		if _, err := compile(t, source(body)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", body, err)
		}
	}
	if _, err := compile(t, source("has(r.b) ? r : Res{a: n, b: 2}")); err != nil {
		t.Fatal(err)
	}
}

func TestProblemsCarryExpressionPositions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.proto")
	source := function("int64", "cel.bind(q, 1 / n, 2)")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := load.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []load.Position
	for _, fn := range loaded.Functions {
		report := fn.Problem
		fn.Problem = func(at load.Position, message string) load.Problem {
			got = append(got, at)
			return report(at, message)
		}
	}
	if _, err := lower.File(loaded); err == nil {
		t.Fatal("accepted")
	}
	if len(got) != 1 || got[0].Label != "body" || got[0].Line != 1 || got[0].Column < 1 {
		t.Errorf("got %+v, want one position in the body", got)
	}
}

func TestCallsInLet(t *testing.T) {
	const source = `package a.v1
host Bus { function put(a: int64) -> int64 }
function g(a: int64) -> int64 { a }
function h(a: int64) -> int64 { put(a) }
function pair(a: int64) -> (x: int64, y: int64) { (x: a, y: a) }
function divided(a: int64) -> (x: int64, y: int64) { (x: 1 / a, y: a) }
function f(a: int64) -> int64 {
  BODY
}
`
	for body, want := range map[string]string{
		"let x = g(a)\n  x":                     "",
		"let x = g(a) + 1\n  x":                 "the function g can only be the whole result of a body or a let",
		"let x = g(g(a))\n  x":                  "the function g can only be the whole result",
		"let x = a > 0 ? g(a) : a\n  x":         "the function g can only be the whole result",
		"require g(a) > 0\n  a":                 "the function g can only be the whole result",
		"let x = pair(a)\n  x == x ? a : 0":     "pair returns several results, so a let cannot hold it",
		"size([pair(a)])":                       "the function pair can only be the whole result",
		"let x = h(a)\n  x":                     "a let cannot call h: it reaches a host method",
		"let x = put(a)\n  x":                   "the host method put can only be the whole result",
		"let x = f(a)\n  x":                     "recursion is not supported: f calls f",
		"let (x, y) = pair(a)\n  x + y":         "",
		"let (x, y) = pair(a)\n  x":             "y is not used",
		"let (x) = pair(a)\n  true ? a : x":     "",
		"let (x) = divided(a)\n  true ? a : x":  "x can fail, and nothing reads it",
		"let (x) = pair(1 / a)\n  true ? a : x": "x can fail, and nothing reads it",
	} {
		path := filepath.Join(t.TempDir(), "a.poly")
		if err := os.WriteFile(path, []byte(strings.Replace(source, "BODY", body, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err == nil {
			_, err = lower.File(loaded)
		}
		got := ""
		if err != nil {
			got = err.Error()
		}
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%q: got %q, want %q", body, got, want)
		}
	}
}

func TestMaps(t *testing.T) {
	const source = `package a.v1
function f(m: map<string, int64>, a: list<string>, s: string) -> int64 {
  BODY
}
`
	for body, want := range map[string]string{
		"m[s]":                         "",
		"size(m)":                      "",
		"s in m && m[s] > 0 ? 1 : 0":   "",
		"m == m ? 1 : 0":               "comparing map(string, int64) values is not supported",
		"m.name":                       `a map is read with m["name"], not m.name`,
		"m[1]":                         "found no matching overload",
		"s in a ? 1 : 0":               "in needs a map or a set, not list(string)",
		"size([m])":                    "a list of maps is not supported yet",
		"s in m ? m[s] : m[s + s] + 1": "",
	} {
		path := filepath.Join(t.TempDir(), "a.poly")
		if err := os.WriteFile(path, []byte(strings.Replace(source, "BODY", strings.ReplaceAll(body, `\n`, "\n"), 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err == nil {
			_, err = lower.File(loaded)
		}
		got := ""
		if err != nil {
			got = err.Error()
		}
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%q: got %q, want %q", body, got, want)
		}
	}
}

func TestStreams(t *testing.T) {
	const source = `package a.v1
host Bus { function put(a: int64) -> int64 }
function g(a: list<int64>) -> stream<int64> { a.map(x, x) }
function f(a: list<int64>) -> stream<int64> {
  BODY
}
`
	for body, want := range map[string]string{
		"a.map(x, x)":                 "",
		"[]":                          "",
		"[size(a)]":                   "",
		"a":                           "",
		"size(a) > 0 ? [1] : []":      "",
		"[1] + [2] + g(a)":            "",
		"size(a) > 0 ? g(a) : a":      "",
		"a.map(x, put(x))":            "the host method put can only be the whole result",
		"let b = g(a)\n  b.map(x, x)": "a stream call can only be a part of the body",
		"g(a).map(x, x)":              "the function g can only be the whole result",
		"let n = size(a)\n  [1]":      "n is not used",
	} {
		path := filepath.Join(t.TempDir(), "a.poly")
		if err := os.WriteFile(path, []byte(strings.Replace(source, "BODY", body, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err == nil {
			_, err = lower.File(loaded)
		}
		got := ""
		if err != nil {
			got = err.Error()
		}
		if (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%q: got %q, want %q", body, got, want)
		}
	}
}

func TestPublicClashes(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"struct Iterator { n: int64 }\nfunction f(a: Iterator) -> int64 { a.n }", "type Iterator clashes with a built-in name in Python; rename it"},
		{"struct IEnumerable { n: int64 }\nfunction f(a: IEnumerable) -> int64 { a.n }", "type IEnumerable clashes with a built-in name in C#"},
		{"struct Generator { n: int64 }\nfunction f(a: Generator) -> int64 { a.n }", "name in TypeScript"},
		{"struct S { dict: int64 }\nfunction f(a: S) -> int64 { a.dict }", "S: field dict clashes"},
		{"function f(a: int64) -> (count: int64, item1: int64) { (count: a, item1: a) }", "result item1 clashes with a built-in name in C#"},
		{"function f(a: int64) -> (class: int64, b: int64) { (class: a, b: a) }", "name in C++ and Python"},
		{"const MATH = 1\nfunction f() -> int64 { MATH }", "constant MATH clashes"},
		{"private const MATH = 1\nfunction f() -> int64 { MATH }", ""},
		{"struct Stream { n: int64 }\nfunction f(a: Stream) -> int64 { a.n }", ""},
		{"struct Stream { n: int64 }\nfunction f(a: Stream) -> stream<int64> { [a.n] }", "name in C++"},
		{"private function g(a: int64) -> (count: int64, n: int64) { (count: a, n: a) }\nfunction f(a: int64) -> int64 {\n  let (count) = g(a)\n  count\n}", ""},
	} {
		path := filepath.Join(t.TempDir(), "t.poly")
		if err := os.WriteFile(path, []byte("package t.v1\n\n"+c.source+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = lower.File(loaded)
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%s: got %v, want %q", c.source, err, c.want)
		}
	}
}

func TestRejectedMapLiterals(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"function f() -> map<string, int64> { {\"a\": 1, \"a\": 2} }", "a map literal repeats a key"},
		{"const A = \"a\"\nfunction f() -> map<string, int64> { {A: 1, \"a\": 2} }", "a map literal repeats a key"},
		{"function f() -> map<string, int64> { {\"a\": 1, \"b\": \"c\"} }", "body has type"},
		{"function f(x: bool) -> int64 { size({x: 1}) }", "a map key is a string or an integer"},
		{"function f() -> int64 { size({}) }", "the type of this empty map cannot be told"},
		{"function f(a: list<int64>) -> int64 { size({\"a\": a}) }", "a map of lists is not supported yet"},
	} {
		path := filepath.Join(t.TempDir(), "t.poly")
		if err := os.WriteFile(path, []byte("package t.v1\n\n"+c.source+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err == nil {
			_, err = lower.File(loaded)
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.source, err, c.want)
		}
	}
}

func TestRejectedSets(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"function f(s: set<bool>) -> int64 { size(s) }", "a set item is a string or an integer, not bool"},
		{"function f(s: list<set<int64>>) -> int64 { size(s) }", "a list of sets is not supported yet"},
		{"function f(s: map<int64, set<int64>>) -> int64 { size(s) }", "a map of sets is not supported yet"},
		{"function f(x: double) -> int64 { size(set([x])) }", "there is no double"},
		{"function f(x: float64) -> int64 { size(set([x])) }", "a set item is a string or an integer"},
		{"function f() -> int64 { size(set([])) }", "the type of this empty set cannot be told"},
		{"function f(s: set<int64>) -> list<int64> { s.map(x, x) }", "expression of type 'set"},
		{"function f(s: set<int64>) -> bool { s == s }", "comparing set(int64) values is not supported"},
		{"function f(s: set<int64>) -> bool { \"a\" in s }", "found no matching overload"},
		{"function f(a: list<int64>) -> int64 { size(list(a)) }", "found no matching overload"},
		{"struct Set { n: int64 }\nfunction f(a: Set, s: set<int64>) -> int64 { a.n + size(s) }", "type Set clashes"},
		{"struct BTreeSet { n: int64 }\nfunction f(a: BTreeSet) -> int64 { a.n + size(set([1])) }", "BTreeSet clashes"},
	} {
		path := filepath.Join(t.TempDir(), "t.poly")
		if err := os.WriteFile(path, []byte("package t.v1\n\n"+c.source+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err == nil {
			_, err = lower.File(loaded)
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.source, err, c.want)
		}
	}
}

func TestInternalMap(t *testing.T) {
	const source = "struct BTreeMap { n: int64 }\nfunction f(a: BTreeMap) -> int64 { a.n + size({\"a\": 1}) }"
	path := filepath.Join(t.TempDir(), "t.poly")
	if err := os.WriteFile(path, []byte("package t.v1\n\n"+source+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := load.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lower.File(loaded); err == nil || !strings.Contains(err.Error(), "BTreeMap clashes") {
		t.Errorf("got %v", err)
	}
}

func TestOlderRenamesClash(t *testing.T) {
	const shop = "host Shop { function ask(a: int64) -> int64 }\n"
	const host = shop + "function f(%s: int64) -> int64 { ask(%[1]s) }"
	for _, c := range []struct{ source, want string }{
		{"struct Task { n: int64 }\nfunction f(a: Task) -> int64 { a.n }", "type Task clashes with a built-in name in C#"},
		{"struct Error { n: int64 }\nfunction f(a: Error) -> int64 { a.n }", "type Error clashes with a built-in name in Rust and TypeScript"},
		{"struct ToString { n: int64 }\nfunction f(a: ToString) -> int64 { a.n }", "type ToString clashes with a built-in name in C#"},
		{"struct Exception { n: int64 }\nfunction f(a: Exception) -> int64 { a.n }", "type Exception clashes with a built-in name in Python"},
		{"struct AbstractSet { n: int64 }\nfunction f(a: AbstractSet) -> int64 { a.n }", ""},
		{"struct Atom { n: int64 }\nfunction f(a: Atom) -> int64 { a.n }", ""},
		{"struct Atom { n: int64 }\nfunction f(a: Atom, s: string) -> bool { s.matches(\"^a$\") && a.n > 0 }", "type Atom clashes with a built-in name in Rust"},
		{"struct PartialOrd { n: int64 }\nfunction f(a: PartialOrd) -> int64 { a.n }", ""},
		{"struct PartialOrd { n: int64 }\nfunction f(a: PartialOrd, x: float64) -> float64 { math.least(x, 1.0) }", "PartialOrd clashes with a built-in name in Rust"},
		{"struct From { n: int64 }\nfunction f(a: From) -> int64 { a.n }", ""},
		{shop + "struct From { n: int64 }\nfunction f(a: From) -> int64 { ask(a.n + 1) }", "From clashes with a built-in name in Rust"},
		{shop + "struct IShopHost { n: int64 }\nfunction f(a: IShopHost) -> int64 { ask(a.n) }", "the C# interface of host Shop"},
		{"struct RequirementError { n: int64 }\nfunction f(a: RequirementError) -> int64 { a.n }", ""},
		{"struct RequirementError { n: int64 }\nfunction f(a: RequirementError, s: string) -> int64 {\n  require a.n > 0, s\n  a.n\n}", "RequirementError clashes with a built-in name in C++"},

		{"struct S { equals: int64 }\nfunction f(a: S) -> int64 { a.equals }", "field equals clashes with a built-in name in C#"},
		{"struct S { class: int64 }\nfunction f(a: S) -> int64 { a.class }", "field class clashes with a built-in name in C++ and Python"},
		{"struct S { self: int64 }\nfunction f(a: S) -> int64 { a.self }", "field self clashes with a built-in name in Rust"},
		{"struct Price { price: int64 }\nfunction f(a: Price) -> int64 { a.price }", "field price clashes with its struct's name in C#"},
		{"struct S { type: int64 }\nfunction f(a: S) -> int64 { a.type }", ""},
		{"struct S { set: int64 }\nfunction f(a: S) -> int64 { a.set }", ""},
		{"struct S { set: int64 }\nfunction f(a: S) -> int64 { a.set + size(set([a.set])) }", "field set clashes with a built-in name in Python"},

		{"function len(a: int64) -> int64 { a }", "function len clashes with a built-in name in Python"},
		{"function delete(a: int64) -> int64 { a }", "function delete clashes with a built-in name in TypeScript"},
		{"function crate(a: int64) -> int64 { a }", "function crate clashes with a built-in name in Rust"},
		{"function to_u8(a: int64) -> int64 { a }", "function to_u8 clashes with a built-in name in Rust"},
		{"function started(a: int64) -> int64 { a }", ""},
		{"function stream(a: int64) -> int64 { a }", ""},
		{"function stream(a: int64) -> stream<int64> { [a] }", "function stream clashes with a built-in name in C++"},
		{"function lower_ascii(s: string) -> string { s }", ""},
		{"function lower_ascii(s: string) -> string { s.lowerAscii() }", "function lower_ascii clashes with a built-in name in TypeScript"},
		{"private function len(a: int64) -> int64 { a }\nfunction f(a: int64) -> int64 { len(a) }", ""},

		{"function f(id: int64) -> int64 { id }", "parameter id clashes with a built-in name in Python"},
		{"function f(type: int64) -> int64 { type }", "parameter type clashes with a built-in name in Python"},
		{"function f(out: int64) -> int64 { out }", "parameter out clashes with a built-in name in C#"},
		{"function f(new: int64) -> int64 { new }", ""},
		{"private function g(len: int64) -> int64 { len }\nfunction f(a: int64) -> int64 { g(a) }", ""},
		{"function f(host: int64) -> int64 { host }", ""},
		{fmt.Sprintf(host, "host"), "parameter host clashes with a built-in name in C# and Python"},
		{fmt.Sprintf(host, "cancellation_token"), "parameter cancellation_token clashes with a built-in name in C#"},
		{"function g(a: int64) -> int64 { a }\nfunction f(g: int64) -> int64 { g(g) }", "parameter g clashes with a function it calls"},

		{"host H { function constructor(a: int64) -> int64 }\nfunction f(a: int64) -> int64 { constructor(a) }", "host method constructor clashes with a built-in name in TypeScript"},
		{"host H { function str(a: int64) -> int64 }\nfunction f(a: int64) -> int64 { str(a) }", "host method str clashes with a built-in name in Python"},
		{"host H { function ask(self: int64) -> int64 }\nfunction f(a: int64) -> int64 { ask(a) }", "H.ask: parameter self clashes"},
		{"host H { function ask(len: int64) -> int64 }\nfunction f(a: int64) -> int64 { ask(a) }", ""},
		{"struct Line { n: int64 }\nhost H { function line(a: int64) -> int64 }\nfunction f(a: Line) -> int64 { line(a.n) }", "host method line clashes with a type name in C++"},
	} {
		check(t, "t.v1", c.source, c.want)
	}
}

func TestKeywordPackageClashes(t *testing.T) {
	const source = "function f(a: int64) -> int64 { a }"
	for pkg, want := range map[string]string{
		"a.default.v1": "package a.default.v1 clashes with a built-in name in C++",
		"del":          "package del clashes with a built-in name in Python",
		"func":         "package func clashes with a built-in name in Go",
		"go.v1":        "",
	} {
		check(t, pkg, source, want)
	}
}

func check(t *testing.T, pkg, source, want string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.poly")
	if err := os.WriteFile(path, []byte("package "+pkg+"\n\n"+source+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := load.Load(path)
	if err != nil {
		t.Error(err)
		return
	}
	_, err = lower.File(loaded)
	if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
		t.Errorf("%s %s: got %v, want %q", pkg, source, err, want)
	}
}

func TestReviewedRejections(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"function f(x: int64) -> int64 { size({b\"a\": x, b\"b\": x}) }", "a map key is a string or an integer, not bytes"},
		{"function f(a: int64) -> map<int32, int64> { {int32(1): a, int32(1): a} }", "a map literal repeats a key"},
		{"const ONE = 1\nfunction f(a: int64) -> map<uint8, int64> { {uint8(ONE): a, uint8(1u): a} }", "a map literal repeats a key"},
		{"function f(a: int64) -> map<int8, int64> { {int8(300): a, int8(1): a} }", "constant expression always fails"},
		{"struct Array { a: int64 }\nfunction f(x: Array) -> int64 { x.a }", "type Array clashes with a built-in name in TypeScript"},
		{"struct S { clone: int64 }\nfunction f(s: S) -> int64 { s.clone }", "S: field clone clashes with a built-in name in C#"},
	} {
		check(t, "t.v1", c.source, c.want)
	}
}

func TestGuardedLookupsCannotFail(t *testing.T) {
	for _, source := range []string{
		"function f(a: list<string>, m: map<string, int64>) -> int64 { reduce(a, k, acc, 0, k in m ? m[k] : acc) }",
		"function f(a: list<string>, m: map<string, string>) -> string { reduce(a, k, acc, \"\", k in m ? acc + m[k] : acc) }",
		"function f(a: list<int64>, m: map<int64, int64>) -> int64 {\n  let n = size(a)\n  n in m ? m[n] : 0\n}",
		"function f(a: list<int64>, m: map<int64, int64>) -> int64 { size(a) in m ? m[size(a)] : 0 }",
		"function f(m: map<int64, int64>) -> list<int64> { lists.range(5).map(n, n in m ? m[n] : 0) }",
	} {
		path := filepath.Join(t.TempDir(), "t.poly")
		if err := os.WriteFile(path, []byte("package t.v1\n\n"+source+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		file, err := lower.File(loaded)
		if err != nil {
			t.Errorf("%s: %v", source, err)
		} else if file.Functions[0].Fails {
			t.Errorf("%s: can fail", source)
		}
	}
}
