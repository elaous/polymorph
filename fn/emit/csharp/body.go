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
	// host and token name the parameters of a method that calls a host.
	host, token string
	// builders names the buffer that holds a local during a loop.
	builders map[*ir.Var]string
	decided  map[*ir.Var]bool
	// sorted holds map and set locals typed as results.
	sorted map[*ir.Var]bool
	// memory holds parameters that a stream keeps and reads as spans.
	memory map[*ir.Var]bool
	// iterator is set while the items are written.
	iterator bool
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
	code, items := accumulate(f.Body), accumulate(f.Items)
	b := &body{
		class: c, fn: f, depth: 2, scopes: []*scope{newScope()}, vars: map[*ir.Var]string{},
		reads: emit.Reads(append(slices.Clone(code), items...)), builders: map[*ir.Var]string{},
		counts: map[*ir.Var]string{}, watched: map[*ir.Var]map[watch]string{},
		decided: map[*ir.Var]bool{}, memory: map[*ir.Var]bool{}, sorted: map[*ir.Var]bool{},
	}
	planned := append(slices.Clone(code), items...)
	b.plan(f, planned)
	// Async methods cannot take spans.
	passing := repSpan
	if f.Host != nil {
		passing = repArray
	}
	var params []string
	for _, p := range f.Params {
		typ := c.typeName(p.Type, passing)
		if f.Stream && isSequence(p.Type) {
			// A span cannot outlive the call.
			b.memory[p] = true
			typ = c.framework("ReadOnlyMemory") + "<" + c.typeName(elem(p.Type), repArray) + ">"
		}
		params = append(params, typ+" "+b.declare(p))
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
	if helper := c.blocks[f]; helper != "" {
		var args []string
		for _, p := range f.Params {
			args = append(args, b.vars[p])
		}
		b.line("return %s(%s);", helper, strings.Join(args, ", "))
	}

	doc := f.Doc
	var sequence string
	if f.Stream {
		c.usings["System.Collections.Generic"] = true
		sequence = c.framework("IEnumerable") + "<" + c.typeName(*f.Result.Elem, repArray) + ">"
		if f.Items != nil {
			b.stream(sequence, items)
		}
		doc = strings.TrimLeft(doc+"\n\nThe sequence is meant to be read once.", "\n")
	}

	summary(out, "    ", emit.Doc(doc, f.Name, c.methods[f]))
	access := "public"
	if f.Private {
		access = "private"
	}
	result := sequence
	if !f.Stream {
		result = c.resultName(f.Result)
	}
	if f.Host != nil {
		result = "async Task<" + result + ">"
	}
	head := access + " static " + result + " " + c.methods[f]
	signature(out, "    ", head, params, "")
	out.WriteString("    {\n" + b.out.String() + "    }\n")
}

// stream writes the items, after what runs at the call.
func (b *body) stream(sequence string, items []ir.Stmt) {
	switch {
	case len(items) == 0:
		b.line("return [];")
	case len(b.fn.Body) == 0:
		b.iterator = true
		b.yielding(items)
	default:
		name := b.unique(b.free("Items"))
		b.line("return %s();", name)
		b.out.WriteString("\n")
		b.line("%s %s()", sequence, name)
		b.open()
		b.iterator = true
		b.yielding(items)
		b.close()
	}
}

// yielding writes the statements of an iterator method.
func (b *body) yielding(items []ir.Stmt) {
	b.stmts(items)
	if !ir.Yields(items) {
		b.line("yield break;")
	}
}

// free returns a name that no member of the file has.
func (b *body) free(hint string) string {
	taken := map[string]bool{}
	for _, names := range []map[*ir.Function]string{b.methods} {
		for _, n := range names {
			taken[n] = true
		}
	}
	for _, n := range b.types {
		taken[n] = true
	}
	for n := range b.members {
		taken[n] = true
	}
	name := hint
	for i := 1; taken[name]; i++ {
		name = fmt.Sprintf("%s%d", hint, i)
	}
	return name
}

// plan chooses the representation of every list local.
func (b *body) plan(f *ir.Function, planned []ir.Stmt) {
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
	lists(planned)
	b.planMaps(planned)

	for changed := true; changed; {
		changed = false
		ir.Walk(planned, func(s ir.Stmt) {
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
			joined := join(b.reps[v], b.rep(value))
			// An iterator cannot hold a span.
			if f.Stream && joined == repSpan {
				joined = repArray
			}
			if joined != b.reps[v] {
				b.reps[v], changed = joined, true
			}
		}, func(ir.Expr) {})
	}
}

// planMaps finds map and set locals only holding sorted ones.
func (b *body) planMaps(planned []ir.Stmt) {
	declare := func(v *ir.Var) {
		if v != nil && keyed(v.Type) {
			b.sorted[v] = true
		}
	}
	ir.Walk(planned, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Let:
			declare(s.Var)
		case *ir.LetResults:
			for _, v := range s.Vars {
				declare(v)
			}
		}
	}, func(ir.Expr) {})
	for changed := true; changed; {
		changed = false
		ir.Walk(planned, func(s ir.Stmt) {
			var v *ir.Var
			var value ir.Expr
			switch s := s.(type) {
			case *ir.Let:
				v, value = s.Var, s.Value
			case *ir.Assign:
				v, value = s.Var, s.Value
			}
			if value != nil && b.sorted[v] && !b.isSorted(value) {
				b.sorted[v], changed = false, true
			}
		}, func(ir.Expr) {})
	}
}

func keyed(t ir.Type) bool { return t.Kind == ir.Map || t.Kind == ir.Set }

// isSorted reports a static type of SortedDictionary or SortedSet.
func (b *body) isSorted(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Ref:
		return b.sorted[e.Var]
	case *ir.MapValue, *ir.NewSet, *ir.Clone, *ir.FuncCall, *ir.HostCall:
		return true
	case *ir.Cond:
		return b.isSorted(e.Then) && b.isSorted(e.Else)
	case *ir.Select:
		return e.X.Type().Message.Results
	}
	return false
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
	case *ir.Insert:
		key := b.argument(s.Key)
		b.line("if (!%s.TryAdd(%s, %s))", b.vars[s.Var], key, b.argument(s.Value))
		b.open()
		b.line("throw %s;", b.exception(ir.DuplicateKey, ir.DuplicateKey.Message()))
		b.close()
	case *ir.Discard:
		b.line("_ = %s;", b.vars[s.Var])
	case *ir.Break:
		b.line("break;")
	case *ir.YieldAll:
		b.push()
		item := b.unique("item")
		b.line("foreach (var %s in %s)", item, b.value(s.Value, repArray))
		b.open()
		b.line("yield return %s;", item)
		b.close()
		b.pop()
	case *ir.Yield:
		b.line("yield return %s;", b.value(s.Value, sequenceRep(*b.fn.Result.Elem)))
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
	if b.sorted[s.Var] {
		typ = b.resultName(s.Var.Type)
	}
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
	// var would be too narrow for a later assignment.
	if keyed(s.Var.Type) && !b.sorted[s.Var] && b.isSorted(s.Value) {
		typ = b.typeName(s.Var.Type, r)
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
	case s.Index != nil || s.Item == nil || !b.reads[s.Item] || b.iterator && b.rep(s.List) == repSpan:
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
