package python

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

const (
	precCond = iota + 1
	precOr
	precAnd
	precNot
	precCompare
	precAdd
	precMul
	precUnary
	precAtom
)

var operators = map[ir.BinaryOp]struct {
	text string
	prec int
}{
	ir.Add: {"+", precAdd}, ir.Sub: {"-", precAdd}, ir.Mul: {"*", precMul}, ir.Div: {"/", precMul}, ir.Rem: {"%", precMul},
	ir.Eq: {"==", precCompare}, ir.Ne: {"!=", precCompare}, ir.Lt: {"<", precCompare}, ir.Le: {"<=", precCompare},
	ir.Gt: {">", precCompare}, ir.Ge: {">=", precCompare}, ir.And: {"and", precAnd}, ir.Or: {"or", precOr},
}

// negation is exact: float orderings are wrapped, never flipped.
func negation(e ir.Expr) ir.Expr {
	switch e := e.(type) {
	case *ir.Const:
		return &ir.Const{T: e.T, Value: !e.Value.(bool)}
	case *ir.Unary:
		if e.Op == ir.Not {
			return e.X
		}
	case *ir.Binary:
		flip := map[ir.BinaryOp]ir.BinaryOp{ir.Eq: ir.Ne, ir.Ne: ir.Eq, ir.Lt: ir.Ge, ir.Ge: ir.Lt, ir.Gt: ir.Le, ir.Le: ir.Gt}
		if op, ok := flip[e.Op]; ok && (e.Op <= ir.Ne || !e.X.Type().Kind.Float()) {
			return &ir.Binary{Op: op, X: e.X, Y: e.Y}
		}
	}
	return &ir.Unary{Op: ir.Not, X: e}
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

func (b *body) call(name string, args ...ir.Expr) (string, int) {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = b.expr(a)
	}
	// ruff rejects a call whose only argument is parenthesized.
	if len(args) == 1 {
		if _, ok := args[0].(*ir.Select); ok && strings.HasPrefix(out[0], "(") {
			out[0] = out[0][1 : len(out[0])-1]
		}
	}
	return name + "(" + strings.Join(out, ", ") + ")", precAtom
}

func wrap(name, inner string) string { return name + "(" + inner + ")" }

