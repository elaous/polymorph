package rust

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

type binding struct {
	name string
	form form
}

type body struct {
	// host names the parameter that implements the host.
	host string
	*generator
	fn     *ir.Function
	out    strings.Builder
	indent int
	names  *emit.Namer
	vars   map[*ir.Var]*binding
	// temps names the operations already stored in a local.
	temps map[ir.Expr]*binding
	// How each variable is used.
	reads, assigned, receivers map[*ir.Var]bool
	// Pinned items borrow from a local.
	ownedVars, pinned map[*ir.Var]bool
	loops             map[*ir.ForRange]*plan
	// counters maps a loop variable to the items it walks.
	counters map[*ir.Var]map[string]*binding
	allows   map[string]bool
	// owning says the parameters are taken by value, so nothing is borrowed.
	owning bool
	// some wraps an item inside a filtering closure.
	some     string
	fallible bool
	// constants are locals that clippy can evaluate.
	constants map[*ir.Var]bool
	// typing is positive inside arithmetic on literals alone.
	typing int
}

func (b *body) allow(lint string) { b.allows[lint] = true }

func (g *generator) function(out *strings.Builder, f *ir.Function, owning bool) {
	b := &body{
		generator: g, fn: f, owning: owning, names: namer(f, g.funcs), indent: 1,
		vars: map[*ir.Var]*binding{}, temps: map[ir.Expr]*binding{},
		reads: map[*ir.Var]bool{}, assigned: map[*ir.Var]bool{}, receivers: map[*ir.Var]bool{},
		ownedVars: map[*ir.Var]bool{}, pinned: map[*ir.Var]bool{},
		loops: map[*ir.ForRange]*plan{}, counters: map[*ir.Var]map[string]*binding{}, allows: map[string]bool{},
		constants: map[*ir.Var]bool{},
	}
	if owning {
		for _, p := range f.Params {
			b.ownedVars[p] = !isCopy(p.Type)
		}
	}
	for _, c := range emit.Calls(f.All()) {
		if c.Stream {
			b.names.Unique(g.owned[c])
		}
	}
	b.analyze()
	helper, native := g.blocks[f]
	if native {
		b.names.Unique(helper)
		// The call of the helper reads every parameter.
		for _, p := range f.Params {
			b.reads[p] = true
		}
	}
	var params []string
	for _, p := range f.Params {
		hint := snake(p.Name)
		if !b.reads[p] {
			hint = "_" + hint
		}
		v := &binding{name: b.names.Unique(ident(hint)), form: ref}
		if isCopy(p.Type) {
			v.form = scalar
		}
		kind := g.borrowedType(p.Type)
		if owning && !isCopy(p.Type) {
			v.form, kind = place, g.typeName(p.Type)
		}
		b.vars[p] = v
		if _, named := b.lifetime(); f.Stream && named {
			kind = strings.Replace(kind, "&", "&'a ", 1)
		}
		params = append(params, v.name+": "+kind)
	}
	if f.Host != nil {
		b.host = b.names.Unique("host")
	}
	b.stmts(f.Body, !native && (!f.Stream || f.Items == nil))
	if native {
		var args []string
		for _, p := range f.Params {
			args = append(args, b.vars[p].name)
		}
		call := helper + "(" + strings.Join(args, ", ") + ")"
		if f.Fails {
			call = "Ok(" + call + ")"
		}
		b.line("%s", call)
	}
	if sameBranches(f.Body) {
		b.allow("clippy::if_same_then_else")
		b.allow("clippy::needless_bool")
	}
	var result string
	wide := g.wideResults(f.Result.Message)
	if f.Stream {
		result = b.streamType()
		b.streamItems()
	} else {
		result = g.typeName(f.Result)
	}
	switch {
	case f.Host != nil:
		result = "Result<" + result + ", " + g.generic + "::Error>"
		params = append([]string{b.host + ": &" + g.generic}, params...)
	case wide && f.Fails:
		result = "Result<\n    " + g.tupleType(f.Result.Message, tab) + ",\n    Error,\n>"
	case wide:
		result = g.tupleType(f.Result.Message, 0)
	case f.Fails:
		result = "Result<" + result + ", Error>"
	}
	if len(params) > 7 {
		b.allow("clippy::too_many_arguments")
	}
	if complexResults(f.Result.Message) {
		b.allow("clippy::type_complexity")
	}
	if f.Orphan {
		// Only a block may call it, which the compiler may not see.
		b.allow("dead_code")
	}

	out.WriteString("\n")
	doc := emit.Doc(f.Doc, f.Name, g.funcs[f])
	if m := f.Result.Message; m != nil && m.Results {
		doc = strings.TrimPrefix(doc+"\n\nReturns "+resultOrder(m)+".", "\n\n")
	}
	if !owning {
		docComment(out, doc, "")
	}
	if len(b.allows) > 0 {
		var lints []string
		for l := range b.allows {
			lints = append(lints, l)
		}
		slices.Sort(lints)
		out.WriteString(attribute("allow", lints))
	}
	// Iterators carry must_use themselves.
	if !f.Private && !owning && !f.Fails && (!f.Stream || f.Items == nil) {
		out.WriteString("#[must_use]\n")
	}
	name := g.funcs[f]
	if owning {
		name = g.owned[f]
	}
	if _, named := b.lifetime(); f.Stream && named {
		name += "<'a>"
	}
	head := "fn " + name + "("
	if f.Host != nil {
		head = "async fn " + g.funcs[f] + "<" + g.generic + ": " + g.hosts[f.Host] + ">("
	}
	if !f.Private && !owning {
		head = "pub " + head
	}
	line := head + strings.Join(params, ", ") + ") -> " + result + " {"
	if (wide || width(line) > maxWidth) && len(params) > 0 {
		if i := strings.IndexByte(head, '<'); f.Host != nil && width(head) >= maxWidth {
			head = head[:i+1] + "\n" + pad(tab) + strings.TrimSuffix(head[i+1:], ">(") + ",\n>("
		}
		line = head + "\n"
		for _, p := range params {
			line += pad(tab) + splitType(p) + ",\n"
		}
		if f.Stream && f.Fails && width(") -> "+result+" {") > maxWidth {
			result = "Result<\n    " + strings.TrimSuffix(strings.TrimPrefix(result, "Result<"), ", Error>") + ",\n    Error,\n>"
		}
		line += ") -> " + result + " {"
	}
	out.WriteString(line + "\n")
	out.WriteString(b.out.String())
	out.WriteString("}\n")
}

