package rust

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

// How a non-Copy value is held.
type form int

const (
	scalar form = iota
	// ref is &str, &[T] or &Record.
	ref
	// refOwned is &String or &Vec<T>.
	refOwned
	place
	// temp is a new value nothing else reads.
	temp
	literal
)

func isCopy(t ir.Type) bool {
	return t.Kind.Numeric() || t.Kind == ir.Bool || t.Kind == ir.Index
}

func view(t ir.Type) string {
	if t.Kind == ir.String {
		return "as_str"
	}
	return "as_slice"
}

// Borrowed records, maps and sets need no view.
func whole(k ir.Kind) bool { return k == ir.Record || k == ir.Map || k == ir.Set }

func borrow(x *node) *node { return unary("&", atLeast(x, precUnary)) }

func receiver(x *node) *node {
	if x.shape == prefix && x.text == "*" {
		return x.kids[0]
	}
	return atLeast(x, precAtom)
}

func (b *body) value(e ir.Expr) *node {
	x, _ := b.natural(e)
	return x
}

func (b *body) borrowed(e ir.Expr) *node {
	if isCopy(e.Type()) {
		return b.value(e)
	}
	record := whole(e.Type().Kind)
	if c, ok := e.(*ir.Cond); ok && b.temps[e] == nil && b.borrowable(c) {
		return b.choose(b.value(c.If), b.borrowed(c.Then), b.borrowed(c.Else))
	}
	x, f := b.natural(e)
	switch {
	case f == ref || f == refOwned && record:
		return x
	case record:
		return borrow(x)
	}
	return method(receiver(x), view(e.Type()))
}

// The expected type already borrows.
func (b *body) coerced(e ir.Expr) *node {
	if isCopy(e.Type()) {
		return b.value(e)
	}
	if c, ok := e.(*ir.Cond); ok && b.temps[e] == nil && b.borrowable(c) {
		return b.choose(b.value(c.If), b.borrowed(c.Then), b.borrowed(c.Else))
	}
	if l, ok := e.(*ir.ListValue); ok && b.temps[e] == nil {
		if len(l.Items) == 1 && !isCopy(*l.T.Elem) {
			b.allow("clippy::cloned_ref_to_slice_refs")
		}
		return borrow(&node{shape: array, text: "[", prec: precAtom, kids: b.items(l)})
	}
	x, f := b.natural(e)
	if f == place || f == temp {
		return borrow(x)
	}
	return x
}

func (b *body) owned(e ir.Expr) *node {
	if isCopy(e.Type()) {
		return b.value(e)
	}
	switch c := e.(type) {
	case *ir.Cond:
		if b.temps[e] != nil {
			break
		}
		if wide(c) {
			return b.typed(c)
		}
		return b.choose(b.value(c.If), b.owned(c.Then), b.owned(c.Else))
	case *ir.Clone:
		return b.owned(c.X)
	}
	x, f := b.natural(e)
	switch {
	case f == temp:
		return x
	case whole(e.Type().Kind) || f == place || f == refOwned:
		return method(receiver(x), "clone")
	case e.Type().Kind == ir.String:
		return method(receiver(x), "to_string")
	}
	return method(receiver(x), "to_vec")
}

// items suffixes the first literal, which fixes the element type.
func (b *body) items(e *ir.ListValue) []*node {
	items := make([]*node, len(e.Items))
	for i, x := range e.Items {
		if i == 0 && isCopy(x.Type()) {
			items[i] = b.typed(x)
			continue
		}
		items[i] = b.owned(x)
	}
	return items
}

// The first entry's literals fix the map's type.
func (b *body) mapValue(e *ir.MapValue) *node {
	b.mapped = true
	if len(e.Keys) == 0 {
		return callOf("BTreeMap::<" + b.typeName(*e.T.Key) + ", " + b.typeName(*e.T.Elem) + ">::new")
	}
	list := &node{shape: array, text: "[", prec: precAtom}
	for i, k := range e.Keys {
		pair := []ir.Expr{k, e.Values[i]}
		parts := make([]*node, len(pair))
		for j, x := range pair {
			if i == 0 && isCopy(x.Type()) {
				parts[j] = b.typed(x)
			} else {
				parts[j] = b.owned(x)
			}
		}
		list.kids = append(list.kids, &node{shape: tuple, prec: precAtom, kids: parts})
	}
	return callOf("BTreeMap::from", list)
}

