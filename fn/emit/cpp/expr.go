package cpp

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
	ir.Eq: {"==", precEquality}, ir.Ne: {"!=", precEquality}, ir.Lt: {"<", precRelational},
	ir.Le: {"<=", precRelational}, ir.Gt: {">", precRelational}, ir.Ge: {">=", precRelational},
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

// isView reports whether e prints as a span, string_view or literal.
func (b *body) isView(e ir.Expr) bool {
	if !allocates(e.Type()) || b.hoisted[e] != "" {
		return false
	}
	switch e := e.(type) {
	case *ir.Ref:
		return b.reprs[e.Var] == asView
	case *ir.Const:
		return e.T.Kind == ir.String
	case *ir.Cond:
		return b.isView(e.Then) || b.isView(e.Else)
	case *ir.Clone:
		return b.isView(e.X)
	}
	return false
}

// isLiteral reports whether e prints as a character array.
func (b *body) isLiteral(e ir.Expr) bool {
	if e.Type().Kind != ir.String || b.hoisted[e] != "" {
		return false
	}
	switch e := e.(type) {
	case *ir.Const:
		return !strings.ContainsRune(e.Value.(string), 0)
	case *ir.Cond:
		_, first := e.Then.(*ir.Const)
		_, second := e.Else.(*ir.Const)
		return first == second && b.isLiteral(e.Then) && b.isLiteral(e.Else)
	}
	return false
}

// copied prints e as a value that its receiver can own.
func (b *body) copied(e ir.Expr) string {
	t := e.Type()
	switch e := e.(type) {
	case *ir.Clone:
		return b.copied(e.X)
	case *ir.Cond:
		if allocates(t) {
			cond := b.operand(e.If, precOr)
			return cond + " ? " + b.copied(e.Then) + " : " + b.copied(e.Else)
		}
	case *ir.Const:
		if s, ok := e.Value.(string); ok && e.Named == nil && strings.ContainsRune(s, 0) {
			return fmt.Sprintf("%s(%s, %d)", b.owned(t), quote(s), len(s))
		}
		if e.Named == nil {
			return b.expr(e)
		}
	}
	if !b.isView(e) {
		return b.expr(e)
	}
	x := b.expr(e)
	if t.Kind == ir.String {
		return b.owned(t) + "(" + x + ")"
	}
	return b.owned(t) + "(" + x + ".begin(), " + x + ".end())"
}

// typed prints e where a template deduces its type.
func (b *body) typed(e ir.Expr) string {
	if !e.Type().Kind.Integer() {
		return b.expr(e)
	}
	switch c := e.(type) {
	case *ir.Const:
		s := b.expr(c)
		if strings.HasPrefix(s, "std::") {
			return s
		}
		return b.owned(c.T) + "{" + s + "}"
	case *ir.Cond:
		return b.operand(c.If, precOr) + " ? " + b.typed(c.Then) + " : " + b.typed(c.Else)
	}
	return b.expr(e)
}

func failures(e ir.Expr) map[ir.FailKind]bool {
	kinds := map[ir.FailKind]bool{}
	ir.Walk([]ir.Stmt{&ir.Return{Value: e}}, func(ir.Stmt) {}, func(x ir.Expr) {
		if k := ir.Failure(x); k != ir.NoFailure {
			kinds[k] = true
		}
	})
	return kinds
}

// ordered evaluates into locals what C++ might otherwise run out of order.
func (b *body) ordered(operands ...ir.Expr) {
	for i, e := range operands {
		kinds := failures(e)
		if len(kinds) == 0 {
			continue
		}
		later := false
		for _, o := range operands[i+1:] {
			for k := range failures(o) {
				later = true
				kinds[k] = true
			}
		}
		if !later || len(kinds) < 2 {
			continue
		}
		value := b.copied(e)
		t := "auto"
		if !allocates(e.Type()) {
			t = b.owned(e.Type())
		}
		name := b.names.Unique(hint(e))
		b.line("const %s %s = %s;", t, name, value)
		b.hoisted[e] = name
	}
}