// splitType puts each generic argument of an overlong parameter on a line.
func splitType(p string) string {
	open := strings.IndexByte(p, '<')
	if width(p)+tab+1 <= maxWidth || open < 0 || !strings.HasSuffix(p, ">") {
		return p
	}
	out, depth, from := p[:open+1], 0, open+1
	for i := from; i < len(p); i++ {
		switch p[i] {
		case '<', '(', '[':
			depth++
		case '>', ')', ']':
			depth--
		}
		if i == len(p)-1 || depth == 0 && p[i] == ',' {
			out += "\n" + pad(2*tab) + strings.TrimSpace(p[from:i]) + ","
			from = i + 1
		}
	}
	return out + "\n" + pad(tab) + ">"
}

func complexResults(m *ir.Message) bool {
	return m != nil && m.Results && (len(m.Fields) > 3 ||
		slices.ContainsFunc(m.Fields, func(f *ir.Field) bool {
			return f.Type.Kind == ir.List || f.Type.Kind == ir.Bytes || f.Type.Kind == ir.Map
		}))
}

// wideResults reports a result tuple that rustfmt splits.
func (g *generator) wideResults(m *ir.Message) bool {
	if m == nil || !m.Results {
		return false
	}
	return width(strings.TrimSuffix(strings.TrimPrefix(g.typeName(ir.RecordOf(m)), "("), ")")) > argsWidth
}

func (g *generator) tupleType(m *ir.Message, ind int) string {
	out := "(\n"
	for _, f := range m.Fields {
		out += pad(ind+tab) + g.typeName(f.Type) + ",\n"
	}
	return out + pad(ind) + ")"
}

// resultOrder names a result tuple, which loses the names.
func resultOrder(m *ir.Message) string {
	names := make([]string, len(m.Fields))
	for i, f := range m.Fields {
		names[i] = f.Name
	}
	return "`(" + strings.Join(names, ", ") + ")`"
}

func attribute(name string, items []string) string {
	list := strings.Join(items, ", ")
	line := "#[" + name + "(" + list + ")]"
	// rustfmt limits attribute arguments, derives excepted.
	if len(line) <= maxWidth && (name == "derive" || len(list) <= attributeWidth) {
		return line + "\n"
	}
	return "#[" + name + "(\n    " + strings.Join(items, ",\n    ") + "\n)]\n"
}

func (b *body) line(format string, args ...any) {
	b.out.WriteString(pad(b.indent*tab) + fmt.Sprintf(format, args...) + "\n")
}

func (b *body) statement(lhs string, rhs *node, end string) {
	b.out.WriteString(statement(lhs, rhs, end, b.indent*tab) + "\n")
}

func (b *body) header(keyword string, x *node) {
	ind := b.indent * tab
	b.out.WriteString(pad(ind) + x.header(keyword, ind, ind) + "\n")
}

func (b *body) open() {
	b.names.Push()
	b.indent++
}

func (b *body) close() {
	b.names.Pop()
	b.indent--
}

// end closes a block, joining an empty one.
func (b *body) end() {
	if text := b.out.String(); strings.HasSuffix(text, " {\n") {
		b.out.Reset()
		b.out.WriteString(strings.TrimSuffix(text, "\n") + "}\n")
		return
	}
	b.line("}")
}

func (b *body) block(stmts []ir.Stmt, tail bool) {
	b.open()
	b.stmts(stmts, tail)
	b.close()
}

// tail says the block ends the function.
func (b *body) stmts(stmts []ir.Stmt, tail bool) {
	for i := 0; i < len(stmts); i++ {
		rest := stmts[i+1:]
		if let, ok := stmts[i].(*ir.Let); ok && len(rest) > 0 {
			if let.Value == nil {
				if s, ok := rest[0].(*ir.If); ok && lateInit(let.Var, s) {
					// A value returned at once needs no name.
					if len(rest) == 2 {
						if value, ok := returned(rest[1], let.Var); ok {
							x := returning(s, value).(*ir.If)
							b.hoist(x.Cond)
							b.ifStmt(x, tail)
							return
						}
					}
					b.letIf(let.Var, s)
					i++
					continue
				}
			} else if value, ok := returned(rest[0], let.Var); ok && len(rest) == 1 {
				b.ret(value(let.Value), tail)
				return
			}
		}
		if boolBranches(stmts[i], rest, tail) {
			b.allow("clippy::needless_bool")
		}
		b.stmt(stmts[i], tail && len(rest) == 0)
	}
}

