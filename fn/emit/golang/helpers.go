package golang

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

type helper struct {
	errors  []ir.FailKind
	imports []string
	needs   []string
	source  string
}

var helpers = map[string]helper{
	"signed":   {source: "type signed interface{ ~int8 | ~int16 | ~int32 | ~int64 }"},
	"unsigned": {source: "type unsigned interface{ ~uint8 | ~uint16 | ~uint32 | ~uint64 }"},
	"integer":  {needs: []string{"signed", "unsigned"}, source: "type integer interface{ signed | unsigned }"},
	"addInt": {errors: []ir.FailKind{ir.Overflow}, needs: []string{"signed"}, source: `func addInt[T signed](a, b T) (T, error) {
	c := a + b
	if (c > a) != (b > 0) {
		return 0, errOverflow
	}
	return c, nil
}`},
	"subInt": {errors: []ir.FailKind{ir.Overflow}, needs: []string{"signed"}, source: `func subInt[T signed](a, b T) (T, error) {
	c := a - b
	if (c < a) != (b > 0) {
		return 0, errOverflow
	}
	return c, nil
}`},
	"mulInt": {errors: []ir.FailKind{ir.Overflow}, needs: []string{"signed"}, source: `func mulInt[T signed](a, b T) (T, error) {
	c := a * b
	if a != 0 && (c/a != b || a == -1 && b < 0 && b == c) {
		return 0, errOverflow
	}
	return c, nil
}`},
	"divInt": {errors: []ir.FailKind{ir.DivisionByZero, ir.Overflow}, needs: []string{"signed"}, source: `func divInt[T signed](a, b T) (T, error) {
	if b == 0 {
		return 0, errDivisionByZero
	}
	if b == -1 && a < 0 && a == -a {
		return 0, errOverflow
	}
	return a / b, nil
}`},
	"remInt": {errors: []ir.FailKind{ir.ModulusByZero, ir.Overflow}, needs: []string{"signed"}, source: `func remInt[T signed](a, b T) (T, error) {
	if b == 0 {
		return 0, errModulusByZero
	}
	if b == -1 && a < 0 && a == -a {
		return 0, errOverflow
	}
	return a % b, nil
}`},
	"negInt": {errors: []ir.FailKind{ir.Overflow}, needs: []string{"signed"}, source: `func negInt[T signed](a T) (T, error) {
	if a < 0 && a == -a {
		return 0, errOverflow
	}
	return -a, nil
}`},
	"absInt": {errors: []ir.FailKind{ir.Overflow}, needs: []string{"signed", "negInt"}, source: `func absInt[T signed](a T) (T, error) {
	if a < 0 {
		return negInt(a)
	}
	return a, nil
}`},
	"addUint": {errors: []ir.FailKind{ir.Overflow}, needs: []string{"unsigned"}, source: `func addUint[T unsigned](a, b T) (T, error) {
	c := a + b
	if c < a {
		return 0, errOverflow
	}
	return c, nil
}`},
	"subUint": {errors: []ir.FailKind{ir.Overflow}, needs: []string{"unsigned"}, source: `func subUint[T unsigned](a, b T) (T, error) {
	if b > a {
		return 0, errOverflow
	}
	return a - b, nil
}`},
	"mulUint": {errors: []ir.FailKind{ir.Overflow}, needs: []string{"unsigned"}, source: `func mulUint[T unsigned](a, b T) (T, error) {
	c := a * b
	if a != 0 && c/a != b {
		return 0, errOverflow
	}
	return c, nil
}`},
	"divUint": {errors: []ir.FailKind{ir.DivisionByZero}, needs: []string{"unsigned"}, source: `func divUint[T unsigned](a, b T) (T, error) {
	if b == 0 {
		return 0, errDivisionByZero
	}
	return a / b, nil
}`},
	"remUint": {errors: []ir.FailKind{ir.ModulusByZero}, needs: []string{"unsigned"}, source: `func remUint[T unsigned](a, b T) (T, error) {
	if b == 0 {
		return 0, errModulusByZero
	}
	return a % b, nil
}`},
	"convert": {errors: []ir.FailKind{ir.ConversionOutOfRange}, needs: []string{"integer"}, source: `func convert[To, From integer](v From) (To, error) {
	r := To(v)
	if From(r) != v || (r < 0) != (v < 0) {
		return 0, errConversion
	}
	return r, nil
}`},
	"decode": {errors: []ir.FailKind{ir.InvalidUTF8}, imports: []string{"unicode/utf8"}, source: `func decode(b []byte) (string, error) {
	if !utf8.Valid(b) {
		return "", errUTF8
	}
	return string(b), nil
}`},
	"orZero": {source: `func orZero[T any](p *T) T {
	var zero T
	if p != nil {
		return *p
	}
	return zero
}`},
	"ref": {source: `func ref[T any](v T) *T { return &v }`},
	"lowerASCII": {imports: []string{"strings"}, source: `// lowerASCII lowers A to Z alone.
func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}`},
	"concat": {source: `func concat(a, b []byte) []byte {
	return append(append(make([]byte, 0, len(a)+len(b)), a...), b...)
}`},
	"join": {source: `func join[T any](parts ...[]T) []T {
	n := 0
	for _, p := range parts {
		n += len(p)
	}
	out := make([]T, 0, n)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}`},
	"at": {errors: []ir.FailKind{ir.IndexOutOfRange}, source: `func at[T any](s []T, i int64) (T, error) {
	if i < 0 || i >= int64(len(s)) {
		var zero T
		return zero, errIndex
	}
	return s[i], nil
}`},
	"lookup": {errors: []ir.FailKind{ir.KeyNotFound}, source: `func lookup[K comparable, V any](m map[K]V, key K) (V, error) {
	v, ok := m[key]
	if !ok {
		return v, errKey
	}
	return v, nil
}`},
	"hasKey": {source: `func hasKey[K comparable, V any](m map[K]V, key K) bool {
	_, ok := m[key]
	return ok
}`},
	"toSet": {source: `func toSet[T comparable](items []T) map[T]struct{} {
	set := make(map[T]struct{}, len(items))
	for _, item := range items {
		set[item] = struct{}{}
	}
	return set
}`},
	"sortedKeys": {imports: []string{"cmp", "slices"}, source: `func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}`},
	"rangeLen": {errors: []ir.FailKind{ir.RangeOutOfBounds}, imports: []string{"math"}, source: `func rangeLen(n int64) (int, error) {
	if n < 0 || n > math.MaxInt32 {
		return 0, errRange
	}
	return int(n), nil
}`},
	"least": {errors: []ir.FailKind{ir.NaNComparison}, source: `func least[T float32 | float64](a, b T) (T, error) {
	if a != a || b != b {
		return 0, errNaN
	}
	if b < a {
		return b, nil
	}
	return a, nil
}`},
	"greatest": {errors: []ir.FailKind{ir.NaNComparison}, source: `func greatest[T float32 | float64](a, b T) (T, error) {
	if a != a || b != b {
		return 0, errNaN
	}
	if b > a {
		return b, nil
	}
	return a, nil
}`},
}