func (b *body) newSet(e *ir.NewSet) *node {
	b.setted = true
	if l, ok := e.X.(*ir.ListValue); ok && b.temps[e.X] == nil {
		if len(l.Items) == 0 {
			return callOf("BTreeSet::<" + b.typeName(*e.T.Elem) + ">::new")
		}
		return callOf("BTreeSet::from", &node{shape: array, text: "[", prec: precAtom, kids: b.items(l)})
	}
	return b.gathered(e.X, "BTreeSet<_>")
}

// gathered collects the items of a list or set.
func (b *body) gathered(e ir.Expr, into string) *node {
	collect := "collect::<" + into + ">"
	x, f := b.natural(e)
	// Collecting twice would be a needless collect.
	if x.shape == chain && x.links[len(x.links)-1].name == "collect::<Vec<_>>" && !x.links[len(x.links)-1].try {
		out := *x
		out.links = slices.Clone(x.links)
		out.links[len(out.links)-1].name = collect
		return &out
	}
	if f == temp {
		return method(method(receiver(x), "into_iter"), collect)
	}
	return method(method(method(receiver(x), "iter"), copying(*e.Type().Elem)), collect)
}

func copying(t ir.Type) string {
	if t.Kind == ir.String {
		return "cloned"
	}
	return "copied"
}

// For literals whose type nothing else fixes.
func (b *body) typed(e ir.Expr) *node {
	if b.temps[e] != nil {
		return b.value(e)
	}
	switch c := e.(type) {
	case *ir.Const:
		if c.T.Kind.Numeric() {
			return b.constant(c, true)
		}
	case *ir.Cond:
		if isCopy(c.Type()) {
			return b.choose(b.value(c.If), b.typed(c.Then), b.typed(c.Else))
		}
	}
	return b.value(e)
}

// wide reports a literal that i32, Rust's fallback, cannot hold.
func wide(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const:
		switch v := e.Value.(type) {
		case int64:
			return e.T.Kind != ir.Index && (v < math.MinInt32 || v > math.MaxInt32)
		case uint64:
			return v > math.MaxInt32
		}
	case *ir.Cond:
		return wide(e.Then) || wide(e.Else)
	}
	return false
}

// discard evaluates a condition whose branches agree.
func (b *body) discard(cond *node) { b.statement("let _ =", cond, ";") }

func (b *body) choose(cond, then, other *node) *node {
	if then.flat() == other.flat() {
		b.discard(cond)
		// A lone vec! read as a slice is useless_vec.
		if then.shape == array && then.text == "vec![" {
			return method(&node{shape: array, text: "[", prec: precAtom, kids: then.kids}, "to_vec")
		}
		return then
	}
	switch then.flat() + " " + other.flat() {
	case "true false":
		return cond
	case "false true":
		return negate(cond)
	}
	// Clippy rejects equal neighbors in an else-if chain.
	nested := other.shape == choice && other.kids[1].flat() == then.flat()
	return &node{shape: choice, prec: precOr, kids: []*node{cond, then, other}, nested: nested}
}

func negate(x *node) *node {
	if x.shape == chain && x.links[len(x.links)-1].name == "is_some" {
		links := slices.Clone(x.links)
		links[len(links)-1].name = "is_none"
		return &node{shape: chain, prec: precAtom, kids: x.kids, links: links}
	}
	if x.shape == prefix && x.text == "!" {
		if inner := x.kids[0]; inner.shape == paren {
			return inner.kids[0]
		}
		return x.kids[0]
	}
	return unary("!", atLeast(x, precUnary))
}

var limits = map[ir.Kind][2]int64{
	ir.Int32: {math.MinInt32, math.MaxInt32},
	ir.Int64: {math.MinInt64, math.MaxInt64},
}

func (b *body) constant(c *ir.Const, suffixed bool) *node {
	if c.Named != nil {
		b.named[c.Named] = true
		return leaf(b.consts[c.Named])
	}
	k := c.T.Kind
	suffixed = suffixed || b.typing > 0
	suffix := func(s string) string {
		if suffixed && k != ir.Index {
			return s + "_" + typeName(k)
		}
		return s
	}
	switch v := c.Value.(type) {
	case int64:
		if l, ok := limits[k]; ok && (v == l[0] || v == l[1]) {
			if v == l[0] {
				return leaf(typeName(k) + "::MIN")
			}
			return leaf(typeName(k) + "::MAX")
		}
		x := leaf(suffix(strconv.FormatInt(v, 10)))
		if v < 0 {
			x.prec = precUnary
		}
		return x
	case uint64:
		if k == ir.Uint32 && v == math.MaxUint32 || k == ir.Uint64 && v == math.MaxUint64 {
			return leaf(typeName(k) + "::MAX")
		}
		return leaf(suffix(strconv.FormatUint(v, 10)))
	case float64:
		return b.float(k, v, suffixed)
	case bool:
		return leaf(strconv.FormatBool(v))
	case string:
		return leaf(quote(v))
	case []byte:
		return leaf(quoteBytes(v))
	}
	panic(fmt.Sprintf("rust: constant %T", c.Value))
}

