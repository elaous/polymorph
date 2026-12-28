package golang

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

const (
	precOr = iota + 1
	precAnd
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
	ir.Gt: {">", precCompare}, ir.Ge: {">=", precCompare}, ir.And: {"&&", precAnd}, ir.Or: {"||", precOr},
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

// typed prints e where its type cannot come from the context.
func (b *body) typed(e ir.Expr) string {
	s := b.expr(e)
	if !untyped(e) {
		return s
	}
	switch k := e.Type().Kind; {
	case k == ir.Index, k == ir.Bool, k == ir.String, k == ir.Bytes, strings.HasPrefix(s, "float32("):
		return s
	case k == ir.Float64:
		return s
	default:
		return k.String() + "(" + s + ")"
	}
}

// untyped reports an expression that Go reads as an untyped constant.
func untyped(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const:
		return e.Named == nil
	case *ir.Unary:
		return !e.Checked && untyped(e.X)
	case *ir.Binary:
		return !e.Checked && !e.Op.Comparison() && untyped(e.X) && untyped(e.Y)
	}
	return false
}

// inferred prints an argument that decides the type of a generic helper.
func (b *body) inferred(x ir.Expr, rest ...ir.Expr) string {
	if slices.ContainsFunc(rest, func(e ir.Expr) bool { return !untyped(e) }) {
		return b.expr(x)
	}
	return b.typed(x)
}

func (b *body) constant(c *ir.Const) (string, int) {
	if c.Named != nil {
		b.named[c.Named] = true
		return b.consts[c.Named], precAtom
	}
	switch v := c.Value.(type) {
	case int64:
		if c.T.Kind == ir.Int64 && v == math.MinInt64 {
			b.imports["math"] = true
			return "math.MinInt64", precAtom
		}
		s := strconv.FormatInt(v, 10)
		if v < 0 {
			return s, precUnary
		}
		return s, precAtom
	case uint64:
		return strconv.FormatUint(v, 10), precAtom
	case float64:
		return b.float(c.T.Kind, v)
	case bool:
		return strconv.FormatBool(v), precAtom
	case string:
		return strconv.Quote(v), precAtom
	case []byte:
		if utf8.Valid(v) {
			return "[]byte(" + strconv.Quote(string(v)) + ")", precAtom
		}
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = fmt.Sprintf("0x%02x", x)
		}
		return "[]byte{" + strings.Join(parts, ", ") + "}", precAtom
	}
	panic(fmt.Sprintf("golang: constant %T", c.Value))
}

func (b *body) float(k ir.Kind, v float64) (string, int) {
	var special string
	switch {
	case math.IsNaN(v):
		special = "math.NaN()"
	case math.IsInf(v, 1):
		special = "math.Inf(1)"
	case math.IsInf(v, -1):
		special = "math.Inf(-1)"
	case v == 0 && math.Signbit(v):
		special = "math.Copysign(0, -1)"
	}
	if special != "" {
		b.imports["math"] = true
		if k == ir.Float32 {
			return "float32(" + special + ")", precAtom
		}
		return special, precAtom
	}
	s := strconv.FormatFloat(v, 'g', -1, k.Bits())
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	if v < 0 {
		return s, precUnary
	}
	return s, precAtom
}

