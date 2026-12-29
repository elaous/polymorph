package csharp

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
	precCond = iota + 1
	precOr
	precAnd
	precEquality
	precRelational
	precAdd
	precMul
	precUnary
	precAtom
)

var operators = map[ir.BinaryOp]struct {
	text string
	prec int
}{
	ir.Add: {"+", precAdd}, ir.Sub: {"-", precAdd}, ir.Mul: {"*", precMul}, ir.Div: {"/", precMul},
	ir.Rem: {"%", precMul}, ir.Eq: {"==", precEquality}, ir.Ne: {"!=", precEquality},
	ir.Lt: {"<", precRelational}, ir.Le: {"<=", precRelational}, ir.Gt: {">", precRelational},
	ir.Ge: {">=", precRelational}, ir.And: {"&&", precAnd}, ir.Or: {"||", precOr},
}

// expr prints e where the context converts int literals and sizes.
func (b *body) expr(e ir.Expr) string {
	s, _ := b.print(e)
	return s
}

// operand parenthesizes e when it binds looser than prec.
func (b *body) operand(e ir.Expr, prec int) string {
	s, p := b.print(e)
	return wrap(s, p, prec)
}

func wrap(s string, have, want int) string {
	if have < want {
		return "(" + s + ")"
	}
	return s
}

func (b *body) items(e *ir.ListValue) string {
	items := make([]string, len(e.Items))
	for i, x := range e.Items {
		items[i] = b.value(x, sequenceRep(x.Type()))
	}
	return strings.Join(items, ", ")
}

// argument prints e where C# infers a type parameter.
func (b *body) argument(e ir.Expr) string {
	// Inference ignores constant conversions, such as int to ulong.
	if k := e.Type().Kind; k.Integer() && k != ir.Int32 && k != ir.Int64 {
		return b.typed(e)
	}
	return b.value(e, sequenceRep(e.Type()))
}

// newMap orders string keys by code point.
func (b *body) newMap(e *ir.MapValue) string {
	var order string
	if e.T.Key.Kind == ir.String {
		order = b.use(codePointOrder) + ".Instance"
	}
	made := "new " + b.resultName(e.T) + "(" + order + ")"
	if len(e.Keys) == 0 {
		return made
	}
	entries := make([]string, len(e.Keys))
	for i, k := range e.Keys {
		key := b.expr(k)
		entries[i] = "{ " + key + ", " + b.value(e.Values[i], sequenceRep(e.Values[i].Type())) + " }"
	}
	return made + " { " + strings.Join(entries, ", ") + " }"
}

// newSet orders string items by code point.
func (b *body) newSet(t ir.Type, source ...string) string {
	if t.Elem.Kind == ir.String {
		source = append(source, b.use(codePointOrder)+".Instance")
	}
	return "new " + b.resultName(t) + "(" + strings.Join(source, ", ") + ")"
}

func (b *body) setOf(e *ir.NewSet) string {
	x := emit.Uncloned(e.X)
	list, literal := x.(*ir.ListValue)
	if !literal {
		if b.rep(x) == repSpan {
			return b.newSet(e.T, b.value(x, repArray))
		}
		return b.newSet(e.T, b.expr(x))
	}
	made := b.newSet(e.T)
	if len(list.Items) == 0 {
		return made
	}
	items := make([]string, len(list.Items))
	for i, item := range list.Items {
		items[i] = b.expr(item)
	}
	return made + " { " + strings.Join(items, ", ") + " }"
}

// container prints a map or set whose members are looked up.
func (b *body) container(e ir.Expr, prec int) string {
	t := e.Type()
	switch {
	case t.Kind == ir.Map && t.Key.Kind == ir.String, t.Kind == ir.Set && t.Elem.Kind == ir.String:
		return b.use(requireOrdinal(t.Kind)) + "(" + b.expr(e) + ")"
	}
	return b.operand(e, prec)
}

func (b *body) spread(e *ir.Binary) string {
	var parts []string
	for _, p := range emit.Joined(e) {
		parts = append(parts, ".. "+b.expr(emit.Uncloned(p)))
	}
	return strings.Join(parts, ", ")
}

// narrow integers promote to int in C# arithmetic.
func narrow(k ir.Kind) bool { return k.Integer() && k.Bits() < 32 }

