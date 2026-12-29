package golang

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

type body struct {
	*generator
	fn    *ir.Function
	out   strings.Builder
	names *emit.Namer
	vars  map[*ir.Var]string
	reads map[*ir.Var]bool
	// positions are the loop variables that index a list.
	positions map[*ir.Var]bool
	// errScopes says which open blocks declare err.
	errScopes []bool
	// yield names the callback while the items are written.
	yield string
	// errTop declares err at the function's top.
	errTop bool
	// results are the named results, in order.
	results []result
}

type result struct {
	name string
	t    ir.Type
	// taken is set once a local is this result.
	taken bool
}

func (g *generator) function(out *strings.Builder, f *ir.Function) {
	b := &body{generator: g, fn: f, names: g.namer(), vars: map[*ir.Var]string{}, reads: emit.Reads(f.All()), errScopes: []bool{false}, positions: map[*ir.Var]bool{}}
	ir.Walk(f.All(), func(s ir.Stmt) {
		if a, ok := s.(*ir.Append); ok && a.At != nil {
			b.positions[a.At] = true
		}
	}, func(ir.Expr) {})
	var params []string
	if f.Host != nil {
		params = append(params, b.names.Unique("ctx")+" context.Context", b.names.Unique("host")+" "+g.hosts[f.Host])
	}
	for i, p := range f.Params {
		name := b.name(p, p.Name)
		if i+1 < len(f.Params) && f.Params[i+1].Type.Equal(p.Type) {
			params = append(params, name)
			continue
		}
		params = append(params, name+" "+g.typeName(p.Type))
	}
	var result string
	if f.Stream {
		g.imports["iter"] = true
		result = b.sequence()
		if f.Fails {
			result = "(" + result + ", error)"
		}
	} else if m := f.Result.Message; m != nil && m.Results {
		result = b.namedResults(m)
	} else if result = g.typeName(f.Result); f.Fails {
		result = "(" + result + ", error)"
	}
	b.stmts(f.Body)
	if f.Items != nil {
		b.items()
	}
	if helper, ok := g.blocks[f]; ok {
		var args []string
		for _, p := range f.Params {
			args = append(args, b.vars[p])
		}
		call := helper + "(" + strings.Join(args, ", ") + ")"
		if f.Fails {
			call += ", nil"
		}
		b.line("return %s", call)
	}

	out.WriteString("\n")
	doc := emit.Doc(f.Doc, f.Name, g.funcs[f])
	if f.Stream {
		doc = strings.TrimLeft(doc+"\n\nThe sequence is meant to be iterated once.", "\n")
	}
	comment(out, doc)
	fmt.Fprintf(out, "func %s(%s) %s {\n", g.funcs[f], strings.Join(params, ", "), result)
	if b.errTop {
		out.WriteString("var err error\n")
	}
	out.WriteString(b.out.String())
	out.WriteString("}\n")
}

// sequence is the type a stream function returns.
func (b *body) sequence() string {
	item := b.typeName(*b.fn.Result.Elem)
	if b.fn.ItemsFail {
		return "iter.Seq2[" + item + ", error]"
	}
	return "iter.Seq[" + item + "]"
}

// items returns the closure that yields the stream.
func (b *body) items() {
	yield := b.names.Unique("yield")
	out := b.typeName(*b.fn.Result.Elem)
	if b.fn.ItemsFail {
		out += ", error"
	}
	signature := "func(" + yield + " func(" + out + ") bool)"
	outer, errTop, errScopes := b.out, b.errTop, b.errScopes
	b.out, b.errTop, b.errScopes, b.yield = strings.Builder{}, false, []bool{false}, yield
	b.names.Push()
	b.stmts(b.fn.Items)
	b.names.Pop()
	inner, declare := b.out.String(), b.errTop
	b.out, b.errTop, b.errScopes, b.yield = outer, errTop, errScopes, ""
	if declare {
		inner = "var err error\n" + inner
	}
	end := ""
	if b.fn.Fails {
		end = ", nil"
	}
	b.line("return %s {\n%s}%s", signature, inner, end)
}