// Constants clippy expects to be written by name.
var named = []float64{math.Pi, math.E, math.Ln2, math.Ln10, math.Log2E, math.Log10E, math.Sqrt2, 1 / math.Sqrt2, math.Log10(2), math.Log2(10)}

func (b *body) float(k ir.Kind, v float64, suffixed bool) *node {
	name := typeName(k)
	switch {
	case math.IsNaN(v):
		return leaf(name + "::NAN")
	case math.IsInf(v, 1):
		return leaf(name + "::INFINITY")
	case math.IsInf(v, -1):
		return leaf(name + "::NEG_INFINITY")
	}
	s := floatText(k, v)
	if nearNamed(v) {
		b.allow("clippy::approx_constant")
	}
	if suffixed {
		s += "_" + name
	}
	x := leaf(s)
	if math.Signbit(v) {
		x.prec = precUnary
	}
	return x
}

func nearNamed(v float64) bool {
	a := math.Abs(v)
	return a > 2e-1 && slices.ContainsFunc(named, func(c float64) bool { return math.Abs(a-c) < 5e-3 })
}

func floatText(k ir.Kind, v float64) string {
	format := byte('f')
	if a := math.Abs(v); a != 0 && (a < 1e-5 || a >= 1e16) {
		format = 'e'
	}
	s := strconv.FormatFloat(v, format, -1, k.Bits())
	if format == 'e' {
		s = strings.Replace(s, "e+", "e", 1)
		s = strings.Replace(s, "e-0", "e-", 1)
	} else if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func escape(out *strings.Builder, r rune) {
	switch r {
	case '"', '\\':
		out.WriteByte('\\')
		out.WriteRune(r)
	case '\n':
		out.WriteString(`\n`)
	case '\r':
		out.WriteString(`\r`)
	case '\t':
		out.WriteString(`\t`)
	default:
		if unicode.IsPrint(r) {
			out.WriteRune(r)
			return
		}
		fmt.Fprintf(out, `\u{%x}`, r)
	}
}

func quote(s string) string {
	var out strings.Builder
	out.WriteByte('"')
	for i, r := range s {
		if r == 0 {
			out.WriteString(null(s[i+1:]))
			continue
		}
		escape(&out, r)
	}
	out.WriteByte('"')
	return out.String()
}

// Clippy reads \0 before a digit as octal.
func null(rest string) string {
	if rest != "" && rest[0] >= '0' && rest[0] <= '7' {
		return `\x00`
	}
	return `\0`
}

func quoteBytes(v []byte) string {
	var out strings.Builder
	out.WriteString(`b"`)
	for i, c := range v {
		if c == 0 {
			out.WriteString(null(string(v[i+1:])))
			continue
		}
		if c >= 0x80 || c < 0x20 && c != '\n' && c != '\r' && c != '\t' || c == 0x7f {
			fmt.Fprintf(&out, `\x%02x`, c)
			continue
		}
		escape(&out, rune(c))
	}
	out.WriteByte('"')
	return out.String()
}

// natural is e in whatever form is cheapest.
func (b *body) natural(e ir.Expr) (*node, form) {
	if name, ok := b.temps[e]; ok {
		if isCopy(e.Type()) {
			return leaf(name.name), scalar
		}
		return leaf(name.name), name.form
	}
	switch e.(type) {
	case *ir.Unary, *ir.Binary:
		if emit.Literal(e) {
			b.typing++
			defer func() { b.typing-- }()
		}
	}
	held := func(f form) form {
		if isCopy(e.Type()) {
			return scalar
		}
		return f
	}
	switch e := e.(type) {
	case *ir.Const:
		return b.constant(e, false), held(constantForm(e.T.Kind))
	case *ir.Ref:
		v := b.vars[e.Var]
		return leaf(v.name), v.form
	case *ir.Select:
		x := field(receiver(b.value(e.X)), b.fields[e.Field])
		switch {
		case !e.Field.Optional:
			return x, held(place)
		case e.Type().Kind == ir.String:
			return method(method(x, "as_deref"), "unwrap_or_default"), ref
		}
		return method(x, "unwrap_or_default"), scalar
	case *ir.ListValue:
		if len(e.Items) == 0 {
			return callOf("Vec::<" + b.typeName(*e.T.Elem) + ">::new"), temp
		}
		return &node{shape: array, text: "vec![", prec: precAtom, kids: b.items(e)}, temp
	case *ir.MapValue:
		return b.mapValue(e), temp
	case *ir.NewRecord:
		fields := make([]*node, len(e.Fields))
		for i, f := range e.Message.Fields {
			value := leaf("None")
			if x := e.Fields[i]; x != nil {
				value = b.owned(x)
				if f.Optional {
					value = callOf("Some", value)
				}
			}
			if e.Message.Results {
				fields[i] = value
				continue
			}
			fields[i] = initialize(b.fields[f], value)
		}
		if e.Message.Results {
			return tupleOf(fields), temp
		}
		return structOf(b.types[e.Message], fields), temp
	case *ir.Has:
		return method(field(receiver(b.value(e.X)), b.fields[e.Field]), "is_some"), scalar
	case *ir.Len:
		return method(receiver(b.sized(e.X)), "len"), scalar
	case *ir.NewSet:
		return b.newSet(e), temp
	case *ir.SortedKeys:
		// B-trees are already in order.
		if e.X.Type().Kind == ir.Set {
			return b.gathered(e.X, "Vec<_>"), temp
		}
		keys := method(method(receiver(b.value(e.X)), "keys"), copying(*e.X.Type().Key))
		return method(keys, "collect::<Vec<_>>"), temp
	case *ir.HasKey:
		test := "contains_key"
		if e.X.Type().Kind == ir.Set {
			test = "contains"
		}
		return method(receiver(b.value(e.X)), test, b.key(e.Key)), scalar
	case *ir.Lookup:
		return b.lookup(e)
	case *ir.RuneCount:
		return method(method(receiver(b.value(e.X)), "chars"), "count"), scalar
	case *ir.At:
		if item, ok := b.element(e); ok {
			return leaf(item.name), item.form
		}
		x := atLeast(b.value(e.X), precAtom)
		return &node{shape: index, prec: precAtom, kids: []*node{x, b.value(e.Index)}}, held(place)
	case *ir.CheckedAt:
		b.helpers[helperOf(e)] = true
		b.errors[ir.IndexOutOfRange] = true
		x := try(callOf(helperOf(e), b.coerced(e.X), b.value(e.Index)))
		switch {
		case isCopy(e.Type()):
			return unary("*", x), scalar
		case e.Type().Kind == ir.Record:
			return x, ref
		}
		return x, refOwned
	case *ir.IndexToInt64:
		return b.as(b.value(e.X), "i64"), scalar
	case *ir.Count:
		if e.Checked {
			b.helpers["range_len"] = true
			b.errors[ir.RangeOutOfBounds] = true
			return try(callOf("range_len", b.value(e.X))), scalar
		}
		return b.as(b.value(e.X), "usize"), scalar
	case *ir.Convert:
		return b.convert(e)
	case *ir.Unary:
		return b.unary(e), scalar
	case *ir.Binary:
		if k := e.X.Type().Kind; e.Op == ir.Add && (k == ir.Bytes || k == ir.String || k == ir.List) {
			return b.concat(e), temp
		}
		return b.binary(e), scalar
	case *ir.Cond:
		if wide(e) {
			return b.typed(e), scalar
		}
		if isCopy(e.Type()) {
			return b.choose(b.value(e.If), b.value(e.Then), b.value(e.Else)), scalar
		}
		if b.borrowable(e) {
			return b.borrowed(e), ref
		}
		return b.owned(e), temp
	case *ir.Call:
		if slices.Contains(stringLibrary, e.Func) {
			return b.stringCall(e)
		}
		return b.library(e), scalar
	case *ir.Clone:
		return b.owned(e.X), temp
	case *ir.FuncCall:
		return b.funcCall(e), held(temp)
	}
	panic(fmt.Sprintf("rust: expression %T", e))
}

// key is a reference to a map key.
func (b *body) key(e ir.Expr) *node {
	if !isCopy(e.Type()) {
		return b.coerced(e)
	}
	x := b.value(e)
	if x.shape == prefix && x.text == "*" {
		return x.kids[0]
	}
	return borrow(x)
}

func (b *body) lookup(e *ir.Lookup) (*node, form) {
	x := receiver(b.value(e.X))
	key := b.key(e.Key)
	copied := isCopy(e.Type())
	if !e.Checked {
		out := &node{shape: index, prec: precAtom, kids: []*node{x, key}}
		if copied {
			return out, scalar
		}
		return out, place
	}
	out := method(x, "get", key)
	if copied {
		out = method(out, "copied")
	}
	b.errors[ir.KeyNotFound] = true
	out = try(method(out, "ok_or", leaf("Error::"+variants[ir.KeyNotFound])))
	switch {
	case copied:
		return out, scalar
	case e.Type().Kind == ir.Record:
		return out, ref
	}
	return out, refOwned
}

func (b *body) funcCall(e *ir.FuncCall) *node {
	args := make([]*node, len(e.Args))
	for i, a := range e.Args {
		args[i] = b.coerced(a)
	}
	x := callOf(b.funcs[e.Func], args...)
	if e.Func.Fails {
		return try(x)
	}
	return x
}

func constantForm(k ir.Kind) form {
	if k == ir.Bytes {
		return literal
	}
	return ref
}

// A string already knows its byte length.
func (b *body) sized(e ir.Expr) *node {
	if c, ok := e.(*ir.Convert); ok && c.To == ir.Bytes && b.temps[e] == nil {
		return b.value(c.X)
	}
	return b.value(e)
}

func (b *body) as(x *node, to string) *node {
	return &node{shape: cast, text: to, prec: precCast, kids: []*node{atLeast(x, precCast)}}
}

func lossless(from, to ir.Kind) bool {
	switch {
	case from.Integer() && to.Integer():
		return to.Bits() > from.Bits() && (from.Unsigned() || to.Signed())
	case from.Integer() && to.Float():
		return from.Bits() <= 16 || from.Bits() == 32 && to == ir.Float64
	}
	return from == ir.Float32 && to == ir.Float64
}

func (b *body) convert(e *ir.Convert) (*node, form) {
	switch e.To {
	case ir.String:
		b.errors[ir.InvalidUTF8] = true
		x := method(callOf("String::from_utf8", b.owned(e.X)), "map_err", leaf("|_| Error::InvalidUtf8"))
		return try(x), temp
	case ir.Bytes:
		return method(receiver(b.value(e.X)), "as_bytes"), ref
	}
	source := e.X
	// An Index casts directly to any number.
	if size, ok := source.(*ir.IndexToInt64); ok && !e.Checked {
		source = size.X
	}
	from, to := source.Type().Kind, typeName(e.To)
	x := b.value(source)
	// Literals alone leave the source type open.
	if emit.Literal(source) {
		x = b.typed(source)
	}
	if e.Checked {
		b.errors[ir.ConversionOutOfRange] = true
		if from.Float() {
			b.helpers["to_"+to] = true
			if from == ir.Float32 {
				x = callOf("f64::from", x)
			}
			return try(callOf("to_"+to, x)), scalar
		}
		call := callOf(to+"::try_from", x)
		return try(method(call, "map_err", leaf("|_| Error::ConversionOutOfRange"))), scalar
	}
	if from != ir.Index && lossless(from, e.To) {
		return callOf(to+"::from", x), scalar
	}
	return b.as(x, to), scalar
}

func (b *body) checked(x *node, name string, kind ir.FailKind, args ...*node) *node {
	b.errors[kind] = true
	return try(method(method(receiver(x), name, args...), "ok_or", leaf("Error::"+variants[kind])))
}

func (b *body) unary(e *ir.Unary) *node {
	if e.Op == ir.Not {
		if c, ok := e.X.(*ir.Binary); ok && c.Op.Comparison() && c.Op > ir.Ne && c.X.Type().Kind.Float() {
			b.allow("clippy::neg_cmp_op_on_partial_ord")
		}
		return negate(b.value(e.X))
	}
	if e.Checked {
		return b.checked(b.typed(e.X), "checked_neg", ir.Overflow)
	}
	x := b.value(e.X)
	if strings.HasPrefix(x.flat(), "-") {
		return unary("-", &node{shape: paren, prec: precAtom, kids: []*node{x}})
	}
	return unary("-", atLeast(x, precUnary))
}

func (b *body) concat(e *ir.Binary) *node {
	var parts []ir.Expr
	var flatten func(x ir.Expr)
	flatten = func(x ir.Expr) {
		if _, hoisted := b.temps[x]; !hoisted {
			if sum, ok := x.(*ir.Binary); ok && sum.Op == ir.Add {
				flatten(sum.X)
				flatten(sum.Y)
				return
			}
		}
		if x.Type().Kind == ir.List {
			x = emit.Uncloned(x)
			if l, ok := x.(*ir.ListValue); ok && len(l.Items) == 1 && !isCopy(*l.T.Elem) {
				b.allow("clippy::cloned_ref_to_slice_refs")
			}
		}
		parts = append(parts, x)
	}
	flatten(e)
	list := &node{shape: array, text: "[", prec: precAtom}
	for i, p := range parts {
		// The first part fixes the element type as a slice.
		if i == 0 {
			list.kids = append(list.kids, b.borrowed(p))
		} else {
			list.kids = append(list.kids, b.coerced(p))
		}
	}
	return method(list, "concat")
}

var operators = map[ir.BinaryOp]struct {
	text string
	prec int
}{
	ir.Add: {"+", precAdd}, ir.Sub: {"-", precAdd}, ir.Mul: {"*", precMul}, ir.Div: {"/", precMul}, ir.Rem: {"%", precMul},
	ir.Eq: {"==", precCompare}, ir.Ne: {"!=", precCompare}, ir.Lt: {"<", precCompare}, ir.Le: {"<=", precCompare},
	ir.Gt: {">", precCompare}, ir.Ge: {">=", precCompare}, ir.And: {"&&", precAnd}, ir.Or: {"||", precOr},
}

var checkedNames = map[ir.BinaryOp]string{ir.Add: "checked_add", ir.Sub: "checked_sub", ir.Mul: "checked_mul", ir.Div: "checked_div", ir.Rem: "checked_rem"}

func (b *body) emptiness(e *ir.Binary) (*node, bool) {
	x, y, op := e.X, e.Y, e.Op
	if _, ok := x.(*ir.Const); ok {
		x, y = y, x
		op = mirrored[op]
	}
	var sized ir.Expr
	switch size := x.(type) {
	case *ir.Len:
		sized = size.X
	case *ir.RuneCount:
		sized = size.X
	}
	c, constant := y.(*ir.Const)
	if sized == nil || !constant || b.temps[x] != nil {
		return nil, false
	}
	n, _ := c.Value.(int64)
	var empty bool
	switch {
	case n == 0 && (op == ir.Eq || op == ir.Le), n == 1 && op == ir.Lt:
		empty = true
	case n == 0 && (op == ir.Ne || op == ir.Gt), n == 1 && op == ir.Ge:
	default:
		return nil, false
	}
	out := b.isEmpty(b.sized(sized), sized)
	if empty {
		return out, true
	}
	return negate(out), true
}

func (b *body) isEmpty(x *node, e ir.Expr) *node {
	if b.evaluable(e) {
		b.allow("clippy::const_is_empty")
	}
	return method(receiver(x), "is_empty")
}

func (b *body) evaluable(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const:
		return !e.T.Kind.Numeric() && e.T.Kind != ir.Bool
	case *ir.Ref:
		return b.constants[e.Var]
	case *ir.Convert:
		return e.To == ir.Bytes && b.evaluable(e.X)
	}
	return false
}

