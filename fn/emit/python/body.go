package python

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
	params map[*ir.Var]bool
	lines  []string
	indent int
	vars   map[*ir.Var]string
	reads  map[*ir.Var]bool
	// refs counts the reads of each variable.
	refs map[*ir.Var]int
	// scopes are the names of the open blocks.
	scopes []map[string]bool
	// used is the hint a name had, which reuse must keep.
	used map[string]string
	// items names the elements that a loop reads instead of indexing.
	items map[element]string
	// built are the lists this function fills with converted values.
	built map[*ir.Var]bool
	// viewed are collections that may hold an input view.
	viewed map[*ir.Var]bool
	// mixed also receive owned values, so need an annotation.
	mixed map[*ir.Var]bool
	// reused says the last fresh name was defined before.
	reused bool
	// host names the parameter that implements the host methods.
	host string
}

// element is list[index], the list given as a path.
type element struct {
	index *ir.Var
	list  string
}

func (g *generator) function(f *ir.Function) string {
	b := &body{
		generator: g, indent: 1, vars: map[*ir.Var]string{}, reads: emit.Reads(f.All()), refs: map[*ir.Var]int{},
		scopes: []map[string]bool{g.structNames, {}}, used: map[string]string{}, items: map[element]string{},
		built: map[*ir.Var]bool{},
	}
	b.viewed, b.mixed = views(f)
	// passed counts the reads that only hand a value on.
	passed := map[*ir.Var]int{}
	hand := func(args []ir.Expr) {
		for _, a := range args {
			if r, ok := a.(*ir.Ref); ok {
				passed[r.Var]++
			}
		}
	}
	ir.Walk(f.All(), func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.NewList:
			b.built[s.Var] = true
		case *ir.Let:
			if sortedSet(s.Value) {
				b.built[s.Var] = true
			}
		}
	}, func(e ir.Expr) {
		switch e := e.(type) {
		case *ir.Ref:
			b.refs[e.Var]++
		case *ir.FuncCall:
			hand(e.Args)
		case *ir.HostCall:
			hand(e.Args)
		}
	})
	for _, called := range emit.Calls(f.All()) {
		b.scopes[1][g.funcs[called]] = true
	}
	var params, names []string
	var types []ir.Type
	if f.Host != nil {
		b.host = b.fresh("host", ir.Scalar(ir.Bool))
		params = append(params, b.host+": "+g.hosts[f.Host])
	}
	b.params = map[*ir.Var]bool{}
	for _, p := range f.Params {
		b.params[p] = true
		name := b.declare(p)
		names, types = append(names, name), append(types, p.Type)
		params = append(params, name+": "+g.typeName(p.Type, true))
	}
	for _, p := range f.Params {
		if (g.blocks[f] != "" || b.refs[p] > passed[p]) && b.converter(p.Type) != "" {
			b.line("%s = %s", b.vars[p], b.converted(b.vars[p], p.Type))
		}
	}
	b.stmts(f.Body)
	if helper, ok := g.blocks[f]; ok {
		var args []string
		for _, p := range f.Params {
			args = append(args, b.vars[p])
		}
		b.line("return %s(%s)", helper, strings.Join(args, ", "))
	}

	var result string
	doc := f.Doc
	if f.Stream {
		g.imports["Iterator"] = true
		result = "Iterator[" + g.typeName(*f.Result.Elem, false) + "]"
		if f.Items != nil {
			b.stream(f.Items, result)
		}
		doc = strings.TrimLeft(doc+"\n\nThe iterator can be read once.", "\n")
	} else {
		result = g.typeName(f.Result, false)
	}
	name := g.funcs[f]
	signature := fmt.Sprintf("def %s(%s) -> %s:", name, strings.Join(params, ", "), result)
	if len(signature) > lineWidth {
		signature = fmt.Sprintf("def %s(\n    %s,\n) -> %s:", name, strings.Join(params, ",\n    "), result)
	}
	return signature + "\n" + docstring(emit.Doc(doc, f.Name, name), ranges(names, types)) + strings.Join(b.lines, "\n") + "\n"
}

