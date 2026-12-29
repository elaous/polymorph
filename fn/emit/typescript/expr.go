package typescript

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

const (
	precCond = iota
	precOr
	precAnd
	precEquality
	precRelational
	precAdditive
	precMultiplicative
	precUnary
	precAtom
)

var operators = map[ir.BinaryOp]struct {
	text string
	prec int
}{
	ir.Add: {"+", precAdditive}, ir.Sub: {"-", precAdditive},
	ir.Mul: {"*", precMultiplicative}, ir.Div: {"/", precMultiplicative}, ir.Rem: {"%", precMultiplicative},
	ir.Eq: {"===", precEquality}, ir.Ne: {"!==", precEquality},
	ir.Lt: {"<", precRelational}, ir.Le: {"<=", precRelational},
	ir.Gt: {">", precRelational}, ir.Ge: {">=", precRelational},
	ir.And: {"&&", precAnd}, ir.Or: {"||", precOr},
}

func (b *body) expr(e ir.Expr) string {
	s, _ := b.print(e)
	return s
}

// operand parenthesizes e when it binds looser than prec.
func (b *body) operand(e ir.Expr, prec int) string {
	s, p := b.print(e)
	if p < prec {
		return "(" + s + ")"
	}
	return s
}

// call prints a call, recording the helper if the name is one.
func (b *body) call(name string, args ...string) (string, int) {
	if _, ok := helpers[name]; ok {
		b.helpers[name] = true
	}
	return name + "(" + strings.Join(args, ", ") + ")", precAtom
}

func (b *body) apply(name string, args ...ir.Expr) (string, int) {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = b.expr(a)
	}
	return b.call(name, out...)
}

func quote(s string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\t':
			out.WriteString(`\t`)
		case unicode.IsPrint(r):
			out.WriteRune(r)
		default:
			fmt.Fprintf(&out, `\u{%x}`, r)
		}
	}
	out.WriteByte('"')
	return out.String()
}

func signed(s string) (string, int) {
	if strings.HasPrefix(s, "-") {
		return s, precUnary
	}
	return s, precAtom
}

func (b *body) constant(c *ir.Const) (string, int) {
	if c.Named != nil {
		b.named[c.Named] = true
		return b.consts[c.Named], precAtom
	}
	switch v := c.Value.(type) {
	case int64:
		if big(c.T.Kind) {
			return signed(strconv.FormatInt(v, 10) + "n")
		}
		return signed(strconv.FormatInt(v, 10))
	case uint64:
		if big(c.T.Kind) {
			return strconv.FormatUint(v, 10) + "n", precAtom
		}
		return strconv.FormatUint(v, 10), precAtom
	case float64:
		return float(c.T.Kind, v)
	case bool:
		return strconv.FormatBool(v), precAtom
	case string:
		return quote(v), precAtom
	case []byte:
		return b.bytes(v)
	}
	panic(fmt.Sprintf("typescript: constant %T", c.Value))
}

func float(k ir.Kind, v float64) (string, int) {
	switch {
	case math.IsNaN(v):
		return "NaN", precAtom
	case math.IsInf(v, 0):
		return signed(strings.TrimPrefix(strconv.FormatFloat(v, 'f', -1, 64), "+") + "inity")
	case v == 0 && math.Signbit(v):
		return "-0", precUnary
	}
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if k == ir.Float32 {
		if short := strconv.FormatFloat(v, 'g', -1, 32); short != s {
			return "Math.fround(" + short + ")", precAtom
		}
	}
	return signed(s)
}

func (b *body) bytes(v []byte) (string, int) {
	if len(v) == 0 {
		return "new Uint8Array(0)", precAtom
	}
	printable := utf8.Valid(v) && strings.IndexFunc(string(v), func(r rune) bool { return !unicode.IsPrint(r) }) < 0
	if printable {
		return b.encode(quote(string(v))), precAtom
	}
	parts := make([]string, len(v))
	for i, x := range v {
		parts[i] = fmt.Sprintf("0x%02x", x)
	}
	return "Uint8Array.of(" + strings.Join(parts, ", ") + ")", precAtom
}