// natural reports whether e already has its own C# type.
func natural(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const:
		return e.Named != nil
	case *ir.IndexToInt64:
		return false
	}
	return true
}

// typed prints e so that C# infers exactly its type.
func (b *body) typed(e ir.Expr) string {
	s, _ := b.printTyped(e)
	return s
}

func (b *body) printTyped(e ir.Expr) (string, int) {
	switch e := e.(type) {
	case *ir.Const:
		return b.constant(e, true)
	case *ir.IndexToInt64:
		return "(long)" + b.operand(e.X, precUnary), precUnary
	case *ir.Cond:
		return b.cond(e, b.printTyped, b.printTyped)
	}
	return b.print(e)
}

func (b *body) cond(e *ir.Cond, then, other func(ir.Expr) (string, int)) (string, int) {
	test := b.operand(e.If, precOr)
	x, xp := then(e.Then)
	y, yp := other(e.Else)
	return test + " ? " + wrap(x, xp, precOr) + " : " + wrap(y, yp, precCond), precCond
}

// rep is how the value of e is held.
func (b *body) rep(e ir.Expr) rep {
	if !isSequence(e.Type()) {
		return repNone
	}
	switch e := e.(type) {
	case *ir.Ref:
		return b.reps[e.Var]
	case *ir.Const:
		if utf8.Valid(e.Value.([]byte)) && b.fn.Host == nil {
			return repSpan
		}
	case *ir.Cond:
		return join(b.rep(e.Then), b.rep(e.Else))
	}
	return repArray
}

// value prints e converted to the representation.
func (b *body) value(e ir.Expr, want rep) string {
	s, _ := b.converted(e, want)
	return s
}

func (b *body) converted(e ir.Expr, want rep) (string, int) {
	have := b.rep(e)
	copies := want == repArray && (have == repSpan || have == repList) || want == repSpan && have == repList
	if !copies {
		return b.print(e)
	}
	if c, ok := e.(*ir.Cond); ok {
		branch := func(x ir.Expr) (string, int) { return b.converted(x, want) }
		return b.cond(c, branch, branch)
	}
	return b.operand(e, precAtom) + ".ToArray()", precAtom
}

func (b *body) length(list ir.Expr) string {
	if k := list.Type().Kind; k == ir.Map || k == ir.Set || b.rep(list) == repList {
		return "Count"
	}
	return "Length"
}

func suffixed(k ir.Kind, digits string) (string, int) {
	switch k {
	case ir.Int64:
		return digits + "L", precAtom
	case ir.Uint32:
		return digits + "u", precAtom
	case ir.Uint64:
		return digits + "ul", precAtom
	case ir.Int8, ir.Int16, ir.Uint8, ir.Uint16:
		return "(" + typeNames[k] + ")" + digits, precUnary
	}
	return digits, precAtom
}

func (b *body) integer(k ir.Kind, digits string, small, typed bool) (string, int) {
	s, p := digits, precAtom
	if typed || !small {
		s, p = suffixed(k, digits)
	}
	if strings.HasPrefix(s, "-") {
		p = precUnary
	}
	return s, p
}

func (b *body) constant(c *ir.Const, typed bool) (string, int) {
	if c.Named != nil {
		b.named[c.Named] = true
		return b.consts[c.Named], precAtom
	}
	switch v := c.Value.(type) {
	case int64:
		if c.T.Kind == ir.Int64 && v == math.MinInt64 {
			return "long.MinValue", precAtom
		}
		return b.integer(c.T.Kind, strconv.FormatInt(v, 10), v >= math.MinInt32 && v <= math.MaxInt32, typed)
	case uint64:
		return b.integer(c.T.Kind, strconv.FormatUint(v, 10), v <= math.MaxInt32, typed)
	case float64:
		return float(c.T.Kind, v)
	case bool:
		return strconv.FormatBool(v), precAtom
	case string:
		return quote(v), precAtom
	case []byte:
		if utf8.Valid(v) {
			if b.fn.Host != nil {
				return quote(string(v)) + "u8.ToArray()", precAtom
			}
			return quote(string(v)) + "u8", precAtom
		}
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = fmt.Sprintf("0x%02x", x)
		}
		return "new byte[] { " + strings.Join(parts, ", ") + " }", precAtom
	}
	panic(fmt.Sprintf("csharp: constant %T", c.Value))
}