func (b *body) print(e ir.Expr) (string, int) {
	if ir.Failure(e) != ir.NoFailure {
		return b.hoist(e), precAtom
	}
	switch e := e.(type) {
	case *ir.Const:
		return b.constant(e)
	case *ir.Ref:
		return b.vars[e.Var], precAtom
	case *ir.Select:
		field := b.operand(e.X, precAtom) + "." + b.fields[e.Field]
		if e.Field.Optional {
			return b.helper("orZero") + "(" + field + ")", precAtom
		}
		return field, precAtom
	case *ir.Has:
		return b.operand(e.X, precAtom) + "." + b.fields[e.Field] + " != nil", precCompare
	case *ir.NewRecord:
		var fields []string
		for i, f := range e.Message.Fields {
			if e.Fields[i] == nil {
				continue
			}
			var value string
			if f.Optional {
				value = b.helper("ref") + "(" + b.typed(e.Fields[i]) + ")"
			} else {
				value = b.expr(e.Fields[i])
			}
			fields = append(fields, b.fields[f]+": "+value)
		}
		return b.types[e.Message] + "{" + strings.Join(fields, ", ") + "}", precAtom
	case *ir.ListValue:
		items := make([]string, len(e.Items))
		for i, x := range e.Items {
			items[i] = b.expr(x)
		}
		return b.typeName(e.T) + "{" + strings.Join(items, ", ") + "}", precAtom
	case *ir.MapValue:
		entries := make([]string, len(e.Keys))
		for i, k := range e.Keys {
			key := b.expr(k)
			entries[i] = key + ": " + b.expr(e.Values[i])
		}
		return b.typeName(e.T) + "{" + strings.Join(entries, ", ") + "}", precAtom
	case *ir.NewSet:
		return b.helper("toSet") + "(" + b.expr(e.X) + ")", precAtom
	case *ir.SortedKeys:
		return b.helper("sortedKeys") + "(" + b.expr(e.X) + ")", precAtom
	case *ir.HasKey:
		key := b.expr(e.Key)
		return b.helper("hasKey") + "(" + b.expr(e.X) + ", " + key + ")", precAtom
	case *ir.Lookup:
		if e.Checked {
			panic("golang: a checked lookup is hoisted")
		}
		return b.operand(e.X, precAtom) + "[" + b.expr(e.Key) + "]", precAtom
	case *ir.Len:
		return "len(" + b.expr(e.X) + ")", precAtom
	case *ir.RuneCount:
		b.imports["unicode/utf8"] = true
		return "utf8.RuneCountInString(" + b.expr(e.X) + ")", precAtom
	case *ir.At:
		x := b.operand(e.X, precAtom)
		return x + "[" + b.expr(e.Index) + "]", precAtom
	case *ir.IndexToInt64:
		return "int64(" + b.expr(e.X) + ")", precAtom
	case *ir.Count:
		return "int(" + b.expr(e.X) + ")", precAtom
	case *ir.Convert:
		from := e.X
		if size, ok := from.(*ir.IndexToInt64); ok {
			from = size.X
		}
		x := b.expr(from)
		return b.typeName(e.Type()) + "(" + x + ")", precAtom
	case *ir.Unary:
		if has, ok := e.X.(*ir.Has); ok && e.Op == ir.Not {
			return b.operand(has.X, precAtom) + "." + b.fields[has.Field] + " == nil", precCompare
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
		return "-" + x, precUnary
	case *ir.Binary:
		return b.binary(e)
	case *ir.Cond:
		return b.temp("result", e), precAtom
	case *ir.Call:
		return library[e.Func](b, e)
	case *ir.FuncCall:
		return b.funcCall(e), precAtom
	case *ir.Clone:
		if e.Type().Kind == ir.Bytes {
			b.imports["bytes"] = true
			return "bytes.Clone(" + b.expr(e.X) + ")", precAtom
		}
		if k := e.Type().Kind; k == ir.Map || k == ir.Set {
			b.imports["maps"] = true
			return "maps.Clone(" + b.expr(e.X) + ")", precAtom
		}
		b.imports["slices"] = true
		return "slices.Clone(" + b.expr(e.X) + ")", precAtom
	}
	panic(fmt.Sprintf("golang: expression %T", e))
}

func (b *body) binary(e *ir.Binary) (string, int) {
	k := e.X.Type().Kind
	op := operators[e.Op]
	if k == ir.List {
		var parts []string
		for _, p := range emit.Joined(e) {
			parts = append(parts, b.expr(emit.Uncloned(p)))
		}
		return b.helper("join") + "(" + strings.Join(parts, ", ") + ")", precAtom
	}
	if k == ir.Bytes {
		x, y := b.expr(e.X), b.expr(e.Y)
		if e.Op == ir.Add {
			b.helpers["concat"] = true
			return "concat(" + x + ", " + y + ")", precAtom
		}
		b.imports["bytes"] = true
		switch e.Op {
		case ir.Eq:
			return "bytes.Equal(" + x + ", " + y + ")", precAtom
		case ir.Ne:
			return "!bytes.Equal(" + x + ", " + y + ")", precUnary
		}
		return "bytes.Compare(" + x + ", " + y + ") " + op.text + " 0", precCompare
	}
	left := op.prec
	// Chained comparisons read badly without parentheses.
	if op.prec == precCompare {
		left++
	}
	x := b.operand(e.X, left)
	var y string
	if c, ok := e.Y.(*ir.Const); ok && e.Op == ir.Div && k.Float() && c.Value.(float64) == 0 && !math.Signbit(c.Value.(float64)) {
		// Go rejects division by a constant zero.
		b.imports["math"] = true
		y = "math.Copysign(0, 1)"
		if k == ir.Float32 {
			y = "float32(" + y + ")"
		}
	} else if e.Op == ir.And || e.Op == ir.Or {
		// Lazy operands cannot fail; regrouping is safe.
		y = b.operand(e.Y, op.prec)
	} else {
		y = b.operand(e.Y, op.prec+1)
	}
	s := x + " " + op.text + " " + y
	// The conversion stops fused multiply-add.
	if e.Op == ir.Mul && k.Float() {
		return k.String() + "(" + s + ")", precAtom
	}
	return s, op.prec
}

// temp stores a value that Go cannot write as an expression.
func (b *body) temp(hint string, e *ir.Cond) string {
	v := &ir.Var{Name: hint, Type: e.Type()}
	b.let(&ir.Let{Var: v, Value: e})
	return b.vars[v]
}

var hints = map[ir.BinaryOp]string{ir.Add: "sum", ir.Sub: "diff", ir.Mul: "product", ir.Div: "quotient", ir.Rem: "remainder"}

// hoist evaluates a failing operation into a variable.
func (b *body) hoist(e ir.Expr) string {
	hint := "value"
	switch e := e.(type) {
	case *ir.CheckedAt:
		hint = "item"
	case *ir.Lookup:
		hint = "entry"
	case *ir.Count:
		hint = "n"
	case *ir.Binary:
		hint = hints[e.Op]
	case *ir.Unary:
		hint = "negated"
	case *ir.Call:
		hint = strings.TrimPrefix(e.Func, "math.")
		hint = map[string]string{"abs": "magnitude", "least": "smallest", "greatest": "largest"}[hint]
	case *ir.Convert:
		hint = "converted"
		if e.To == ir.String {
			hint = "text"
		}
	}
	call := b.call(e)
	name := b.names.Unique(hint)
	b.line("%s, err := %s", name, call)
	b.errScopes[len(b.errScopes)-1] = true
	b.check()
	return name
}