func (b *body) encode(text string) string {
	b.helpers["utf8Encoder"] = true
	return "utf8Encoder.encode(" + text + ")"
}

func (b *body) print(e ir.Expr) (string, int) {
	switch e := e.(type) {
	case *ir.Const:
		return b.constant(e)
	case *ir.Ref:
		return b.vars[e.Var], precAtom
	case *ir.Select:
		field := b.operand(e.X, precAtom) + "." + b.fields[e.Field]
		if e.Field.Optional {
			return "(" + field + " ?? " + zero(e.Field.Type.Kind) + ")", precAtom
		}
		return field, precAtom
	case *ir.Has:
		return b.operand(e.X, precAtom) + "." + b.fields[e.Field] + " != null", precEquality
	case *ir.NewRecord:
		var fields []string
		for i, f := range e.Message.Fields {
			if e.Fields[i] == nil {
				continue
			}
			value, name := b.expr(e.Fields[i]), b.fields[f]
			if value != name {
				name += ": " + value
			}
			fields = append(fields, name)
		}
		if len(fields) == 0 {
			return "{}", precAtom
		}
		return "{ " + strings.Join(fields, ", ") + " }", precAtom
	case *ir.ListValue:
		items := make([]string, len(e.Items))
		for i, x := range e.Items {
			items[i] = b.expr(x)
		}
		return "[" + strings.Join(items, ", ") + "]", precAtom
	case *ir.NewSet:
		return b.newSet(e), precAtom
	case *ir.SortedKeys:
		t := e.X.Type()
		kind, key := "Keys", t.Key
		if t.Kind == ir.Set {
			kind, key = "Items", t.Elem
		}
		if key.Kind == ir.String {
			kind = "String" + kind
		}
		return b.apply("sorted"+kind, e.X)
	case *ir.MapValue:
		return b.mapValue(e), precAtom
	case *ir.HasKey:
		// CEL evaluates the key first.
		if canFail(e.Key) && canFail(e.X) {
			if e.X.Type().Kind == ir.Set {
				return b.apply("hasItem", e.Key, e.X)
			}
			return b.apply("hasKey", e.Key, e.X)
		}
		x := b.operand(e.X, precAtom)
		return x + ".has(" + b.expr(e.Key) + ")", precAtom
	case *ir.Lookup:
		if e.Checked {
			return b.apply("valueAt", e.X, e.Key)
		}
		x := b.operand(e.X, precAtom)
		return x + ".get(" + b.expr(e.Key) + ")!", precAtom
	case *ir.Len:
		if k := e.X.Type().Kind; k == ir.Map || k == ir.Set {
			return b.operand(e.X, precAtom) + ".size", precAtom
		}
		return b.operand(e.X, precAtom) + ".length", precAtom
	case *ir.RuneCount:
		return b.apply("countCodePoints", e.X)
	case *ir.At:
		x := b.operand(e.X, precAtom)
		return x + "[" + b.expr(e.Index) + "]!", precAtom
	case *ir.CheckedAt:
		return b.apply("itemAt", e.X, e.Index)
	case *ir.IndexToInt64:
		return b.apply("BigInt", e.X)
	case *ir.Count:
		if e.Checked {
			return b.apply("checkRange", e.X)
		}
		return b.apply("Number", e.X)
	case *ir.Convert:
		return b.convert(e)
	case *ir.Unary:
		return b.unary(e)
	case *ir.Binary:
		return b.binary(e)
	case *ir.Cond:
		cond := b.operand(e.If, precOr)
		release := b.narrow(e.If, true)
		then := b.operand(e.Then, precOr)
		release()
		defer b.narrow(e.If, false)()
		return cond + " ? " + then + " : " + b.expr(e.Else), precCond
	case *ir.Call:
		return b.library(e)
	case *ir.HostCall:
		args := make([]string, len(e.Args))
		for i, a := range e.Args {
			args[i] = b.expr(a)
		}
		return b.host + "." + b.methods[e.Method] + "(" + strings.Join(args, ", ") + ")", precAtom
	case *ir.FuncCall:
		var args []string
		if e.Func.Host != nil {
			args = append(args, b.host)
		}
		for _, a := range e.Args {
			args = append(args, b.expr(a))
		}
		return b.funcs[e.Func] + "(" + strings.Join(args, ", ") + ")", precAtom
	case *ir.Clone:
		switch {
		case e.Type().Kind == ir.Bytes:
			return b.apply("new Uint8Array", e.X)
		case e.Type().Kind == ir.Map:
			return b.apply("new Map", e.X)
		case e.Type().Kind == ir.Set:
			return b.apply("new Set", e.X)
		case b.iterable(e.X):
			return "[..." + b.expr(e.X) + "]", precAtom
		}
		return b.apply("Array.from", e.X)
	}
	panic(fmt.Sprintf("typescript: expression %T", e))
}