// views finds the locals that hold input views, alone or mixed.
func views(f *ir.Function) (viewed, mixed map[*ir.Var]bool) {
	viewed, mixed = map[*ir.Var]bool{}, map[*ir.Var]bool{}
	collection := func(t ir.Type) bool { return t.Kind == ir.List || t.Kind == ir.Map || t.Kind == ir.Set }
	for _, p := range f.Params {
		viewed[p] = collection(p.Type)
	}
	sources := map[*ir.Var][]ir.Expr{}
	ir.Walk(f.All(), func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Let:
			if s.Value != nil {
				sources[s.Var] = append(sources[s.Var], s.Value)
			}
		case *ir.Assign:
			sources[s.Var] = append(sources[s.Var], s.Value)
		}
	}, func(ir.Expr) {})
	// holds reports whether some, or every, branch of e is a view.
	var holds func(e ir.Expr, self *ir.Var, every bool) bool
	holds = func(e ir.Expr, self *ir.Var, every bool) bool {
		switch e := e.(type) {
		case *ir.Ref:
			return viewed[e.Var] || every && e.Var == self
		case *ir.Select, *ir.At, *ir.CheckedAt, *ir.Lookup:
			return true
		case *ir.Cond:
			then, other := holds(e.Then, self, every), holds(e.Else, self, every)
			return then && other || !every && (then || other)
		}
		return false
	}
	for changed := true; changed; {
		changed = false
		for v, values := range sources {
			if !viewed[v] && collection(v.Type) && slices.ContainsFunc(values, func(e ir.Expr) bool { return holds(e, v, false) }) {
				viewed[v], changed = true, true
			}
		}
	}
	for v, values := range sources {
		owns := slices.ContainsFunc(values, func(e ir.Expr) bool { return !holds(e, v, true) })
		mixed[v] = viewed[v] && len(values) > 1 && owns
	}
	return viewed, mixed
}

// stream returns the iterator that yields the items.
func (b *body) stream(items []ir.Stmt, result string) {
	if len(items) == 0 {
		b.line("return iter(())")
		return
	}
	if ir.Yields(items) && b.genexp(items) {
		return
	}
	name := b.fresh("items", ir.Scalar(ir.Bool))
	b.lines = append(b.lines, "")
	b.line("def %s() -> %s:", name, result)
	b.block(func() {
		b.stmts(items)
		if !ir.Yields(items) {
			b.line("yield from ()")
		}
	})
	b.lines = append(b.lines, "")
	b.line("return %s()", name)
}

// genexp writes a lone loop as a generator expression.
func (b *body) genexp(items []ir.Stmt) bool {
	if len(items) != 1 {
		return false
	}
	each, ok := items[0].(*ir.ForEach)
	// Its source is evaluated at the call, so it cannot fail.
	if !ok || ir.CanFail([]ir.Stmt{&ir.Return{Value: each.List}}) {
		return false
	}
	inner := each.Body
	var conditions []ir.Expr
	for {
		cond, ok := only[*ir.If](inner)
		if !ok || len(cond.Else) != 0 {
			break
		}
		conditions, inner = append(conditions, cond.Cond), cond.Then
	}
	last, ok := only[*ir.Yield](inner)
	if !ok {
		return false
	}
	b.push()
	target, iterable, _ := b.header(each)
	clauses := []string{b.operand(last.Value, precOr), "for " + target + " in " + iterable}
	for _, c := range conditions {
		clauses = append(clauses, "if "+b.operand(c, precOr))
	}
	b.pop()
	if whole := "return (" + strings.Join(clauses, " ") + ")"; len(whole)+4*b.indent <= lineWidth {
		b.line("%s", whole)
		return true
	}
	b.line("return (")
	b.indent++
	for _, c := range clauses {
		b.line("%s", c)
	}
	b.indent--
	b.line(")")
	return true
}

// fresh takes a name free here; siblings may reuse it for one type.
func (b *body) fresh(hint string, t ir.Type) string { return b.freshAs(hint, b.typeHint(t)) }

func (b *body) freshAs(hint, kind string) string {
	hint = escape(hint, keywords, reserved)
	taken := func(name string) bool {
		for _, s := range b.scopes {
			if s[name] {
				return true
			}
		}
		previous, ok := b.used[name]
		return ok && previous != kind
	}
	name := hint
	for i := 1; taken(name); i++ {
		name = strings.TrimSuffix(hint, "_") + strconv.Itoa(i)
	}
	b.scopes[len(b.scopes)-1][name] = true
	_, b.reused = b.used[name]
	b.used[name] = kind
	return name
}

