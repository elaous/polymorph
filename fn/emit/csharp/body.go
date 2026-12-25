package csharp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

type body struct {
	*class
	fn     *ir.Function
	out    strings.Builder
	depth  int
	scopes []*scope
	vars   map[*ir.Var]string
	reps   map[*ir.Var]rep
	reads  map[*ir.Var]bool
	// filled maps a loop to the array it fills by position.
	filled map[ir.Stmt]*ir.Var
	// index is the position variable of the filling loop.
	index map[*ir.Var]string
}

// C# rejects a name declared after a nested block used it.
type scope struct{ declared, nested map[string]bool }

func newScope() *scope { return &scope{map[string]bool{}, map[string]bool{}} }

var contextual = words("var await nameof dynamic nint nuint")

func (b *body) push() { b.scopes = append(b.scopes, newScope()) }

func (b *body) pop() {
	child := b.scopes[len(b.scopes)-1]
	b.scopes = b.scopes[:len(b.scopes)-1]
	parent := b.scopes[len(b.scopes)-1]
	for _, names := range []map[string]bool{child.declared, child.nested} {
		for n := range names {
			parent.nested[n] = true
		}
	}
}

func (b *body) unique(hint string) string {
	current := b.scopes[len(b.scopes)-1]
	taken := func(name string) bool {
		if contextual[name] || current.nested[name] {
			return true
		}
		for _, s := range b.scopes {
			if s.declared[name] {
				return true
			}
		}
		return false
	}
	name := hint
	for i := 1; taken(name); i++ {
		name = fmt.Sprintf("%s%d", hint, i)
	}
	current.declared[name] = true
	return escape(name)
}

func (b *body) declare(v *ir.Var) string {
	hint := camel(v.Name)
	if hint == "out" {
		hint = "results"
	}
	b.vars[v] = b.unique(hint)
	return b.vars[v]
}

func (c *class) function(out *strings.Builder, f *ir.Function) {
	b := &body{
		class: c, fn: f, depth: 2, scopes: []*scope{newScope()}, vars: map[*ir.Var]string{},
		reads: emit.Reads(f.Body), filled: map[ir.Stmt]*ir.Var{}, index: map[*ir.Var]string{},
	}
	b.plan(f)
	var params []string
	for _, p := range f.Params {
		params = append(params, c.typeName(p.Type, repSpan)+" "+b.declare(p))
	}
	b.stmts(f.Body)

	summary(out, "    ", f.Doc)
	head := "public static " + c.typeName(f.Result, repArray) + " " + c.methods[f]
	signature(out, "    ", head, params, "")
	out.WriteString("    {\n" + b.out.String() + "    }\n")
}

// plan chooses the representation of every list local.
func (b *body) plan(f *ir.Function) {
	appends := map[*ir.Var]int{}
	ir.Walk(f.Body, func(s ir.Stmt) {
		if a, ok := s.(*ir.Append); ok {
			appends[a.Var]++
		}
	}, func(ir.Expr) {})

	b.reps = map[*ir.Var]rep{}
	for _, p := range f.Params {
		if isSequence(p.Type) {
			b.reps[p] = repSpan
		}
	}
	var lists func(stmts []ir.Stmt)
	lists = func(stmts []ir.Stmt) {
		for i, s := range stmts {
			switch s := s.(type) {
			case *ir.NewList:
				b.reps[s.Var] = repList
				if loop := filling(stmts[i+1:], s.Var); s.Cap != nil && appends[s.Var] == 1 && loop != nil {
					b.reps[s.Var] = repArray
					b.filled[loop] = s.Var
				}
			case *ir.ForEach:
				if s.Item != nil && isSequence(s.Item.Type) {
					b.reps[s.Item] = repArray
				}
			}
			for _, block := range ir.Blocks(s) {
				lists(block)
			}
		}
	}
	lists(f.Body)

	for changed := true; changed; {
		changed = false
		ir.Walk(f.Body, func(s ir.Stmt) {
			var v *ir.Var
			var value ir.Expr
			switch s := s.(type) {
			case *ir.Let:
				v, value = s.Var, s.Value
			case *ir.Assign:
				v, value = s.Var, s.Value
			}
			if value == nil || !isSequence(v.Type) {
				return
			}
			if joined := join(b.reps[v], b.rep(value)); joined != b.reps[v] {
				b.reps[v], changed = joined, true
			}
		}, func(ir.Expr) {})
	}
}