func (b *body) mapValue(e *ir.MapValue) string {
	entries := make([]string, len(e.Keys))
	for i, k := range e.Keys {
		key := b.expr(k)
		entries[i] = "[" + key + ", " + b.expr(e.Values[i]) + "]"
	}
	if len(entries) == 0 {
		return "new " + b.newType(e.T) + "()"
	}
	name := "Map"
	// Inference from the first entry can be too narrow.
	if k := e.T.Elem.Kind; k == ir.Record || k == ir.Bytes {
		name = b.newType(e.T)
	}
	return "new " + name + "([" + strings.Join(entries, ", ") + "])"
}

func (b *body) newSet(e *ir.NewSet) string {
	// Inference from [] would give Set<never>.
	if list, ok := e.X.(*ir.ListValue); ok && len(list.Items) == 0 {
		return "new " + b.newType(e.T) + "()"
	}
	items := b.expr(e.X)
	if !b.iterable(e.X) {
		items = "Array.from(" + items + ")"
	}
	return "new Set(" + items + ")"
}

func canFail(e ir.Expr) bool { return ir.CanFail([]ir.Stmt{&ir.Return{Value: e}}) }

func (b *body) convert(e *ir.Convert) (string, int) {
	x := e.X
	if size, ok := x.(*ir.IndexToInt64); ok {
		x = size.X
	}
	from := x.Type().Kind
	switch {
	case e.To == ir.String:
		return b.apply("decodeUtf8", x)
	case e.To == ir.Bytes:
		return b.encode(b.expr(x)), precAtom
	case big(e.To):
		if e.Checked {
			return b.apply("to"+title(e.To), x)
		}
		if !big(from) {
			return b.apply("BigInt", x)
		}
	case e.To.Integer():
		if !e.Checked {
			break
		}
		if big(from) {
			s, _ := b.apply("Number", x)
			return b.call("to"+title(e.To), s)
		}
		return b.apply("to"+title(e.To), x)
	case e.To == ir.Float32:
		switch {
		case big(from):
			return b.apply("roundToFloat32", x)
		case from == ir.Float64 || from == ir.Index || from.Integer() && from.Bits() == 32:
			return b.apply("Math.fround", x)
		}
	}
	if big(from) && !big(e.To) {
		return b.apply("Number", x)
	}
	return b.print(x)
}