// sameBranches finds an if and else that clippy rejects as equal.
func sameBranches(body []ir.Stmt) bool {
	found := false
	// A choice between a local and itself prints no branches.
	unprinted := map[ir.Expr]bool{}
	ir.Walk(body, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Assign:
			if c, ok := selfChoice(s.Var, s.Value); ok {
				unprinted[c] = true
			}
		case *ir.If:
			found = found || len(s.Else) > 0 && equalBlocks(s.Then, s.Else)
		}
	}, func(e ir.Expr) {
		if c, ok := e.(*ir.Cond); ok && !unprinted[e] {
			found = found || equalBlocks([]ir.Stmt{&ir.Return{Value: c.Then}}, []ir.Stmt{&ir.Return{Value: c.Else}})
		}
	})
	return found
}

func equalBlocks(x, y []ir.Stmt) bool {
	return reflect.DeepEqual(x, y) && slices.Equal(floatBits(x), floatBits(y))
}

// floatBits tells apart zeros that compare equal.
func floatBits(body []ir.Stmt) []uint64 {
	var out []uint64
	ir.Walk(body, func(ir.Stmt) {}, func(e ir.Expr) {
		if c, ok := e.(*ir.Const); ok {
			if f, ok := c.Value.(float64); ok {
				out = append(out, math.Float64bits(f))
			}
		}
	})
	return out
}

func boolBranches(s ir.Stmt, rest []ir.Stmt, tail bool) bool {
	x, ok := s.(*ir.If)
	if !ok {
		return false
	}
	other := x.Else
	if len(other) == 0 && len(rest) > 0 && tail {
		other = rest[:1]
	}
	return returnsBool(x.Then) && returnsBool(other)
}

func returnsBool(stmts []ir.Stmt) bool {
	if len(stmts) != 1 {
		return false
	}
	r, ok := stmts[0].(*ir.Return)
	if !ok {
		return false
	}
	c, ok := r.Value.(*ir.Const)
	if !ok {
		return false
	}
	_, ok = c.Value.(bool)
	return ok
}

func returned(s ir.Stmt, v *ir.Var) (func(ir.Expr) ir.Expr, bool) {
	r, ok := s.(*ir.Return)
	if !ok {
		return nil, false
	}
	x := r.Value
	if c, ok := x.(*ir.Clone); ok {
		x = c.X
	}
	if ref, ok := x.(*ir.Ref); !ok || ref.Var != v {
		return nil, false
	}
	return func(value ir.Expr) ir.Expr {
		if x != r.Value {
			return &ir.Clone{X: value}
		}
		return value
	}, true
}

func returning(s ir.Stmt, value func(ir.Expr) ir.Expr) ir.Stmt {
	switch s := s.(type) {
	case *ir.Assign:
		return &ir.Return{Value: value(s.Value)}
	case *ir.If:
		last := func(stmts []ir.Stmt) []ir.Stmt {
			out := slices.Clone(stmts)
			out[len(out)-1] = returning(out[len(out)-1], value)
			return out
		}
		return &ir.If{Cond: s.Cond, Then: last(s.Then), Else: last(s.Else)}
	}
	return s
}

// Every path of s ends by first assigning v.
func lateInit(v *ir.Var, s *ir.If) bool {
	var ends func(stmts []ir.Stmt) bool
	ends = func(stmts []ir.Stmt) bool {
		if len(stmts) == 0 {
			return false
		}
		early := false
		ir.Walk(stmts[:len(stmts)-1], func(s ir.Stmt) {
			if a, ok := s.(*ir.Assign); ok && a.Var == v {
				early = true
			}
		}, func(ir.Expr) {})
		if early {
			return false
		}
		switch last := stmts[len(stmts)-1].(type) {
		case *ir.Assign:
			return last.Var == v
		case *ir.If:
			return ends(last.Then) && ends(last.Else)
		case *ir.Fail:
			return true
		}
		return false
	}
	return ends(s.Then) && ends(s.Else)
}

func (b *body) declare(v *ir.Var) string {
	hint := snake(v.Name)
	if !b.reads[v] {
		hint = "_" + hint
	}
	out := &binding{name: b.names.Unique(ident(hint)), form: b.formOf(v)}
	b.vars[v] = out
	if b.assigned[v] {
		return "let mut " + out.name + " ="
	}
	return "let " + out.name + " ="
}

func (b *body) formOf(v *ir.Var) form {
	switch {
	case isCopy(v.Type):
		return scalar
	case b.ownedVars[v]:
		return place
	}
	return ref
}

func (b *body) initial(v *ir.Var, value ir.Expr) *node {
	switch {
	case v.Type.Kind == ir.Float64 && !b.receivers[v]:
		return b.value(value)
	case isCopy(v.Type):
		return b.typed(value)
	case b.ownedVars[v]:
		return b.owned(value)
	}
	return b.borrowed(value)
}

func (b *body) letIf(v *ir.Var, s *ir.If) {
	b.hoist(s.Cond)
	cond := b.value(s.Cond)
	form := b.formOf(v)
	hint := snake(v.Name)
	if !b.reads[v] {
		hint = "_" + hint
	}
	// Taken before the branches declare names.
	name := b.names.Unique(ident(hint))
	lhs := "let " + name + " ="
	if b.assigned[v] && assignedAfter(b.fn.All(), v, s) {
		lhs = "let mut " + name + " ="
	}
	b.vars[v] = &binding{name: name, form: form}
	b.valueIf(lhs, cond, v, s, ";")
}

