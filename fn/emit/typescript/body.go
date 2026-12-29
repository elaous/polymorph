package typescript

import (
	"fmt"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

type body struct {
	*generator
	out    strings.Builder
	indent int
	names  *emit.Namer
	vars   map[*ir.Var]string
	reads  map[*ir.Var]bool
	// assigned variables are declared with let.
	assigned map[*ir.Var]bool
	// views may hold a read-only input rather than a new array.
	views map[*ir.Var]bool
	// literals are locals tsc gives a literal type.
	literals map[*ir.Var]bool
	// narrowed counts the conditions that narrow a reference.
	narrowed map[string]int
	analyzed map[analysis]narrowing
	// aliases counts the constants being followed.
	aliases int
	defined map[*ir.Var]ir.Expr
	// host names the parameter that implements the host methods.
	host string
}

func (g *generator) function(out *strings.Builder, f *ir.Function) {
	b := &body{generator: g, indent: 1, names: g.namer(), vars: map[*ir.Var]string{}, reads: emit.Reads(f.All())}
	b.analyze(f)
	b.literals, b.narrowed = map[*ir.Var]bool{}, map[string]int{}
	b.analyzed, b.defined = map[analysis]narrowing{}, map[*ir.Var]ir.Expr{}
	for _, called := range emit.Calls(f.All()) {
		b.names.Unique(g.funcs[called])
	}
	var params, tags []string
	if f.Host != nil {
		b.host = b.names.Unique("host")
		params = append(params, b.host+": "+g.hosts[f.Host])
	}
	for _, p := range f.Params {
		name := b.name(p)
		params = append(params, name+": "+g.typeName(p.Type))
		if note := rangeNote(p.Type); note != "" {
			tags = append(tags, "@param "+name+" "+note)
		}
	}
	// With nothing to run at the call, the function is the generator.
	lazy := f.Stream && f.Items != nil && len(f.Body) == 0
	switch {
	case lazy:
		b.stmts(f.Items)
	case f.Stream && f.Items != nil:
		b.stmts(f.Body)
		b.line("return (function* () {")
		b.block(f.Items)
		b.line("})();")
	default:
		b.stmts(f.Body)
	}
	if helper, ok := g.blocks[f]; ok {
		var args []string
		for _, p := range f.Params {
			args = append(args, b.vars[p])
		}
		b.line("return %s(%s);", helper, strings.Join(args, ", "))
	}

	out.WriteString("\n")
	doc := f.Doc
	if f.Stream {
		doc = strings.TrimLeft(doc+"\n\nThe generator can be read once.", "\n")
	}
	docComment(out, "", emit.Doc(doc, f.Name, g.funcs[f]), tags)
	keyword := "export "
	if f.Private {
		keyword = ""
	}
	head := keyword + "function " + g.funcs[f] + "("
	if lazy {
		head = keyword + "function* " + g.funcs[f] + "("
	}
	tail := "): " + g.newType(f.Result) + " {"
	if f.Stream {
		tail = "): Generator<" + g.newType(*f.Result.Elem) + ", void, undefined> {"
	}
	if f.Host != nil {
		head = keyword + "async function " + g.funcs[f] + "("
		tail = "): Promise<" + g.newType(f.Result) + "> {"
	}
	signature := head + strings.Join(params, ", ") + tail
	if len(signature) > lineWidth {
		signature = head + "\n  " + strings.Join(params, ",\n  ") + ",\n" + tail
	}
	out.WriteString(signature + "\n" + b.out.String() + "}\n")
	if f.Orphan {
		// Only a block may call it, which the compiler may not see.
		out.WriteString("void " + g.funcs[f] + ";\n")
	}
}

func (b *body) analyze(f *ir.Function) {
	b.assigned, b.views = map[*ir.Var]bool{}, map[*ir.Var]bool{}
	for _, p := range f.Params {
		b.views[p] = true
	}
	// Repeats until no view reaches another variable.
	for changed := true; changed; {
		changed = false
		flow := func(v *ir.Var, value ir.Expr) {
			if value != nil && !b.views[v] && b.view(value) {
				b.views[v], changed = true, true
			}
		}
		ir.Walk(f.All(), func(s ir.Stmt) {
			switch s := s.(type) {
			case *ir.Let:
				flow(s.Var, s.Value)
			case *ir.Assign:
				b.assigned[s.Var] = true
				flow(s.Var, s.Value)
			case *ir.ForEach:
				if s.Item != nil && !b.views[s.Item] {
					b.views[s.Item], changed = true, true
				}
			}
		}, func(ir.Expr) {})
	}
}

func (b *body) view(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Ref:
		return b.views[e.Var]
	case *ir.Select, *ir.At, *ir.CheckedAt:
		return true
	case *ir.Cond:
		return b.view(e.Then) || b.view(e.Else)
	}
	return false
}

