package csharp

import (
	"fmt"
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
	// host and token name the parameters of a method that calls a host.
	host, token string
	builders    map[*ir.Var]string
	// counts names the code point count of a built string.
	counts map[*ir.Var]string
	// watched names the search state of a built string.
	watched map[*ir.Var]map[watch]string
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
	code := accumulate(f.Body)
	b := &body{
		class: c, fn: f, depth: 2, scopes: []*scope{newScope()}, vars: map[*ir.Var]string{},
		reads: emit.Reads(code), builders: map[*ir.Var]string{}, counts: map[*ir.Var]string{}, watched: map[*ir.Var]map[watch]string{},
	}
	b.plan(f, code)
	// Async methods cannot take spans.
	passing := repSpan
	if f.Host != nil {
		passing = repArray
	}
	var params []string
	for _, p := range f.Params {
		params = append(params, c.typeName(p.Type, passing)+" "+b.declare(p))
	}
	if f.Host != nil {
		b.host, b.token = b.unique("host"), b.unique("cancellationToken")
		c.usings["System.Threading"] = true
		c.usings["System.Threading.Tasks"] = true
		params = append([]string{c.hosts[f.Host] + " " + b.host}, params...)
		token := c.framework("CancellationToken") + " " + b.token
		if !f.Private {
			token += " = default"
		}
		params = append(params, token)
	}
	b.stmts(code)

	summary(out, "    ", emit.Doc(f.Doc, f.Name, c.methods[f]))
	access := "public"
	if f.Private {
		access = "private"
	}
	result := c.typeName(f.Result, repArray)
	if f.Host != nil {
		result = "async Task<" + result + ">"
	}
	head := access + " static " + result + " " + c.methods[f]
	signature(out, "    ", head, params, "")
	out.WriteString("    {\n" + b.out.String() + "    }\n")
}

// plan chooses the representation of every list local.
func (b *body) plan(f *ir.Function, code []ir.Stmt) {
	b.reps = map[*ir.Var]rep{}
	for _, p := range f.Params {
		if isSequence(p.Type) {
			b.reps[p] = repSpan
			if f.Host != nil {
				b.reps[p] = repArray
			}
		}
	}
	var lists func(stmts []ir.Stmt)
	lists = func(stmts []ir.Stmt) {
		for _, s := range stmts {
			switch s := s.(type) {
			case *ir.LetResults:
				for _, v := range s.Vars {
					if v != nil && isSequence(v.Type) {
						b.reps[v] = repArray
					}
				}
			case *ir.NewList:
				b.reps[s.Var] = repList
				if s.Cap != nil {
					b.reps[s.Var] = repArray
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
	lists(code)

	for changed := true; changed; {
		changed = false
		ir.Walk(code, func(s ir.Stmt) {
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
	}
}

func (b *body) stmt(s ir.Stmt) {
	switch s := s.(type) {
	case *ir.Let:
		b.let(s)
	case *ir.LetResults:
		value := b.expr(s.Value)
		names := make([]string, len(s.Vars))
		for i, v := range s.Vars {
			names[i] = "_"
			if v != nil {
				names[i] = b.declare(v)
			}
		}
		b.line("var (%s) = %s;", strings.Join(names, ", "), value)
	case *ir.Assign:
		b.assign(s)
	case *ir.If:
		b.ifStmt("if", s)
	case *ir.ForEach:
		b.loop(s, func() { b.forEach(s) })
	case *ir.ForRange:
		b.loop(s, func() { b.forRange(s) })
	case *ir.NewList:
		b.newList(s)
	case *ir.Append:
		item := elem(s.Var.Type)
		value := b.value(s.Value, sequenceRep(item))
		if s.At != nil {
			b.line("%s[%s] = %s;", b.vars[s.Var], b.vars[s.At], value)
			return
		}
		b.line("%s.Add(%s);", b.vars[s.Var], value)
	case *ir.Break:
		b.line("break;")
	case *ir.Return:
		if list, ok := s.Value.(*ir.ListValue); ok {
			b.line("return [%s];", b.items(list))
			return
		}
		if sum, ok := s.Value.(*ir.Binary); ok && sum.Type().Kind == ir.List {
			b.line("return [%s];", b.spread(sum))
			return
		}
		b.line("return %s;", b.value(s.Value, sequenceRep(b.fn.Result)))
	case *ir.Fail:
		if s.Text != nil {
			b.line("throw new %s(%s);", b.framework(exceptions[s.Kind]), b.expr(s.Text))
			return
		}
		b.line("throw %s;", b.exception(s.Kind, s.Message))
	}
}

func parameterRep(t ir.Type) rep {
	if isSequence(t) {
		return repSpan
	}
	return repNone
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
	if parts, ok := appendsTo(s.Value, s.Var); ok && b.builders[s.Var] != "" {
		b.append(s.Var, parts)
		return
	}
	parts, ok := emit.Appended(s.Value, s.Var)
	if ok && s.Var.Type.Kind == ir.String {
		out := make([]string, len(parts))
		for i, part := range parts {
			out[i] = b.operand(part, precAdd)
		}
		b.line("%s += %s;", name, strings.Join(out, " + "))
		return
	}
	if c := unchanged(s); c != nil {
		b.line("_ = %s;", b.expr(c))
		return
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
	b.line("%s (%s)", keyword, b.expr(s.Cond))
	b.block(s.Then)
	if len(s.Else) == 0 {
		return
	}
	if next, ok := s.Else[0].(*ir.If); ok && len(s.Else) == 1 {
		b.ifStmt("else if", next)
		return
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

func (b *body) counted(i, start, count string, stmts []ir.Stmt, first func()) {
	b.line("for (var %s = %s; %s < %s; %s++)", i, start, i, count, i)
	b.open()
	if first != nil {
		first()
	}
	b.stmts(stmts)
	b.close()
}

func (b *body) forEach(s *ir.ForEach) {
	list := b.operand(s.List, precAtom)
	b.push()
	switch {
	case s.Index != nil || s.Item == nil || !b.reads[s.Item]:
		var i string
		if s.Index != nil {
			i = b.declare(s.Index)
		} else {
			i = b.unique("i")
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
	b.counted(i, fmt.Sprint(s.Start), count, s.Body, nil)
	b.pop()
}
