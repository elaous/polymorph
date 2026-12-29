package cpp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

// repr is how C++ holds a variable.
type repr int

const (
	byValue repr = iota
	// asView is a std::span or std::string_view.
	asView
	// asRef and asPointer borrow a record or container element.
	asRef
	asPointer
)

type body struct {
	*generator
	fn    *ir.Function
	out   strings.Builder
	names *emit.Namer
	depth int
	vars  map[*ir.Var]string
	reprs map[*ir.Var]repr
	reads map[*ir.Var]bool
	// reassigned marks variables that change after their declaration.
	reassigned map[*ir.Var]bool
	// rooted marks variables whose buffers live as long as the arguments.
	rooted map[*ir.Var]bool
	// hoisted holds operands already evaluated into locals.
	hoisted map[ir.Expr]string
	params  []string
	// host names the parameter that implements the host.
	host string
	// forward is the function that holds the items of this stream.
	forward *ir.Function
	// holdsItems marks the body that gives the items.
	holdsItems bool
	// typing is positive inside arithmetic on literals alone.
	typing int
}

func (g *generator) newBody(f *ir.Function) *body { return g.newStream(f, nil) }

// newStream takes parameters that hold a value instead of reading one.
func (g *generator) newStream(f *ir.Function, held map[*ir.Var]bool) *body {
	b := &body{
		generator: g, fn: f, names: g.namer(), depth: 1, vars: map[*ir.Var]string{}, reprs: map[*ir.Var]repr{},
		reads: emit.Reads(f.All()), reassigned: map[*ir.Var]bool{}, rooted: map[*ir.Var]bool{}, hoisted: map[ir.Expr]string{},
	}
	for _, p := range f.Params {
		name := b.name(p, snake(p.Name))
		b.params = append(b.params, name)
		b.rooted[p] = true
		switch p.Type.Kind {
		case ir.Record, ir.Map, ir.Set:
			// A stream copies what it could outlive.
			if !f.Stream {
				b.reprs[p] = asRef
			}
		case ir.String:
			if !f.Stream {
				b.reprs[p] = asView
			}
		case ir.Bytes, ir.List:
			if !held[p] {
				b.reprs[p] = asView
			}
		}
	}
	if f.Host != nil {
		b.host = b.names.Unique("host")
	}
	b.analyze()
	if _, native := f.Natives["cpp"]; native {
		// The call of the helper reads every parameter.
		for _, p := range f.Params {
			b.reads[p] = true
		}
	}
	return b
}

// signature is the declaration; definitions hide the names of unread parameters.
func (b *body) signature(definition bool) string {
	params := b.parameters(definition)
	var head string
	if b.fn.Stream {
		head = b.yield()
	} else {
		head = b.owned(b.fn.Result)
	}
	head += " " + b.funcs[b.fn] + "("
	// A host call has effects, so its result may go unused.
	if !definition && b.fn.Host == nil {
		head = "[[nodiscard]] " + head
	}
	tail := ")"
	if b.noexcept() {
		tail += " noexcept"
	}
	return parameters(head, params, tail)
}

func (b *body) parameters(definition bool) []string {
	params := make([]string, len(b.fn.Params))
	for i, p := range b.fn.Params {
		t := b.view(p.Type)
		switch {
		case b.reprs[p] == byValue && (allocates(p.Type) || b.fn.Stream && p.Type.Kind == ir.Record):
			t = b.owned(p.Type)
		case byReference(p.Type):
			t = "const " + t + "&"
		}
		name := b.params[i]
		if definition && !b.reads[p] {
			name = "/*" + name + "*/"
		}
		params[i] = t + " " + name
	}
	if b.fn.Host != nil {
		params = append([]string{b.hosts[b.fn.Host] + "& " + b.host}, params...)
	}
	return params
}

// noexcept reports whether nothing in the function throws or allocates.
func (b *body) noexcept() bool {
	if quiet, ok := b.quiet[b.fn]; ok {
		return quiet
	}
	b.quiet[b.fn] = b.inspect()
	return b.quiet[b.fn]
}

// calls reports whether calling f may throw.
func (b *body) calls(f *ir.Function) bool {
	if quiet, ok := b.quiet[f]; ok {
		return !quiet
	}
	return !b.newBody(f).noexcept()
}