func extreme(e ir.Expr) bool {
	c, ok := e.(*ir.Const)
	if !ok {
		return false
	}
	k := c.T.Kind
	switch v := c.Value.(type) {
	case int64:
		if k == ir.Index {
			return v == 0
		}
		return k.Integer() && (v == -1<<(k.Bits()-1) || v == 1<<(k.Bits()-1)-1)
	case uint64:
		return v == 0 || v == math.MaxUint64>>(64-k.Bits())
	}
	return false
}

func (b *body) binary(e *ir.Binary) *node {
	k := e.X.Type().Kind
	op := operators[e.Op]
	if e.Checked {
		if k.Signed() && (e.Op == ir.Div || e.Op == ir.Rem) {
			name, kind := "div_"+typeName(k), ir.DivisionByZero
			if e.Op == ir.Rem {
				name, kind = "rem_"+typeName(k), ir.ModulusByZero
			}
			b.helpers[name] = true
			b.errors[kind], b.errors[ir.Overflow] = true, true
			return try(callOf(name, b.value(e.X), b.value(e.Y)))
		}
		kind := ir.Overflow
		switch e.Op {
		case ir.Div:
			kind = ir.DivisionByZero
		case ir.Rem:
			kind = ir.ModulusByZero
		}
		return b.checked(b.typed(e.X), checkedNames[e.Op], kind, b.value(e.Y))
	}
	if e.Op.Comparison() {
		if x, ok := b.emptiness(e); ok {
			return x
		}
		if isNaN(e.X) || isNaN(e.Y) {
			b.allow("invalid_nan_comparisons")
		}
		if absurd(e) {
			b.allow("unused_comparisons")
			b.allow("clippy::absurd_extreme_comparisons")
		}
		if c, ok := e.Y.(*ir.Const); ok && k == ir.Bool && b.temps[e.X] == nil {
			x := b.value(e.X)
			if c.Value.(bool) == (e.Op == ir.Eq) {
				return x
			}
			return negate(x)
		}
	}
	if x, ok := b.contains(e); ok {
		return x
	}
	if !e.Checked && k.Integer() {
		b.trivia(e)
	}
	if (e.Op == ir.And || e.Op == ir.Or) && sameOperands(e.X, e.Y) {
		b.allow("clippy::double_comparisons")
	}
	if (k == ir.String || k == ir.Bytes) && (e.Op == ir.Eq || e.Op == ir.Ne) {
		x, y := e.X, e.Y
		if _, ok := x.(*ir.Const); ok {
			x, y = y, x
		}
		if c, ok := y.(*ir.Const); ok && emptyConstant(c) {
			out := b.isEmpty(b.value(x), x)
			if e.Op == ir.Eq {
				return out
			}
			return negate(out)
		}
	}
	var x, y *node
	if (k == ir.String || k == ir.Bytes) && e.Op.Comparison() {
		xn, xf := b.natural(e.X)
		yn, yf := b.natural(e.Y)
		if xf == yf && xf != literal {
			x, y = xn, yn
		} else {
			x, y = b.borrowed(e.X), b.borrowed(e.Y)
		}
	} else {
		x, y = b.value(e.X), b.value(e.Y)
	}
	if e.Op.Comparison() && x.flat() == y.flat() {
		if k.Float() && e.Op <= ir.Ne {
			out := method(receiver(x), "is_nan")
			if e.Op == ir.Eq {
				return negate(out)
			}
			return out
		}
		b.allow("clippy::eq_op")
	}
	left, right := op.prec, op.prec+1
	switch {
	case e.Op.Comparison():
		left = op.prec + 1
	case e.Op == ir.And || e.Op == ir.Or:
		// Lazy operands cannot fail; regrouping is safe.
		right = op.prec
	case x.flat() == y.flat() && (e.Op == ir.Sub || e.Op == ir.Div || e.Op == ir.Rem):
		b.allow("clippy::eq_op")
	}
	x, y = atLeast(x, left), atLeast(y, right)
	// A cast before < reads as the start of generics.
	if e.Op == ir.Lt || e.Op == ir.Le {
		if endsInCast(x) {
			x = &node{shape: paren, prec: precAtom, kids: []*node{x}}
		}
	}
	return &node{shape: binary, text: op.text, prec: op.prec, kids: []*node{x, y}}
}

