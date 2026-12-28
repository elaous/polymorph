package lower

import (
	"math"

	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
)

// The builders decide whether an operation can fail and fold constants.

// constant also sees through the conversion of a named constant.
func constant(e ir.Expr) (ref.Val, bool) {
	switch e := e.(type) {
	case *ir.Const:
		return load.Value(e.T.Kind, e.Value), true
	case *ir.Convert:
		if isNamed(e.X) {
			v := load.Convert(e.To, load.Value(e.X.Type().Kind, e.X.(*ir.Const).Value))
			return v, !types.IsError(v)
		}
	}
	return nil, false
}

func isNamed(e ir.Expr) bool {
	c, ok := e.(*ir.Const)
	return ok && c.Named != nil
}

// keepsName reports a conversion that every target can write on the name.
func keepsName(x ir.Expr, to ir.Kind, value ref.Val) bool {
	from := x.Type().Kind
	if !isNamed(x) || !from.Numeric() || !to.Numeric() || from.Float() && to.Integer() {
		return false
	}
	f, ok := load.GoValue(value).(float64)
	// Go constants have no negative zero.
	return !ok || !math.IsInf(f, 0) && (f != 0 || !math.Signbit(f))
}

func boolConst(v bool) ir.Expr { return &ir.Const{T: ir.Scalar(ir.Bool), Value: v} }

// folded wraps the value of a constant expression.
func (l *lowerer) folded(t ir.Type, v ref.Val) ir.Expr {
	if types.IsError(v) {
		l.fail("constant expression always fails: %v", v)
	}
	return &ir.Const{T: t, Value: load.GoValue(v)}
}

func (l *lowerer) not(x ir.Expr) ir.Expr {
	switch x := x.(type) {
	case *ir.Const:
		return boolConst(!x.Value.(bool))
	case *ir.Unary:
		if x.Op == ir.Not {
			return x.X
		}
	case *ir.Binary:
		flip := map[ir.BinaryOp]ir.BinaryOp{ir.Eq: ir.Ne, ir.Ne: ir.Eq, ir.Lt: ir.Ge, ir.Ge: ir.Lt, ir.Gt: ir.Le, ir.Le: ir.Gt}
		// A size is never negative.
		if x.Op == ir.Gt && x.X.Type().Kind == ir.Index && isZero(x.Y) {
			return &ir.Binary{Op: ir.Eq, X: x.X, Y: x.Y}
		}
		op, ok := flip[x.Op]
		// NaN keeps float orderings from flipping.
		if ok && (x.Op <= ir.Ne || !x.X.Type().Kind.Float()) {
			return &ir.Binary{Op: op, X: x.X, Y: x.Y}
		}
	}
	return &ir.Unary{Op: ir.Not, X: x}
}

// deny is not, with the negation moved into && and ||.
func (l *lowerer) deny(x ir.Expr) ir.Expr {
	if b, ok := x.(*ir.Binary); ok && (b.Op == ir.And || b.Op == ir.Or) {
		op := ir.And
		if b.Op == ir.And {
			op = ir.Or
		}
		return &ir.Binary{Op: op, X: l.deny(b.X), Y: l.deny(b.Y)}
	}
	return l.not(x)
}

func isZero(e ir.Expr) bool {
	c, ok := e.(*ir.Const)
	return ok && c.Value == int64(0)
}

func (l *lowerer) negate(x ir.Expr) ir.Expr {
	if v, ok := constant(x); ok {
		return l.folded(x.Type(), v.(traits.Negater).Negate())
	}
	return &ir.Unary{Op: ir.Neg, X: x, Checked: x.Type().Kind.Signed() && l.hasMinimum(x)}
}

func (l *lowerer) arithmetic(op ir.BinaryOp, x, y ir.Expr) ir.Expr {
	k := x.Type().Kind
	if !k.Numeric() && !(op == ir.Add && (k == ir.Bytes || k == ir.String || k == ir.List)) {
		l.fail("arithmetic on %s is not supported", x.Type())
	}
	if k == ir.List {
		if !same(x.Type(), y.Type()) {
			l.fail("the elements of a list must have one type, found %s and %s", x.Type().Elem, y.Type().Elem)
		}
		return &ir.Binary{Op: op, X: l.owned(x), Y: l.owned(y)}
	}
	if k == ir.String {
		// Concatenation associates, so chains need no parentheses.
		if rest, ok := y.(*ir.Binary); ok {
			x, y = l.arithmetic(op, x, rest.X), rest.Y
		}
	}
	if a, ok := constant(x); ok {
		if b, ok := constant(y); ok {
			return l.folded(x.Type(), apply(op, a, b))
		}
	}
	checked := false
	if k.Integer() {
		switch op {
		case ir.Div, ir.Rem:
			checked = l.canDivideFail(x, y)
		default:
			checked = !combine(op, l.bounds(x), l.bounds(y)).within(rangeOf(k))
		}
	}
	return &ir.Binary{Op: op, X: x, Y: y, Checked: checked}
}