func (b *body) inspect() bool {
	if _, native := b.fn.Natives["cpp"]; native {
		return false
	}
	if b.fn.Stream || b.fn.Fails || allocates(b.fn.Result) {
		return false
	}
	safe := true
	ir.Walk(b.fn.Body, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.NewList:
			safe = false
		case *ir.Let:
			safe = safe && (!allocates(s.Var.Type) || b.rooted[s.Var])
		case *ir.LetResults:
			// The callee's strings and lists are built here.
			safe = safe && !slices.ContainsFunc(s.Value.Func.Result.Message.Fields, func(f *ir.Field) bool { return allocates(f.Type) })
		}
	}, func(e ir.Expr) {
		switch e := e.(type) {
		case *ir.Const:
			safe = safe && e.T.Kind != ir.Bytes
		case *ir.Binary:
			safe = safe && !(e.Op == ir.Add && allocates(e.X.Type()))
		case *ir.Call:
			// Testing a prefix, suffix or substring allocates nothing.
			safe = safe && (!slices.Contains(library, e.Func) ||
				e.Func == ir.StartsWith || e.Func == ir.EndsWith || e.Func == ir.Contains)
		case *ir.Convert:
			safe = safe && !allocates(e.Type())
		case *ir.Clone, *ir.ListValue, *ir.MapValue, *ir.NewSet, *ir.SortedKeys:
			safe = false
		case *ir.NewRecord:
			safe = safe && !slices.ContainsFunc(e.Message.Fields, func(f *ir.Field) bool { return allocates(f.Type) })
		case *ir.FuncCall:
			safe = safe && !b.calls(e.Func) && !slices.ContainsFunc(e.Args, b.builds)
		}
	})
	return safe
}

// builds reports whether passing e may construct a buffer.
func (b *body) builds(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Ref:
		return boolList(e.Type()) && b.reprs[e.Var] != asView
	case *ir.Const:
		return e.T.Kind == ir.Bytes
	}
	return allocates(e.Type())
}

func allocates(t ir.Type) bool {
	switch t.Kind {
	case ir.String, ir.Bytes, ir.List:
		return true
	}
	return byReference(t)
}

// byReference reports the types that no view can stand for.
func byReference(t ir.Type) bool {
	return t.Kind == ir.Record || t.Kind == ir.Map || t.Kind == ir.Set
}

// analyze finds which locals may borrow instead of copying.
func (b *body) analyze() {
	sources := map[*ir.Var][]ir.Expr{}
	var locals []*ir.Var
	declare := func(v *ir.Var) {
		locals = append(locals, v)
		b.rooted[v] = true
	}
	items := map[*ir.Var]ir.Expr{}
	ir.Walk(b.fn.Body, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Let:
			declare(s.Var)
			if s.Value != nil {
				sources[s.Var] = append(sources[s.Var], s.Value)
			}
		case *ir.Assign:
			b.reassigned[s.Var] = true
			sources[s.Var] = append(sources[s.Var], s.Value)
		case *ir.ForEach:
			if s.Item != nil {
				declare(s.Item)
				items[s.Item] = s.List
			}
		case *ir.NewList:
			b.reassigned[s.Var] = true
		}
	}, func(ir.Expr) {})
	for changed := true; changed; {
		changed = false
		for _, v := range locals {
			borrows := !slices.ContainsFunc(sources[v], func(e ir.Expr) bool { return !b.borrows(e) })
			if list := items[v]; list != nil {
				borrows = b.borrows(list)
			}
			if b.rooted[v] && !borrows {
				b.rooted[v], changed = false, true
			}
		}
	}
}

// borrows reports whether e refers to memory that outlives every local.
func (b *body) borrows(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const:
		return e.T.Kind == ir.String
	case *ir.Ref:
		return b.rooted[e.Var]
	case *ir.Select:
		// No span can view a std::vector<bool>.
		return !boolList(e.Type()) && b.borrows(e.X)
	case *ir.At:
		return b.borrows(e.X)
	case *ir.CheckedAt:
		return b.borrows(e.X)
	case *ir.Lookup:
		return b.borrows(e.X)
	case *ir.Cond:
		return b.borrows(e.Then) && b.borrows(e.Else)
	}
	return false
}

func boolList(t ir.Type) bool { return t.Kind == ir.List && t.Elem.Kind == ir.Bool }

func (b *body) name(v *ir.Var, hint string) string {
	b.vars[v] = b.names.Unique(hint)
	return b.vars[v]
}

func (b *body) line(format string, args ...any) {
	indent := strings.Repeat("  ", b.depth)
	b.out.WriteString(wrap(indent, fmt.Sprintf(format, args...)))
}

func (b *body) open(format string, args ...any) {
	b.line(format+" {", args...)
	b.names.Push()
	b.depth++
}

func (b *body) close() {
	b.names.Pop()
	b.depth--
	b.line("}")
}

