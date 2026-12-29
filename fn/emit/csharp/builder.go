package csharp

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/elaous/polymorph/fn/ir"
)

func (b *body) loop(s ir.Stmt, write func()) {
	grown := b.grown(s)
	reps := map[*ir.Var]rep{}
	for _, v := range grown {
		b.startBuilder(v)
		if counted(s, v) {
			b.counts[v] = b.unique(strings.TrimPrefix(b.vars[v], "@") + "Length")
			b.line("var %s = %s(%s);", b.counts[v], b.use(codePointCount), b.vars[v])
		}
		for _, w := range watches(s, v) {
			b.startWatch(v, w)
		}
		// Reads in the loop see the buffer as a span.
		if v.Type.Kind == ir.Bytes {
			reps[v], b.reps[v] = b.reps[v], repSpan
		}
	}
	write()
	for _, v := range grown {
		if held, ok := reps[v]; ok {
			b.reps[v] = held
		}
		delete(b.counts, v)
		delete(b.watched, v)
		b.finishBuilder(v)
	}
}

// grown lists the outer locals that loop only appends to.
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
		if local[v] || b.builders[v] != "" || slices.Contains(out, v) {
			continue
		}
		if onlyAppended(loop, v) {
			out = append(out, v)
		}
	}
	return out
}

// onlyAppended reports whether a builder can serve every use of v.
func onlyAppended(loop ir.Stmt, v *ir.Var) bool {
	appends := 0
	changing := map[*ir.Var]bool{}
	ir.Walk([]ir.Stmt{loop}, func(s ir.Stmt) {
		if a, ok := s.(*ir.Assign); ok {
			changing[a.Var] = true
		}
	}, func(ir.Expr) {})
	var served func(stmts []ir.Stmt) bool
	served = func(stmts []ir.Stmt) bool {
		for _, s := range stmts {
			exprs := ir.Exprs(s)
			if a, ok := s.(*ir.Assign); ok && a.Var == v {
				if parts, ok := appendsTo(a.Value, v); ok {
					appends++
					exprs = parts
				} else if c := unchanged(a); c != nil {
					exprs = []ir.Expr{c}
				} else {
					return false
				}
			}
			if slices.ContainsFunc(exprs, func(e ir.Expr) bool { return !answers(e, v, changing) }) {
				return false
			}
			for _, block := range ir.Blocks(s) {
				if !served(block) {
					return false
				}
			}
		}
		return true
	}
	return served([]ir.Stmt{loop}) && appends > 0
}

// answers reports whether reading v in e costs no copy.
func answers(e ir.Expr, v *ir.Var, changing map[*ir.Var]bool) bool {
	if v.Type.Kind == ir.Bytes {
		return true
	}
	if empty, _, ok := emptiness(e); ok && empty == v {
		return true
	}
	if r, ok := readOf(e, v); ok {
		served := func(o ir.Expr) bool { return answers(o, v, changing) }
		return !slices.ContainsFunc(r.operands, func(o ir.Expr) bool {
			// Another builder's variable is stale.
			stale := r.state != nil || r.text
			return stale && slices.ContainsFunc(mentioned(o), func(u *ir.Var) bool { return changing[u] }) || !served(o)
		}) && !slices.ContainsFunc(r.parts, func(p ir.Expr) bool { return !served(p) })
	}
	operands := ir.Operands(e)
	switch e := e.(type) {
	case *ir.Ref:
		return e.Var != v
	case *ir.RuneCount:
		if parts, ok := measured(e.X, v); ok {
			operands = parts
		}
	case *ir.Binary:
		if other, ok := compared(e, v); ok {
			// Another builder's variable is stale.
			if slices.ContainsFunc(mentioned(other), func(u *ir.Var) bool { return changing[u] }) {
				return false
			}
			operands = []ir.Expr{other}
		}
	case *ir.Call:
		if (e.Func == ir.StartsWith || e.Func == ir.EndsWith) && isRef(e.Args[0], v) {
			operands = e.Args[1:]
		}
	}
	return !slices.ContainsFunc(operands, func(o ir.Expr) bool { return !answers(o, v, changing) })
}

// measured returns what e adds to v, when only its size is read.
func measured(e ir.Expr, v *ir.Var) ([]ir.Expr, bool) {
	head, parts := chain(e)
	grows := isRef(head, v) && !slices.ContainsFunc(parts, func(p ir.Expr) bool { return reads(p, v) })
	return parts, grows
}

// compared returns what an equality compares v with.
func compared(e *ir.Binary, v *ir.Var) (ir.Expr, bool) {
	if e.Op != ir.Eq && e.Op != ir.Ne {
		return nil, false
	}
	x, other := e.X, e.Y
	if !isRef(x, v) {
		x, other = other, x
	}
	return other, isRef(x, v) && !reads(other, v)
}