func (b *body) unary(e *ir.Unary) (string, int) {
	if e.Op == ir.Not {
		if has, ok := e.X.(*ir.Has); ok {
			return b.operand(has.X, precAtom) + "." + b.fields[has.Field] + " == null", precEquality
		}
		x := b.operand(e.X, precUnary)
		if rest, negated := strings.CutPrefix(x, "!"); negated {
			return rest, precUnary
		}
		return "!" + x, precUnary
	}
	x := b.operand(e.X, precUnary)
	if strings.HasPrefix(x, "-") {
		x = "(" + x + ")"
	}
	k := e.X.Type().Kind
	switch {
	case e.Checked:
		return b.call("check"+title(k), "-"+x)
	case k.Signed() && !big(k):
		return b.call("dropNegativeZero", "-"+x)
	}
	return "-" + x, precUnary
}

func (b *body) infix(e *ir.Binary) (string, int) {
	op := operators[e.Op]
	left, right := op.prec, op.prec+1
	switch e.Op {
	case ir.And, ir.Or:
		// Lazy operands cannot fail; regrouping is safe.
		right = op.prec
	case ir.Eq, ir.Ne, ir.Lt, ir.Le, ir.Gt, ir.Ge:
		left, right = precAdditive, precAdditive
	}
	side := func(x ir.Expr, prec int) string {
		s := b.operand(x, prec)
		// tsc rejects equality with the NaN identifier.
		if s == "NaN" && (e.Op == ir.Eq || e.Op == ir.Ne) {
			return "Number.NaN"
		}
		return s
	}
	x := side(e.X, left)
	switch e.Op {
	case ir.And, ir.Or:
		defer b.narrow(e.X, e.Op == ir.And)()
	case ir.Eq, ir.Ne:
		// tsc rejects comparing literal types that cannot overlap.
		if b.literal(e.X) && b.literal(e.Y) {
			x = b.operand(e.X, precUnary) + " as " + b.typeName(e.X.Type())
		}
	}
	return x + " " + op.text + " " + side(e.Y, right), op.prec
}

// literal reports whether tsc may give e a literal type.
func (b *body) literal(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const:
		return e.T.Kind != ir.Bytes
	case *ir.Cond:
		release := b.narrow(e.If, true)
		then := b.literal(e.Then)
		release()
		defer b.narrow(e.If, false)()
		return then && b.literal(e.Else)
	case *ir.Ref:
		return b.literals[e.Var] || b.narrowed[b.expr(e)] > 0
	case *ir.Select:
		return b.narrowed[b.expr(e)] > 0
	case *ir.Unary:
		return e.Op == ir.Not && b.literal(e.X)
	}
	return false
}

// narrowing lists what tsc narrows when a condition holds or fails.
type narrowing struct{ whenTrue, whenFalse []string }

// aliasLimit is how many constant conditions tsc follows.
const aliasLimit = 5

type analysis struct {
	e       ir.Expr
	aliases int
}

// narrow records what e narrows, until the result is called.
func (b *body) narrow(e ir.Expr, truth bool) func() {
	found := b.facts(e).whenFalse
	if truth {
		found = b.facts(e).whenTrue
	}
	return b.assume(found)
}

func (b *body) assume(names []string) func() {
	for _, name := range names {
		b.narrowed[name]++
	}
	return func() {
		for _, name := range names {
			b.narrowed[name]--
		}
	}
}

// facts visits each condition once, to stay polynomial.
func (b *body) facts(e ir.Expr) narrowing {
	key := analysis{e, b.aliases}
	if found, ok := b.analyzed[key]; ok {
		return found
	}
	found := b.infer(e)
	b.analyzed[key] = found
	return found
}

// under analyzes e where names are narrowed.
func (b *body) under(names []string, e ir.Expr) narrowing {
	defer b.assume(names)()
	return b.facts(e)
}