func assignedAfter(body []ir.Stmt, v *ir.Var, s *ir.If) bool {
	inside := map[ir.Stmt]bool{}
	ir.Walk([]ir.Stmt{s}, func(x ir.Stmt) { inside[x] = true }, func(ir.Expr) {})
	found := false
	ir.Walk(body, func(x ir.Stmt) {
		switch x := x.(type) {
		case *ir.Assign:
			found = found || x.Var == v && !inside[x]
		case *ir.Append:
			found = found || x.Var == v
		case *ir.Insert:
			found = found || x.Var == v
		}
	}, func(ir.Expr) {})
	return found
}

func (b *body) branch(v *ir.Var, stmts []ir.Stmt) (string, *node) {
	stmts = unnamed(stmts)
	var tail *node
	lines := b.printed(func() {
		b.open()
		tail = b.assigns(v, stmts)
		b.close()
	})
	return lines, tail
}

// assigns writes a branch and returns the value it gives v.
func (b *body) assigns(v *ir.Var, stmts []ir.Stmt) *node {
	b.stmts(stmts[:len(stmts)-1], false)
	declared := map[*ir.Var]bool{}
	for _, s := range stmts {
		switch s := s.(type) {
		case *ir.Let:
			declared[s.Var] = true
		case *ir.NewList:
			declared[s.Var] = true
		}
	}
	var tail *node
	switch last := stmts[len(stmts)-1].(type) {
	case *ir.Assign:
		b.hoist(last.Value)
		tail = b.initial(v, last.Value)
		if r, ok := last.Value.(*ir.Ref); ok && declared[r.Var] {
			if name, ok := b.movable(r); ok {
				tail = name
			}
		}
	case *ir.If:
		b.hoist(last.Cond)
		b.valueIf("", b.value(last.Cond), v, last, "")
	default:
		b.stmt(last, false)
	}
	return tail
}

// unnamed drops a local that only carries the block's value.
func unnamed(stmts []ir.Stmt) []ir.Stmt {
	n := len(stmts)
	if n < 2 {
		return stmts
	}
	last, ok := stmts[n-1].(*ir.Assign)
	if !ok {
		return stmts
	}
	ref, ok := uncloned(last.Value).(*ir.Ref)
	if !ok {
		return stmts
	}
	switch s := stmts[n-2].(type) {
	case *ir.Let:
		if s.Var == ref.Var && s.Value != nil {
			return append(slices.Clone(stmts[:n-2]), &ir.Assign{Var: last.Var, Value: s.Value})
		}
	case *ir.If:
		if n > 2 && declares(stmts[n-3], ref.Var) && lateInit(ref.Var, s) {
			assign := func(value ir.Expr) ir.Expr { return value }
			return append(slices.Clone(stmts[:n-3]), assigning(s, last.Var, assign))
		}
	}
	return stmts
}

// assigning makes every path of s assign to v instead.
func assigning(s ir.Stmt, v *ir.Var, value func(ir.Expr) ir.Expr) ir.Stmt {
	switch s := s.(type) {
	case *ir.Assign:
		return &ir.Assign{Var: v, Value: value(s.Value)}
	case *ir.If:
		last := func(stmts []ir.Stmt) []ir.Stmt {
			out := slices.Clone(stmts)
			out[len(out)-1] = assigning(out[len(out)-1], v, value)
			return out
		}
		return &ir.If{Cond: s.Cond, Then: last(s.Then), Else: last(s.Else)}
	}
	return s
}

func declares(s ir.Stmt, v *ir.Var) bool {
	let, ok := s.(*ir.Let)
	return ok && let.Var == v && let.Value == nil
}

func uncloned(e ir.Expr) ir.Expr {
	if c, ok := e.(*ir.Clone); ok {
		return c.X
	}
	return e
}

// conditional is an if whose paths only yield values.
func conditional(s *ir.If) (ir.Expr, bool) {
	arm := func(stmts []ir.Stmt) (ir.Expr, bool) {
		if stmts = unnamed(stmts); len(stmts) != 1 {
			return nil, false
		}
		switch s := stmts[0].(type) {
		case *ir.Assign:
			return s.Value, true
		case *ir.If:
			return conditional(s)
		}
		return nil, false
	}
	then, ok := arm(s.Then)
	other, otherOK := arm(s.Else)
	return &ir.Cond{If: s.Cond, Then: then, Else: other}, ok && otherOK
}

// ending writes a block that yields value.
func (b *body) ending(stmts []ir.Stmt, value ir.Expr, fails bool, write func(ir.Expr)) {
	ref, ok := uncloned(value).(*ir.Ref)
	if n := len(stmts); ok && !fails && n > 0 {
		switch s := stmts[n-1].(type) {
		case *ir.Let:
			if s.Var == ref.Var && s.Value != nil {
				b.ending(stmts[:n-1], s.Value, fails, write)
				return
			}
		case *ir.If:
			if n > 1 && declares(stmts[n-2], ref.Var) && lateInit(ref.Var, s) {
				if value, ok := conditional(s); ok {
					b.ending(stmts[:n-2], value, fails, write)
					return
				}
				b.stmts(stmts[:n-2], false)
				b.hoist(s.Cond)
				b.valueIf("", b.value(s.Cond), ref.Var, s, "")
				return
			}
		}
	}
	b.stmts(stmts, false)
	write(value)
}