func endsInCast(x *node) bool {
	switch x.shape {
	case cast:
		return true
	case binary:
		return endsInCast(x.kids[1])
	}
	return false
}

func (b *body) library(c *ir.Call) *node {
	switch c.Func {
	case ir.Sqrt:
		return method(receiver(b.typed(c.Args[0])), "sqrt")
	case ir.Abs:
		if c.Checked {
			return b.checked(b.typed(c.Args[0]), "checked_abs", ir.Overflow)
		}
		return method(receiver(b.typed(c.Args[0])), "abs")
	}
	name := "min"
	if c.Func == ir.Greatest {
		name = "max"
	}
	_, first := c.Args[0].(*ir.Const)
	_, second := c.Args[1].(*ir.Const)
	if c.Checked {
		b.helpers[helperOf(c)] = true
		b.errors[ir.NaNComparison] = true
		x := b.value(c.Args[0])
		if first && second {
			x = b.typed(c.Args[0])
		}
		return try(callOf(helperOf(c), x, b.value(c.Args[1])))
	}
	if first && second || extreme(c.Args[0]) || extreme(c.Args[1]) {
		b.allow("clippy::unnecessary_min_or_max")
	}
	if inner, ok := c.Args[0].(*ir.Call); ok && (inner.Func == ir.Least || inner.Func == ir.Greatest) && inner.Func != c.Func {
		b.allow("clippy::manual_clamp")
	}
	// Ord::min and Ord::max do not dereference their receiver.
	return method(atLeast(b.typed(c.Args[0]), precAtom), name, b.value(c.Args[1]))
}