func (b *body) otherwise(format string, args ...any) {
	b.names.Pop()
	b.depth--
	b.line(format, args...)
	b.names.Push()
	b.depth++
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
		keyword := "const auto"
		names := make([]string, len(s.Vars))
		for i, v := range s.Vars {
			if v == nil {
				names[i] = b.names.Unique("unused")
				continue
			}
			if allocates(v.Type) {
				keyword = "auto"
			}
			names[i] = b.name(v, snake(v.Name))
		}
		b.line("%s [%s] = %s;", keyword, strings.Join(names, ", "), value)
	case *ir.Assign:
		b.assign(s)
	case *ir.If:
		b.open("if (%s)", b.expr(s.Cond))
		b.branches(s)
		b.close()
	case *ir.ForEach:
		b.forEach(s)
	case *ir.ForRange:
		count := b.expr(s.Count)
		i := b.names.Unique(snake(s.Var.Name))
		b.vars[s.Var] = i
		below := "<"
		// An unsigned < 0 fails -Wtype-limits.
		if c, ok := s.Count.(*ir.Const); ok && c.Value == int64(0) {
			below = "!="
		}
		b.open("for (%s %s = %d; %s %s %s; ++%s)", b.owned(s.Var.Type), i, s.Start, i, below, count, i)
		b.stmts(s.Body)
		b.close()
	case *ir.NewList:
		t := b.owned(s.Var.Type)
		size := ""
		if s.Cap != nil {
			size = b.expr(s.Cap)
		}
		out := b.name(s.Var, snake(s.Var.Name))
		b.line("%s %s;", t, out)
		if size != "" {
			b.line("%s.reserve(%s);", out, size)
		}
	case *ir.Append:
		out := b.vars[s.Var]
		elem := *s.Var.Type.Elem
		value := s.Value
		if c, ok := value.(*ir.Clone); ok {
			value = c.X
		}
		switch {
		case elem.Kind == ir.String && b.isViewVar(value):
			b.line("%s.emplace_back(%s);", out, b.expr(value))
		case (elem.Kind == ir.Bytes || elem.Kind == ir.List) && b.isViewVar(value):
			x := b.expr(value)
			b.line("%s.emplace_back(%s.begin(), %s.end());", out, x, x)
		default:
			b.line("%s.push_back(%s);", out, b.copied(value))
		}
	case *ir.Insert:
		b.ordered(s.Key, s.Value)
		key := b.copied(s.Key)
		value := b.copied(s.Value)
		b.open("if (!%s.emplace(%s, %s).second)", b.vars[s.Var], key, value)
		b.line("%s", b.throw(ir.DuplicateKey, ir.DuplicateKey.Message()))
		b.close()
	case *ir.YieldAll:
		b.yieldAll(s)
	case *ir.Yield:
		b.yieldItem(s.Value)
	case *ir.Discard:
		b.line("static_cast<void>(%s);", b.vars[s.Var])
	case *ir.Break:
		b.line("break;")
	case *ir.Return:
		b.ret(s.Value)
	case *ir.Fail:
		switch {
		case s.Text != nil:
			b.line("throw %s(%s);", b.renamed["RequirementError"], b.copied(s.Text))
		case emit.CutShort(s):
			b.line("throw %s(std::string(%s, %d));", b.renamed["RequirementError"], quote(s.Message), len(s.Message))
		case s.Kind == ir.RequireFailed && b.requirement:
			b.line("throw %s(%s);", b.renamed["RequirementError"], quote(s.Message))
		default:
			b.line("%s", b.throw(s.Kind, s.Message))
		}
	}
}

// branches writes the arms of an if, chaining else-if.
func (b *body) branches(s *ir.If) {
	b.stmts(s.Then)
	if len(s.Else) == 0 {
		return
	}
	if next, ok := s.Else[0].(*ir.If); ok && len(s.Else) == 1 && len(failures(next.Cond)) == 0 {
		b.otherwise("} else if (%s) {", b.expr(next.Cond))
		b.branches(next)
		return
	}
	b.otherwise("} else {")
	b.stmts(s.Else)
}

func (b *body) declaredRepr(v *ir.Var) repr {
	if !allocates(v.Type) || !b.rooted[v] {
		return byValue
	}
	if !byReference(v.Type) {
		return asView
	}
	if b.reassigned[v] {
		return asPointer
	}
	return asRef
}

func (b *body) let(s *ir.Let) {
	v := s.Var
	r := b.declaredRepr(v)
	b.reprs[v] = r
	var t string
	switch r {
	case asView:
		t = b.view(v.Type)
	case asRef:
		t = "const " + b.owned(v.Type) + "&"
	case asPointer:
		t = "const " + b.owned(v.Type) + "*"
	default:
		t = b.owned(v.Type)
	}
	if m, ok := s.Value.(*ir.MapValue); s.Value == nil || ok && len(m.Keys) == 0 {
		b.line("%s %s;", t, b.name(v, snake(v.Name)))
		return
	}
	// Moving out of an owned local needs it mutable.
	if !b.reassigned[v] && (r == asView || r == byValue && !allocates(v.Type)) {
		t = "const " + t
	}
	value := s.Value
	if c, ok := value.(*ir.Clone); ok {
		value = c.X
	}
	switch {
	case r == byValue && allocates(v.Type) && b.isViewVar(value):
		x := b.expr(value)
		if v.Type.Kind == ir.String {
			b.line("%s %s(%s);", t, b.name(v, snake(v.Name)), x)
		} else {
			b.line("%s %s(%s.begin(), %s.end());", t, b.name(v, snake(v.Name)), x, x)
		}
		return
	}
	printed := b.initial(r, value)
	b.line("%s %s = %s;", t, b.name(v, snake(v.Name)), printed)
}

