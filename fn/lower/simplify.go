package lower

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
)

// simplify never removes what could run and fail.
func (l *lowerer) simplify(body []ir.Stmt) []ir.Stmt {
	l.unsafeLocals = map[*ir.Var]bool{}
	for {
		body = l.prune(body)
		dead := unread(body)
		if len(dead) == 0 {
			break
		}
		body = without(body, dead)
	}
	body = join(body)
	trim(body)
	body = discard(body, consumed(body))
	return body
}

// join declares a local where its first mention assigns it.
func join(stmts []ir.Stmt) []ir.Stmt {
	for i := 0; i < len(stmts); i++ {
		switch s := stmts[i].(type) {
		case *ir.If:
			s.Then, s.Else = join(s.Then), join(s.Else)
		case *ir.ForEach:
			s.Body = join(s.Body)
		case *ir.ForRange:
			s.Body = join(s.Body)
		case *ir.Let:
			if s.Value != nil {
				continue
			}
			next := i + 1 + slices.IndexFunc(stmts[i+1:], func(x ir.Stmt) bool { return mentions(x, s.Var) })
			if next <= i {
				continue
			}
			if a, ok := stmts[next].(*ir.Assign); ok && a.Var == s.Var {
				stmts[next] = &ir.Let{Var: s.Var, Value: a.Value}
				stmts = slices.Delete(stmts, i, i+1)
				i--
			}
		}
	}
	return stmts
}

func mentions(s ir.Stmt, v *ir.Var) bool {
	found := false
	ir.Walk([]ir.Stmt{s}, func(x ir.Stmt) {
		target, _ := written(x)
		found = found || target == v
	}, func(e ir.Expr) {
		if r, ok := e.(*ir.Ref); ok && r.Var == v {
			found = true
		}
	})
	return found
}

func (l *lowerer) prune(stmts []ir.Stmt) []ir.Stmt {
	var out []ir.Stmt
	var add func(s ir.Stmt)
	add = func(s ir.Stmt) {
		if len(out) > 0 && terminates(out[len(out)-1]) {
			return
		}
		switch s := s.(type) {
		case *ir.Let:
			if s.Value != nil {
				s.Value = l.fold(s.Value)
				l.record(s.Value, s.Var)
			}
		case *ir.LetResults:
			for i, a := range s.Value.Args {
				s.Value.Args[i] = l.fold(a)
			}
			l.record(s.Value, s.Vars...)
		case *ir.Assign:
			s.Value = l.fold(s.Value)
			// Targets reject a self-assignment.
			if r, ok := s.Value.(*ir.Ref); ok && r.Var == s.Var {
				return
			}
			l.record(s.Value, s.Var)
			if len(out) > 0 {
				if let, ok := out[len(out)-1].(*ir.Let); ok && let.Var == s.Var && let.Value == nil {
					let.Value = s.Value
					return
				}
			}
		case *ir.Append:
			s.Value = l.fold(s.Value)
			l.record(s.Value, s.Var)
		case *ir.Insert:
			s.Key, s.Value = l.fold(s.Key), l.fold(s.Value)
			l.record(s.Key, s.Var)
			l.record(s.Value, s.Var)
		case *ir.Yield:
			if s.Value != nil {
				s.Value = l.fold(s.Value)
			}
		case *ir.YieldAll:
			for i, a := range s.Value.Args {
				s.Value.Args[i] = l.fold(a)
			}
		case *ir.Return:
			s.Value = l.fold(s.Value)
		case *ir.Fail:
			if s.Text != nil {
				s.Text = l.fold(s.Text)
			}
		case *ir.If:
			s.Cond = l.fold(s.Cond)
			s.Then, s.Else = l.prune(s.Then), l.prune(s.Else)
			if c, ok := s.Cond.(*ir.Const); ok {
				taken := s.Else
				if c.Value.(bool) {
					taken = s.Then
				}
				for _, t := range taken {
					add(t)
				}
				return
			}
			if len(s.Then) == 0 {
				if len(s.Else) == 0 {
					// An empty if fails lints; keep only the failure.
					if canFail(nil, s.Cond) {
						v := &ir.Var{Name: "ok", Type: s.Cond.Type()}
						out = append(out, &ir.Let{Var: v, Value: s.Cond})
					}
					return
				}
				s.Cond, s.Then, s.Else = l.not(s.Cond), s.Else, nil
			}
		case *ir.ForEach:
			s.Body = l.prune(s.Body)
			if !effective(s.Body) {
				return
			}
			if s.Item == nil || !reads(s.Body, s.Item) {
				if once, ok := unrolled(&ir.Len{X: s.List}, s.Body); ok {
					add(once)
					return
				}
			}
		case *ir.ForRange:
			s.Body = l.prune(s.Body)
			if !effective(s.Body) {
				return
			}
			if s.Start == 0 && !reads(s.Body, s.Var) {
				if once, ok := unrolled(s.Count, s.Body); ok {
					add(once)
					return
				}
			}
		}
		out = append(out, s)
	}
	for _, s := range stmts {
		add(s)
	}
	return out
}