func emptyConstant(c *ir.Const) bool {
	switch v := c.Value.(type) {
	case string:
		return v == ""
	case []byte:
		return len(v) == 0
	}
	return false
}

func sameOperands(x, y ir.Expr) bool {
	a, aok := x.(*ir.Binary)
	b, bok := y.(*ir.Binary)
	return aok && bok && a.Op.Comparison() && b.Op.Comparison() && emit.SameRead(a.X, b.X) && emit.SameRead(a.Y, b.Y)
}

func (b *body) trivia(e *ir.Binary) {
	is := func(x ir.Expr, n int64) bool {
		c, ok := x.(*ir.Const)
		return ok && (c.Value == n || c.Value == uint64(n))
	}
	switch e.Op {
	case ir.Add, ir.Sub:
		if is(e.Y, 0) || e.Op == ir.Add && is(e.X, 0) {
			b.allow("clippy::identity_op")
		}
	case ir.Mul, ir.Div:
		if is(e.Y, 1) || e.Op == ir.Mul && is(e.X, 1) {
			b.allow("clippy::identity_op")
		}
		if is(e.X, 0) || e.Op == ir.Mul && is(e.Y, 0) {
			b.allow("clippy::erasing_op")
		}
	case ir.Rem:
		if is(e.Y, 1) {
			b.allow("clippy::modulo_one")
		}
	}
}