// filling finds the loop that appends to v once per iteration.
func filling(stmts []ir.Stmt, v *ir.Var) ir.Stmt {
	for _, s := range stmts {
		var inner []ir.Stmt
		switch s := s.(type) {
		case *ir.ForEach:
			inner = s.Body
		case *ir.ForRange:
			if s.Start == 0 {
				inner = s.Body
			}
		}
		for _, x := range inner {
			if a, ok := x.(*ir.Append); ok && a.Var == v {
				return s
			}
		}
	}
	return nil
}

func join(a, b rep) rep {
	switch {
	case a == repNone || a == b:
		return b
	case b == repNone:
		return a
	case a == repSpan || b == repSpan:
		return repSpan
	}
	return repArray
}

func (b *body) line(format string, args ...any) {
	b.out.WriteString(strings.Repeat("    ", b.depth) + fmt.Sprintf(format, args...) + "\n")
}

func (b *body) open() {
	b.line("{")
	b.depth++
}

func (b *body) close() {
	b.depth--
	b.line("}")
}

func (b *body) block(stmts []ir.Stmt) {
	b.push()
	b.open()
	b.stmts(stmts)
	b.close()
	b.pop()
}

func (b *body) stmts(stmts []ir.Stmt) {
	for _, s := range stmts {
		b.stmt(s)
		// Statements after an always-taken exit would be unreachable.
		if i, ok := s.(*ir.If); ok && isConst(i.Cond, true) && leaves(i.Then) {
			return
		}
	}
}

func leaves(stmts []ir.Stmt) bool {
	switch stmts[len(stmts)-1].(type) {
	case *ir.Return, *ir.Fail, *ir.Break:
		return true
	}
	return false
}

// inlines reports whether an always-taken block needs no braces.
func inlines(stmts []ir.Stmt) bool {
	if leaves(stmts) {
		_, breaks := stmts[len(stmts)-1].(*ir.Break)
		return !breaks
	}
	return !slices.ContainsFunc(stmts, func(s ir.Stmt) bool {
		switch s.(type) {
		case *ir.Let, *ir.NewList:
			return true
		}
		return false
	})
}

// idle reports whether a loop body renders as nothing.
func idle(stmts []ir.Stmt) bool {
	return !slices.ContainsFunc(stmts, func(s ir.Stmt) bool {
		i, ok := s.(*ir.If)
		return !ok || !isConst(i.Cond, false) || !idle(i.Else)
	})
}

func isConst(e ir.Expr, value bool) bool {
	c, ok := e.(*ir.Const)
	return ok && c.Value == value
}

func (b *body) stmt(s ir.Stmt) {
	switch s := s.(type) {
	case *ir.Let:
		b.let(s)
	case *ir.Assign:
		b.assign(s)
	case *ir.If:
		b.ifStmt("if", s)
	case *ir.ForEach:
		if !idle(s.Body) {
			b.forEach(s)
		}
	case *ir.ForRange:
		if !idle(s.Body) {
			b.forRange(s)
		}
	case *ir.NewList:
		b.newList(s)
	case *ir.Append:
		item := elem(s.Var.Type)
		value := b.value(s.Value, sequenceRep(item))
		if i, ok := b.index[s.Var]; ok {
			b.line("%s[%s] = %s;", b.vars[s.Var], i, value)
			return
		}
		b.line("%s.Add(%s);", b.vars[s.Var], value)
	case *ir.Break:
		b.line("break;")
	case *ir.Return:
		b.line("return %s;", b.value(s.Value, sequenceRep(b.fn.Result)))
	case *ir.Fail:
		b.line("throw %s;", b.exception(s.Kind, s.Message))
	}
}

func sequenceRep(t ir.Type) rep {
	if isSequence(t) {
		return repArray
	}
	return repNone
}

func (b *body) let(s *ir.Let) {
	r := b.reps[s.Var]
	typ := b.typeName(s.Var.Type, r)
	if s.Value == nil {
		b.line("%s %s;", typ, b.declare(s.Var))
		return
	}
	var value string
	switch s.Value.(type) {
	case *ir.Const, *ir.Cond:
		// C# would infer int for narrow literals.
		if narrow(s.Var.Type.Kind) {
			value = b.expr(s.Value)
			break
		}
		value, typ = b.typed(s.Value), "var"
	default:
		value, typ = b.typed(s.Value), "var"
	}
	if r != repNone {
		value = b.value(s.Value, r)
		if b.rep(s.Value) != r {
			typ = b.typeName(s.Var.Type, r)
		}
	}
	b.line("%s %s = %s;", typ, b.declare(s.Var), value)
}