// typeHint does not record an import.
func (b *body) typeHint(t ir.Type) string {
	if t.Kind == ir.List {
		return "list[" + b.typeHint(*t.Elem) + "]"
	}
	return b.typeName(t, false)
}

func (b *body) declare(v *ir.Var) string {
	kind := b.typeHint(v.Type)
	if b.viewed[v] {
		kind = "view " + kind
	}
	b.vars[v] = b.freshAs(snake(v.Name), kind)
	return b.vars[v]
}

func (b *body) line(format string, args ...any) {
	b.lines = append(b.lines, strings.Repeat("    ", b.indent)+fmt.Sprintf(format, args...))
}

func (b *body) push() { b.scopes = append(b.scopes, map[string]bool{}) }

func (b *body) pop() { b.scopes = b.scopes[:len(b.scopes)-1] }

func (b *body) block(f func()) {
	b.push()
	b.indent++
	start := len(b.lines)
	f()
	if len(b.lines) == start {
		b.line("pass")
	}
	b.indent--
	b.pop()
}

func (b *body) stmts(stmts []ir.Stmt) {
	for i := 0; i < len(stmts); {
		if n := b.idiom(stmts[i:]); n > 0 {
			i += n
			continue
		}
		if cond, n := returnedCondition(stmts[i:]); n > 0 {
			b.set("return ", b.expr(cond))
			i += n
			continue
		}
		if b.extremum(stmts[i]) {
			i++
			continue
		}
		b.stmt(stmts[i])
		i++
	}
}

// returnedCondition matches branches returning True and False, as ruff does.
func returnedCondition(stmts []ir.Stmt) (ir.Expr, int) {
	s, ok := stmts[0].(*ir.If)
	if !ok {
		return nil, 0
	}
	other, n := s.Else, 1
	if len(other) == 0 && len(stmts) > 1 {
		other, n = stmts[1:2], 2
	}
	then, first := returnedBool(s.Then)
	otherwise, second := returnedBool(other)
	switch {
	case !first || !second || then == otherwise:
		return nil, 0
	case then:
		return s.Cond, n
	}
	return negation(s.Cond), n
}

func returnedBool(stmts []ir.Stmt) (value, ok bool) {
	if len(stmts) != 1 {
		return false, false
	}
	r, ok := stmts[0].(*ir.Return)
	if !ok {
		return false, false
	}
	c, ok := r.Value.(*ir.Const)
	if !ok {
		return false, false
	}
	value, ok = c.Value.(bool)
	return value, ok
}

// delegates reports a loop that only yields its items.
func (b *body) delegates(target string, inner []ir.Stmt) bool {
	if b.host != "" || len(inner) != 1 {
		return false
	}
	y, ok := inner[0].(*ir.Yield)
	if !ok || y.Value == nil {
		return false
	}
	// A converted index prints as the bare name.
	return b.expr(y.Value) == target
}

// extremum writes an assignment under a comparison as max or min.
func (b *body) extremum(s ir.Stmt) bool {
	branch, ok := s.(*ir.If)
	if !ok || len(branch.Then) != 1 || len(branch.Else) != 0 {
		return false
	}
	assign, ok := branch.Then[0].(*ir.Assign)
	if !ok {
		return false
	}
	test, ok := branch.Cond.(*ir.Binary)
	if !ok || test.Op != ir.Gt && test.Op != ir.Lt {
		return false
	}
	old, ok := test.Y.(*ir.Ref)
	if !ok || old.Var != assign.Var || !isName(assign.Value) && !isCall(assign.Value) {
		return false
	}
	value := b.expr(assign.Value)
	if b.expr(test.X) != value {
		return false
	}
	name := "max"
	if test.Op == ir.Lt {
		name = "min"
	}
	target := b.vars[assign.Var]
	b.set(target+" = ", name+"("+target+", "+value+")")
	return true
}

// isCall reports whether e prints as a call.
func isCall(e ir.Expr) bool {
	if converted, ok := e.(*ir.IndexToInt64); ok {
		e = converted.X
	}
	switch e.(type) {
	case *ir.Call, *ir.Len, *ir.RuneCount:
		return true
	}
	return false
}

