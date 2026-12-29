package csharp

import (
	"slices"

	"github.com/elaous/polymorph/fn/ir"
)

// unalias replaces a name for d plus parts with the saved parts.
func unalias(stmts []ir.Stmt, i int, let *ir.Let) ([]ir.Stmt, bool) {
	a := let.Var
	if let.Value == nil {
		return nil, false
	}
	head, parts := chain(let.Value)
	ref, ok := head.(*ir.Ref)
	if !ok || ref.Var == a || !growable(ref.Var) {
		return nil, false
	}
	d := ref.Var
	if slices.ContainsFunc(parts, func(p ir.Expr) bool { return reads(p, d) }) {
		return nil, false
	}
	j := len(stmts) - 1
	for j > i && !mentions(stmts[j], a) {
		j--
	}
	if j == i || receiver(stmts[j]) != d || !extends(stmts[j:j+1], a, d) {
		return nil, false
	}
	between := stmts[i+1 : j]
	if slices.ContainsFunc(between, func(s ir.Stmt) bool { return writes(s, d) }) || !onlyGrows(between, a) {
		return nil, false
	}
	out := slices.Clone(stmts[:i])
	value := ir.Expr(&ir.Ref{Var: d})
	if slices.ContainsFunc(between, func(s ir.Stmt) bool { return mentions(s, a) }) {
		// a collects only what follows d.
		out = append(out, &ir.Let{Var: a, Value: emptyConst(a.Type)})
		if len(parts) > 0 {
			out = append(out, &ir.Assign{Var: a, Value: joined(&ir.Ref{Var: a}, parts)})
		}
		parts, value = nil, joined(value, []ir.Expr{&ir.Ref{Var: a}})
	}
	for _, p := range parts {
		if _, ok := p.(*ir.Const); !ok {
			saved := &ir.Var{Name: "part", Type: p.Type()}
			out = append(out, &ir.Let{Var: saved, Value: p})
			p = &ir.Ref{Var: saved}
		}
		value = joined(value, []ir.Expr{p})
	}
	out = append(out, between...)
	out = append(out, replaced(stmts[j:j+1], a, d, value)...)
	return append(out, stmts[j+1:]...), true
}

// onlyGrows reports whether stmts read a only to append to it.
func onlyGrows(stmts []ir.Stmt, a *ir.Var) bool {
	for _, s := range stmts {
		exprs := ir.Exprs(s)
		if target, _ := assigned(s); target == a {
			assign, ok := s.(*ir.Assign)
			if !ok {
				return false
			}
			parts, ok := appendsTo(assign.Value, a)
			if !ok {
				return false
			}
			exprs = parts
		}
		if slices.ContainsFunc(exprs, func(e ir.Expr) bool { return reads(e, a) }) {
			return false
		}
		for _, block := range ir.Blocks(s) {
			if !onlyGrows(block, a) {
				return false
			}
		}
	}
	return true
}

func emptyConst(t ir.Type) ir.Expr {
	if t.Kind == ir.Bytes {
		return &ir.Const{T: t, Value: []byte{}}
	}
	return &ir.Const{T: t, Value: ""}
}

// extends reports whether a is only what d grows from.
func extends(stmts []ir.Stmt, a, d *ir.Var) bool {
	written := false
	for _, s := range stmts {
		if written && mentions(s, a) {
			return false
		}
		switch s := s.(type) {
		case *ir.Assign:
			if s.Var == d && !startsFrom(s.Value, a) || s.Var != d && mentions(s, a) {
				return false
			}
		case *ir.If:
			if !servable(s.Cond, a) || !extends(s.Then, a, d) || !extends(s.Else, a, d) {
				return false
			}
		default:
			if mentions(s, a) {
				return false
			}
		}
		written = written || writes(s, d)
	}
	return true
}

// startsFrom reports whether e reads a only as a leading operand.
func startsFrom(e ir.Expr, a *ir.Var) bool {
	head, parts := chain(e)
	if slices.ContainsFunc(parts, func(p ir.Expr) bool { return reads(p, a) }) {
		return false
	}
	if c, ok := head.(*ir.Cond); ok {
		return servable(c.If, a) && startsFrom(c.Then, a) && startsFrom(c.Else, a)
	}
	return isRef(head, a) || !reads(head, a)
}