func float(k ir.Kind, v float64) (string, int) {
	name, suffix := typeNames[k], ""
	if k == ir.Float32 {
		suffix = "f"
	}
	switch {
	case math.IsNaN(v):
		return name + ".NaN", precAtom
	case math.IsInf(v, 1):
		return name + ".PositiveInfinity", precAtom
	case math.IsInf(v, -1):
		return name + ".NegativeInfinity", precAtom
	}
	s := strconv.FormatFloat(v, 'g', -1, k.Bits())
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	if strings.HasPrefix(s, "-") {
		return s + suffix, precUnary
	}
	return s + suffix, precAtom
}

// Quote returns s as a C# string literal.
func Quote(s string) string { return quote(s) }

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
		case r == '\r':
			out.WriteString(`\r`)
		case r == '\t':
			out.WriteString(`\t`)
		case unicode.IsPrint(r):
			out.WriteRune(r)
		case r <= 0xffff:
			fmt.Fprintf(&out, `\u%04x`, r)
		default:
			fmt.Fprintf(&out, `\U%08x`, r)
		}
	}
	out.WriteByte('"')
	return out.String()
}

func (b *body) print(e ir.Expr) (string, int) {
	switch e := e.(type) {
	case *ir.Const:
		return b.constant(e, false)
	case *ir.Ref:
		if b.memory[e.Var] {
			return b.vars[e.Var] + ".Span", precAtom
		}
		if e.Var.Type.Kind == ir.Bytes && b.builders[e.Var] != "" {
			return b.builders[e.Var] + ".WrittenSpan", precAtom
		}
		if b.builders[e.Var] != "" {
			panic("csharp: stale accumulator " + b.vars[e.Var])
		}
		return b.vars[e.Var], precAtom
	case *ir.Select:
		field := b.operand(e.X, precAtom) + "." + b.fields[e.Field]
		if !e.Field.Optional {
			return field, precAtom
		}
		zero := "0"
		switch e.Type().Kind {
		case ir.String:
			zero = `""`
		case ir.Bool:
			zero = "false"
		}
		return "(" + field + " ?? " + zero + ")", precAtom
	case *ir.NewRecord:
		fields := make([]string, len(e.Fields))
		for i, f := range e.Message.Fields {
			value := "null"
			if x := e.Fields[i]; x != nil {
				value = b.value(x, repArray)
			}
			fields[i] = b.fields[f] + ": " + value
			if e.Message.Results {
				fields[i] = value
			}
		}
		if e.Message.Results {
			return "(" + strings.Join(fields, ", ") + ")", precAtom
		}
		return "new " + b.types[e.Message] + "(" + strings.Join(fields, ", ") + ")", precAtom
	case *ir.ListValue:
		return "new " + b.typeName(e.T, repArray) + " { " + b.items(e) + " }", precAtom
	case *ir.MapValue:
		return b.newMap(e), precAtom
	case *ir.Has:
		return b.operand(e.X, precAtom) + "." + b.fields[e.Field] + " is not null", precRelational
	case *ir.Len:
		if s, prec, ok := b.answered(e); ok {
			return s, prec
		}
		if sum, ok := b.size(e.X); ok {
			return sum, precAdd
		}
		return b.operand(e.X, precAtom) + "." + b.length(e.X), precAtom
	case *ir.NewSet:
		return b.setOf(e), precAtom
	case *ir.SortedKeys:
		if t := e.X.Type(); t.Kind == ir.Set {
			return b.use(sortedItems(t.Elem.Kind)) + "(" + b.expr(e.X) + ")", precAtom
		}
		return b.use(sortedKeys(e.X.Type().Key.Kind)) + "(" + b.expr(e.X) + ")", precAtom
	case *ir.HasKey:
		method, ordered := ".ContainsKey(", containsKey
		if e.X.Type().Kind == ir.Set {
			method, ordered = ".Contains(", containsItem
		}
		if ir.CanFail([]ir.Stmt{&ir.Return{Value: e.Key}}) && ir.CanFail([]ir.Stmt{&ir.Return{Value: e.X}}) {
			key := b.typed(e.Key)
			return b.use(ordered) + "(" + key + ", " + b.container(e.X, precCond) + ")", precAtom
		}
		x := b.container(e.X, precAtom)
		return x + method + b.expr(e.Key) + ")", precAtom
	case *ir.Lookup:
		if !e.Checked {
			x := b.container(e.X, precAtom)
			return x + "[" + b.expr(e.Key) + "]", precAtom
		}
		x := b.container(e.X, precCond)
		return b.use(valueAt) + "(" + x + ", " + b.typed(e.Key) + ")", precAtom
	case *ir.RuneCount:
		if s, prec, ok := b.answered(e); ok {
			return s, prec
		}
		if sum, ok := b.size(e.X); ok {
			if _, grown := e.X.(*ir.Binary); grown {
				return sum, precAdd
			}
			return sum, precAtom
		}
		return b.use(codePointCount) + "(" + b.expr(e.X) + ")", precAtom
	case *ir.At:
		x := b.operand(e.X, precAtom)
		return x + "[" + b.expr(e.Index) + "]", precAtom
	case *ir.CheckedAt:
		h := listElement
		if b.rep(e.X) == repSpan {
			h = spanElement
		}
		x := b.expr(e.X)
		return b.use(h) + "(" + x + ", " + b.expr(e.Index) + ")", precAtom
	case *ir.IndexToInt64:
		return b.print(e.X)
	case *ir.Count:
		if e.Checked {
			return b.use(rangeSize) + "(" + b.expr(e.X) + ")", precAtom
		}
		return "(int)" + b.operand(e.X, precUnary), precUnary
	case *ir.Convert:
		return b.convert(e)
	case *ir.Unary:
		return b.unary(e)
	case *ir.Binary:
		if e.Type().Kind == ir.List {
			return "(" + b.typeName(e.Type(), repArray) + ")[" + b.spread(e) + "]", precUnary
		}
		return b.binary(e)
	case *ir.Cond:
		// Two literals need their type spelled out.
		_, x := e.Then.(*ir.Const)
		_, y := e.Else.(*ir.Const)
		if x && y || !natural(e.Then) && !natural(e.Else) || narrow(e.Type().Kind) {
			return b.cond(e, b.printTyped, b.printTyped)
		}
		return b.cond(e, b.print, b.print)
	case *ir.Call:
		if slices.Contains(library, e.Func) {
			return b.stringCall(e)
		}
		return b.call(e)
	case *ir.FuncCall:
		if e.Func.Host != nil {
			return b.awaited(b.methods[e.Func], []string{b.host}, e.Args)
		}
		args := make([]string, len(e.Args))
		for i, a := range e.Args {
			if e.Func.Stream && isSequence(a.Type()) {
				// A stream keeps memory, not a span.
				if r, ok := a.(*ir.Ref); ok && b.memory[r.Var] {
					args[i] = b.vars[r.Var]
					continue
				}
				args[i] = b.value(a, repArray)
				continue
			}
			args[i] = b.value(a, parameterRep(a.Type()))
		}
		return b.methods[e.Func] + "(" + strings.Join(args, ", ") + ")", precAtom
	case *ir.HostCall:
		return b.awaited(b.host+"."+b.hostMethods[e.Method], nil, e.Args)
	case *ir.Clone:
		if t := e.Type(); t.Kind == ir.Map {
			return b.use(sortedCopy(t.Key.Kind)) + "(" + b.expr(e.X) + ")", precAtom
		} else if t.Kind == ir.Set {
			return b.newSet(t, b.expr(e.X)), precAtom
		}
		x := b.operand(e.X, precAtom)
		if b.rep(e.X) == repArray {
			x += ".AsSpan()"
			b.usings["System"] = true
		}
		return x + ".ToArray()", precAtom
	}
	panic(fmt.Sprintf("csharp: expression %T", e))
}