func (b *body) print(e ir.Expr) (string, int) {
	switch e := e.(type) {
	case *ir.Const:
		return b.constant(e)
	case *ir.Ref:
		return b.vars[e.Var], precAtom
	case *ir.Select:
		field := b.operand(e.X, precAtom) + "." + b.fields[e.Field]
		if !e.Field.Optional {
			return b.converted(field, e.Field.Type), precAtom
		}
		// "or" would turn -0.0 into 0.0.
		value := field + " or " + zero(e.Field.Type.Kind)
		if e.Field.Type.Kind.Float() {
			value = field + " if " + field + " is not None else 0.0"
		}
		if b.converter(e.Field.Type) != "" {
			return b.converted(value, e.Field.Type), precAtom
		}
		return "(" + value + ")", precAtom
	case *ir.Has:
		return b.operand(e.X, precAtom) + "." + b.fields[e.Field] + " is not None", precCompare
	case *ir.NewRecord:
		var fields []string
		for i, f := range e.Message.Fields {
			value := "None"
			if e.Fields[i] != nil {
				value = b.expr(e.Fields[i])
			}
			fields = append(fields, b.fields[f]+"="+value)
		}
		return b.types[e.Message] + "(" + strings.Join(fields, ", ") + ")", precAtom
	case *ir.ListValue:
		return "[" + strings.Join(b.elements(e), ", ") + "]", precAtom
	case *ir.MapValue:
		return "{" + strings.Join(b.entries(e), ", ") + "}", precAtom
	case *ir.NewSet:
		return b.newSet(e), precAtom
	case *ir.SortedKeys:
		if e.X.Type().Kind == ir.Set {
			return "sorted(" + b.narrowed(e.X) + ")", precAtom
		}
		return b.call("sorted", e.X)
	case *ir.Len:
		return b.call("len", e.X)
	case *ir.RuneCount:
		return b.call("len", e.X)
	case *ir.At:
		if r, ok := e.Index.(*ir.Ref); ok {
			list, _ := listPath(e.X)
			if item, ok := b.items[element{r.Var, list}]; ok {
				return item, precAtom
			}
		}
		x := b.operand(e.X, precAtom)
		return b.element(x+"["+b.expr(e.Index)+"]", e.X), precAtom
	case *ir.CheckedAt:
		s, _ := b.call(b.helper("_at"), e.X, e.Index)
		return b.element(s, e.X), precAtom
	case *ir.HasKey:
		return b.has(e, "in"), precCompare
	case *ir.Lookup:
		var value string
		if e.Checked {
			value, _ = b.call(b.helper("_lookup"), e.X, e.Key)
		} else {
			x := b.operand(e.X, precAtom)
			value = x + "[" + b.expr(e.Key) + "]"
		}
		return b.converted(value, e.Type()), precAtom
	case *ir.IndexToInt64:
		return b.print(e.X)
	case *ir.Count:
		if e.Checked {
			return b.call(b.helper("_range_size"), e.X)
		}
		return b.print(e.X)
	case *ir.Convert:
		return b.convert(e)
	case *ir.Unary:
		if e.Op == ir.Not {
			switch inner := e.X.(type) {
			case *ir.HasKey:
				return b.has(inner, "not in"), precCompare
			case *ir.Has:
				return b.operand(inner.X, precAtom) + "." + b.fields[inner.Field] + " is None", precCompare
			case *ir.Unary:
				if inner.Op == ir.Not {
					return b.print(inner.X)
				}
			case *ir.Binary:
				if inner.Op == ir.Eq || inner.Op == ir.Ne {
					return b.print(negation(inner))
				}
			case *ir.Call:
				if searches(inner) {
					return b.search(inner, "not in"), precCompare
				}
				if inner.Func == ir.Matches {
					return b.match(inner) + " is None", precCompare
				}
			}
			x := b.operand(e.X, precNot)
			// A negated NaN test prints its own "not".
			if rest, ok := strings.CutPrefix(x, "not "); ok {
				return rest, precNot
			}
			return "not " + x, precNot
		}
		x := b.operand(e.X, precUnary)
		if strings.HasPrefix(x, "-") {
			x = "(" + x + ")"
		}
		if e.Checked {
			return wrap(b.checked(e.X.Type().Kind), "-"+x), precAtom
		}
		return "-" + x, precUnary
	case *ir.Binary:
		if e.Type().Kind == ir.List {
			var parts []string
			for _, p := range emit.Joined(e) {
				parts = append(parts, "*"+b.operand(p, precAtom))
			}
			return "[" + strings.Join(parts, ", ") + "]", precAtom
		}
		return b.binary(e)
	case *ir.Cond:
		then := b.operand(e.Then, precOr)
		// Printing the condition once keeps nesting linear.
		cond, prec := b.print(e.If)
		if value, ok := boolArms(e); ok {
			if value {
				return cond, prec
			}
			// Only a whole negation starts with its own "not".
			if rest, ok := strings.CutPrefix(cond, "not "); ok && prec == precNot {
				return rest, precNot
			}
			if prec < precNot {
				cond = "(" + cond + ")"
			}
			return "not " + cond, precNot
		}
		if prec < precOr {
			cond = "(" + cond + ")"
		}
		other := b.operand(e.Else, precCond)
		// ruff rejects equal arms; the condition still runs.
		if other == then {
			return "(" + cond + ", " + then + ")[1]", precAtom
		}
		return then + " if " + cond + " else " + other, precCond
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
		if e.Type().Kind == ir.Bytes {
			return b.call("bytes", e.X)
		}
		if e.Type().Kind == ir.Map {
			return b.copied(e.X), precAtom
		}
		if e.Type().Kind == ir.Set {
			return setOf(e.X, b.narrowed(e.X)), precAtom
		}
		return "list(" + b.each(b.expr(e.X), e.X) + ")", precAtom
	}
	panic(fmt.Sprintf("python: expression %T", e))
}