func (b *body) stmt(s ir.Stmt) {
	switch s := s.(type) {
	case *ir.Let:
		// Python needs no declaration without a value.
		if s.Value == nil {
			if name := b.declare(s.Var); b.mixed[s.Var] && !b.reused {
				b.line("%s: %s", name, b.typeName(s.Var.Type, true))
			}
			return
		}
		value := b.expr(s.Value)
		name := b.declare(s.Var)
		if (empty(s.Value) || b.mixed[s.Var]) && !b.reused {
			name += ": " + b.typeName(s.Var.Type, b.viewed[s.Var])
		}
		if !b.exploded(name+" = ", s.Value) {
			b.set(name+" = ", value)
		}
	case *ir.LetResults:
		value := b.expr(s.Value)
		names := make([]string, len(s.Vars))
		for i, v := range s.Vars {
			names[i] = "_"
			if v != nil {
				names[i] = b.declare(v)
			}
		}
		b.set(strings.Join(names, ", ")+" = ", value)
	case *ir.Assign:
		b.assign(s.Var, s.Value)
	case *ir.If:
		b.ifStmt("if", s)
	case *ir.ForEach, *ir.ForRange:
		b.push()
		target, iterable, inner := b.header(s)
		if b.delegates(target, inner) {
			b.set("yield from ", iterable)
		} else {
			b.line("for %s in %s:", target, iterable)
			b.block(func() { b.stmts(inner) })
		}
		b.pop()
	case *ir.NewList:
		name := b.declare(s.Var)
		if !b.reused {
			name += ": " + b.typeName(s.Var.Type, false)
		}
		b.line("%s = []", name)
	case *ir.Append:
		b.line("%s.append(%s)", b.vars[s.Var], b.expr(s.Value))
	case *ir.Insert:
		b.insert(s)
	case *ir.Discard:
		b.line("_ = %s", b.vars[s.Var])
	case *ir.Break:
		b.line("break")
	case *ir.Return:
		b.ret(s.Value)
	case *ir.YieldAll:
		b.set("yield from ", b.expr(s.Value))
	case *ir.Yield:
		b.set("yield ", b.expr(s.Value))
	case *ir.Fail:
		if s.Text != nil {
			b.raise(exception(s.Kind), b.expr(s.Text))
			return
		}
		b.line("raise %s(%s)", exception(s.Kind), strconv.Quote(s.Message))
	}
}

func (b *body) raise(class, message string) {
	if line := "raise " + class + "(" + message + ")"; len(line)+4*b.indent <= lineWidth {
		b.line("%s", line)
		return
	}
	b.line("raise %s(", class)
	b.indent++
	b.line("%s", message)
	b.indent--
	b.line(")")
}

func exception(k ir.FailKind) string {
	switch k {
	case ir.Overflow:
		return "OverflowError"
	case ir.DivisionByZero, ir.ModulusByZero:
		return "ZeroDivisionError"
	case ir.IndexOutOfRange:
		return "IndexError"
	case ir.KeyNotFound, ir.DuplicateKey:
		return "LookupError"
	}
	return "ValueError"
}

var compound = map[ir.BinaryOp]string{ir.Add: "+=", ir.Sub: "-=", ir.Mul: "*="}

func (b *body) assign(v *ir.Var, value ir.Expr) {
	name := b.vars[v]
	self := func(e ir.Expr) bool {
		r, ok := e.(*ir.Ref)
		return ok && r.Var == v
	}
	switch e := value.(type) {
	case *ir.Cond:
		switch {
		case self(e.Then) && self(e.Else):
			b.line("_ = %s", b.expr(e.If))
			return
		case self(e.Else):
			b.line("if %s:", b.expr(e.If))
			b.block(func() { b.assign(v, e.Then) })
			return
		case self(e.Then):
			b.line("if %s:", b.expr(negation(e.If)))
			b.block(func() { b.assign(v, e.Else) })
			return
		}
	case *ir.Binary:
		k := e.X.Type().Kind
		// bytes stay rebound: += would mutate a bytearray argument.
		if op := compound[e.Op]; op != "" && self(e.X) && !e.Checked && (k.Numeric() || k == ir.String) && k != ir.Float32 {
			b.line("%s %s %s", name, op, b.expr(e.Y))
			return
		}
	}
	b.put(name+" = ", value)
}