func (l *lowerer) fold(e ir.Expr) ir.Expr {
	switch e := e.(type) {
	case *ir.Unary:
		e.X = l.fold(e.X)
		if c, ok := e.X.(*ir.Const); ok && e.Op == ir.Not {
			return boolConst(!c.Value.(bool))
		}
		if inner, ok := e.X.(*ir.Unary); ok && e.Op == ir.Not && inner.Op == ir.Not {
			return inner.X
		}
		return evaluate(e)
	case *ir.Binary:
		if e.Op == ir.And || e.Op == ir.Or {
			return l.reduced(e)
		}
		e.X, e.Y = l.fold(e.X), l.fold(e.Y)
		if e.Op == ir.Eq || e.Op == ir.Ne {
			if x, ok := unwrapped(e); ok {
				return x
			}
		}
		if same, ok := l.itself(e); ok {
			return same
		}
		return evaluate(e)
	case *ir.FuncCall:
		for i := range e.Args {
			e.Args[i] = l.fold(e.Args[i])
		}
	case *ir.HostCall:
		for i := range e.Args {
			e.Args[i] = l.fold(e.Args[i])
		}
	case *ir.Cond:
		e.If, e.Then, e.Else = l.fold(e.If), l.fold(e.Then), l.fold(e.Else)
		if c, ok := e.If.(*ir.Const); ok {
			if c.Value.(bool) {
				return e.Then
			}
			return e.Else
		}
		if identical(e.Then, e.Else) && !canFail(nil, e.If) && !l.keeps(e.If) {
			return e.Then
		}
	case *ir.Select:
		e.X = l.fold(e.X)
	case *ir.Has:
		e.X = l.fold(e.X)
	case *ir.NewRecord:
		for i, f := range e.Fields {
			if f != nil {
				e.Fields[i] = l.fold(f)
			}
		}
	case *ir.ListValue:
		for i, x := range e.Items {
			e.Items[i] = l.fold(x)
		}
	case *ir.MapValue:
		for i := range e.Keys {
			e.Keys[i], e.Values[i] = l.fold(e.Keys[i]), l.fold(e.Values[i])
		}
	case *ir.CheckedAt:
		e.X, e.Index = l.fold(e.X), l.fold(e.Index)
	case *ir.NewSet:
		e.X = l.fold(e.X)
	case *ir.SortedKeys:
		e.X = l.fold(e.X)
	case *ir.HasKey:
		e.X, e.Key = l.fold(e.X), l.fold(e.Key)
	case *ir.Lookup:
		e.X, e.Key = l.fold(e.X), l.fold(e.Key)
	case *ir.Count:
		e.X = l.fold(e.X)
	case *ir.Convert:
		e.X = l.fold(e.X)
		return evaluate(e)
	case *ir.Call:
		for i, a := range e.Args {
			e.Args[i] = l.fold(a)
		}
	}
	return e
}

// unwrapped drops a comparison of a bool with a constant.
func unwrapped(e *ir.Binary) (ir.Expr, bool) {
	x, y := e.X, e.Y
	if _, ok := x.(*ir.Const); ok {
		x, y = y, x
	}
	c, ok := y.(*ir.Const)
	if !ok || x.Type().Kind != ir.Bool {
		return nil, false
	}
	if _, both := x.(*ir.Const); both {
		return nil, false
	}
	if c.Value.(bool) == (e.Op == ir.Eq) {
		return x, true
	}
	return (*lowerer)(nil).not(x), true
}

// record marks locals holding a value that can fail, or derived.
func (l *lowerer) record(value ir.Expr, vars ...*ir.Var) {
	if canFail(nil, value) || l.reads(value) {
		for _, v := range vars {
			l.unsafeLocals[v] = true
		}
	}
}