// servable reports whether e reads a only as a builder can answer.
func servable(e ir.Expr, a *ir.Var) bool {
	all := func(list []ir.Expr) bool {
		return !slices.ContainsFunc(list, func(o ir.Expr) bool { return !servable(o, a) })
	}
	if r, ok := readOf(e, a); ok {
		return all(r.operands) && all(r.parts)
	}
	switch n := e.(type) {
	case *ir.Ref:
		return n.Var != a
	case *ir.Len:
		if parts, ok := measured(n.X, a); ok {
			return all(parts)
		}
	case *ir.RuneCount:
		if parts, ok := measured(n.X, a); ok {
			return all(parts)
		}
	case *ir.Binary:
		if _, _, _, other, ok := comparison(n, a); ok {
			return servable(other, a)
		}
	case *ir.Call:
		if (n.Func == ir.StartsWith || n.Func == ir.EndsWith) && isRef(n.Args[0], a) {
			return servable(n.Args[1], a)
		}
	}
	return all(ir.Operands(e))
}

func writes(s ir.Stmt, v *ir.Var) bool {
	found := false
	ir.Walk([]ir.Stmt{s}, func(s ir.Stmt) {
		target, _ := assigned(s)
		found = found || target == v
	}, func(ir.Expr) {})
	return found
}

// resets turns assignments to an empty accumulator into appends.
func resets(stmts []ir.Stmt, inLoop bool) []ir.Stmt {
	out := make([]ir.Stmt, len(stmts))
	for i, s := range stmts {
		out[i] = inBlocks(s, inLoop, resets)
		if !inLoop {
			continue
		}
		switch s := out[i].(type) {
		case *ir.If:
			if v, whenTrue, ok := emptiness(s.Cond); ok {
				if whenTrue {
					s.Then = fromEmpty(s.Then, v)
				} else {
					s.Else = fromEmpty(s.Else, v)
				}
			}
		case *ir.Assign:
			if growable(s.Var) {
				out[i] = &ir.Assign{Var: s.Var, Value: resetValue(s.Value, s.Var)}
			}
		}
	}
	return out
}

// fromEmpty rewrites the first write to v, which is empty here.
func fromEmpty(stmts []ir.Stmt, v *ir.Var) []ir.Stmt {
	out := slices.Clone(stmts)
	for i, s := range out {
		switch s := s.(type) {
		case *ir.Assign:
			if s.Var == v && !reads(s.Value, v) {
				out[i] = &ir.Assign{Var: v, Value: appendedTo(v, s.Value)}
			}
		case *ir.If:
			out[i] = &ir.If{Cond: s.Cond, Then: fromEmpty(s.Then, v), Else: fromEmpty(s.Else, v)}
		}
		if writes(s, v) {
			break
		}
	}
	return out
}

func appendedTo(v *ir.Var, value ir.Expr) ir.Expr {
	head, parts := chain(value)
	return joined(&ir.Ref{Var: v}, append([]ir.Expr{head}, parts...))
}

func resetValue(e ir.Expr, v *ir.Var) ir.Expr {
	c, ok := e.(*ir.Cond)
	if !ok {
		return e
	}
	then, other := resetValue(c.Then, v), resetValue(c.Else, v)
	if empty, whenTrue, ok := emptiness(c.If); ok && empty == v {
		if whenTrue && !reads(then, v) {
			then = appendedTo(v, then)
		} else if !whenTrue && !reads(other, v) {
			other = appendedTo(v, other)
		}
	}
	return &ir.Cond{If: c.If, Then: then, Else: other}
}

// emptiness matches a test of whether a string or bytes is empty.
func emptiness(e ir.Expr) (v *ir.Var, whenTrue, ok bool) {
	b, isBinary := e.(*ir.Binary)
	if !isBinary {
		return nil, false, false
	}
	x := b.X
	if i, ok := x.(*ir.IndexToInt64); ok {
		x = i.X
	}
	sized := false
	switch n := x.(type) {
	case *ir.Len:
		x, sized = n.X, true
	case *ir.RuneCount:
		x, sized = n.X, true
	}
	ref, isRef := x.(*ir.Ref)
	c, isConst := b.Y.(*ir.Const)
	if !isRef || !isConst || !growable(ref.Var) || !isZeroValue(c.Value, sized) {
		return nil, false, false
	}
	switch {
	case b.Op == ir.Eq || sized && b.Op == ir.Le:
		return ref.Var, true, true
	case b.Op == ir.Ne || sized && b.Op == ir.Gt:
		return ref.Var, false, true
	}
	return nil, false, false
}

func isZeroValue(v any, sized bool) bool {
	if sized {
		return v == int64(0)
	}
	s, text := v.(string)
	data, raw := v.([]byte)
	return text && s == "" || raw && len(data) == 0
}