func (b *body) ifStmt(keyword string, s *ir.If) {
	b.line("%s %s:", keyword, b.expr(s.Cond))
	b.block(func() { b.stmts(s.Then) })
	if len(s.Else) == 0 {
		return
	}
	if next, ok := s.Else[0].(*ir.If); ok && len(s.Else) == 1 {
		b.ifStmt("elif", next)
		return
	}
	b.line("else:")
	b.block(func() { b.stmts(s.Else) })
}

func (b *body) ret(value ir.Expr) {
	if c, ok := value.(*ir.Cond); ok {
		b.line("if %s:", b.expr(c.If))
		b.block(func() { b.ret(c.Then) })
		b.ret(c.Else)
		return
	}
	b.put("return ", value)
}

func empty(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.ListValue:
		return len(e.Items) == 0
	case *ir.MapValue:
		return len(e.Keys) == 0
	case *ir.NewSet:
		list, ok := e.X.(*ir.ListValue)
		return ok && len(list.Items) == 0
	}
	return false
}

func (b *body) fits(line string) bool { return len(line)+4*b.indent <= lineWidth }

// put writes prefix and the value of e.
func (b *body) put(prefix string, e ir.Expr) {
	if !b.exploded(prefix, e) {
		b.set(prefix, b.expr(e))
	}
}

// exploded writes a long dict or set display, one entry per line.
func (b *body) exploded(prefix string, e ir.Expr) bool {
	var entries func() []string
	switch e := e.(type) {
	case *ir.MapValue:
		if len(e.Keys) == 0 {
			return false
		}
		entries = func() []string { return b.entries(e) }
	case *ir.NewSet:
		list, ok := e.X.(*ir.ListValue)
		if !ok || len(list.Items) == 0 {
			return false
		}
		entries = func() []string { return b.elements(list) }
	default:
		return false
	}
	if b.fits(prefix + b.expr(e)) {
		return false
	}
	b.line("%s{", prefix)
	b.indent++
	for _, entry := range entries() {
		b.line("%s,", entry)
	}
	b.indent--
	b.line("}")
	return true
}

// insert calls a helper, which runs after key and value.
func (b *body) insert(s *ir.Insert) {
	open := b.helper("_insert") + "("
	args := []string{b.vars[s.Var], b.expr(s.Key), b.expr(s.Value)}
	joined := strings.Join(args, ", ")
	if b.fits(open + joined + ")") {
		b.line("%s%s)", open, joined)
		return
	}
	b.line("%s", open)
	b.indent++
	if b.fits(joined) {
		b.line("%s", joined)
	} else {
		for _, a := range args {
			b.line("%s,", a)
		}
	}
	b.indent--
	b.line(")")
}

// set writes a statement, in parentheses when it is too long.
func (b *body) set(prefix, value string) {
	if len(prefix)+len(value)+4*b.indent <= lineWidth || strings.HasPrefix(value, "[") {
		b.line("%s%s", prefix, value)
		return
	}
	b.line("%s(", prefix)
	b.indent++
	b.line("%s", value)
	b.indent--
	b.line(")")
}

// header opens a loop: its target, iterable and body. The caller pops.
func (b *body) header(s ir.Stmt) (target, iterable string, inner []ir.Stmt) {
	switch s := s.(type) {
	case *ir.ForEach:
		iterable = b.expr(s.List)
		target = "_"
		if s.Item != nil && b.reads[s.Item] {
			target = b.declare(s.Item)
		}
		if target != "_" {
			iterable = b.each(iterable, s.List)
		}
		return target, iterable, s.Body
	case *ir.ForRange:
		if target, iterable, ok := b.direct(s); ok {
			return target, iterable, s.Body
		}
		iterable = b.expr(s.Count)
		if s.Start != 0 {
			iterable = fmt.Sprintf("%d, %s", s.Start, iterable)
		}
		target = "_"
		if b.reads[s.Var] {
			target = b.declare(s.Var)
		}
		return target, "range(" + iterable + ")", s.Body
	}
	panic(fmt.Sprintf("python: loop %T", s))
}