// boolArms matches "True if x else False" and its reverse.
func boolArms(e *ir.Cond) (then, ok bool) {
	x, first := e.Then.(*ir.Const)
	y, second := e.Else.(*ir.Const)
	if !first || !second {
		return false, false
	}
	then, first = x.Value.(bool)
	other, second := y.Value.(bool)
	return then, first && second && then != other
}

// displayed reports a list that prints as one display.
func displayed(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.ListValue:
		return true
	case *ir.Binary:
		return e.Op == ir.Add && e.Type().Kind == ir.List
	case *ir.Call:
		_, ok := literalSplit(e)
		return ok
	}
	return false
}

// newSet writes a display for listed items, else set().
func (b *body) newSet(e *ir.NewSet) string {
	if list, ok := e.X.(*ir.ListValue); ok {
		if len(list.Items) == 0 {
			return "set()"
		}
		return "{" + strings.Join(b.elements(list), ", ") + "}"
	}
	return setOf(e.X, b.each(b.expr(e.X), e.X))
}

// setOf writes a set display where the items print as a list one.
func setOf(e ir.Expr, items string) string {
	if c, ok := e.(*ir.Call); ok {
		if parts, ok := splitParts(c); ok {
			// ruff refuses a repeated display item.
			slices.Sort(parts)
			return "{" + strings.Join(slices.Compact(parts), ", ") + "}"
		}
	}
	// A converted list prints as map(...), not in brackets.
	if displayed(e) && strings.HasPrefix(items, "[") && items != "[]" {
		return "{" + items[1:len(items)-1] + "}"
	}
	return "set(" + items + ")"
}

func (b *body) elements(list *ir.ListValue) []string {
	out := make([]string, len(list.Items))
	for i, x := range list.Items {
		out[i] = b.expr(x)
	}
	return out
}

// narrowed iterates a set, its NumPy scalars converted.
func (b *body) narrowed(set ir.Expr) string {
	if name := b.converter(*set.Type().Elem); name != "" {
		return "map(" + name + ", " + b.expr(set) + ")"
	}
	return b.expr(set)
}

// entries prints each key before its value, as evaluated.
func (b *body) entries(m *ir.MapValue) []string {
	out := make([]string, len(m.Keys))
	for i, k := range m.Keys {
		key := b.expr(k)
		out[i] = key + ": " + b.expr(m.Values[i])
	}
	return out
}

func (b *body) has(e *ir.HasKey, operator string) string {
	key := b.operand(e.Key, precAdd)
	return key + " " + operator + " " + b.operand(e.X, precAdd)
}

// copied is a new dict, its NumPy scalars narrowed.
func (b *body) copied(x ir.Expr) string {
	t := x.Type()
	if b.converter(*t.Key) == "" && b.converter(*t.Elem) == "" {
		return "dict(" + b.expr(x) + ")"
	}
	source := b.operand(x, precAtom)
	return "{" + b.converted("k", *t.Key) + ": " + b.converted("v", *t.Elem) + " for k, v in " + source + ".items()}"
}

func (b *body) convert(e *ir.Convert) (string, int) {
	from := e.X.Type().Kind
	switch {
	case e.To == ir.String:
		return b.call(b.helper("_decode"), e.X)
	case e.To == ir.Bytes:
		return b.operand(e.X, precAtom) + ".encode()", precAtom
	case e.To.Integer():
		switch {
		case !e.Checked:
			return b.print(e.X)
		case from.Float():
			return b.call(b.helper("_float_to_"+e.To.String()), e.X)
		}
		return b.call(b.helper("_to_"+e.To.String()), e.X)
	case e.To == ir.Float64:
		if from == ir.Float32 {
			return b.print(e.X)
		}
		return b.call("float", e.X)
	// float64 would round a 64-bit integer twice.
	case from == ir.Int64 || from == ir.Uint64:
		return b.call(b.helper("_int_to_float32"), e.X)
	}
	return b.call(b.helper("_float32"), e.X)
}