func mentioned(e ir.Expr) []*ir.Var {
	var out []*ir.Var
	if r, ok := e.(*ir.Ref); ok {
		out = append(out, r.Var)
	}
	for _, o := range ir.Operands(e) {
		out = append(out, mentioned(o)...)
	}
	return out
}

// appendsTo returns what an assignment adds to v.
func appendsTo(value ir.Expr, v *ir.Var) ([]ir.Expr, bool) {
	head, parts := chain(value)
	return parts, isRef(head, v) && len(parts) > 0
}

// counted reports whether the loop needs the code point count of v.
func counted(loop ir.Stmt, v *ir.Var) bool {
	if v.Type.Kind != ir.String {
		return false
	}
	var needs func(e ir.Expr) bool
	needs = func(e ir.Expr) bool {
		if empty, _, ok := emptiness(e); ok && empty == v {
			return false
		}
		if r, ok := readOf(e, v); ok && r.count {
			return true
		}
		if n, ok := e.(*ir.RuneCount); ok {
			if _, ok := measured(n.X, v); ok {
				return true
			}
		}
		return slices.ContainsFunc(ir.Operands(e), needs)
	}
	found := false
	ir.Walk([]ir.Stmt{loop}, func(s ir.Stmt) {
		found = found || slices.ContainsFunc(ir.Exprs(s), needs)
	}, func(ir.Expr) {})
	return found
}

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

func (b *body) append(v *ir.Var, parts []ir.Expr) {
	builder, count := b.builders[v], b.counts[v]
	// Later parts must not see earlier appends.
	save := count != "" || b.watched[v] != nil || slices.ContainsFunc(parts[1:], func(p ir.Expr) bool { return reads(p, v) })
	texts := make([]string, len(parts))
	var counts []string
	for i, part := range parts {
		c, constant := part.(*ir.Const)
		switch {
		case constant && count != "":
			texts[i] = b.expr(part)
			counts = append(counts, strconv.Itoa(utf8.RuneCountInString(c.Value.(string))))
		case constant || !save:
			texts[i] = b.expr(part)
		default:
			value := b.expr(part)
			// Async methods cannot hold spans.
			if v.Type.Kind == ir.Bytes && b.host != "" {
				value = b.value(part, repArray)
			}
			texts[i] = b.unique("part")
			b.line("var %s = %s;", texts[i], value)
			if count != "" {
				counts = append(counts, b.use(codePointCount)+"("+texts[i]+")")
			}
		}
	}
	if v.Type.Kind == ir.Bytes {
		for _, text := range texts {
			b.line("%s.Write(%s);", builder, text)
		}
		return
	}
	for _, text := range texts {
		builder += ".Append(" + text + ")"
	}
	b.line("%s;", builder)
	if count != "" {
		b.line("%s += %s;", count, strings.Join(counts, " + "))
	}
	b.feed(v, texts)
}

// size is the size of a built value plus what follows it.
func (b *body) size(e ir.Expr) (string, bool) {
	e = unlowered(e)
	head, parts := chain(e)
	r, ok := head.(*ir.Ref)
	if !ok || b.builders[r.Var] == "" {
		return "", false
	}
	if _, ok := measured(e, r.Var); !ok {
		return "", false
	}
	text := r.Var.Type.Kind == ir.String
	var sizes []string
	if !text && len(parts) == 0 {
		return "", false
	}
	switch {
	case text && b.counts[r.Var] == "":
		return "", false
	case text:
		sizes = append(sizes, b.counts[r.Var])
	default:
		sizes = append(sizes, b.builders[r.Var]+".WrittenCount")
	}
	for _, p := range parts {
		c, constant := p.(*ir.Const)
		switch {
		case text && constant:
			sizes = append(sizes, strconv.Itoa(utf8.RuneCountInString(c.Value.(string))))
		case text:
			sizes = append(sizes, b.use(codePointCount)+"("+b.expr(p)+")")
		default:
			sizes = append(sizes, b.operand(p, precAtom)+".Length")
		}
	}
	return strings.Join(sizes, " + "), true
}

// built is the builder holding the string that e reads.
func (b *body) built(e ir.Expr) (string, bool) {
	for v, states := range b.watched {
		if parts, lowered, ok := viewOf(e, v); ok && lowered && len(parts) == 0 {
			name, ok := states[watch{kind: watchLower, lowered: true}]
			return name, ok
		}
	}
	r, ok := e.(*ir.Ref)
	if !ok || r.Var.Type.Kind != ir.String || b.builders[r.Var] == "" {
		return "", false
	}
	return b.builders[r.Var], true
}