// truncation is the helper that converts a float to the integer kind.
func truncation(to ir.Kind) (string, helper) {
	kind := to.String()
	name := "to" + strings.ToUpper(kind[:1]) + kind[1:]
	low, high := "0", "1<<"+strconv.Itoa(to.Bits())
	if to.Signed() {
		high = "1<<" + strconv.Itoa(to.Bits()-1)
		low = "-" + high
	}
	return name, helper{errors: []ir.FailKind{ir.ConversionOutOfRange}, imports: []string{"math"}, source: fmt.Sprintf(`func %s(v float64) (%s, error) {
	if t := math.Trunc(v); t >= %s && t < %s {
		return %s(t), nil
	}
	return 0, errConversion
}`, name, kind, low, high, kind)}
}

func (g *generator) helper(name string) string {
	g.helpers[name] = true
	return name
}

var checkedOps = map[ir.BinaryOp]string{ir.Add: "add", ir.Sub: "sub", ir.Mul: "mul", ir.Div: "div", ir.Rem: "rem"}

// call prints an operation that can fail as a call returning (value, error).
func (b *body) call(e ir.Expr) string {
	switch e := e.(type) {
	case *ir.Lookup:
		x := b.expr(e.X)
		return b.helper("lookup") + "(" + x + ", " + b.expr(e.Key) + ")"
	case *ir.CheckedAt:
		x := b.expr(e.X)
		return b.helper("at") + "(" + x + ", " + b.expr(e.Index) + ")"
	case *ir.Count:
		return b.helper("rangeLen") + "(" + b.expr(e.X) + ")"
	case *ir.Unary:
		return b.helper("negInt") + "(" + b.inferred(e.X) + ")"
	case *ir.Binary:
		suffix := "Int"
		if e.X.Type().Kind.Unsigned() {
			suffix = "Uint"
		}
		x := b.inferred(e.X, e.Y)
		return b.helper(checkedOps[e.Op]+suffix) + "(" + x + ", " + b.expr(e.Y) + ")"
	case *ir.Call:
		return failingCall(b, e)
	case *ir.HostCall:
		args := []string{"ctx"}
		for _, a := range e.Args {
			args = append(args, b.expr(a))
		}
		return "host." + b.methods[e.Method] + "(" + strings.Join(args, ", ") + ")"
	case *ir.FuncCall:
		return b.funcCall(e)
	case *ir.Convert:
		x := b.expr(e.X)
		from := e.X.Type().Kind
		switch {
		case e.To == ir.String:
			return b.helper("decode") + "(" + x + ")"
		case from.Float():
			name, _ := truncation(e.To)
			if from == ir.Float32 {
				x = "float64(" + x + ")"
			}
			return b.helper(name) + "(" + x + ")"
		}
		if untyped(e.X) {
			x = b.typed(e.X)
		}
		return b.helper("convert") + "[" + e.To.String() + "](" + x + ")"
	}
	panic(fmt.Sprintf("golang: failing expression %T", e))
}