// checked names the helper that fails outside the range of k.
func (b *body) checked(k ir.Kind) string { return b.helper("_" + k.String()) }

func isName(e ir.Expr) bool {
	switch e.(type) {
	case *ir.Ref, *ir.Select:
		return true
	}
	return false
}

// comparisons name the functions of the operator module.
var comparisons = map[ir.BinaryOp]string{ir.Eq: "eq", ir.Ne: "ne", ir.Lt: "lt", ir.Le: "le", ir.Gt: "gt", ir.Ge: "ge"}

// readsParam reports a read that leaves no local unused.
func (b *body) readsParam(e ir.Expr) bool {
	for {
		switch x := e.(type) {
		case *ir.Select:
			e = x.X
		case *ir.Ref:
			return b.params[x.Var]
		default:
			return false
		}
	}
}

// selfComparison holds for everything or nothing but NaN.
func (b *body) selfComparison(op ir.BinaryOp, x string) (string, int) {
	// ruff rejects a local that nothing reads.
	if op == ir.Lt || op == ir.Gt {
		b.imports["operator"] = true
		return "bool(operator." + comparisons[op] + "(" + x + ", " + x + "))", precAtom
	}
	b.imports["math"] = true
	if op == ir.Ne {
		return "math.isnan(" + x + ")", precAtom
	}
	return "not math.isnan(" + x + ")", precNot
}

func (b *body) binary(e *ir.Binary) (string, int) {
	k := e.X.Type().Kind
	op := operators[e.Op]
	switch {
	case e.Op == ir.Div && k.Float():
		s, prec := b.divide(e)
		if k == ir.Float32 {
			return wrap(b.helper("_float32"), s), precAtom
		}
		return s, prec
	case (e.Op == ir.Div || e.Op == ir.Rem) && k.Integer():
		return b.integerDivision(e)
	}
	// ruff rejects comparing a name with itself.
	// Rendering an operand twice doubles the work per level.
	if e.Op.Comparison() && k.Float() && isName(e.X) && isName(e.Y) && !ir.CanFail([]ir.Stmt{&ir.Return{Value: e.X}}) {
		if x := b.operand(e.X, precAtom); x == b.operand(e.Y, precAtom) {
			if (e.Op == ir.Lt || e.Op == ir.Gt) && b.readsParam(e.X) {
				return "False", precAtom
			}
			return b.selfComparison(e.Op, x)
		}
	}
	if _, ok := e.X.(*ir.Ref); ok && e.Op.Comparison() && !k.Float() && emit.SameRead(e.X, e.Y) {
		b.imports["operator"] = true
		x := b.expr(e.X)
		return "bool(operator." + comparisons[e.Op] + "(" + x + ", " + x + "))", precAtom
	}
	left, right := op.prec, op.prec+1
	switch e.Op {
	case ir.And, ir.Or:
		// Lazy operands cannot fail; regrouping is safe.
		right = op.prec
	default:
		// Python chains comparisons.
		if op.prec == precCompare {
			left = right
		}
	}
	x := b.operand(e.X, left)
	s := x + " " + op.text + " " + b.operand(e.Y, right)
	switch {
	case e.Checked:
		return wrap(b.checked(k), s), precAtom
	case k == ir.Float32 && !e.Op.Comparison():
		return wrap(b.helper("_float32"), s), precAtom
	}
	return s, op.prec
}

func (b *body) divide(e *ir.Binary) (string, int) {
	if c, ok := e.Y.(*ir.Const); ok && c.Value.(float64) != 0 {
		x := b.operand(e.X, precMul)
		return x + " / " + b.operand(e.Y, precMul+1), precMul
	}
	return b.call(b.helper("_divide"), e.X, e.Y)
}