var mirrored = map[ir.BinaryOp]ir.BinaryOp{ir.Eq: ir.Eq, ir.Ne: ir.Ne, ir.Lt: ir.Gt, ir.Gt: ir.Lt, ir.Le: ir.Ge, ir.Ge: ir.Le}

type limit struct {
	x     *ir.Ref
	value *ir.Const
	op    ir.BinaryOp
}

func limitOf(e ir.Expr) (limit, bool) {
	c, ok := e.(*ir.Binary)
	if !ok || c.Op < ir.Lt || c.Op > ir.Ge || !c.X.Type().Kind.Numeric() {
		return limit{}, false
	}
	x, y, op := c.X, c.Y, c.Op
	if _, ok := x.(*ir.Const); ok {
		x, y, op = y, x, mirrored[op]
	}
	ref, rok := x.(*ir.Ref)
	value, cok := y.(*ir.Const)
	return limit{ref, value, op}, rok && cok
}

func span(op ir.BinaryOp, a, b ir.Expr) (low, high limit, ok bool) {
	low, lok := limitOf(a)
	high, hok := limitOf(b)
	if !lok || !hok || low.x.Var != high.x.Var {
		return low, high, false
	}
	upper := func(l limit) bool { return l.op == ir.Lt || l.op == ir.Le }
	// Under Or the bounds exclude, so their directions swap.
	if upper(low) == (op == ir.And) {
		low, high = high, low
	}
	return low, high, upper(low) != upper(high)
}