func (b *body) convert(e *ir.Convert) (string, int) {
	from, to := e.X.Type().Kind, e.To
	x := e.X
	if size, ok := x.(*ir.IndexToInt64); ok {
		x = size.X
	}
	switch {
	case to == ir.String:
		if e.Checked {
			return b.use(decodeUTF8) + "(" + b.expr(x) + ")", precAtom
		}
		b.usings["System.Text"] = true
		return b.framework("Encoding") + ".UTF8.GetString(" + b.expr(x) + ")", precAtom
	case to == ir.Bytes:
		b.usings["System.Text"] = true
		return b.framework("Encoding") + ".UTF8.GetBytes(" + b.expr(x) + ")", precAtom
	case e.Checked:
		return b.use(narrowing(from, to)) + "(" + b.expr(x) + ")", precAtom
	case from == ir.Uint64 && to.Float():
		return b.use(unsignedToFloat(to)) + "(" + b.expr(x) + ")", precAtom
	}
	return "(" + typeNames[to] + ")" + b.operand(x, precUnary), precUnary
}

func (b *body) unary(e *ir.Unary) (string, int) {
	if e.Checked {
		return b.use(negate) + "(" + b.typed(e.X) + ")", precAtom
	}
	if h, ok := e.X.(*ir.Has); ok && e.Op == ir.Not {
		return b.operand(h.X, precAtom) + "." + b.fields[h.Field] + " is null", precRelational
	}
	x := b.operand(e.X, precUnary)
	if e.Op == ir.Not {
		if rest, negated := strings.CutPrefix(x, "!"); negated {
			return rest, precUnary
		}
		return "!" + x, precUnary
	}
	if strings.HasPrefix(x, "-") {
		x = "(" + x + ")"
	}
	if k := e.X.Type().Kind; narrow(k) {
		return "(" + typeNames[k] + ")(-" + x + ")", precUnary
	}
	return "-" + x, precUnary
}