// path identifies a parameter, local or field, and gives its base variable.
func listPath(e ir.Expr) (string, *ir.Var) {
	switch e := e.(type) {
	case *ir.Ref:
		return fmt.Sprintf("%p", e.Var), e.Var
	case *ir.Select:
		if p, v := listPath(e.X); v != nil {
			return p + "." + e.Field.Name, v
		}
	}
	return "", nil
}

// direct iterates the lists that a loop indexes with proven positions.
func (b *body) direct(s *ir.ForRange) (target, iterable string, ok bool) {
	if s.Start != 0 {
		return "", "", false
	}
	// Skipping a count read nowhere else would leave it unused.
	if r, ok := s.Count.(*ir.Ref); ok && b.refs[r.Var] == 1 {
		return "", "", false
	}
	inside := map[*ir.Var]bool{}
	var lists []ir.Expr
	seen := map[string]bool{}
	uses, indexing := 0, 0
	ir.Walk(s.Body, func(s ir.Stmt) {
		if v := declared(s); v != nil {
			inside[v] = true
		}
		if loop, ok := s.(*ir.ForEach); ok {
			inside[loop.Item] = true
		}
		if loop, ok := s.(*ir.ForRange); ok {
			inside[loop.Var] = true
		}
	}, func(e ir.Expr) {
		if r, ok := e.(*ir.Ref); ok && r.Var == s.Var {
			uses++
		}
		at, ok := e.(*ir.At)
		if !ok {
			return
		}
		if r, ok := at.Index.(*ir.Ref); !ok || r.Var != s.Var {
			return
		}
		p, base := listPath(at.X)
		if base == nil || inside[base] {
			return
		}
		indexing++
		if !seen[p] {
			seen[p] = true
			lists = append(lists, at.X)
		}
	})
	if len(lists) == 0 {
		return "", "", false
	}
	var iterables, targets []string
	for _, list := range lists {
		text := b.expr(list)
		var name string
		switch list := list.(type) {
		case *ir.Ref:
			name = b.vars[list.Var]
		case *ir.Select:
			name = b.fields[list.Field]
		}
		if singular, plural := strings.CutSuffix(name, "s"); plural && len(singular) > 2 {
			name = singular
		} else {
			name = strings.TrimSuffix(name, "_") + "_" + snake(s.Var.Name)
		}
		element := element{s.Var, ""}
		element.list, _ = listPath(list)
		var t ir.Type
		if list.Type().Kind == ir.Bytes {
			t = ir.Scalar(ir.Uint8)
		} else {
			t = *list.Type().Elem
		}
		item := b.fresh(name, t)
		b.items[element] = item
		iterables, targets = append(iterables, b.each(text, list)), append(targets, item)
	}
	target, iterable = targets[0], iterables[0]
	if len(lists) > 1 {
		target, iterable = strings.Join(targets, ", "), "zip("+strings.Join(iterables, ", ")+")"
	}
	if uses > indexing {
		if len(lists) > 1 {
			target = "(" + target + ")"
		}
		target, iterable = b.declare(s.Var)+", "+target, "enumerate("+iterable+")"
	}
	return target, iterable, true
}

func declared(s ir.Stmt) *ir.Var {
	switch s := s.(type) {
	case *ir.Let:
		return s.Var
	case *ir.NewList:
		return s.Var
	}
	return nil
}

func returns(s ir.Stmt, v *ir.Var) bool {
	r, ok := s.(*ir.Return)
	if !ok || v == nil {
		return false
	}
	ref, ok := r.Value.(*ir.Ref)
	return ok && ref.Var == v
}

func loopBody(s ir.Stmt) []ir.Stmt {
	switch s := s.(type) {
	case *ir.ForEach:
		return s.Body
	case *ir.ForRange:
		return s.Body
	}
	return nil
}

// only returns the single statement of a block as a T.
func only[T ir.Stmt](stmts []ir.Stmt) (T, bool) {
	var zero T
	if len(stmts) != 1 {
		return zero, false
	}
	s, ok := stmts[0].(T)
	return s, ok
}

func boolean(e ir.Expr) (value, ok bool) {
	c, ok := e.(*ir.Const)
	if !ok {
		return false, false
	}
	value, ok = c.Value.(bool)
	return value, ok
}