// iterable reports whether the list's static type supports for-of.
func (b *body) iterable(list ir.Expr) bool {
	t := list.Type()
	return t.Kind == ir.Bytes || !numeric(t.Elem.Kind) || !b.view(list)
}

func (b *body) name(v *ir.Var) string {
	b.vars[v] = b.names.Unique(camel(v.Name, false))
	return b.vars[v]
}

func (b *body) line(format string, args ...any) {
	b.out.WriteString(strings.Repeat("  ", b.indent))
	fmt.Fprintf(&b.out, format+"\n", args...)
}

// nest writes the statements of a block whose braces the caller writes.
func (b *body) nest(write func()) {
	b.names.Push()
	b.indent++
	write()
	b.indent--
	b.names.Pop()
}

func (b *body) block(stmts []ir.Stmt) { b.nest(func() { b.stmts(stmts) }) }

func (b *body) stmts(stmts []ir.Stmt) {
	var narrowed []func()
	for _, s := range stmts {
		b.stmt(s)
		if s, ok := s.(*ir.If); ok {
			// A branch that leaves narrows what follows.
			switch {
			case exits(s.Then):
				narrowed = append(narrowed, b.narrow(s.Cond, false))
			case exits(s.Else):
				narrowed = append(narrowed, b.narrow(s.Cond, true))
			}
		}
	}
	for _, release := range narrowed {
		release()
	}
}

func exits(stmts []ir.Stmt) bool {
	if len(stmts) == 0 {
		return false
	}
	switch s := stmts[len(stmts)-1].(type) {
	case *ir.Return, *ir.Fail, *ir.Break:
		return true
	case *ir.If:
		return exits(s.Then) && exits(s.Else)
	}
	return false
}

func (b *body) annotation(v *ir.Var) string {
	if b.views[v] {
		return b.typeName(v.Type)
	}
	return b.newType(v.Type)
}

func (b *body) stmt(s ir.Stmt) {
	switch s := s.(type) {
	case *ir.Let:
		b.let(s)
	case *ir.LetResults:
		value := b.expr(s.Value)
		var names []string
		for i, v := range s.Vars {
			if v == nil {
				continue
			}
			field, name := b.fields[s.Value.Func.Result.Message.Fields[i]], b.name(v)
			if field != name {
				field += ": " + name
			}
			names = append(names, field)
		}
		b.line("const { %s } = %s;", strings.Join(names, ", "), value)
	case *ir.Assign:
		b.assign(s)
	case *ir.If:
		b.ifStmt("", s)
	case *ir.ForEach:
		b.forEach(s)
	case *ir.ForRange:
		count := b.operand(s.Count, precAdditive)
		b.names.Push()
		i := b.name(s.Var)
		b.line("for (let %s = %d; %s < %s; %s++) {", i, s.Start, i, count, i)
		b.block(s.Body)
		b.line("}")
		b.names.Pop()
	case *ir.NewList:
		b.line("const %s: %s = [];", b.name(s.Var), b.newType(s.Var.Type))
	case *ir.Append:
		value := b.expr(s.Value)
		b.line("%s.push(%s);", b.vars[s.Var], value)
	case *ir.Insert:
		// A call computes key and value before checking.
		call, _ := b.call("insertUnique", b.vars[s.Var], b.expr(s.Key), b.expr(s.Value))
		b.line("%s;", call)
	case *ir.Discard:
		b.line("void %s;", b.vars[s.Var])
	case *ir.Break:
		b.line("break;")
	case *ir.Return:
		b.line("return %s;", b.expr(s.Value))
	case *ir.YieldAll:
		b.line("yield* %s;", b.expr(s.Value))
	case *ir.Yield:
		b.line("yield %s;", b.expr(s.Value))
	case *ir.Fail:
		message := quote(s.Message)
		if s.Text != nil {
			message = b.expr(s.Text)
		}
		b.line("throw new %s(%s);", errorClass(s.Kind), message)
	}
}