func apply(op ir.BinaryOp, a, b ref.Val) ref.Val {
	switch op {
	case ir.Add:
		return a.(traits.Adder).Add(b)
	case ir.Sub:
		return a.(traits.Subtractor).Subtract(b)
	case ir.Mul:
		return a.(traits.Multiplier).Multiply(b)
	case ir.Div:
		return a.(traits.Divider).Divide(b)
	}
	return a.(traits.Modder).Modulo(b)
}

func (l *lowerer) compare(op ir.BinaryOp, x, y ir.Expr) ir.Expr {
	k := x.Type().Kind
	ordered := k.Numeric() || k == ir.String || k == ir.Bytes
	if !ordered && !(k == ir.Bool && op <= ir.Ne) {
		l.fail("comparing %s values is not supported", x.Type())
	}
	if a, ok := constant(x); ok {
		if b, ok := constant(y); ok {
			return boolConst(holds(op, a, b))
		}
	}
	// Sizes and counters compare as Index, without conversions.
	ix, iy := asIndex(x), asIndex(y)
	switch {
	case ix != nil && iy != nil:
		x, y = ix, iy
	case ix != nil && smallConst(y):
		x, y = ix, &ir.Const{T: ir.Scalar(ir.Index), Value: y.(*ir.Const).Value}
	case iy != nil && smallConst(x):
		x, y = &ir.Const{T: ir.Scalar(ir.Index), Value: x.(*ir.Const).Value}, iy
	}
	return &ir.Binary{Op: op, X: x, Y: y}
}

func asIndex(e ir.Expr) ir.Expr {
	if c, ok := e.(*ir.IndexToInt64); ok {
		return c.X
	}
	return nil
}

// smallConst reports a literal that can take the Index type.
func smallConst(e ir.Expr) bool {
	c, ok := e.(*ir.Const)
	return ok && c.Named == nil && smallValue(c)
}

func smallValue(c *ir.Const) bool {
	v, ok := c.Value.(int64)
	return ok && v >= 0 && v <= math.MaxInt32
}

func holds(op ir.BinaryOp, a, b ref.Val) bool {
	switch op {
	case ir.Eq:
		return a.Equal(b) == types.True
	case ir.Ne:
		return a.Equal(b) != types.True
	}
	if d, ok := a.(types.Double); ok && math.IsNaN(float64(d)) {
		return false
	}
	if d, ok := b.(types.Double); ok && math.IsNaN(float64(d)) {
		return false
	}
	switch a.(traits.Comparer).Compare(b) {
	case types.IntNegOne:
		return op == ir.Lt || op == ir.Le
	case types.IntZero:
		return op == ir.Le || op == ir.Ge
	case types.IntOne:
		return op == ir.Gt || op == ir.Ge
	}
	return false
}

func (l *lowerer) convert(to ir.Kind, x ir.Expr) ir.Expr {
	from := x.Type().Kind
	if from == to {
		return x
	}
	if v, ok := constant(x); ok {
		out := l.folded(ir.Scalar(to), load.Convert(to, v))
		if keepsName(x, to, load.Convert(to, v)) {
			return &ir.Convert{X: x, To: to}
		}
		return out
	}
	checked := false
	switch {
	case to == ir.String:
		checked = true
	case to.Integer() && from.Float():
		checked = true
	case to.Integer():
		checked = !l.bounds(x).within(rangeOf(to))
	}
	return &ir.Convert{X: x, To: to, Checked: checked}
}

func (l *lowerer) math(name string, x ir.Expr) ir.Expr {
	k := x.Type().Kind
	switch name {
	case ir.Sqrt:
		t := x.Type()
		if k.Integer() {
			x, t = l.convert(ir.Float64, x), ir.Scalar(ir.Float64)
		}
		return &ir.Call{Func: name, Args: []ir.Expr{x}, T: t}
	default:
		if k.Unsigned() {
			return x
		}
		return &ir.Call{Func: name, Args: []ir.Expr{x}, T: x.Type(), Checked: k.Signed() && l.hasMinimum(x)}
	}
}

func (l *lowerer) pick(name string, x, y ir.Expr) ir.Expr {
	if !x.Type().Equal(y.Type()) {
		l.fail("%s needs arguments of one type", name)
	}
	return &ir.Call{Func: name, Args: []ir.Expr{x, y}, T: x.Type(), Checked: x.Type().Kind.Float()}
}

// count turns the argument of lists.range into an Index.
func (l *lowerer) count(n ir.Expr) ir.Expr {
	if i := asIndex(n); i != nil {
		return i
	}
	if c, ok := n.(*ir.Const); ok {
		if !smallValue(c) {
			l.fail("constant expression always fails: %s", ir.RangeOutOfBounds.Message())
		}
		if c.Named == nil {
			return &ir.Const{T: ir.Scalar(ir.Index), Value: c.Value}
		}
	}
	limit := interval{rangeOf(ir.Index).lo, rangeOf(ir.Int32).hi}
	return &ir.Count{X: n, Checked: !l.bounds(n).within(limit)}
}