// initial prints a value for a variable held as r.
func (b *body) initial(r repr, value ir.Expr) string {
	switch r {
	case asView, asRef:
		return b.expr(value)
	case asPointer:
		if ref, ok := value.(*ir.Ref); ok && b.reprs[ref.Var] == asPointer {
			return b.vars[ref.Var]
		}
		return "&" + b.operand(value, precUnary)
	}
	return b.copied(value)
}

var compound = map[ir.BinaryOp]string{ir.Add: "+=", ir.Sub: "-=", ir.Mul: "*=", ir.Div: "/="}

func (b *body) assign(s *ir.Assign) {
	v := s.Var
	name, r := b.vars[v], b.reprs[v]
	if parts, ok := emit.Appended(s.Value, v); ok {
		for _, part := range parts {
			if v.Type.Kind == ir.Bytes {
				b.line("%s(%s, %s);", b.helper("appendBytes"), name, b.expr(part))
				continue
			}
			b.line("%s += %s;", name, b.expr(part))
		}
		return
	}
	switch e := s.Value.(type) {
	case *ir.Cond:
		if ref, ok := e.Then.(*ir.Ref); ok && ref.Var == v && e.Then == e.Else {
			b.line("static_cast<void>(%s);", b.expr(e.If))
			return
		}
	case *ir.Binary:
		ref, self := e.X.(*ir.Ref)
		k := e.X.Type().Kind
		op := compound[e.Op]
		// Narrow integers would convert back implicitly.
		if self && ref.Var == v && !e.Checked && op != "" && k.Numeric() && (k.Float() || k.Bits() >= 32) {
			if c, ok := e.Y.(*ir.Const); ok && k.Integer() && (e.Op == ir.Add || e.Op == ir.Sub) && fmt.Sprint(c.Value) == "1" {
				b.line("%s%s;", strings.Repeat(op[:1], 2), name)
				return
			}
			b.line("%s %s %s;", name, op, b.expr(e.Y))
			return
		}
	}
	if r == byValue && (v.Type.Kind == ir.Bytes || v.Type.Kind == ir.List) && b.isViewVar(s.Value) {
		x := b.expr(s.Value)
		b.line("%s.assign(%s.begin(), %s.end());", name, x, x)
		return
	}
	// std::string assigns from a view without conversion.
	if r == byValue && v.Type.Kind == ir.String && b.isView(s.Value) {
		b.line("%s = %s;", name, b.expr(s.Value))
		return
	}
	value := b.initial(r, s.Value)
	b.line("%s = %s;", name, value)
}

func (b *body) forEach(s *ir.ForEach) {
	list := b.expr(s.List)
	elem := ir.Scalar(ir.Uint8)
	if s.List.Type().Kind == ir.List {
		elem = *s.List.Type().Elem
	}
	if s.Item == nil || !b.reads[s.Item] {
		// The body shares the loop variable's scope.
		b.names.Push()
		defer b.names.Pop()
		item := b.names.Unique("item")
		b.open("for ([[maybe_unused]] const auto& %s : %s)", item, list)
	} else {
		t := b.owned(elem)
		if allocates(elem) {
			t = "const " + t + "&"
			b.reprs[s.Item] = asRef
		}
		item := b.names.Unique(snake(s.Item.Name))
		b.vars[s.Item] = item
		b.open("for (%s %s : %s)", t, item, list)
	}
	b.stmts(s.Body)
	b.close()
}

func (b *body) ret(value ir.Expr) {
	if c, ok := value.(*ir.Clone); ok {
		value = c.X
	}
	if c, ok := value.(*ir.Cond); ok && allocates(c.Type()) {
		b.open("if (%s)", b.expr(c.If))
		b.ret(c.Then)
		b.close()
		b.ret(c.Else)
		return
	}
	if m, ok := value.(*ir.MapValue); ok {
		entries := b.entries(m)
		b.line("return %s;", entries)
		return
	}
	t := value.Type()
	if (t.Kind == ir.Bytes || t.Kind == ir.List) && b.isViewVar(value) && !boolList(t) {
		x := b.expr(value)
		b.line("return {%s.begin(), %s.end()};", x, x)
		return
	}
	if c, ok := value.(*ir.Const); ok && t.Kind == ir.Bytes {
		b.line("return {%s};", byteList(c.Value.([]byte)))
		return
	}
	b.line("return %s;", b.copied(value))
}