func hint(e ir.Expr) string {
	switch e := e.(type) {
	case *ir.CheckedAt:
		return "item"
	case *ir.Lookup:
		return "entry"
	case *ir.Binary:
		if h, ok := map[ir.BinaryOp]string{
			ir.Add: "sum", ir.Sub: "difference", ir.Mul: "product", ir.Div: "quotient", ir.Rem: "remainder",
		}[e.Op]; ok {
			return h
		}
	}
	return "value"
}

func (b *body) constant(c *ir.Const) (string, int) {
	if c.Named != nil {
		b.named[c.Named] = true
		return b.consts[c.Named], precAtom
	}
	switch v := c.Value.(type) {
	case int64:
		if c.T.Kind.Signed() && c.T.Kind.Bits() >= 32 && v == math.MinInt64>>(64-c.T.Kind.Bits()) {
			b.include("limits")
			return "std::numeric_limits<" + b.owned(c.T) + ">::min()", precAtom
		}
		s := strconv.FormatInt(v, 10)
		if b.typing > 0 && c.T.Kind == ir.Int64 {
			return b.owned(c.T) + "{" + s + "}", precAtom
		}
		if v < 0 {
			return s, precUnary
		}
		return s, precAtom
	case uint64:
		s := strconv.FormatUint(v, 10)
		if c.T.Kind.Bits() >= 32 {
			s += "u"
		}
		if b.typing > 0 && c.T.Kind == ir.Uint64 {
			return b.owned(c.T) + "{" + s + "}", precAtom
		}
		return s, precAtom
	case float64:
		return b.float(c.T, v)
	case bool:
		return strconv.FormatBool(v), precAtom
	case string:
		if strings.ContainsRune(v, 0) {
			b.include("string_view")
			return fmt.Sprintf("std::string_view(%s, %d)", quote(v), len(v)), precAtom
		}
		return quote(v), precAtom
	case []byte:
		return b.owned(c.T) + "{" + byteList(v) + "}", precAtom
	}
	panic(fmt.Sprintf("cpp: constant %T", c.Value))
}

func byteList(data []byte) string {
	parts := make([]string, len(data))
	for i, x := range data {
		parts[i] = fmt.Sprintf("0x%02x", x)
	}
	return strings.Join(parts, ", ")
}

// quote uses three-digit octal escapes, which no following digit extends.
func quote(s string) string {
	var out strings.Builder
	out.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		// Adjacent question marks would form a trigraph.
		case r == '?' && i > 0 && s[i-1] == '?':
			out.WriteString(`\?`)
		case r == '"' || r == '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\t':
			out.WriteString(`\t`)
		case unicode.IsPrint(r) && (r != utf8.RuneError || size > 1):
			out.WriteRune(r)
		default:
			for _, c := range []byte(s[i : i+size]) {
				fmt.Fprintf(&out, `\%03o`, c)
			}
		}
		i += size
	}
	out.WriteByte('"')
	return out.String()
}

func (b *body) float(t ir.Type, v float64) (string, int) {
	limits := func(member string) string {
		b.include("limits")
		return "std::numeric_limits<" + b.owned(t) + ">::" + member + "()"
	}
	switch {
	case math.IsNaN(v):
		return limits("quiet_NaN"), precAtom
	case math.IsInf(v, 1):
		return limits("infinity"), precAtom
	case math.IsInf(v, -1):
		return "-" + limits("infinity"), precUnary
	}
	s := strconv.FormatFloat(v, 'g', -1, t.Kind.Bits())
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	if t.Kind == ir.Float32 {
		s += "f"
	}
	if math.Signbit(v) {
		return s, precUnary
	}
	return s, precAtom
}

// narrow reports whether C++ promotes arithmetic on the kind to int.
func narrow(k ir.Kind) bool { return k.Integer() && k.Bits() < 32 }

func (b *body) cast(t ir.Type, x string) string {
	return "static_cast<" + b.owned(t) + ">(" + x + ")"
}

