package csharp

import (
	"slices"

	"github.com/elaous/polymorph/fn/ir"
)

// accumulate rewrites loop bodies so accumulators are only appended to.
func accumulate(body []ir.Stmt) []ir.Stmt {
	return appendOnly(resets(coalesce(body, false), false), false)
}

// inBlocks copies s with its blocks rewritten.
func inBlocks(s ir.Stmt, inLoop bool, rewrite func([]ir.Stmt, bool) []ir.Stmt) ir.Stmt {
	switch s := s.(type) {
	case *ir.If:
		return &ir.If{Cond: s.Cond, Then: rewrite(s.Then, inLoop), Else: rewrite(s.Else, inLoop)}
	case *ir.ForEach:
		c := *s
		c.Body = rewrite(s.Body, true)
		return &c
	case *ir.ForRange:
		c := *s
		c.Body = rewrite(s.Body, true)
		return &c
	}
	return s
}

func growable(v *ir.Var) bool { return v.Type.Kind == ir.String || v.Type.Kind == ir.Bytes }

// coalesce merges each temporary copy into the local receiving it.
func coalesce(stmts []ir.Stmt, inLoop bool) []ir.Stmt {
	out := make([]ir.Stmt, len(stmts))
	for i, s := range stmts {
		out[i] = inBlocks(s, inLoop, coalesce)
	}
	if !inLoop {
		return out
	}
	for i := 0; i < len(out); i++ {
		let, ok := out[i].(*ir.Let)
		if !ok || !growable(let.Var) {
			continue
		}
		if merged, ok := merge(out, i, let.Var); ok {
			out, i = merged, -1
		} else if expanded, ok := unalias(out, i, let); ok {
			out, i = expanded, -1
		}
	}
	return out
}

// merge renames u, declared at i, to the local it ends up in.
func merge(stmts []ir.Stmt, i int, u *ir.Var) ([]ir.Stmt, bool) {
	j := len(stmts) - 1
	for j > i && !mentions(stmts[j], u) {
		j--
	}
	d := receiver(stmts[j])
	if j == i || d == nil || d == u || d.Type.Kind != u.Type.Kind || !handsOver(stmts[j], u, d) {
		return nil, false
	}
	if ok, _ := seeds(stmts[i:j], u, d, false); !ok || breaks(stmts[i:j]) {
		return nil, false
	}
	out := slices.Clone(stmts[:i])
	out = append(out, renamed(stmts[i:j+1], u, d)...)
	return append(out, stmts[j+1:]...), true
}

// receiver is the local that s, or its first branch, assigns last.
func receiver(s ir.Stmt) *ir.Var {
	switch s := s.(type) {
	case *ir.Assign:
		return s.Var
	case *ir.If:
		for i := len(s.Then) - 1; i >= 0; i-- {
			if d := receiver(s.Then[i]); d != nil {
				return d
			}
		}
	}
	return nil
}

// handsOver reports whether every path of s moves u into d.
func handsOver(s ir.Stmt, u, d *ir.Var) bool {
	switch s := s.(type) {
	case *ir.Assign:
		return s.Var == d && rooted(s.Value, u) && !reads(s.Value, d)
	case *ir.If:
		if reads(s.Cond, d) {
			return false
		}
		return !slices.ContainsFunc([][]ir.Stmt{s.Then, s.Else}, func(block []ir.Stmt) bool {
			i := slices.IndexFunc(block, func(s ir.Stmt) bool { return mentions(s, d) })
			return i < 0 || !handsOver(block[i], u, d) ||
				slices.ContainsFunc(block[i+1:], func(s ir.Stmt) bool { return mentions(s, u) })
		})
	}
	return false
}

// seeds reports whether d is read only before u is first written.
func seeds(stmts []ir.Stmt, u, d *ir.Var, written bool) (bool, bool) {
	for _, s := range stmts {
		target, value := assigned(s)
		branch, isIf := s.(*ir.If)
		switch {
		case target == u:
			if value != nil && reads(value, d) && (written || !rooted(value, d)) {
				return false, false
			}
			written = written || value != nil
		case !mentions(s, d):
			written = written || mentions(s, u)
		case isIf && !written:
			ok1, then := seeds(branch.Then, u, d, false)
			ok2, other := seeds(branch.Else, u, d, false)
			if !ok1 || !ok2 {
				return false, false
			}
			written = then || other
		default:
			return false, false
		}
	}
	return true, written
}