var compound = map[ir.BinaryOp]string{ir.Add: "+=", ir.Sub: "-=", ir.Mul: "*="}

func (b *body) assign(s *ir.Assign) {
	name := b.vars[s.Var]
	if c, ok := s.Value.(*ir.Cond); ok && c.Then == c.Else {
		if r, ok := c.Then.(*ir.Ref); ok && r.Var == s.Var {
			b.line("_ = %s;", b.expr(c.If))
			return
		}
	}
	if e, ok := s.Value.(*ir.Binary); ok && !e.Checked {
		r, self := e.X.(*ir.Ref)
		k := e.X.Type().Kind
		if op := compound[e.Op]; self && r.Var == s.Var && op != "" && k.Numeric() && k != ir.Float32 {
			if c, ok := e.Y.(*ir.Const); ok && k.Integer() && e.Op != ir.Mul && fmt.Sprint(c.Value) == "1" {
				b.line("%s%s;", name, op[:1]+op[:1])
				return
			}
			b.line("%s %s %s;", name, op, b.expr(e.Y))
			return
		}
	}
	b.line("%s = %s;", name, b.value(s.Value, b.reps[s.Var]))
}

func (b *body) ifStmt(keyword string, s *ir.If) {
	switch {
	case isConst(s.Cond, true) && keyword == "if" && inlines(s.Then):
		b.stmts(s.Then)
		return
	case isConst(s.Cond, false):
		if len(s.Else) > 0 {
			b.block(s.Else)
		}
		return
	case isConst(s.Cond, true):
		b.line("%s (true)", keyword)
		b.block(s.Then)
		return
	}
	b.line("%s (%s)", keyword, b.expr(s.Cond))
	b.block(s.Then)
	if len(s.Else) == 0 {
		return
	}
	if next, ok := s.Else[0].(*ir.If); ok && len(s.Else) == 1 {
		if _, constant := next.Cond.(*ir.Const); !constant {
			b.ifStmt("else if", next)
			return
		}
	}
	b.line("else")
	b.block(s.Else)
}

func (b *body) newList(s *ir.NewList) {
	var size string
	if s.Cap != nil {
		size = b.expr(s.Cap)
	}
	item := b.typeName(elem(s.Var.Type), repArray)
	if b.reps[s.Var] == repArray {
		suffix := ""
		if i := strings.Index(item, "["); i >= 0 {
			item, suffix = item[:i], item[i:]
		}
		b.line("var %s = new %s[%s]%s;", b.declare(s.Var), item, size, suffix)
		return
	}
	b.line("var %s = new %s(%s);", b.declare(s.Var), b.typeName(s.Var.Type, repList), size)
}

// exits reports whether a loop body never completes an iteration.
func exits(stmts []ir.Stmt) bool {
	return slices.ContainsFunc(stmts, func(s ir.Stmt) bool {
		i, ok := s.(*ir.If)
		return ok && isConst(i.Cond, true) && leaves(i.Then)
	})
}

func (b *body) counted(i, start, count string, stmts []ir.Stmt, first func()) {
	step := " " + i + "++"
	// The compiler rejects an unreachable increment.
	if exits(stmts) {
		step = ""
	}
	b.line("for (var %s = %s; %s < %s;%s)", i, start, i, count, step)
	b.open()
	if first != nil {
		first()
	}
	b.stmts(stmts)
	b.close()
}

func (b *body) forEach(s *ir.ForEach) {
	list := b.operand(s.List, precAtom)
	target := b.filled[s]
	b.push()
	switch {
	case target != nil || s.Item == nil || !b.reads[s.Item]:
		i := b.unique("i")
		if target != nil {
			b.index[target] = i
		}
		b.counted(i, "0", list+"."+b.length(s.List), s.Body, func() {
			if s.Item != nil && b.reads[s.Item] {
				b.line("var %s = %s[%s];", b.declare(s.Item), list, i)
			}
		})
	default:
		b.line("foreach (var %s in %s)", b.declare(s.Item), list)
		b.open()
		b.stmts(s.Body)
		b.close()
	}
	b.pop()
}

func (b *body) forRange(s *ir.ForRange) {
	count := b.expr(s.Count)
	b.push()
	i := b.declare(s.Var)
	if target := b.filled[s]; target != nil {
		b.index[target] = i
	}
	b.counted(i, fmt.Sprint(s.Start), count, s.Body, nil)
	b.pop()
}