func (b *body) valueIf(lhs string, cond *node, v *ir.Var, s *ir.If, end string) {
	branch := func(stmts []ir.Stmt) block {
		lines, value := b.branch(v, stmts)
		tail := b.printed(func() {
			if value != nil {
				b.indent++
				b.statement("", value, "")
				b.indent--
			}
		})
		return block{text: lines + tail, plain: lines == "", value: value}
	}
	if lhs != "" && !cond.fits(b.indent*tab+width(lhs+" if "), 0) && movesDown(lhs, cond, b.indent*tab) && !b.agree(s, branch) {
		b.line("%s", lhs)
		b.indent++
		b.valueIf("", cond, v, s, end)
		b.indent--
		return
	}
	next := func(x *ir.If) (*node, []ir.Stmt) { return b.value(x.Cond), x.Then }
	b.ifElse(lhs, cond, s.Then, s.Else, next, branch, end)
}

// movesDown reports that rustfmt puts if below let.
func movesDown(lhs string, cond *node, ind int) bool {
	if cond.shape != binary {
		return true
	}
	same := cond.header(lhs+" if ", ind, ind)
	// The next line gives up a column to the semicolon.
	next := cond.header("if ", ind+tab, ind+tab+1)
	return overlong(pad(ind)+same, maxWidth) || prefersNextLine(same, next)
}

// agree reports two branches that print the same.
func (b *body) agree(s *ir.If, branch func([]ir.Stmt) block) bool {
	if _, chained := elseIf(s.Else); chained {
		return false
	}
	return branch(s.Then).text == branch(s.Else).text
}

// block is the printed inside of a braced branch.
type block struct {
	text string
	// plain says that value is all of it.
	plain bool
	value *node
}

func (b *body) printed(write func()) string {
	outer, restore := b.out, b.restore()
	b.out = strings.Builder{}
	b.names.Push()
	write()
	b.names.Pop()
	restore()
	text := b.out.String()
	b.out = outer
	return text
}

// ifElse writes a chain in which no neighbors print the same.
func (b *body) ifElse(lhs string, cond *node, then, other []ir.Stmt,
	split func(*ir.If) (*node, []ir.Stmt), branch func([]ir.Stmt) block, end string) {
	conds, blocks := []*node{cond}, []block{branch(then)}
	for {
		next, ok := elseIf(other)
		if !ok {
			break
		}
		cond, then := split(next)
		found := branch(then)
		if found.text == blocks[len(blocks)-1].text {
			break
		}
		conds, blocks = append(conds, cond), append(blocks, found)
		other = next.Else
	}
	var last block
	if len(other) > 0 {
		last = branch(other)
	}
	n := len(conds) - 1
	if lhs != "" && n == 0 && blocks[0].plain && last.plain && blocks[0].value != nil && last.value != nil {
		b.statement(lhs, b.choose(cond, blocks[0].value, last.value), end)
		return
	}
	if len(other) > 0 && last.text == blocks[n].text {
		if n > 0 {
			b.indent++
			last.text = b.printed(func() { b.discard(conds[n]) }) + last.text
			b.indent--
			conds, blocks = conds[:n], blocks[:n]
		} else {
			b.discard(cond)
			if lhs == "" {
				b.indent--
				b.out.WriteString(branch(other).text)
				b.indent++
			} else {
				b.line("%s {", lhs)
				b.out.WriteString(last.text)
				b.line("}%s", end)
			}
			return
		}
	}
	keyword := "if "
	if lhs != "" {
		keyword = lhs + " if "
	}
	for i, cond := range conds {
		b.header(keyword, cond)
		b.out.WriteString(blocks[i].text)
		keyword = "} else if "
	}
	if len(other) > 0 {
		b.line("} else {")
		b.out.WriteString(last.text)
	}
	b.line("}%s", end)
}

func elseIf(stmts []ir.Stmt) (*ir.If, bool) {
	if len(stmts) != 1 {
		return nil, false
	}
	s, ok := stmts[0].(*ir.If)
	if !ok || ir.CanFail([]ir.Stmt{&ir.Return{Value: s.Cond}}) || len(s.Else) == 0 && len(s.Then) == 0 {
		return nil, false
	}
	return s, true
}

func (b *body) stmt(s ir.Stmt, tail bool) {
	switch s := s.(type) {
	case *ir.Let:
		if l, ok := s.Value.(*ir.ListValue); ok && len(l.Items) > 0 {
			b.allow("clippy::useless_vec")
		}
		b.let(s)
	case *ir.LetResults:
		b.letResults(s)
	case *ir.Assign:
		b.assign(s.Var, s.Value)
	case *ir.If:
		b.hoist(s.Cond)
		b.ifStmt(s, tail)
	case *ir.ForEach:
		b.forEach(s)
	case *ir.ForRange:
		b.forRange(s)
	case *ir.NewList:
		b.newList(s)
	case *ir.Append:
		b.hoist(s.Value)
		if _, ok := s.Value.(*ir.Const); ok {
			b.allow("clippy::same_item_push")
		}
		var value *node
		if isCopy(*s.Var.Type.Elem) {
			value = b.typed(s.Value)
		} else {
			value = b.owned(s.Value)
		}
		b.statement("", method(leaf(b.vars[s.Var].name), "push", value), ";")
	case *ir.Yield:
		b.statement("return", b.given(s.Value, b.fallible, b.some), ";")
	case *ir.Insert:
		b.insert(s)
	case *ir.Discard:
		// An unread local already has an underscore.
		if b.reads[s.Var] {
			b.line("let _ = &%s;", b.vars[s.Var].name)
		}
	case *ir.Break:
		b.line("break;")
	case *ir.Return:
		b.ret(s.Value, tail)
	case *ir.Fail:
		variant := leaf("Error::" + variants[s.Kind])
		if s.Kind == ir.RequireFailed {
			message := leaf(quote(s.Message))
			switch {
			case s.Text != nil:
				b.hoist(s.Text)
				message = method(b.owned(s.Text), "into")
			case b.computed:
				message = method(message, "into")
			}
			variant = callOf("Error::"+variants[s.Kind], message)
		}
		b.errors[s.Kind] = true
		if b.fn.Host != nil {
			// Converting in place defeats the rustfmt layout.
			if s.Kind == ir.RequireFailed {
				name := b.names.Unique("error")
				b.statement("let "+name+" =", variant, ";")
				variant = leaf(name)
			}
			variant = method(variant, "into")
		}
		failure := callOf("Err", variant)
		// The nested call breaks before the outer one gives up.
		if tail {
			b.statement("", failure, "")
		} else {
			b.statement("return", failure, ";")
		}
	}
}