// reads reports whether e reads a local marked unsafe.
func (l *lowerer) reads(e ir.Expr) bool {
	found := false
	if len(l.unsafeLocals) > 0 {
		ir.Walk([]ir.Stmt{&ir.Return{Value: e}}, func(ir.Stmt) {}, func(e ir.Expr) {
			if r, ok := e.(*ir.Ref); ok && l.unsafeLocals[r.Var] {
				found = true
			}
		})
	}
	return found
}

// keeps stops a fold dropping a read, on the second attempt.
func (l *lowerer) keeps(e ir.Expr) bool { return l.careful && l.reads(e) }

// stranded reports an unsafe local that folding left unread.
func (l *lowerer) stranded(body []ir.Stmt) bool {
	used := consumed(body)
	for _, v := range declarations(body) {
		if l.unsafeLocals[v] && !used[v] {
			return true
		}
	}
	return false
}

// itself decides a bool compared with itself.
func (l *lowerer) itself(e *ir.Binary) (ir.Expr, bool) {
	switch e.X.(type) {
	case *ir.Ref, *ir.Select:
	default:
		return nil, false
	}
	if !e.Op.Comparison() || e.X.Type().Kind != ir.Bool || canFail(nil, e.X) || l.keeps(e) || !identical(e.X, e.Y) {
		return nil, false
	}
	return boolConst(e.Op == ir.Eq || e.Op == ir.Le || e.Op == ir.Ge), true
}

// operands is a set of expressions, hashed to keep long chains linear.
type operands map[string][]ir.Expr

func (o operands) find(x ir.Expr) []ir.Expr { return o[fingerprint(x)] }

func (o operands) has(x ir.Expr) bool {
	return slices.ContainsFunc(o.find(x), func(k ir.Expr) bool { return identical(k, x) })
}

func (o operands) add(key, x ir.Expr) {
	f := fingerprint(key)
	o[f] = append(o[f], x)
}

// fingerprint is equal for identical expressions.
func fingerprint(e ir.Expr) string {
	var out strings.Builder
	ir.Walk([]ir.Stmt{&ir.Return{Value: e}}, func(ir.Stmt) {}, func(e ir.Expr) {
		fmt.Fprintf(&out, "%T", e)
		switch e := e.(type) {
		case *ir.Ref:
			fmt.Fprintf(&out, "%p", e.Var)
		case *ir.Const:
			fmt.Fprintf(&out, "%v", e.Value)
		case *ir.Unary:
			fmt.Fprint(&out, e.Op)
		case *ir.Binary:
			fmt.Fprint(&out, e.Op)
		}
		out.WriteByte(' ')
	})
	return out.String()
}

// reduced folds a whole chain of && or ||, dropping decided operands.
func (l *lowerer) reduced(e *ir.Binary) ir.Expr {
	var all []ir.Expr
	changed := false
	var flatten func(x ir.Expr, folded bool)
	flatten = func(x ir.Expr, folded bool) {
		if b, ok := x.(*ir.Binary); ok && b.Op == e.Op {
			flatten(b.X, folded)
			flatten(b.Y, folded)
			return
		}
		if folded {
			all = append(all, x)
			return
		}
		out := l.fold(x)
		changed = changed || out != x
		flatten(out, true)
	}
	flatten(e, false)

	// The value that leaves the other operands in charge.
	neutral := e.Op == ir.And
	want := ir.Eq
	if e.Op == ir.Or {
		want = ir.Ne
	}
	seen, negated, compared := operands{}, operands{}, operands{}
	var kept []ir.Expr
	fails, keeps := false, l.keeps(e)
	for _, x := range all {
		if c, ok := x.(*ir.Const); ok {
			if c.Value == neutral {
				continue
			}
			if !fails && !keeps {
				return x
			}
		}
		if seen.has(x) {
			continue
		}
		unsafe := canFail(nil, x)
		opposite := (*lowerer)(nil).not(x)
		// not() is not symmetric for sizes.
		decided := seen.has(opposite) || negated.has(x)
		if side, c := against(want, x); c != nil {
			// x == 1 && x == 2, or x != 1 || x != 2.
			decided = decided || slices.ContainsFunc(compared.find(side), func(k ir.Expr) bool {
				other, d := against(want, k)
				return identical(other, side) && !reflect.DeepEqual(c.Value, d.Value)
			})
			compared.add(side, x)
		}
		if decided && !fails && !unsafe && !keeps {
			return boolConst(e.Op == ir.Or)
		}
		fails = fails || unsafe
		seen.add(x, x)
		negated.add(opposite, opposite)
		kept = append(kept, x)
	}
	switch {
	case len(kept) == 0:
		return boolConst(neutral)
	case !changed && len(kept) == len(all):
		return e
	}
	out := kept[0]
	for _, x := range kept[1:] {
		out = &ir.Binary{Op: e.Op, X: out, Y: x}
	}
	return out
}