var checkedOps = map[ir.BinaryOp]helper{ir.Add: add, ir.Sub: subtract, ir.Mul: multiply, ir.Div: divide, ir.Rem: remainder}

// pair prints two operands of one generic type parameter.
func (b *body) pair(x, y ir.Expr) string {
	k := x.Type().Kind
	// An int literal converts to long, but not the reverse.
	infers := func(other ir.Expr) bool { return (k == ir.Int64 || k == ir.Int32) && natural(other) }
	print := func(e, other ir.Expr) string {
		if infers(other) {
			return b.expr(e)
		}
		return b.typed(e)
	}
	s := print(x, y)
	return s + ", " + print(y, x)
}

func (b *body) binary(e *ir.Binary) (string, int) {
	if s, prec, ok := b.answered(e); ok {
		return s, prec
	}
	if v, whenTrue, ok := emptiness(e); ok && v.Type.Kind == ir.String && b.builders[v] != "" {
		if whenTrue {
			return b.builders[v] + ".Length == 0", precEquality
		}
		return b.builders[v] + ".Length != 0", precEquality
	}
	if e.Op == ir.Eq || e.Op == ir.Ne {
		x, other := e.X, e.Y
		if _, ok := b.built(x); !ok {
			x, other = other, x
		}
		if text, ok := b.built(x); ok {
			call := text + ".Equals(" + b.expr(other) + ")"
			if e.Op == ir.Ne {
				return "!" + call, precUnary
			}
			return call, precAtom
		}
	}
	k := e.X.Type().Kind
	op := operators[e.Op]
	switch {
	case e.Checked:
		return b.use(checkedOps[e.Op]) + "(" + b.pair(e.X, e.Y) + ")", precAtom
	case k == ir.Bytes:
		return b.bytes(e)
	case k == ir.String && e.Op.Comparison() && e.Op > ir.Ne:
		x := b.expr(e.X)
		return b.use(compareCodePoints) + "(" + x + ", " + b.expr(e.Y) + ") " + op.text + " 0", op.prec
	}
	left, right := op.prec, op.prec+1
	switch {
	case e.Op.Comparison():
		// Chained comparisons read badly without parentheses.
		left, right = precAdd, precAdd
	case e.Op == ir.And || e.Op == ir.Or:
		// Lazy operands cannot fail; regrouping is safe.
		right = op.prec
	}
	var x, y string
	if !e.Op.Comparison() && k == ir.Int64 && !natural(e.X) && !natural(e.Y) {
		s, p := b.printTyped(e.X)
		x, y = wrap(s, p, left), b.operand(e.Y, right)
	} else {
		x = b.operand(e.X, left)
		y = b.operand(e.Y, right)
	}
	if e.Op.Comparison() && x == y && (k.Numeric() || k == ir.Index || k == ir.Bool || k == ir.String && e.Op <= ir.Ne) {
		return selfComparison(e.Op, k, b.operand(e.X, precAtom), b.expr(e.X))
	}
	s := x + " " + op.text + " " + y
	switch {
	case e.Op.Comparison() || e.Op == ir.And || e.Op == ir.Or:
		return s, op.prec
	case k == ir.Float32 || narrow(k):
		return "(" + typeNames[k] + ")(" + s + ")", precUnary
	}
	return s, op.prec
}