func assigned(s ir.Stmt) (*ir.Var, ir.Expr) {
	switch s := s.(type) {
	case *ir.Let:
		return s.Var, s.Value
	case *ir.Assign:
		return s.Var, s.Value
	}
	return nil, nil
}

// breaks reports whether a Break leaves the surrounding loop.
func breaks(stmts []ir.Stmt) bool {
	return slices.ContainsFunc(stmts, func(s ir.Stmt) bool {
		switch s := s.(type) {
		case *ir.Break:
			return true
		case *ir.If:
			return breaks(s.Then) || breaks(s.Else)
		}
		return false
	})
}

func mentions(s ir.Stmt, v *ir.Var) bool {
	found := false
	ir.Walk([]ir.Stmt{s}, func(s ir.Stmt) {
		target, _ := assigned(s)
		found = found || target == v
	}, func(e ir.Expr) {
		found = found || isRef(e, v)
	})
	return found
}

func reads(e ir.Expr, v *ir.Var) bool { return mentions(&ir.Return{Value: e}, v) }

func isRef(e ir.Expr, v *ir.Var) bool {
	r, ok := e.(*ir.Ref)
	return ok && r.Var == v
}

// chain splits a concatenation into its first operand and the rest.
func chain(e ir.Expr) (ir.Expr, []ir.Expr) {
	b, ok := e.(*ir.Binary)
	if !ok || b.Op != ir.Add || b.Type().Kind != ir.String && b.Type().Kind != ir.Bytes {
		return e, nil
	}
	head, parts := chain(b.X)
	rest, more := chain(b.Y)
	return head, append(append(parts, rest), more...)
}

func joined(head ir.Expr, parts []ir.Expr) ir.Expr {
	for _, p := range parts {
		head = &ir.Binary{Op: ir.Add, X: head, Y: p}
	}
	return head
}

// rooted reports whether every value of e starts with v.
func rooted(e ir.Expr, v *ir.Var) bool {
	head, parts := chain(e)
	if slices.ContainsFunc(parts, func(p ir.Expr) bool { return reads(p, v) }) {
		return false
	}
	if c, ok := head.(*ir.Cond); ok {
		return rooted(c.Then, v) && rooted(c.Else, v)
	}
	return isRef(head, v)
}

// appendOnly turns conditional values of an accumulator into branches.
func appendOnly(stmts []ir.Stmt, inLoop bool) []ir.Stmt {
	var out []ir.Stmt
	for _, s := range stmts {
		if a, ok := s.(*ir.Assign); ok && inLoop && growable(a.Var) {
			out = append(out, split(a.Var, a.Value)...)
			continue
		}
		out = append(out, inBlocks(s, inLoop, appendOnly))
	}
	return out
}

func split(v *ir.Var, value ir.Expr) []ir.Stmt {
	head, parts := chain(value)
	c, ok := head.(*ir.Cond)
	if !ok || !rooted(value, v) {
		if isRef(value, v) {
			return nil
		}
		return []ir.Stmt{&ir.Assign{Var: v, Value: value}}
	}
	out := []ir.Stmt{branch(v, c.If, split(v, c.Then), split(v, c.Else))}
	if len(parts) > 0 {
		out = append(out, &ir.Assign{Var: v, Value: joined(&ir.Ref{Var: v}, parts)})
	}
	return out
}

// branch keeps a condition that may fail, even with nothing to do.
func branch(v *ir.Var, cond ir.Expr, then, other []ir.Stmt) ir.Stmt {
	switch {
	case len(then) > 0:
		return &ir.If{Cond: cond, Then: then, Else: other}
	case len(other) > 0:
		return &ir.If{Cond: &ir.Unary{Op: ir.Not, X: cond}, Then: other}
	}
	same := &ir.Ref{Var: v}
	return &ir.Assign{Var: v, Value: &ir.Cond{If: cond, Then: same, Else: same}}
}