// against splits a comparison with a constant on either side.
func against(want ir.BinaryOp, e ir.Expr) (ir.Expr, *ir.Const) {
	x, ok := e.(*ir.Binary)
	if !ok || x.Op != want {
		return nil, nil
	}
	if c, ok := x.Y.(*ir.Const); ok {
		return x.X, c
	}
	c, _ := x.X.(*ir.Const)
	return x.Y, c
}

// identical reports whether two expressions compute the same value.
func identical(a, b ir.Expr) bool {
	// DeepEqual looks through variables and ignores the sign of zero.
	leaves := func(e ir.Expr) []any {
		var out []any
		ir.Walk([]ir.Stmt{&ir.Return{Value: e}}, func(ir.Stmt) {}, func(e ir.Expr) {
			switch e := e.(type) {
			case *ir.Ref:
				out = append(out, e.Var)
			case *ir.Const:
				if f, ok := e.Value.(float64); ok {
					out = append(out, math.Float64bits(f))
				}
			}
		})
		return out
	}
	return reflect.DeepEqual(a, b) && slices.Equal(leaves(a), leaves(b))
}

// evaluate computes an operation whose operands folding made constant.
// One that would fail stays, to fail when run.
func evaluate(e ir.Expr) ir.Expr {
	var v ref.Val
	switch x := e.(type) {
	case *ir.Unary:
		if a, ok := constant(x.X); ok && x.Op == ir.Neg {
			v = a.(traits.Negater).Negate()
		}
	case *ir.Binary:
		a, first := constant(x.X)
		b, second := constant(x.Y)
		switch {
		case !first || !second:
		case x.Op.Comparison():
			return boolConst(holds(x.Op, a, b))
		default:
			v = apply(x.Op, a, b)
		}
	case *ir.Convert:
		if a, ok := constant(x.X); ok && !isNamed(x.X) {
			v = load.Convert(x.To, a)
		}
	}
	if v == nil || types.IsError(v) {
		return e
	}
	return &ir.Const{T: e.Type(), Value: load.GoValue(v)}
}

func terminates(s ir.Stmt) bool {
	ends := func(b []ir.Stmt) bool { return len(b) > 0 && terminates(b[len(b)-1]) }
	switch s := s.(type) {
	case *ir.Return, *ir.Fail, *ir.Break:
		return true
	case *ir.If:
		return ends(s.Then) && ends(s.Else)
	}
	return false
}

// effective reports whether a loop body does more than finish.
func effective(body []ir.Stmt) bool {
	found := ir.CanFail(body)
	ir.Walk(body, func(s ir.Stmt) {
		switch s.(type) {
		case *ir.Assign, *ir.Append, *ir.Insert, *ir.Return, *ir.Yield, *ir.YieldAll:
			found = true
		}
	}, func(ir.Expr) {})
	return found
}