// idiom writes a comprehension, any or all; it counts the statements used.
func (b *body) idiom(stmts []ir.Stmt) int {
	if len(stmts) < 2 {
		return 0
	}
	switch first := stmts[0].(type) {
	case *ir.NewList:
		return b.comprehension(stmts, first)
	case *ir.Let:
		return b.quantifierValue(stmts, first)
	case *ir.ForEach, *ir.ForRange:
		return b.quantifierReturn(first, stmts[1])
	}
	return 0
}

// bind starts the statement that yields v, returning it when that follows.
func (b *body) bind(stmts []ir.Stmt, v *ir.Var) (string, int) {
	if len(stmts) > 2 && returns(stmts[2], v) {
		return "return ", 3
	}
	return "", 2
}

func (b *body) comprehension(stmts []ir.Stmt, list *ir.NewList) int {
	inner := loopBody(stmts[1])
	var conditions []ir.Expr
	for {
		cond, ok := only[*ir.If](inner)
		if !ok || len(cond.Else) != 0 {
			break
		}
		conditions, inner = append(conditions, cond.Cond), cond.Then
	}
	last, ok := only[*ir.Append](inner)
	if !ok || last.Var != list.Var {
		return 0
	}
	b.push()
	target, iterable, _ := b.header(stmts[1])
	value := b.operand(last.Value, precOr)
	clauses := []string{"for " + target + " in " + iterable}
	for _, c := range conditions {
		clauses = append(clauses, "if "+b.operand(c, precOr))
	}
	b.pop()

	prefix, used := b.bind(stmts, list.Var)
	if prefix == "" {
		prefix = b.declare(list.Var) + " = "
	}
	if len(conditions) == 0 && value == target {
		b.line("%slist(%s)", prefix, iterable)
		return used
	}
	whole := prefix + "[" + value + " " + strings.Join(clauses, " ") + "]"
	if len(whole)+4*b.indent <= lineWidth {
		b.line("%s", whole)
		return used
	}
	b.line("%s[", prefix)
	b.indent++
	b.line("%s", value)
	for _, c := range clauses {
		b.line("%s", c)
	}
	b.indent--
	b.line("]")
	return used
}

// decision matches a loop whose body only reacts to a condition.
func decision(loop ir.Stmt) (*ir.If, bool) {
	cond, ok := only[*ir.If](loopBody(loop))
	return cond, ok && len(cond.Else) == 0
}

// quantifier is any(cond ...), or all(not cond ...) when all.
func (b *body) quantifier(loop ir.Stmt, cond ir.Expr, all bool) string {
	name := "any"
	if all {
		name, cond = "all", negation(cond)
	}
	b.push()
	target, iterable, _ := b.header(loop)
	test := b.operand(cond, precOr)
	b.pop()
	return fmt.Sprintf("%s(%s for %s in %s)", name, test, target, iterable)
}

func (b *body) quantifierReturn(loop, after ir.Stmt) int {
	cond, ok := decision(loop)
	if !ok {
		return 0
	}
	inside, ok := only[*ir.Return](cond.Then)
	outside, ok2 := after.(*ir.Return)
	if !ok || !ok2 {
		return 0
	}
	found, ok := boolean(inside.Value)
	otherwise, ok2 := boolean(outside.Value)
	if !ok || !ok2 || found == otherwise {
		return 0
	}
	b.set("return ", b.quantifier(loop, cond.Cond, !found))
	return 2
}

func (b *body) quantifierValue(stmts []ir.Stmt, let *ir.Let) int {
	initial, ok := boolean(let.Value)
	cond, ok2 := decision(stmts[1])
	if !ok || !ok2 || len(cond.Then) != 2 {
		return 0
	}
	assign, ok := cond.Then[0].(*ir.Assign)
	_, stops := cond.Then[1].(*ir.Break)
	if !ok || !stops || assign.Var != let.Var {
		return 0
	}
	if found, ok := boolean(assign.Value); !ok || found == initial {
		return 0
	}
	value := b.quantifier(stmts[1], cond.Cond, initial)
	prefix, used := b.bind(stmts, let.Var)
	if prefix == "" {
		prefix = b.declare(let.Var) + " = "
	}
	b.set(prefix, value)
	return used
}