func (b *body) infer(e ir.Expr) narrowing {
	switch e := e.(type) {
	case *ir.Ref, *ir.Select:
		if e.Type().Kind == ir.Bool {
			name := []string{b.expr(e)}
			found := narrowing{name, name}
			// tsc also narrows through a constant condition.
			if r, ok := e.(*ir.Ref); ok && b.defined[r.Var] != nil && b.aliases < aliasLimit {
				b.aliases++
				def := b.facts(b.defined[r.Var])
				b.aliases--
				found = narrowing{union(name, def.whenTrue), union(name, def.whenFalse)}
			}
			return found
		}
	case *ir.Unary:
		if e.Op == ir.Not {
			x := b.facts(e.X)
			return narrowing{x.whenFalse, x.whenTrue}
		}
	case *ir.Cond:
		test := b.facts(e.If)
		then, other := b.under(test.whenTrue, e.Then), b.under(test.whenFalse, e.Else)
		return narrowing{
			common(union(test.whenTrue, then.whenTrue), union(test.whenFalse, other.whenTrue)),
			common(union(test.whenTrue, then.whenFalse), union(test.whenFalse, other.whenFalse)),
		}
	case *ir.Binary:
		switch e.Op {
		case ir.And:
			x := b.facts(e.X)
			y := b.under(x.whenTrue, e.Y)
			// Either side may be why it fails: keep what both narrow.
			return narrowing{union(x.whenTrue, y.whenTrue), common(x.whenFalse, union(x.whenTrue, y.whenFalse))}
		case ir.Or:
			x := b.facts(e.X)
			y := b.under(x.whenFalse, e.Y)
			return narrowing{common(x.whenTrue, union(x.whenFalse, y.whenTrue)), union(x.whenFalse, y.whenFalse)}
		case ir.Eq, ir.Ne:
			var found []string
			for _, side := range [][2]ir.Expr{{e.X, e.Y}, {e.Y, e.X}} {
				switch side[0].(type) {
				case *ir.Ref, *ir.Select:
					if b.literal(side[1]) {
						found = union(found, []string{b.expr(side[0])})
					}
				}
			}
			if e.Op == ir.Eq {
				return narrowing{whenTrue: found}
			}
			return narrowing{whenFalse: found}
		}
	}
	return narrowing{}
}