// unrolled rewrites a loop that always stops in its first iteration.
func unrolled(size ir.Expr, body []ir.Stmt) (ir.Stmt, bool) {
	last := len(body) - 1
	for i, s := range body {
		switch s.(type) {
		case *ir.Let, *ir.LetResults, *ir.Assign:
		case *ir.Break, *ir.Return, *ir.Fail:
			if i != last {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	if !terminates(body[last]) {
		return nil, false
	}
	if _, ok := body[last].(*ir.Break); ok {
		body = body[:last]
	}
	var cond ir.Expr = &ir.Binary{Op: ir.Ne, X: size, Y: &ir.Const{T: ir.Scalar(ir.Index), Value: int64(0)}}
	if c, ok := size.(*ir.Const); ok {
		cond = boolConst(c.Value != int64(0))
	}
	return &ir.If{Cond: cond, Then: body}, true
}

func reads(body []ir.Stmt, v *ir.Var) bool {
	found := false
	ir.Walk(body, func(ir.Stmt) {}, func(e ir.Expr) {
		if r, ok := e.(*ir.Ref); ok && r.Var == v {
			found = true
		}
	})
	return found
}

// unread lists locals that only feed themselves and cannot fail.
func unread(body []ir.Stmt) map[*ir.Var]bool {
	declared, fallible := map[*ir.Var]bool{}, map[*ir.Var]bool{}
	ir.Walk(body, func(s ir.Stmt) {
		target, value := written(s)
		switch s.(type) {
		case *ir.Let, *ir.NewList:
			declared[target] = true
		}
		if value != nil && canFail(nil, value) {
			fallible[target] = true
		}
	}, func(ir.Expr) {})
	used := consumed(body)
	ir.Walk(body, func(s ir.Stmt) {
		if r, ok := s.(*ir.LetResults); ok {
			for _, v := range r.Vars {
				if v != nil {
					declared[v] = true
				}
			}
		}
	}, func(ir.Expr) {})
	for v := range declared {
		if used[v] || fallible[v] {
			delete(declared, v)
		}
	}
	return declared
}

// discard uses each local whose last value nothing reads.
func discard(stmts []ir.Stmt, used map[*ir.Var]bool) []ir.Stmt {
	for _, s := range stmts {
		switch s := s.(type) {
		case *ir.If:
			s.Then, s.Else = discard(s.Then, used), discard(s.Else, used)
		case *ir.ForEach:
			s.Body = discard(s.Body, used)
		case *ir.ForRange:
			s.Body = discard(s.Body, used)
		}
	}
	for i := len(stmts) - 1; i >= 0; i-- {
		v, _ := written(stmts[i])
		switch stmts[i].(type) {
		case *ir.Let, *ir.NewList:
		default:
			continue
		}
		last := i
		for j := i + 1; j < len(stmts); j++ {
			if mentions(stmts[j], v) {
				last = j
			}
		}
		if used[v] && !assigns(stmts[last], v) {
			continue
		}
		stmts = slices.Insert(stmts, last+1, ir.Stmt(&ir.Discard{Var: v}))
	}
	return stmts
}

func assigns(s ir.Stmt, v *ir.Var) bool {
	found := false
	ir.Walk([]ir.Stmt{s}, func(x ir.Stmt) {
		a, ok := x.(*ir.Assign)
		found = found || ok && a.Var == v
	}, func(ir.Expr) {})
	return found
}

// written returns the local a statement writes, and the value written.
func written(s ir.Stmt) (*ir.Var, ir.Expr) {
	switch s := s.(type) {
	case *ir.Let:
		return s.Var, s.Value
	case *ir.NewList:
		return s.Var, nil
	case *ir.Assign:
		return s.Var, s.Value
	case *ir.Append:
		return s.Var, s.Value
	}
	return nil, nil
}

// consumed lists the locals read by something other than their own writes.
func consumed(body []ir.Stmt) map[*ir.Var]bool {
	used := map[*ir.Var]bool{}
	ir.Walk(body, func(s ir.Stmt) {
		target, _ := written(s)
		if in, ok := s.(*ir.Insert); ok {
			used[in.Var] = true
		}
		for _, e := range ir.Exprs(s) {
			ir.Walk([]ir.Stmt{&ir.Return{Value: e}}, func(ir.Stmt) {}, func(e ir.Expr) {
				if r, ok := e.(*ir.Ref); ok && r.Var != target {
					used[r.Var] = true
				}
			})
		}
	}, func(ir.Expr) {})
	return used
}

func without(stmts []ir.Stmt, dead map[*ir.Var]bool) []ir.Stmt {
	return slices.DeleteFunc(stmts, func(s ir.Stmt) bool {
		switch s := s.(type) {
		case *ir.Let:
			return dead[s.Var]
		case *ir.NewList:
			return dead[s.Var]
		case *ir.Assign:
			return dead[s.Var]
		case *ir.Append:
			return dead[s.Var]
		case *ir.LetResults:
			for i, v := range s.Vars {
				if dead[v] {
					s.Vars[i] = nil
				}
			}
			bound := slices.ContainsFunc(s.Vars, func(v *ir.Var) bool { return v != nil })
			return !bound && !canFail(nil, s.Value)
		case *ir.If:
			s.Then, s.Else = without(s.Then, dead), without(s.Else, dead)
		case *ir.ForEach:
			s.Body = without(s.Body, dead)
		case *ir.ForRange:
			s.Body = without(s.Body, dead)
		}
		return false
	})
}

// trim clears loop variables that nothing uses anymore.
func trim(body []ir.Stmt) {
	for _, s := range body {
		if each, ok := s.(*ir.ForEach); ok {
			if each.Item != nil && !reads(each.Body, each.Item) {
				each.Item = nil
			}
			if !slices.ContainsFunc(each.Body, func(s ir.Stmt) bool {
				a, ok := s.(*ir.Append)
				return ok && a.At == each.Index
			}) {
				each.Index = nil
			}
		}
		for _, block := range ir.Blocks(s) {
			trim(block)
		}
	}
}