// selfComparison avoids the compiler warning for x == x.
func selfComparison(op ir.BinaryOp, k ir.Kind, x, arg string) (string, int) {
	switch {
	case op == ir.Lt || op == ir.Gt:
		return x + ".CompareTo(" + arg + ") " + operators[op].text + " 0", precRelational
	case k.Float() && op == ir.Ne:
		return typeNames[k] + ".IsNaN(" + arg + ")", precAtom
	case k.Float():
		return "!" + typeNames[k] + ".IsNaN(" + arg + ")", precUnary
	case op == ir.Ne:
		return "!" + x + ".Equals(" + arg + ")", precUnary
	}
	return x + ".Equals(" + arg + ")", precAtom
}

func (b *body) bytes(e *ir.Binary) (string, int) {
	if e.Op == ir.Add {
		x := b.expr(e.X)
		return b.use(concat) + "(" + x + ", " + b.expr(e.Y) + ")", precAtom
	}
	b.usings["System"] = true
	x := b.operand(e.X, precAtom)
	if b.rep(e.X) == repArray {
		x += ".AsSpan()"
	}
	y := b.expr(e.Y)
	switch e.Op {
	case ir.Eq:
		return x + ".SequenceEqual(" + y + ")", precAtom
	case ir.Ne:
		return "!" + x + ".SequenceEqual(" + y + ")", precUnary
	}
	op := operators[e.Op]
	return x + ".SequenceCompareTo(" + y + ") " + op.text + " 0", op.prec
}

func (b *body) call(c *ir.Call) (string, int) {
	k := c.T.Kind
	math := func(method string) string {
		class := "Math"
		if k == ir.Float32 && method == "Sqrt" {
			class = "MathF"
		}
		return b.framework(class) + "." + method
	}
	switch c.Func {
	case ir.Sqrt:
		return math("Sqrt") + "(" + b.expr(c.Args[0]) + ")", precAtom
	case ir.Abs:
		if c.Checked {
			return b.use(abs) + "(" + b.typed(c.Args[0]) + ")", precAtom
		}
		return math("Abs") + "(" + b.typed(c.Args[0]) + ")", precAtom
	case ir.Least:
		if c.Checked {
			return b.use(least) + "(" + b.pair(c.Args[0], c.Args[1]) + ")", precAtom
		}
		return math("Min") + "(" + b.pair(c.Args[0], c.Args[1]) + ")", precAtom
	case ir.Greatest:
		if c.Checked {
			return b.use(greatest) + "(" + b.pair(c.Args[0], c.Args[1]) + ")", precAtom
		}
		return math("Max") + "(" + b.pair(c.Args[0], c.Args[1]) + ")", precAtom
	}
	panic("csharp: function " + c.Func)
}

var exceptions = map[ir.FailKind]string{
	ir.RequireFailed: "ArgumentException", ir.Overflow: "OverflowException",
	ir.DivisionByZero: "DivideByZeroException", ir.ModulusByZero: "DivideByZeroException",
	ir.IndexOutOfRange: "IndexOutOfRangeException", ir.RangeOutOfBounds: "ArgumentOutOfRangeException",
	ir.ConversionOutOfRange: "OverflowException", ir.NaNComparison: "ArithmeticException",
	ir.EmptyList: "InvalidOperationException", ir.InvalidUTF8: "DecoderFallbackException",
	ir.KeyNotFound: "KeyNotFoundException", ir.DuplicateKey: "ArgumentException",
}

func (b *body) exception(k ir.FailKind, message string) string {
	if k == ir.InvalidUTF8 {
		b.usings["System.Text"] = true
	}
	// A null parameter name keeps the message exact.
	args := quote(message)
	if k == ir.RangeOutOfBounds {
		args = "null, " + args
	}
	return "new " + b.framework(exceptions[k]) + "(" + args + ")"
}

func (b *body) awaited(method string, args []string, values []ir.Expr) (string, int) {
	for _, a := range values {
		args = append(args, b.value(a, sequenceRep(a.Type())))
	}
	args = append(args, b.token)
	return "await " + method + "(" + strings.Join(args, ", ") + ").ConfigureAwait(false)", precUnary
}