func (b *body) let(s *ir.Let) {
	if s.Value == nil {
		lhs := strings.TrimSuffix(b.declare(s.Var), " =")
		b.line("%s;", lhs)
		return
	}
	if !b.reads[s.Var] && !b.assigned[s.Var] && !ir.CanFail([]ir.Stmt{&ir.Return{Value: s.Value}}) {
		return
	}
	b.hoist(s.Value)
	b.constants[s.Var] = !b.assigned[s.Var] && b.evaluable(s.Value)
	var value *node
	if m, ok := s.Value.(*ir.MapValue); ok && len(m.Keys) == 0 && inserted(b.fn.All(), s.Var) {
		// The inserts fix the types.
		b.mapped = true
		value = callOf("BTreeMap::new")
	} else {
		value = b.initial(s.Var, s.Value)
	}
	b.statement(b.declare(s.Var), value, ";")
}

func (b *body) letResults(s *ir.LetResults) {
	b.hoist(s.Value)
	value := b.funcCall(s.Value)
	names := make([]string, len(s.Vars))
	for i, v := range s.Vars {
		names[i] = "_"
		if v != nil {
			names[i] = strings.TrimSuffix(strings.TrimPrefix(b.declare(v), "let "), " =")
		}
	}
	lhs := "let (" + strings.Join(names, ", ") + ") ="
	// rustfmt does not count the " =" against the width.
	if width(lhs)+b.indent*tab > maxWidth+1 {
		lhs = "let (\n" + pad((b.indent+1)*tab) + strings.Join(names, ",\n"+pad((b.indent+1)*tab)) + ",\n" + pad(b.indent*tab) + ") ="
	}
	b.statement(lhs, value, ";")
}

var compound = map[ir.BinaryOp]string{ir.Add: "+=", ir.Sub: "-=", ir.Mul: "*=", ir.Div: "/=", ir.Rem: "%="}

func selfChoice(v *ir.Var, value ir.Expr) (*ir.Cond, bool) {
	c, ok := value.(*ir.Cond)
	if !ok || c.Then != c.Else {
		return nil, false
	}
	r, ok := c.Then.(*ir.Ref)
	return c, ok && r.Var == v
}

func (b *body) assign(v *ir.Var, value ir.Expr) {
	if c, ok := selfChoice(v, value); ok {
		b.hoist(c.If)
		b.statement("let _ =", b.value(c.If), ";")
		return
	}
	name := b.vars[v].name
	is := func(e ir.Expr) bool {
		r, ok := e.(*ir.Ref)
		return ok && r.Var == v
	}
	if parts, ok := emit.Appended(value, v); ok && v.Type.Kind == ir.String {
		for _, part := range parts {
			b.hoist(part)
			if c, ok := part.(*ir.Const); ok {
				if r := []rune(c.Value.(string)); len(r) == 1 {
					b.statement("", method(leaf(name), "push", leaf(charLiteral(r[0]))), ";")
					continue
				}
			}
			b.statement("", method(leaf(name), "push_str", b.coerced(part)), ";")
		}
		return
	}
	if e, ok := value.(*ir.Binary); ok && !e.Checked && compound[e.Op] != "" {
		k := e.X.Type().Kind
		switch {
		case k == ir.Bytes && is(e.X) && !reads(e.Y, v):
			b.hoist(e.Y)
			b.statement("", method(leaf(name), "extend_from_slice", b.coerced(e.Y)), ";")
			return
		case k.Numeric() && is(e.X):
			b.hoist(e.Y)
			b.statement(name+" "+compound[e.Op], b.value(e.Y), ";")
			return
		case k.Numeric() && is(e.Y) && (e.Op == ir.Add || e.Op == ir.Mul):
			b.hoist(e.X)
			b.statement(name+" "+compound[e.Op], b.value(e.X), ";")
			return
		}
	}
	b.hoist(value)
	var x *node
	switch {
	case isCopy(v.Type):
		x = b.value(value)
	case b.ownedVars[v]:
		x = b.owned(value)
	default:
		x = b.coerced(value)
	}
	b.statement(name+" =", x, ";")
}

func reads(e ir.Expr, v *ir.Var) bool {
	if r, ok := e.(*ir.Ref); ok {
		return r.Var == v
	}
	return slices.ContainsFunc(ir.Operands(e), func(o ir.Expr) bool { return reads(o, v) })
}