// integerDivision truncates toward zero, unlike // and % on negatives.
func (b *body) integerDivision(e *ir.Binary) (string, int) {
	k := e.X.Type().Kind
	if k.Unsigned() && !e.Checked {
		text := map[ir.BinaryOp]string{ir.Div: " // ", ir.Rem: " % "}[e.Op]
		x := b.operand(e.X, precMul)
		return x + text + b.operand(e.Y, precMul+1), precMul
	}
	if e.Op == ir.Div {
		s, _ := b.call(b.helper("_quotient"), e.X, e.Y)
		if e.Checked && k.Signed() {
			s = wrap(b.checked(k), s)
		}
		return s, precAtom
	}
	s, _ := b.call(b.helper("_remainder"), e.X, e.Y)
	if e.Checked && k.Signed() {
		s = fmt.Sprintf("%s, -(2**%d))", strings.TrimSuffix(s, ")"), k.Bits()-1)
	}
	return s, precAtom
}

var stringMethods = map[string]string{
	ir.StartsWith: "startswith", ir.EndsWith: "endswith", ir.Split: "split", ir.Strip: "strip",
	ir.Rstrip: "rstrip",
}

// zero is what an unset optional field reads as.
func zero(k ir.Kind) string {
	switch k {
	case ir.Bool:
		return "False"
	case ir.String:
		return `""`
	}
	return "0"
}

func (b *body) method(name string, c *ir.Call) string {
	x := b.operand(c.Args[0], precAtom)
	return x + "." + name + "(" + b.expr(c.Args[1]) + ")"
}

// searches excludes two failing operands, which in evaluates in reverse.
func searches(c *ir.Call) bool {
	fails := func(e ir.Expr) bool { return ir.CanFail([]ir.Stmt{&ir.Return{Value: e}}) }
	return c.Func == ir.Contains && !(fails(c.Args[0]) && fails(c.Args[1]))
}

func (b *body) search(c *ir.Call, operator string) string {
	return b.operand(c.Args[1], precAdd) + " " + operator + " " + b.operand(c.Args[0], precAdd)
}

func (b *body) match(c *ir.Call) string {
	return b.patterns[emit.PatternOf(c)] + ".fullmatch(" + b.expr(c.Args[0]) + ")"
}

func (b *body) library(c *ir.Call) (string, int) {
	k := c.T.Kind
	switch c.Func {
	case ir.LowerASCII:
		return b.call(b.helper("_ascii_lower"), c.Args[0])
	case ir.StartsWith, ir.EndsWith, ir.Split, ir.Strip, ir.Rstrip:
		if items, ok := literalSplit(c); ok {
			return items, precAtom
		}
		return b.method(stringMethods[c.Func], c), precAtom
	case ir.Replace:
		x := b.operand(c.Args[0], precAtom)
		return x + ".replace(" + b.expr(c.Args[1]) + ", " + b.expr(c.Args[2]) + ")", precAtom
	case ir.Contains:
		if searches(c) {
			return b.search(c, "in"), precCompare
		}
		return b.method("find", c) + " >= 0", precCompare
	case ir.Matches:
		return b.match(c) + " is not None", precCompare
	case ir.Sqrt:
		s, _ := b.call(b.helper("_sqrt"), c.Args...)
		if k == ir.Float32 {
			s = wrap(b.helper("_float32"), s)
		}
		return s, precAtom
	case ir.Abs:
		s, _ := b.call("abs", c.Args...)
		if c.Checked {
			s = wrap(b.checked(k), s)
		}
		return s, precAtom
	}
	name := "min"
	if c.Func == ir.Greatest {
		name = "max"
	}
	if c.Checked {
		return b.call(b.helper("_"+strings.TrimPrefix(c.Func, "math.")), c.Args...)
	}
	// min(min(a, b), c) is min(a, b, c).
	args := c.Args
	for {
		first, ok := args[0].(*ir.Call)
		if !ok || first.Func != c.Func || first.Checked {
			break
		}
		args = append(append([]ir.Expr{}, first.Args...), args[1:]...)
	}
	return b.call(name, args...)
}

