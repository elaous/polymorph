package csharp

import (
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

// loop collects what a loop only appends to in a growable buffer.
func (b *body) loop(s ir.Stmt, write func()) {
	grown := b.grown(s)
	for _, v := range grown {
		b.startBuilder(v)
	}
	write()
	for _, v := range grown {
		b.finishBuilder(v)
	}
}

// grown decides each outer accumulator at its outermost loop.
func (b *body) grown(loop ir.Stmt) []*ir.Var {
	local := map[*ir.Var]bool{}
	var assigned []*ir.Var
	ir.Walk([]ir.Stmt{loop}, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Let:
			local[s.Var] = true
		case *ir.Assign:
			assigned = append(assigned, s.Var)
		}
	}, func(ir.Expr) {})
	var out []*ir.Var
	for _, v := range assigned {
		if local[v] || b.decided[v] {
			continue
		}
		b.decided[v] = true
		if onlyAppended(loop, v) {
			out = append(out, v)
		}
	}
	return out
}

// onlyAppended reports whether loop appends to v and never reads it.
func onlyAppended(loop ir.Stmt, v *ir.Var) bool {
	appends, own, reads, other := 0, 0, 0, false
	ir.Walk([]ir.Stmt{loop}, func(s ir.Stmt) {
		a, ok := s.(*ir.Assign)
		if !ok || a.Var != v {
			return
		}
		if _, ok := emit.Appended(a.Value, v); ok {
			appends, own = appends+1, own+1
		} else if unchanged(a) != nil {
			own += 2
		} else {
			other = true
		}
	}, func(e ir.Expr) {
		if r, ok := e.(*ir.Ref); ok && r.Var == v {
			reads++
		}
	})
	return appends > 0 && reads == own && !other
}

// unchanged returns the condition of an assignment that keeps its variable.
func unchanged(a *ir.Assign) ir.Expr {
	if c, ok := a.Value.(*ir.Cond); ok && c.Then == c.Else {
		if r, ok := c.Then.(*ir.Ref); ok && r.Var == a.Var {
			return c.If
		}
	}
	return nil
}

func (b *body) startBuilder(v *ir.Var) {
	name := b.vars[v]
	suffix := "Builder"
	if v.Type.Kind == ir.Bytes {
		suffix = "Buffer"
	}
	builder := b.unique(strings.TrimPrefix(name, "@") + suffix)
	b.builders[v] = builder
	if v.Type.Kind == ir.String {
		b.usings["System.Text"] = true
		b.line("var %s = new %s(%s);", builder, b.framework("StringBuilder"), name)
		return
	}
	// Write is an extension method of this namespace.
	b.usings["System.Buffers"] = true
	b.line("var %s = new %s<byte>();", builder, b.framework("ArrayBufferWriter"))
	b.line("%s.Write(%s);", builder, name)
}

func (b *body) finishBuilder(v *ir.Var) {
	name, builder := b.vars[v], b.builders[v]
	delete(b.builders, v)
	switch {
	case v.Type.Kind == ir.String:
		b.line("%s = %s.ToString();", name, builder)
	case b.reps[v] == repSpan:
		b.line("%s = %s.WrittenSpan;", name, builder)
	default:
		b.line("%s = %s.WrittenSpan.ToArray();", name, builder)
	}
}

// append writes parts to the builder of v.
func (b *body) append(v *ir.Var, parts []ir.Expr) {
	builder := b.builders[v]
	if v.Type.Kind == ir.Bytes {
		for _, part := range parts {
			b.line("%s.Write(%s);", builder, b.expr(part))
		}
		return
	}
	for _, part := range parts {
		builder += ".Append(" + b.expr(part) + ")"
	}
	b.line("%s;", builder)
}