// namedResults claims the result names and returns their declaration.
func (b *body) namedResults(m *ir.Message) string {
	var parts []string
	for i, f := range m.Fields {
		name := b.names.Unique(camel(f.Name, false))
		b.results = append(b.results, result{name: name, t: f.Type})
		if i+1 < len(m.Fields) && m.Fields[i+1].Type.Equal(f.Type) {
			parts = append(parts, name)
			continue
		}
		parts = append(parts, name+" "+b.typeName(f.Type))
	}
	if b.fn.Fails {
		parts = append(parts, "err error")
		b.errScopes[0] = true
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// local names v; a top-level local can be the result it is named for.
func (b *body) local(v *ir.Var) (name, define string) {
	if len(b.errScopes) == 1 {
		for i, r := range b.results {
			if !r.taken && r.name == camel(v.Name, false) && r.t.Equal(v.Type) {
				b.results[i].taken = true
				b.vars[v] = r.name
				return r.name, "="
			}
		}
	}
	return b.name(v, v.Name), ":="
}

func (b *body) declare(v *ir.Var) {
	if name, define := b.local(v); define == ":=" {
		b.line("var %s %s", name, b.typeName(v.Type))
	}
}

func (b *body) name(v *ir.Var, hint string) string {
	b.vars[v] = b.names.Unique(camel(hint, false))
	return b.vars[v]
}

func (b *body) line(format string, args ...any) {
	fmt.Fprintf(&b.out, format+"\n", args...)
}

func (b *body) open() {
	b.names.Push()
	b.errScopes = append(b.errScopes, false)
}

func (b *body) close() {
	b.names.Pop()
	b.errScopes = b.errScopes[:len(b.errScopes)-1]
}

func (b *body) block(stmts []ir.Stmt) {
	b.open()
	b.stmts(stmts)
	b.close()
}

func (b *body) stmts(stmts []ir.Stmt) {
	for _, s := range stmts {
		b.stmt(s)
	}
}

func (b *body) failure(value string) {
	if b.yield != "" {
		b.line("%s(%s, %s)\nreturn", b.yield, b.zero(*b.fn.Result.Elem), value)
		return
	}
	if b.fn.Stream {
		b.line("return nil, %s", value)
		return
	}
	zeros := []string{}
	if len(b.results) == 0 {
		zeros = append(zeros, b.zero(b.fn.Result))
	}
	for _, r := range b.results {
		zeros = append(zeros, b.zero(r.t))
	}
	b.line("return %s, %s", strings.Join(zeros, ", "), value)
}

func (b *body) check() {
	b.line("if err != nil {")
	b.failure("err")
	b.line("}")
}

// plain reports whether e prints without statements of its own.
func plain(e ir.Expr) bool {
	if _, ok := e.(*ir.Cond); ok || ir.Failure(e) != ir.NoFailure {
		return false
	}
	return !slices.ContainsFunc(ir.Operands(e), func(o ir.Expr) bool { return !plain(o) })
}

func (b *body) stmt(s ir.Stmt) {
	switch s := s.(type) {
	case *ir.Let:
		b.let(s)
	case *ir.LetResults:
		b.letResults(s)
	case *ir.Assign:
		b.assign(b.vars[s.Var], s.Var, s.Value)
	case *ir.If:
		b.ifStmt("if", s)
	case *ir.ForEach:
		list := b.expr(s.List)
		b.open()
		index := "_"
		if s.Index != nil {
			index = b.names.Position()
			b.vars[s.Index] = index
		}
		switch {
		case b.reads[s.Item]:
			b.line("for %s, %s := range %s {", index, b.name(s.Item, s.Item.Name), list)
		case s.Index != nil:
			b.line("for %s := range %s {", index, list)
		default:
			b.line("for range %s {", list)
		}
		b.stmts(s.Body)
		b.close()
		b.line("}")
	case *ir.ForRange:
		b.forRange(s)
	case *ir.NewList:
		if s.Cap == nil {
			b.declare(s.Var)
			return
		}
		size := b.expr(s.Cap)
		name, define := b.local(s.Var)
		b.line("%s %s make(%s, %s)", name, define, b.typeName(s.Var.Type), size)
	case *ir.Append:
		value := b.expr(s.Value)
		out := b.vars[s.Var]
		if s.At != nil {
			b.line("%s[%s] = %s", out, b.vars[s.At], value)
			return
		}
		b.line("%s = append(%s, %s)", out, out, value)
	case *ir.Insert:
		key := b.expr(s.Key)
		value := b.expr(s.Value)
		out := b.vars[s.Var]
		b.line("if _, found := %s[%s]; found {", out, key)
		b.errors[ir.DuplicateKey] = true
		b.failure("errDuplicate")
		b.line("}")
		b.line("%s[%s] = %s", out, key, value)
	case *ir.Discard:
		b.line("_ = %s", b.vars[s.Var])
	case *ir.Break:
		b.line("break")
	case *ir.Return:
		b.ret(s.Value)
	case *ir.Yield:
		value := b.expr(s.Value)
		if b.fn.ItemsFail {
			value += ", nil"
		}
		b.line("if !%s(%s) {\nreturn\n}", b.yield, value)
	case *ir.YieldAll:
		items := b.expr(s.Value)
		item := b.names.Unique("item")
		switch {
		case s.Value.Func.ItemsFail:
			b.line("for %s, err := range %s {\nif !%s(%s, err) || err != nil {\nreturn\n}\n}", item, items, b.yield, item)
		case b.fn.ItemsFail:
			b.line("for %s := range %s {\nif !%s(%s, nil) {\nreturn\n}\n}", item, items, b.yield, item)
		default:
			b.line("for %s := range %s {\nif !%s(%s) {\nreturn\n}\n}", item, items, b.yield, item)
		}
	case *ir.Fail:
		message := strconv.Quote(s.Message)
		if s.Text != nil {
			if c, ok := s.Text.(*ir.Cond); ok {
				message = b.temp("message", c)
			} else {
				message = b.expr(s.Text)
			}
		}
		b.imports["errors"] = true
		b.failure("errors.New(" + message + ")")
	}
}

func (b *body) let(s *ir.Let) {
	if s.Value == nil {
		b.declare(s.Var)
		return
	}
	if c, ok := s.Value.(*ir.Cond); ok {
		if _, nested := c.Else.(*ir.Cond); nested {
			b.declare(s.Var)
			b.assign(b.vars[s.Var], s.Var, c)
			return
		}
		cond := b.expr(c.If)
		other := b.typed(c.Else)
		name, define := b.local(s.Var)
		b.line("%s %s %s", name, define, other)
		b.line("if %s {", cond)
		b.open()
		b.assign(name, s.Var, c.Then)
		b.close()
		b.line("}")
		return
	}
	if ir.Failure(s.Value) != ir.NoFailure {
		call := b.call(s.Value)
		name, define := b.local(s.Var)
		b.line("%s, err %s %s", name, define, call)
		b.errScopes[len(b.errScopes)-1] = true
		b.check()
		return
	}
	value := b.typed(s.Value)
	name, define := b.local(s.Var)
	b.line("%s %s %s", name, define, value)
}

func (b *body) letResults(s *ir.LetResults) {
	names, define := make([]string, len(s.Vars)), "="
	for i, v := range s.Vars {
		names[i] = "_"
		if v == nil {
			continue
		}
		var op string
		if names[i], op = b.local(v); op == ":=" {
			define = op
		}
	}
	fails := s.Value.Func.Fails
	if fails {
		if !slices.Contains(b.errScopes, true) {
			define = ":="
		}
		names = append(names, "err")
	}
	b.line("%s %s %s", strings.Join(names, ", "), define, b.funcCall(s.Value))
	if fails {
		b.errScopes[len(b.errScopes)-1] = true
		b.check()
	}
}

var compound = map[ir.BinaryOp]string{ir.Add: "+=", ir.Sub: "-=", ir.Mul: "*="}

func (b *body) assign(name string, v *ir.Var, value ir.Expr) {
	switch e := value.(type) {
	case *ir.Cond:
		if r, ok := e.Then.(*ir.Ref); ok && r.Var == v && e.Then == e.Else {
			b.line("_ = %s", b.expr(e.If))
			return
		}
		b.choose(name, v, e)
		return
	case *ir.Binary:
		r, self := e.X.(*ir.Ref)
		k := e.X.Type().Kind
		// A float product has to be rounded before it is stored.
		op := compound[e.Op]
		if self && r.Var == v && !e.Checked && op != "" && (k.Numeric() || k == ir.String) && !(e.Op == ir.Mul && k.Float()) {
			if c, ok := e.Y.(*ir.Const); ok && k.Integer() && e.Op != ir.Mul && fmt.Sprint(c.Value) == "1" {
				b.line("%s%s", name, op[:1]+op[:1])
				return
			}
			b.line("%s %s %s", name, op, b.expr(e.Y))
			return
		}
	}
	if ir.Failure(value) != ir.NoFailure {
		call := b.call(value)
		if !slices.Contains(b.errScopes, true) {
			b.errTop, b.errScopes[0] = true, true
		}
		b.line("%s, err = %s", name, call)
		b.check()
		return
	}
	b.line("%s = %s", name, b.expr(value))
}

// choose assigns a conditional, chaining nested ones as else-if.
func (b *body) choose(name string, v *ir.Var, e *ir.Cond) {
	// go vet rejects self-assignment.
	if keeps(e.Then, v) && !keeps(e.Else, v) {
		e = &ir.Cond{If: &ir.Unary{Op: ir.Not, X: e.If}, Then: e.Else, Else: e.Then}
	}
	b.line("if %s {", b.expr(e.If))
	b.open()
	b.assign(name, v, e.Then)
	b.close()
	if next, ok := e.Else.(*ir.Cond); ok && plain(next.If) && next.Then != next.Else {
		b.out.WriteString("} else ")
		b.choose(name, v, next)
		return
	}
	if !keeps(e.Else, v) {
		b.line("} else {")
		b.open()
		b.assign(name, v, e.Else)
		b.close()
	}
	b.line("}")
}

func keeps(e ir.Expr, v *ir.Var) bool {
	r, ok := e.(*ir.Ref)
	return ok && r.Var == v
}

func (b *body) ifStmt(keyword string, s *ir.If) {
	b.line("%s %s {", keyword, b.expr(s.Cond))
	b.block(s.Then)
	if len(s.Else) == 0 {
		b.line("}")
		return
	}
	if next, ok := s.Else[0].(*ir.If); ok && len(s.Else) == 1 && plain(next.Cond) {
		b.out.WriteString("} else ")
		b.ifStmt("if", next)
		return
	}
	b.line("} else {")
	b.block(s.Else)
	b.line("}")
}

func (b *body) forRange(s *ir.ForRange) {
	if n, ok := s.Count.(*ir.Len); ok && s.Start == 0 {
		list := b.expr(n.X)
		b.open()
		if b.reads[s.Var] || b.positions[s.Var] {
			b.line("for %s := range %s {", b.name(s.Var, s.Var.Name), list)
		} else {
			b.line("for range %s {", list)
		}
	} else {
		count := b.expr(s.Count)
		b.open()
		i := b.name(s.Var, s.Var.Name)
		b.line("for %s := %d; %s < %s; %s++ {", i, s.Start, i, count, i)
	}
	b.stmts(s.Body)
	b.close()
	b.line("}")
}

func (b *body) ret(value ir.Expr) {
	if c, ok := value.(*ir.Cond); ok {
		b.line("if %s {", b.expr(c.If))
		b.open()
		b.ret(c.Then)
		b.close()
		b.line("}")
		b.ret(c.Else)
		return
	}
	if len(b.results) > 0 {
		b.retNamed(value)
		return
	}
	switch {
	case !b.fn.Fails:
		b.line("return %s", b.expr(value))
	case ir.Failure(value) != ir.NoFailure:
		b.line("return %s", b.call(value))
	default:
		b.line("return %s, nil", b.expr(value))
	}
}

func (b *body) retNamed(value ir.Expr) {
	var values []string
	switch e := value.(type) {
	case *ir.NewRecord:
		for _, x := range e.Fields {
			values = append(values, b.expr(x))
		}
	case *ir.FuncCall:
		// The call already returns the error, if it has one.
		if !b.fn.Fails || e.Func.Fails {
			b.line("return %s", b.funcCall(e))
			return
		}
		for _, r := range b.results {
			values = append(values, r.name)
		}
		b.line("%s = %s", strings.Join(values, ", "), b.funcCall(e))
	default:
		panic(fmt.Sprintf("golang: named results from %T", e))
	}
	if b.fn.Fails {
		values = append(values, "nil")
	}
	b.line("return %s", strings.Join(values, ", "))
}