func errorClass(k ir.FailKind) string {
	switch k {
	case ir.Overflow, ir.IndexOutOfRange, ir.RangeOutOfBounds, ir.ConversionOutOfRange:
		return "RangeError"
	}
	return "Error"
}

func (b *body) let(s *ir.Let) {
	if s.Value == nil {
		b.line("let %s: %s;", b.name(s.Var), b.annotation(s.Var))
		return
	}
	value := b.expr(s.Value)
	b.literals[s.Var] = !b.assigned[s.Var] && b.literal(s.Value)
	if !b.assigned[s.Var] && s.Value.Type().Kind == ir.Bool {
		b.defined[s.Var] = s.Value
	}
	keyword, name := "const", b.name(s.Var)
	// Inference would narrow a message literal to its set fields.
	_, literal := s.Value.(*ir.ListValue)
	if s.Var.Type.Kind == ir.Record || literal {
		name += ": " + b.annotation(s.Var)
	}
	if b.assigned[s.Var] {
		keyword = "let"
		// Inference would be too narrow for later assignments.
		if k := s.Var.Type.Kind; !literal && (k == ir.List || k == ir.Bytes || k == ir.Map || k == ir.Set) {
			name += ": " + b.annotation(s.Var)
		}
	}
	b.line("%s %s = %s;", keyword, name, value)
}

var compound = map[ir.BinaryOp]string{ir.Add: "+=", ir.Sub: "-=", ir.Mul: "*="}

func (b *body) assign(s *ir.Assign) {
	name := b.vars[s.Var]
	switch e := s.Value.(type) {
	case *ir.Cond:
		if r, ok := e.Then.(*ir.Ref); ok && r.Var == s.Var && e.Then == e.Else {
			b.line("void (%s);", b.expr(e.If))
			return
		}
	case *ir.Binary:
		r, self := e.X.(*ir.Ref)
		k := e.X.Type().Kind
		op := compound[e.Op]
		exact := k == ir.Float64 || k == ir.String || big(k) || k.Unsigned() || k.Signed() && e.Op != ir.Mul
		if self && r.Var == s.Var && !e.Checked && op != "" && exact {
			if c, ok := e.Y.(*ir.Const); ok && k.Integer() && e.Op != ir.Mul && fmt.Sprint(c.Value) == "1" {
				b.line("%s%s;", name, op[:1]+op[:1])
				return
			}
			b.line("%s %s %s;", name, op, b.expr(e.Y))
			return
		}
	}
	b.line("%s = %s;", name, b.expr(s.Value))
}

func (b *body) ifStmt(prefix string, s *ir.If) {
	b.line("%sif (%s) {", prefix, b.expr(s.Cond))
	release := b.narrow(s.Cond, true)
	b.block(s.Then)
	release()
	defer b.narrow(s.Cond, false)()
	if len(s.Else) == 1 {
		if next, ok := s.Else[0].(*ir.If); ok {
			b.ifStmt("} else ", next)
			return
		}
	}
	if len(s.Else) > 0 {
		b.line("} else {")
		b.block(s.Else)
	}
	b.line("}")
}

func (b *body) forEach(s *ir.ForEach) {
	used := s.Item != nil && b.reads[s.Item]
	if b.iterable(s.List) {
		list := b.expr(s.List)
		b.names.Push()
		item := "_"
		if used {
			item = b.name(s.Item)
		}
		b.line("for (const %s of %s) {", item, list)
		b.block(s.Body)
	} else {
		list := b.operand(s.List, precAtom)
		b.names.Push()
		item := ""
		if used {
			item = b.name(s.Item)
		}
		i := b.position()
		b.line("for (let %s = 0; %s < %s.length; %s++) {", i, i, list, i)
		b.nest(func() {
			if used {
				b.line("const %s = %s[%s]!;", item, list, i)
			}
			b.stmts(s.Body)
		})
	}
	b.line("}")
	b.names.Pop()
}

// position names the counter of an indexed loop.
func (b *body) position() string {
	for _, name := range []string{"i", "j", "k"} {
		b.names.Push()
		free := b.names.Unique(name) == name
		b.names.Pop()
		if free {
			return b.names.Unique(name)
		}
	}
	return b.names.Unique("i")
}