func (b *body) funcCall(e *ir.FuncCall) string {
	var args []string
	if e.Func.Host != nil {
		args = []string{"ctx", "host"}
	}
	for _, a := range e.Args {
		args = append(args, b.expr(a))
	}
	return b.funcs[e.Func] + "(" + strings.Join(args, ", ") + ")"
}

// helperSource collects the helpers in use and records what they need.
func (g *generator) helperSource() string {
	all := map[string]helper{}
	var add func(name string)
	add = func(name string) {
		h, ok := helpers[name]
		if !ok {
			for k := ir.Int8; k <= ir.Uint64; k++ {
				if n, t := truncation(k); n == name {
					h = t
				}
			}
		}
		all[name] = h
		for _, n := range h.needs {
			add(n)
		}
	}
	for name := range g.helpers {
		add(name)
	}
	var names []string
	for name, h := range all {
		names = append(names, name)
		for _, k := range h.errors {
			g.errors[k] = true
		}
		for _, p := range h.imports {
			g.imports[p] = true
		}
	}
	// Constraint types go ahead of the functions.
	slices.SortFunc(names, func(a, b string) int {
		if t := strings.HasPrefix(all[a].source, "type "); t != strings.HasPrefix(all[b].source, "type ") {
			if t {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	var out strings.Builder
	for _, name := range names {
		out.WriteString("\n" + all[name].source + "\n")
	}
	return out.String()
}

var errorNames = map[ir.FailKind]string{
	ir.Overflow: "errOverflow", ir.DivisionByZero: "errDivisionByZero", ir.ModulusByZero: "errModulusByZero",
	ir.IndexOutOfRange: "errIndex", ir.KeyNotFound: "errKey", ir.DuplicateKey: "errDuplicate", ir.RangeOutOfBounds: "errRange", ir.ConversionOutOfRange: "errConversion",
	ir.NaNComparison: "errNaN", ir.InvalidUTF8: "errUTF8",
}

func (g *generator) errorSource() string {
	var lines []string
	for k := range g.errors {
		lines = append(lines, fmt.Sprintf("%s = errors.New(%q)", errorNames[k], k.Message()))
	}
	if len(lines) == 0 {
		return ""
	}
	g.imports["errors"] = true
	slices.Sort(lines)
	return "\nvar (\n" + strings.Join(lines, "\n") + "\n)\n"
}