func union(x, y []string) []string {
	out := slices.Clip(x)
	for _, name := range y {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

func common(x, y []string) []string {
	return slices.DeleteFunc(slices.Clone(x), func(name string) bool { return !slices.Contains(y, name) })
}

func positive(e ir.Expr) bool {
	c, ok := e.(*ir.Const)
	if !ok {
		return false
	}
	v, ok := c.Value.(int64)
	return ok && v > 0
}

var checkedNames = map[ir.BinaryOp]string{ir.Div: "divide", ir.Rem: "remainder"}

func (b *body) binary(e *ir.Binary) (string, int) {
	k := e.X.Type().Kind
	switch {
	case k == ir.List:
		var parts []string
		for _, p := range emit.Joined(e) {
			parts = append(parts, "..."+b.operand(p, precAtom))
		}
		return "[" + strings.Join(parts, ", ") + "]", precAtom
	case k == ir.Bytes:
		switch e.Op {
		case ir.Add:
			return b.apply("concatBytes", e.X, e.Y)
		case ir.Eq:
			return b.apply("equalBytes", e.X, e.Y)
		case ir.Ne:
			s, _ := b.apply("equalBytes", e.X, e.Y)
			return "!" + s, precUnary
		}
		return b.ordering("compareBytes", e)
	case k == ir.String && e.Op == ir.Add:
		return b.infix(e)
	case k == ir.String && e.Op != ir.Eq && e.Op != ir.Ne:
		return b.ordering("compareStrings", e)
	case e.Op.Comparison() || e.Op == ir.And || e.Op == ir.Or:
		return b.infix(e)
	case k == ir.Float32:
		s, _ := b.infix(e)
		return b.call("Math.fround", s)
	case !k.Integer():
		return b.infix(e)
	case e.Checked:
		if name := checkedNames[e.Op]; name != "" {
			suffix := title(k)
			if k.Unsigned() && !big(k) {
				suffix = "Uint"
			}
			return b.apply(name+suffix, e.X, e.Y)
		}
		s, _ := b.infix(e)
		return b.call("check"+title(k), s)
	case big(k):
		return b.infix(e)
	}
	s, p := b.infix(e)
	switch {
	case e.Op == ir.Div && k.Signed():
		return b.call("truncate", s)
	case e.Op == ir.Div:
		return b.call("Math.trunc", s)
	case k.Signed() && (e.Op == ir.Rem || e.Op == ir.Mul && !positive(e.X) && !positive(e.Y)):
		return b.call("dropNegativeZero", s)
	}
	return s, p
}

func (b *body) ordering(helper string, e *ir.Binary) (string, int) {
	s, _ := b.apply(helper, e.X, e.Y)
	op := operators[e.Op]
	return s + " " + op.text + " 0", op.prec
}

// regex prints a pattern as a literal.
func regex(pattern string) string {
	var out strings.Builder
	for _, r := range pattern {
		switch {
		case r == '/':
			out.WriteString(`\/`)
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\t':
			out.WriteString(`\t`)
		// Linters reject these as numeric escapes.
		case r == '\v':
			out.WriteString(`\v`)
		case r == '\f':
			out.WriteString(`\f`)
		case r == '\r':
			out.WriteString(`\r`)
		case unicode.IsPrint(r):
			out.WriteRune(r)
		default:
			fmt.Fprintf(&out, `\u{%x}`, r)
		}
	}
	return "/^" + out.String() + "$/u"
}

// zero is what an unset optional field reads as.
func zero(k ir.Kind) string {
	switch {
	case k == ir.Bool:
		return "false"
	case k == ir.String:
		return `""`
	case big(k):
		return "0n"
	}
	return "0"
}

var stringMethods = map[string]string{
	ir.StartsWith: "startsWith", ir.EndsWith: "endsWith", ir.Contains: "includes", ir.Split: "split",
}

func (b *body) library(c *ir.Call) (string, int) {
	k := c.T.Kind
	switch c.Func {
	case ir.StartsWith, ir.EndsWith, ir.Contains, ir.Split:
		x := b.operand(c.Args[0], precAtom)
		return x + "." + stringMethods[c.Func] + "(" + b.expr(c.Args[1]) + ")", precAtom
	case ir.Strip:
		return b.apply("stripCodePoints", c.Args...)
	case ir.Replace:
		// replaceAll reads "$" in its replacement as a pattern.
		x := b.operand(c.Args[0], precAtom)
		old, fresh := b.expr(c.Args[1]), b.expr(c.Args[2])
		if strings.Contains(c.Args[2].(*ir.Const).Value.(string), "$") {
			return x + ".split(" + old + ").join(" + fresh + ")", precAtom
		}
		return x + ".replaceAll(" + old + ", " + fresh + ")", precAtom
	case ir.Rstrip:
		return b.apply("stripEndCodePoints", c.Args...)
	case ir.LowerASCII:
		return b.apply("lowerAscii", c.Args...)
	case ir.Matches:
		return regex(emit.PatternOf(c)) + ".test(" + b.expr(c.Args[0]) + ")", precAtom
	case ir.Sqrt:
		s, p := b.apply("Math.sqrt", c.Args...)
		if k == ir.Float32 {
			return b.call("Math.fround", s)
		}
		return s, p
	case ir.Abs:
		name := "Math.abs"
		if big(k) {
			name = "absBigInt"
		}
		s, p := b.apply(name, c.Args...)
		if c.Checked {
			return b.call("check"+title(k), s)
		}
		return s, p
	}
	names := map[string][3]string{
		ir.Least:    {"least", "leastBigInt", "Math.min"},
		ir.Greatest: {"greatest", "greatestBigInt", "Math.max"},
	}[c.Func]
	switch {
	case c.Checked:
		return b.apply(names[0], c.Args...)
	case big(k):
		return b.apply(names[1], c.Args...)
	}
	return b.apply(names[2], c.Args...)
}