func (b *body) contains(e *ir.Binary) (*node, bool) {
	if e.Op != ir.And && e.Op != ir.Or {
		return nil, false
	}
	low, high, ok := span(e.Op, e.X, e.Y)
	// The range includes its start and may include its end.
	included := map[ir.BinaryOp]ir.BinaryOp{ir.And: ir.Ge, ir.Or: ir.Lt}
	// A negated range would accept NaN.
	if ok && e.Op == ir.Or && low.x.Var.Type.Kind.Float() {
		b.allow("clippy::manual_range_contains")
		return nil, false
	}
	if !ok || low.op != included[e.Op] {
		if inner, same := e.X.(*ir.Binary); ok || same && inner.Op == e.Op && paired(e.Op, inner.Y, e.Y) {
			b.allow("clippy::manual_range_contains")
		}
		return nil, false
	}
	dots := ".."
	if high.op == ir.Le || high.op == ir.Gt {
		dots = "..="
	}
	bounds := leaf("(" + b.value(low.value).flat() + dots + b.value(high.value).flat() + ")")
	test := method(bounds, "contains", borrow(b.value(low.x)))
	if extreme(low.value) || extreme(high.value) {
		b.allow("unused_comparisons")
	}
	if e.Op == ir.Or {
		return negate(test), true
	}
	return test, true
}

func paired(op ir.BinaryOp, a, b ir.Expr) bool {
	_, _, ok := span(op, a, b)
	return ok
}

// clippy rejects comparisons that are always decided.
func absurd(e *ir.Binary) bool {
	op, x := e.Op, e.Y
	if extreme(e.X) {
		op, x = mirrored[op], e.X
	}
	if op <= ir.Ne || !extreme(x) {
		return false
	}
	c := x.(*ir.Const)
	v, signed := c.Value.(int64)
	least := c.Value == uint64(0) || signed && (v < 0 && c.T.Kind != ir.Index || v == 0 && c.T.Kind == ir.Index)
	if least {
		return op != ir.Gt
	}
	return op != ir.Lt
}

func isNaN(e ir.Expr) bool {
	c, ok := e.(*ir.Const)
	if !ok {
		return false
	}
	v, ok := c.Value.(float64)
	return ok && math.IsNaN(v)
}