func (b *body) ifStmt(s *ir.If, tail bool) {
	cond, then := b.conjunction(s)
	branch := func(stmts []ir.Stmt) block {
		return block{text: b.printed(func() { b.block(stmts, tail) })}
	}
	b.ifElse("", cond, then, s.Else, b.conjunction, branch, "")
}

// Nested ifs without else read as one condition.
func (b *body) conjunction(s *ir.If) (*node, []ir.Stmt) {
	cond := b.value(s.Cond)
	then := s.Then
	seen := map[string]bool{cond.flat(): true}
	for len(s.Else) == 0 && len(then) == 1 {
		inner, ok := then[0].(*ir.If)
		if !ok || len(inner.Else) != 0 || ir.CanFail([]ir.Stmt{&ir.Return{Value: inner.Cond}}) {
			break
		}
		// Clippy rejects a condition repeated within &&.
		if next := b.value(inner.Cond); !seen[next.flat()] {
			seen[next.flat()] = true
			cond = &node{shape: binary, text: "&&", prec: precAnd,
				kids: []*node{atLeast(cond, precAnd), atLeast(next, precAnd)}}
		}
		then = inner.Then
	}
	return cond, then
}

func direct(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.CheckedAt:
		return false
	case *ir.Lookup:
		// A borrowed value is still to be cloned.
		if !isCopy(e.Type()) {
			return false
		}
	}
	return ir.Failure(e) != ir.NoFailure
}

func boolValue(e ir.Expr) (bool, bool) {
	c, ok := e.(*ir.Const)
	if !ok {
		return false, false
	}
	v, ok := c.Value.(bool)
	return v, ok
}

func (b *body) ret(value ir.Expr, tail bool) {
	if copied, ok := value.(*ir.Clone); ok {
		if c, ok := copied.X.(*ir.Cond); ok {
			value = &ir.Cond{If: c.If, Then: &ir.Clone{X: c.Then}, Else: &ir.Clone{X: c.Else}}
		}
	}
	if c, ok := value.(*ir.Cond); ok {
		x, xok := boolValue(c.Then)
		y, yok := boolValue(c.Else)
		if !xok || !yok || x == y {
			b.hoist(c.If)
			cond := b.value(c.If)
			branch := func(x ir.Expr) string {
				return b.printed(func() {
					b.open()
					b.ret(x, tail)
					b.close()
				})
			}
			then := branch(c.Then)
			if !tail {
				b.header("if ", cond)
				b.out.WriteString(then)
				b.line("}")
				b.ret(c.Else, tail)
				return
			}
			other := branch(c.Else)
			if then == other {
				b.discard(cond)
				b.ret(c.Then, tail)
				return
			}
			b.header("if ", cond)
			b.out.WriteString(then)
			b.line("} else {")
			b.out.WriteString(other)
			b.line("}")
			return
		}
	}
	b.hoist(value)
	if x, ok := b.hosted(value); ok {
		b.finish(x, tail)
		return
	}
	x := b.result(value)
	if b.fn.Fails {
		if direct(value) && b.temps[value] == nil && b.fn.Host == nil {
			x = untried(x)
		} else {
			x = callOf("Ok", x)
		}
	}
	b.finish(x, tail)
}

func (b *body) finish(x *node, tail bool) {
	if tail {
		b.statement("", x, "")
	} else {
		b.statement("return", x, ";")
	}
}

// hosted is a call whose failure is the host's.
func (b *body) hosted(value ir.Expr) (*node, bool) {
	switch c := value.(type) {
	case *ir.HostCall:
		args := make([]*node, len(c.Args))
		for i, a := range c.Args {
			args[i] = b.coerced(a)
		}
		return field(method(leaf(b.host), b.methods[c.Method], args...), "await"), true
	case *ir.FuncCall:
		if c.Func.Host == nil {
			return nil, false
		}
		args := []*node{leaf(b.host)}
		for _, a := range c.Args {
			args = append(args, b.coerced(a))
		}
		return field(callOf(b.funcs[c.Func], args...), "await"), true
	}
	return nil, false
}

func untried(x *node) *node {
	out := *x
	if x.shape == chain {
		out.links = append([]link{}, x.links...)
		out.links[len(out.links)-1].try = false
		return &out
	}
	out.try = false
	return &out
}

// Returning moves an owned local out.
func (b *body) result(value ir.Expr) *node {
	x := value
	if c, ok := x.(*ir.Clone); ok {
		x = c.X
	}
	if name, ok := b.movable(x); ok {
		return name
	}
	// Decoding takes the buffer itself.
	if c, ok := x.(*ir.Convert); ok && c.To == ir.String && b.temps[x] == nil {
		if name, ok := b.movable(c.X); ok {
			b.errors[ir.InvalidUTF8] = true
			return try(method(callOf("String::from_utf8", name), "map_err", leaf("|_| Error::InvalidUtf8")))
		}
	}
	if isCopy(value.Type()) {
		return b.value(value)
	}
	return b.owned(value)
}

func (b *body) movable(e ir.Expr) (*node, bool) {
	if r, ok := e.(*ir.Ref); ok {
		if v := b.vars[r.Var]; v.form == place {
			return leaf(v.name), true
		}
	}
	return nil, false
}

var hints = map[ir.BinaryOp]string{ir.Add: "sum", ir.Sub: "diff", ir.Mul: "product", ir.Div: "quotient", ir.Rem: "remainder"}