func (b *body) constant(c *ir.Const) (string, int) {
	if c.Named != nil {
		b.named[c.Named] = true
		return b.consts[c.Named], precAtom
	}
	switch v := c.Value.(type) {
	case int64:
		if v < 0 {
			return strconv.FormatInt(v, 10), precUnary
		}
		return strconv.FormatInt(v, 10), precAtom
	case uint64:
		return strconv.FormatUint(v, 10), precAtom
	case float64:
		return b.float(v)
	case bool:
		if v {
			return "True", precAtom
		}
		return "False", precAtom
	case string:
		return strconv.Quote(v), precAtom
	case []byte:
		return bytesLiteral(v), precAtom
	}
	panic(fmt.Sprintf("python: constant %T", c.Value))
}

// float prints the double, which a float32 constant already is.
func (b *body) float(v float64) (string, int) {
	switch {
	case math.IsNaN(v):
		b.imports["math"] = true
		return "math.nan", precAtom
	case math.IsInf(v, 0):
		b.imports["math"] = true
		if v < 0 {
			return "-math.inf", precUnary
		}
		return "math.inf", precAtom
	}
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	if math.Signbit(v) {
		return s, precUnary
	}
	return s, precAtom
}

func bytesLiteral(data []byte) string {
	var out strings.Builder
	out.WriteString(`b"`)
	for _, c := range data {
		switch {
		case c == '"' || c == '\\':
			out.WriteByte('\\')
			out.WriteByte(c)
		case c >= 0x20 && c < 0x7f:
			out.WriteByte(c)
		default:
			fmt.Fprintf(&out, `\x%02x`, c)
		}
	}
	out.WriteString(`"`)
	return out.String()
}

// converter narrows caller data, whose NumPy scalars wrap or round.
func (b *body) converter(t ir.Type) string {
	switch {
	case t.Kind.Integer():
		b.imports["operator"] = true
		return "operator.index"
	case t.Kind.Float():
		return "float"
	case t.Kind == ir.Bytes:
		return b.helper("_bytes")
	}
	return ""
}

func (b *body) converted(value string, t ir.Type) string {
	if name := b.converter(t); name != "" {
		return wrap(name, value)
	}
	return value
}

// sortedSet reports items already converted while sorting.
func sortedSet(e ir.Expr) bool {
	s, ok := e.(*ir.SortedKeys)
	return ok && s.X.Type().Kind == ir.Set
}

// raw reports a list that may hold the caller's own values.
func (b *body) raw(list ir.Expr) bool {
	if list.Type().Kind != ir.List || sortedSet(list) {
		return false
	}
	r, ok := list.(*ir.Ref)
	return !ok || !b.built[r.Var]
}

// element converts one item read from list.
func (b *body) element(value string, list ir.Expr) string {
	if !b.raw(list) {
		return value
	}
	return b.converted(value, *list.Type().Elem)
}

// each converts the items of an iterable lazily, without a copy.
func (b *body) each(iterable string, list ir.Expr) string {
	if b.raw(list) {
		if name := b.converter(*list.Type().Elem); name != "" {
			return "map(" + name + ", " + iterable + ")"
		}
	}
	return iterable
}

// literalSplit writes the result of splitting one constant by another.
func literalSplit(c *ir.Call) (string, bool) {
	parts, ok := splitParts(c)
	return "[" + strings.Join(parts, ", ") + "]", ok
}

// splitParts quotes the pieces of a constant split.
func splitParts(c *ir.Call) ([]string, bool) {
	if c.Func != ir.Split || len(c.Args) != 2 {
		return nil, false
	}
	text, first := c.Args[0].(*ir.Const)
	sep, second := c.Args[1].(*ir.Const)
	if !first || !second || sep.Value == "" {
		return nil, false
	}
	parts := strings.Split(text.Value.(string), sep.Value.(string))
	for i, part := range parts {
		parts[i] = strconv.Quote(part)
	}
	return parts, true
}