func (b *body) print(e ir.Expr) (string, int) {
	if name := b.hoisted[e]; name != "" {
		return name, precAtom
	}
	switch e.(type) {
	case *ir.Unary, *ir.Binary:
		if emit.Literal(e) {
			b.typing++
			defer func() { b.typing-- }()
		}
	}
	switch e := e.(type) {
	case *ir.Const:
		return b.constant(e)
	case *ir.Ref:
		if b.reprs[e.Var] == asPointer {
			return "*" + b.vars[e.Var], precUnary
		}
		return b.vars[e.Var], precAtom
	case *ir.Select:
		switch x := b.member(e.X, e.Field); {
		case !e.Field.Optional:
			return x, precAtom
		case e.Type().Kind == ir.String:
			return b.helper("orEmpty") + "(" + x + ")", precAtom
		case e.Type().Kind == ir.Bool:
			return x + ".value_or(false)", precAtom
		default:
			return x + ".value_or(0)", precAtom
		}
	case *ir.NewRecord:
		fields := make([]string, len(e.Fields))
		for i, f := range e.Message.Fields {
			value := "std::nullopt"
			if x := e.Fields[i]; x != nil {
				value = b.copied(x)
			}
			fields[i] = "." + b.fields[f] + " = " + value
		}
		return b.types[e.Message] + "{" + strings.Join(fields, ", ") + "}", precAtom
	case *ir.ListValue:
		items := make([]string, len(e.Items))
		for i, x := range e.Items {
			items[i] = b.copied(x)
		}
		return b.owned(e.T) + "{" + strings.Join(items, ", ") + "}", precAtom
	case *ir.MapValue:
		entries := b.entries(e)
		return b.owned(e.T) + entries, precAtom
	case *ir.Has:
		return b.member(e.X, e.Field) + ".has_value()", precAtom
	case *ir.Len:
		return b.dot(e.X) + "size()", precAtom
	case *ir.RuneCount:
		return b.helper("codePoints") + "(" + b.expr(e.X) + ")", precAtom
	case *ir.At:
		b.ordered(e.X, e.Index)
		x := b.operand(e.X, precAtom)
		return x + "[" + b.expr(e.Index) + "]", precAtom
	case *ir.CheckedAt:
		b.ordered(e.X, e.Index)
		x := b.expr(e.X)
		return b.helper("at") + "(" + x + ", " + b.expr(e.Index) + ")", precAtom
	case *ir.NewSet:
		return b.set(e), precAtom
	case *ir.SortedKeys:
		key := "keys"
		if e.X.Type().Kind == ir.Set {
			key = "setItems"
		}
		return b.helper(key) + "(" + b.expr(e.X) + ")", precAtom
	case *ir.HasKey:
		b.ordered(e.Key, e.X)
		x := b.dot(e.X)
		return x + "contains(" + b.expr(e.Key) + ")", precAtom
	case *ir.Lookup:
		b.ordered(e.X, e.Key)
		if e.Checked {
			x := b.expr(e.X)
			return b.helper("find") + "(" + x + ", " + b.expr(e.Key) + ")", precAtom
		}
		x := b.dot(e.X)
		return x + "find(" + b.expr(e.Key) + ")->second", precAtom
	case *ir.IndexToInt64:
		return b.cast(e.Type(), b.expr(e.X)), precAtom
	case *ir.Count:
		if e.Checked {
			return b.helper("rangeSize") + "(" + b.expr(e.X) + ")", precAtom
		}
		return b.cast(e.Type(), b.expr(e.X)), precAtom
	case *ir.Convert:
		return b.convert(e), precAtom
	case *ir.Unary:
		if e.Checked {
			return b.helper("neg") + "(" + b.typed(e.X) + ")", precAtom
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
		if narrow(e.Type().Kind) {
			return b.cast(e.Type(), "-"+x), precAtom
		}
		return "-" + x, precUnary
	case *ir.Binary:
		return b.binary(e)
	case *ir.Cond:
		return b.cond(e), precCond
	case *ir.Call:
		if slices.Contains(library, e.Func) {
			b.ordered(e.Args...)
			return b.stringCall(e)
		}
		return b.call(e), precAtom
	case *ir.Clone:
		return b.copied(e.X), precAtom
	case *ir.FuncCall:
		args := make([]string, len(e.Args))
		for i, a := range e.Args {
			args[i] = b.argument(a)
		}
		if e.Func.Host != nil {
			args = append([]string{b.host}, args...)
		}
		return b.funcs[e.Func] + "(" + strings.Join(args, ", ") + ")", precAtom
	case *ir.HostCall:
		args := make([]string, len(e.Args))
		for i, a := range e.Args {
			args[i] = b.argument(a)
		}
		return b.host + "." + b.methods[e.Method] + "(" + strings.Join(args, ", ") + ")", precAtom
	}
	panic(fmt.Sprintf("cpp: expression %T", e))
}

// entries prints the braced initializer of a map.
func (b *body) entries(e *ir.MapValue) string {
	// Braces keep order, but a later entry may hoist.
	b.ordered(ir.Operands(e)...)
	entries := make([]string, len(e.Keys))
	for i, k := range e.Keys {
		key := b.copied(k)
		entries[i] = "{" + key + ", " + b.copied(e.Values[i]) + "}"
	}
	return "{" + strings.Join(entries, ", ") + "}"
}

// set builds a set from a literal or from any list.
func (b *body) set(e *ir.NewSet) string {
	list, ok := e.X.(*ir.ListValue)
	if !ok {
		return b.helper("toSet") + "(" + b.argument(e.X) + ")"
	}
	// Braces keep order, but a later item may hoist.
	b.ordered(list.Items...)
	items := make([]string, len(list.Items))
	for i, x := range list.Items {
		items[i] = b.copied(x)
	}
	return b.owned(e.T) + "{" + strings.Join(items, ", ") + "}"
}

// argument prints e for a parameter that views it.
func (b *body) argument(e ir.Expr) string {
	switch {
	case b.hoisted[e] != "":
		return b.hoisted[e]
	case boolList(e.Type()) && !b.isViewVar(e):
		return b.helper("boolArray") + "(" + b.copied(e) + ")"
	case byReference(e.Type()) || !allocates(e.Type()):
		return b.expr(e)
	}
	// Branches of a conditional need one type.
	if _, ok := e.(*ir.Cond); ok {
		return b.copied(e)
	}
	return b.expr(e)
}

func (b *body) cond(e *ir.Cond) string {
	cond := b.operand(e.If, precOr)
	then := b.operand(e.Then, precOr)
	other := b.expr(e.Else)
	// A literal beside a std::string would make a temporary std::string.
	if e.Type().Kind == ir.String && !b.isViewVar(e.Then) && !b.isViewVar(e.Else) {
		_, first := e.Then.(*ir.Const)
		_, second := e.Else.(*ir.Const)
		view := func(s string) string {
			if strings.HasPrefix(s, "std::string_view(") {
				return s
			}
			return b.view(e.Type()) + "(" + s + ")"
		}
		switch {
		case first && !second:
			then = view(then)
		case second && !first:
			other = view(other)
		}
	}
	return cond + " ? " + then + " : " + other
}

func (b *body) isViewVar(e ir.Expr) bool {
	r, ok := e.(*ir.Ref)
	return ok && b.reprs[r.Var] == asView
}

func (b *body) convert(e *ir.Convert) string {
	from := e.X
	if size, ok := from.(*ir.IndexToInt64); ok {
		from = size.X
	}
	t := e.Type()
	switch {
	case e.To == ir.String:
		return b.helper("decode") + "(" + b.expr(from) + ")"
	case e.To == ir.Bytes:
		return b.helper("encode") + "(" + b.expr(from) + ")"
	case !e.Checked:
		return b.cast(t, b.expr(from))
	case from.Type().Kind.Float():
		return b.helper("truncate") + "<" + b.owned(t) + ">(" + b.expr(from) + ")"
	}
	return b.helper("cast") + "<" + b.owned(t) + ">(" + b.expr(from) + ")"
}

var library = []string{
	ir.StartsWith, ir.EndsWith, ir.Contains, ir.Matches, ir.Split, ir.Strip, ir.Rstrip, ir.Replace, ir.LowerASCII,
}

var checkedOps = map[ir.BinaryOp]string{ir.Add: "add", ir.Sub: "sub", ir.Mul: "mul", ir.Div: "div", ir.Rem: "rem"}

func (b *body) binary(e *ir.Binary) (string, int) {
	if e.Op == ir.Add && e.X.Type().Kind == ir.String {
		return b.concatenation(e), precAtom
	}
	if e.Type().Kind == ir.List {
		parts := emit.Joined(e)
		for i := range parts {
			parts[i] = emit.Uncloned(parts[i])
		}
		b.ordered(parts...)
		out := make([]string, len(parts))
		for i, p := range parts {
			out[i] = b.expr(p)
		}
		return b.helper("join") + "<" + b.owned(*e.Type().Elem) + ">(" + strings.Join(out, ", ") + ")", precAtom
	}
	b.ordered(e.X, e.Y)
	k := e.X.Type().Kind
	op := operators[e.Op]
	if e.Checked {
		name := checkedOps[e.Op] + "Signed"
		if k.Unsigned() {
			name = checkedOps[e.Op] + "Unsigned"
		}
		x := b.typed(e.X)
		return b.helper(name) + "(" + x + ", " + b.typed(e.Y) + ")", precAtom
	}
	if k == ir.Bytes {
		return b.bytesOp(e)
	}
	if e.Op.Comparison() {
		if s, ok := b.emptiness(e); ok {
			return s, precUnary
		}
		if (k.Integer() || k == ir.Index || k == ir.Bool) && b.tautology(e) {
			return b.safeCompare(e), precAtom
		}
	}
	left, right := op.prec, op.prec+1
	switch {
	case e.Op.Comparison():
		left = precRelational + 1
		right = left
	case e.Op == ir.And:
		right = op.prec
	case e.Op == ir.Or:
		// GCC and Clang warn about && inside || without parentheses.
		left, right = precAnd+1, precAnd+1
		if inner, ok := e.X.(*ir.Binary); ok && inner.Op == ir.Or {
			left = precOr
		}
		if inner, ok := e.Y.(*ir.Binary); ok && inner.Op == ir.Or {
			right = precOr
		}
	}
	x := b.operand(e.X, left)
	if e.Op.Comparison() && strings.HasPrefix(x, "!") {
		x = "(" + x + ")"
	}
	y := b.operand(e.Y, right)
	// Two literals would compare as pointers.
	if e.Op.Comparison() && b.isLiteral(e.X) && b.isLiteral(e.Y) {
		x = b.view(e.X.Type()) + "(" + b.expr(e.X) + ")"
	}
	s := x + " " + op.text + " " + y
	if narrow(k) && !e.Op.Comparison() {
		return b.cast(e.Type(), s), precAtom
	}
	return s, op.prec
}

// emptiness writes a comparison of a size with zero as empty().
func (b *body) emptiness(e *ir.Binary) (string, bool) {
	size, ok := e.X.(*ir.Len)
	c, zero := e.Y.(*ir.Const)
	if !ok || !zero || c.Value != int64(0) {
		return "", false
	}
	switch e.Op {
	case ir.Eq:
		return b.dot(size.X) + "empty()", true
	case ir.Ne, ir.Gt:
		return "!" + b.dot(size.X) + "empty()", true
	}
	return "", false
}

// tautology reports comparisons that compilers reject as always true or false.
func (b *body) tautology(e *ir.Binary) bool {
	if x, ok := e.X.(*ir.Ref); ok {
		if y, ok := e.Y.(*ir.Ref); ok && x.Var == y.Var {
			return true
		}
	}
	limit := func(x ir.Expr, low, high bool) bool {
		c, ok := x.(*ir.Const)
		if !ok {
			return false
		}
		k := c.T.Kind
		switch v := c.Value.(type) {
		case int64:
			if k == ir.Index {
				return low && v == 0
			}
			return low && v == math.MinInt64>>(64-k.Bits()) || high && v == math.MaxInt64>>(64-k.Bits())
		case uint64:
			return low && v == 0 || high && v == math.MaxUint64>>(64-k.Bits())
		}
		return false
	}
	switch e.Op {
	case ir.Lt, ir.Ge:
		return limit(e.Y, true, false) || limit(e.X, false, true)
	case ir.Gt, ir.Le:
		return limit(e.Y, false, true) || limit(e.X, true, false)
	}
	return false
}

var safeComparisons = map[ir.BinaryOp][2]string{
	ir.Eq: {"std::cmp_equal", "std::equal_to<>{}"}, ir.Ne: {"std::cmp_not_equal", "std::not_equal_to<>{}"},
	ir.Lt: {"std::cmp_less", "std::less<>{}"}, ir.Le: {"std::cmp_less_equal", "std::less_equal<>{}"},
	ir.Gt: {"std::cmp_greater", "std::greater<>{}"}, ir.Ge: {"std::cmp_greater_equal", "std::greater_equal<>{}"},
}

func (b *body) safeCompare(e *ir.Binary) string {
	name := safeComparisons[e.Op][0]
	if e.X.Type().Kind == ir.Bool {
		b.include("functional")
		name = safeComparisons[e.Op][1]
	} else {
		b.include("utility")
	}
	x := b.expr(e.X)
	return name + "(" + x + ", " + b.expr(e.Y) + ")"
}

func (b *body) bytesOp(e *ir.Binary) (string, int) {
	x, y := b.expr(e.X), b.expr(e.Y)
	if e.Op == ir.Add {
		return b.helper("concat") + "(" + x + ", " + y + ")", precAtom
	}
	b.include("algorithm")
	less := func(x, y string) string { return "std::ranges::lexicographical_compare(" + x + ", " + y + ")" }
	switch e.Op {
	case ir.Eq:
		return "std::ranges::equal(" + x + ", " + y + ")", precAtom
	case ir.Ne:
		return "!std::ranges::equal(" + x + ", " + y + ")", precUnary
	case ir.Lt:
		return less(x, y), precAtom
	case ir.Gt:
		return less(y, x), precAtom
	case ir.Le:
		return "!" + less(y, x), precUnary
	}
	return "!" + less(x, y), precUnary
}

func (b *body) call(c *ir.Call) string {
	b.ordered(c.Args...)
	k := c.T.Kind
	if c.Checked {
		name := map[string]string{ir.Abs: "abs", ir.Least: "least", ir.Greatest: "greatest"}[c.Func]
		args := make([]string, len(c.Args))
		for i, a := range c.Args {
			args[i] = b.typed(a)
		}
		return b.helper(name) + "(" + strings.Join(args, ", ") + ")"
	}
	switch c.Func {
	case ir.Sqrt:
		b.include("cmath")
		return "std::sqrt(" + b.expr(c.Args[0]) + ")"
	case ir.Abs:
		if k.Float() {
			b.include("cmath")
			return "std::abs(" + b.expr(c.Args[0]) + ")"
		}
		b.include("cstdlib")
		s := "std::abs(" + b.typed(c.Args[0]) + ")"
		if narrow(k) {
			return b.cast(c.T, s)
		}
		return s
	}
	b.include("algorithm")
	name := "std::min"
	if c.Func == ir.Greatest {
		name = "std::max"
	}
	x := b.typed(c.Args[0])
	return name + "(" + x + ", " + b.typed(c.Args[1]) + ")"
}

// dot prints x up to the name of a member.
func (b *body) dot(x ir.Expr) string {
	if r, ok := x.(*ir.Ref); ok && b.reprs[r.Var] == asPointer {
		return b.vars[r.Var] + "->"
	}
	return b.operand(x, precAtom) + "."
}

func (b *body) member(x ir.Expr, f *ir.Field) string {
	return b.dot(x) + b.fields[f]
}