func hint(e ir.Expr) string {
	switch e := e.(type) {
	case *ir.CheckedAt:
		return "item"
	case *ir.Lookup:
		return "entry"
	case *ir.MapValue:
		return "entries"
	case *ir.Count:
		return "n"
	case *ir.Binary:
		return hints[e.Op]
	case *ir.Cond:
		return "result"
	case *ir.Unary:
		return "negated"
	case *ir.Call:
		return map[string]string{ir.Split: "parts", ir.Abs: "magnitude", ir.Least: "smallest", ir.Greatest: "largest"}[e.Func]
	case *ir.Convert:
		if e.To == ir.String {
			return "text"
		}
		return "converted"
	}
	return "value"
}

// Nested failing operations become locals, in evaluation order.
func (b *body) hoist(e ir.Expr) {
	// A clone is written as part of what it copies.
	for c, ok := e.(*ir.Clone); ok; c, ok = e.(*ir.Clone) {
		e = c.X
	}
	var nested []ir.Expr
	var visit func(x ir.Expr)
	visit = func(x ir.Expr) {
		// Branches cannot fail, so they stay inside their conditional.
		operands := ir.Operands(x)
		if c, ok := x.(*ir.Cond); ok {
			operands = []ir.Expr{c.If}
		}
		for _, o := range operands {
			visit(o)
		}
		// A conditional inside another expression reads better named.
		_, conditional := x.(*ir.Cond)
		call, _ := x.(*ir.Call)
		split := call != nil && call.Func == ir.Split
		// Nested map literals always read better named.
		literal, _ := x.(*ir.MapValue)
		entries := literal != nil && len(literal.Keys) > 0
		if x != e && (conditional || split || entries || ir.Failure(x) != ir.NoFailure) {
			nested = append(nested, x)
		}
	}
	visit(e)
	// One short index reads well where it is used.
	if len(nested) == 1 && ir.Failure(e) == ir.NoFailure {
		if at, ok := nested[0].(*ir.CheckedAt); ok && isCopy(at.Type()) && simple(at.X) && simple(at.Index) {
			return
		}
	}
	for _, x := range nested {
		value, f := b.natural(x)
		if isCopy(x.Type()) {
			f = scalar
		}
		// Two literals need a suffix where nothing fixes their type.
		if _, ok := x.(*ir.Cond); ok && emit.Literal(x) && untypedUse(e, x) {
			value = b.typed(x)
		}
		name := b.names.Unique(hint(x))
		b.statement("let "+name+" =", value, ";")
		b.temps[x] = &binding{name: name, form: f}
	}
}

// untypedUse reports a use of x in e that does not fix its type.
func untypedUse(e, x ir.Expr) bool {
	var first ir.Expr
	switch e := e.(type) {
	case *ir.MapValue:
		if len(e.Keys) > 0 && (e.Keys[0] == x || e.Values[0] == x) {
			return true
		}
	case *ir.NewSet:
		if l, ok := e.X.(*ir.ListValue); ok && len(l.Items) > 0 && l.Items[0] == x {
			return true
		}
	case *ir.Call:
		first = e.Args[0]
	case *ir.Binary:
		if e.Checked || emit.Literal(e) && !isConst(e.X) && !isConst(e.Y) {
			first = e.X
		}
	case *ir.Unary:
		first = e.X
	case *ir.Convert:
		first = e.X
	}
	return first == x || slices.ContainsFunc(ir.Operands(e), func(o ir.Expr) bool { return untypedUse(o, x) })
}

func isConst(e ir.Expr) bool {
	_, ok := e.(*ir.Const)
	return ok
}

func simple(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Ref, *ir.Const:
		return true
	case *ir.IndexToInt64:
		return simple(e.X)
	}
	return false
}

func (b *body) newList(s *ir.NewList) {
	list := "Vec"
	// Without an append nothing fixes the element type.
	if !appended(b.fn.All(), s.Var) {
		list = "Vec::<" + b.typeName(*s.Var.Type.Elem) + ">"
	}
	var value *node
	if s.Cap == nil {
		value = callOf(list + "::new")
	} else {
		b.hoist(s.Cap)
		value = callOf(list+"::with_capacity", b.value(s.Cap))
	}
	b.statement(b.declare(s.Var), value, ";")
}

func appended(body []ir.Stmt, v *ir.Var) bool {
	found := false
	ir.Walk(body, func(s ir.Stmt) {
		a, ok := s.(*ir.Append)
		found = found || ok && a.Var == v
	}, func(ir.Expr) {})
	return found
}

func (b *body) insert(s *ir.Insert) {
	// Hoisting both keeps the key's failure before the value's.
	b.hoist(&ir.MapValue{Keys: []ir.Expr{s.Key}, Values: []ir.Expr{s.Value}})
	entry := []ir.Expr{s.Key, s.Value}
	args := make([]*node, len(entry))
	for i, x := range entry {
		if isCopy(x.Type()) {
			args[i] = b.typed(x)
		} else {
			args[i] = b.owned(x)
		}
	}
	found := method(method(leaf(b.vars[s.Var].name), "insert", args...), "is_some")
	b.header("if ", found)
	b.open()
	b.stmt(&ir.Fail{Kind: ir.DuplicateKey}, false)
	b.close()
	b.line("}")
}

func inserted(body []ir.Stmt, v *ir.Var) bool {
	found := false
	ir.Walk(body, func(s ir.Stmt) {
		in, ok := s.(*ir.Insert)
		found = found || ok && in.Var == v
	}, func(ir.Expr) {})
	return found
}
