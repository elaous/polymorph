package lower

import (
	"math"
	"math/big"

	"github.com/elaous/polymorph/fn/ir"
)

// interval is the closed range of an integer expression.
type interval struct{ lo, hi *big.Int }

var maxSize = big.NewInt(1 << 48)

func rangeOf(k ir.Kind) interval {
	one := big.NewInt(1)
	switch {
	case k.Signed():
		limit := new(big.Int).Lsh(one, uint(k.Bits()-1))
		return interval{new(big.Int).Neg(limit), new(big.Int).Sub(limit, one)}
	case k.Unsigned():
		return interval{new(big.Int), new(big.Int).Sub(new(big.Int).Lsh(one, uint(k.Bits())), one)}
	}
	return interval{new(big.Int), maxSize}
}

func (a interval) within(b interval) bool { return a.lo.Cmp(b.lo) >= 0 && a.hi.Cmp(b.hi) <= 0 }

func (a interval) contains(v int64) bool {
	n := big.NewInt(v)
	return a.lo.Cmp(n) <= 0 && a.hi.Cmp(n) >= 0
}

func (a interval) clamp(b interval) interval {
	if a.lo.Cmp(b.lo) < 0 {
		a.lo = b.lo
	}
	if a.hi.Cmp(b.hi) > 0 {
		a.hi = b.hi
	}
	return a
}

func (a interval) union(b interval) interval {
	if b.lo.Cmp(a.lo) < 0 {
		a.lo = b.lo
	}
	if b.hi.Cmp(a.hi) > 0 {
		a.hi = b.hi
	}
	return a
}

// combine is the unclamped result of Add, Sub or Mul.
func combine(op ir.BinaryOp, a, b interval) interval {
	var out interval
	for _, x := range []*big.Int{a.lo, a.hi} {
		for _, y := range []*big.Int{b.lo, b.hi} {
			v := new(big.Int)
			switch op {
			case ir.Add:
				v.Add(x, y)
			case ir.Sub:
				v.Sub(x, y)
			default:
				v.Mul(x, y)
			}
			if out.lo == nil {
				out = interval{v, v}
			} else {
				out = out.union(interval{v, v})
			}
		}
	}
	return out
}

func (l *lowerer) bounds(e ir.Expr) interval {
	all := rangeOf(e.Type().Kind)
	switch e := e.(type) {
	case *ir.Const:
		switch v := e.Value.(type) {
		case int64:
			return interval{big.NewInt(v), big.NewInt(v)}
		case uint64:
			n := new(big.Int).SetUint64(v)
			return interval{n, n}
		}
	case *ir.Ref:
		if b, ok := l.ranges[e.Var]; ok {
			return b
		}
	case *ir.Len, *ir.RuneCount:
		return interval{new(big.Int), maxSize}
	case *ir.IndexToInt64:
		return l.bounds(e.X)
	case *ir.Count:
		return l.bounds(e.X).clamp(interval{new(big.Int), big.NewInt(math.MaxInt32)})
	case *ir.Convert:
		if e.To.Integer() && e.X.Type().Kind.Integer() {
			return l.bounds(e.X).clamp(all)
		}
	case *ir.Binary:
		if e.Op <= ir.Mul && e.X.Type().Kind.Integer() {
			return combine(e.Op, l.bounds(e.X), l.bounds(e.Y)).clamp(all)
		}
	case *ir.Cond:
		if e.Type().Kind.Integer() {
			return l.bounds(e.Then).union(l.bounds(e.Else))
		}
	}
	return all
}

// steps bounds how often a loop body runs.
func (l *lowerer) steps(p loop) *big.Int {
	if p.list != nil {
		return maxSize
	}
	if most := l.bounds(p.count).hi; most.Sign() > 0 {
		return most
	}
	return new(big.Int)
}

// proveSums unchecks acc±t when no partial sum leaves the type.
func (l *lowerer) proveSums(acc *ir.Var, start interval, steps *big.Int, sums []*ir.Binary) *interval {
	each := interval{new(big.Int), new(big.Int)}
	for _, sum := range sums {
		term := sum.Y
		if r, ok := sum.X.(*ir.Ref); !ok || r.Var != acc {
			term = sum.X
		}
		added := l.bounds(term)
		if sum.Op == ir.Sub {
			added = interval{new(big.Int).Neg(added.hi), new(big.Int).Neg(added.lo)}
		}
		each = each.union(added)
	}
	reach := interval{
		new(big.Int).Add(start.lo, new(big.Int).Mul(steps, each.lo)),
		new(big.Int).Add(start.hi, new(big.Int).Mul(steps, each.hi)),
	}
	if !reach.within(rangeOf(acc.Type.Kind)) {
		return nil
	}
	for _, sum := range sums {
		sum.Checked = false
	}
	return &reach
}

// canDivideFail covers a zero divisor and the minimum divided by -1.
func (l *lowerer) canDivideFail(x, y ir.Expr) bool {
	k := x.Type().Kind
	d := l.bounds(y)
	return d.contains(0) || k.Signed() && d.contains(-1) && l.hasMinimum(x)
}

func (l *lowerer) hasMinimum(x ir.Expr) bool {
	return l.bounds(x).lo.Cmp(rangeOf(x.Type().Kind).lo) <= 0
}
