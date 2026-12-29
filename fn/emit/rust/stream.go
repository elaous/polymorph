package rust

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

// yields reports whether s gives items.
func yields(s ir.Stmt) bool { return ir.Yields([]ir.Stmt{s}) }

// lifetime is the one that the items of a stream borrow for.
func (b *body) lifetime() (string, bool) {
	return lifetime(b.fn, b.owning)
}

func lifetime(f *ir.Function, owning bool) (string, bool) {
	if owning {
		return "", false
	}
	borrowed := 0
	for _, p := range f.Params {
		if !isCopy(p.Type) {
			borrowed++
		}
	}
	switch borrowed {
	case 0:
		return "", false
	case 1:
		return "'_", false
	}
	return "'a", true
}

// item is the type a stream gives.
func (b *body) item() string {
	t := b.typeName(*b.fn.Result.Elem)
	if b.fn.ItemsFail {
		return "Result<" + t + ", Error>"
	}
	return t
}

func (b *body) streamType() string {
	if b.fn.Items == nil {
		return "std::iter::Empty<" + b.item() + ">"
	}
	out := "impl Iterator<Item = " + b.item() + ">"
	if l, _ := b.lifetime(); l != "" {
		out += " + " + l
	}
	return out
}

// streamItems writes the iterator that ends the function.
func (b *body) streamItems() {
	if b.fn.Items == nil {
		return
	}
	write, annotation := b.sequence(b.fn.Items, nil, "items")
	if b.fn.ItemsFail {
		b.helpers["until_error"] = true
	}
	if !b.fn.Fails && !b.fn.ItemsFail && annotation == "" {
		write()
		return
	}
	expression := b.final(write)
	if !brief(expression, annotation) && !plainName(expression) {
		expression = b.bind("items", annotation, write)
	}
	if b.fn.ItemsFail {
		expression = "until_error(" + expression + ")"
	}
	if b.fn.Fails {
		expression = "Ok(" + expression + ")"
	}
	b.line("%s", expression)
}

// brief reports an iterator that reads well without a name.
func brief(s, annotation string) bool {
	return annotation == "" && !strings.Contains(s, "\n") && len(s) < 40
}

func plainName(s string) bool {
	return s != "" && !strings.ContainsAny(s, "(.: \n{")
}

// writer prints an expression.
type writer func()

// final returns what write prints.
func (b *body) final(write writer) string {
	return strings.TrimSuffix(b.printed(write), "\n")
}

// bind declares a local.
func (b *body) bind(hint, annotation string, write writer) string {
	text := b.final(write)
	name := b.names.Unique(hint)
	b.line("let %s%s = %s;", name, annotation, text)
	return name
}

// parts splits after each statement that yields; adjacent elements stay together.
func parts(stmts []ir.Stmt) [][]ir.Stmt {
	var out [][]ir.Stmt
	start := 0
	for i, s := range stmts {
		if !yields(s) {
			continue
		}
		part := stmts[start : i+1]
		start = i + 1
		if _, ok := s.(*ir.Yield); ok && len(out) > 0 {
			last := out[len(out)-1]
			if _, ok := last[len(last)-1].(*ir.Yield); ok {
				out[len(out)-1] = stmts[start-len(part)-len(last) : i+1]
				continue
			}
		}
		out = append(out, part)
	}
	if rest := stmts[start:]; ir.CanFail(rest) {
		out = append(out, rest)
	}
	return out
}

// sequence writes what the parts need first and returns their iterator.
func (b *body) sequence(stmts []ir.Stmt, later captures, hint string) (writer, string) {
	all := parts(stmts)
	switch len(all) {
	case 0:
		return func() { b.line("std::iter::empty()") }, ""
	case 1:
		return b.part(all[0], later, hint)
	}
	names := make([]string, len(all))
	for i, part := range all {
		rest := later
		for _, next := range all[i+1:] {
			rest = append(rest, b.capture(next)...)
		}
		restore := b.restore()
		b.keep(part, rest)
		write, annotation := b.part(part, rest, "part")
		names[i] = b.bind("part", annotation, write)
		restore()
	}
	links := make([]string, len(names)-1)
	for i, name := range names[1:] {
		links[i] = ".chain(" + name + ")"
	}
	return func() { b.chain(leaf(names[0]), links) }, ""
}

// keep copies the locals that a later part reads before a closure takes them.
func (b *body) keep(part []ir.Stmt, later captures) {
	for _, v := range b.capture(part) {
		old := b.vars[v]
		if old.form != place || !slices.Contains(later, v) {
			continue
		}
		name := b.names.Unique(old.name)
		b.line("let %s = %s.clone();", name, old.name)
		b.vars[v] = &binding{name: name, form: place}
	}
}

// part is the iterator of statements that end by yielding.
func (b *body) part(stmts []ir.Stmt, later captures, hint string) (writer, string) {
	last := stmts[len(stmts)-1]
	setup := stmts[:len(stmts)-1]
	if !ir.Yields(stmts) {
		return b.failing(stmts), ""
	}
	switch x := last.(type) {
	case *ir.Yield:
		return func() { b.elements(stmts) }, ""
	case *ir.YieldAll:
		return b.called(stmts, x.Value), ""
	case *ir.If:
		if !ir.CanFail(setup) && !ir.CanFail([]ir.Stmt{&ir.Return{Value: x.Cond}}) {
			b.stmts(setup, false)
			return b.choice(x, later, hint)
		}
	default:
		if !ir.CanFail(setup) {
			b.stmts(setup, false)
			b.source(last)
			return func() { b.walk(last) }, ""
		}
	}
	// A failure before the first item arrives as that item.
	b.helpers["started"] = true
	captured := b.capture(stmts)
	return func() {
		b.started(captured, func() {
			b.stmts(setup, false)
			var write writer
			var annotation string
			if x, ok := last.(*ir.If); ok {
				write, annotation = b.choice(x, later, "items")
			} else {
				b.source(last)
				write = func() { b.walk(last) }
			}
			expression := b.final(write)
			if !plainName(expression) && (annotation != "" || strings.Contains(expression, "\n") || len(expression) > longestResult) {
				expression = b.bind("items", annotation, write)
			}
			b.line("Ok(%s)", expression)
		})
	}, ""
}

// longestResult keeps an unnamed iterator within rustfmt's chain_width.
const longestResult = 56

// started writes an iterator whose first item may be the failure of body.
func (b *body) started(captured captures, body func()) {
	b.line("%s", b.closure("started("+captured.move()+"|| -> Result<_, Error> ", captured, body))
}

// failing gives no item, only the failure of the statements.
func (b *body) failing(stmts []ir.Stmt) writer {
	b.helpers["started"] = true
	captured := b.capture(stmts)
	return func() {
		b.started(captured, func() {
			b.stmts(stmts, false)
			b.line("Ok(std::iter::empty())")
		})
	}
}

// source names what a loop walks before its adapters.
func (b *body) source(s ir.Stmt) {
	switch s := s.(type) {
	case *ir.ForRange:
		b.hoist(s.Count)
	case *ir.ForEach:
		b.hoist(s.List)
	}
}

// called gives the items of another stream, run where it is reached.
func (b *body) called(stmts []ir.Stmt, call *ir.FuncCall) writer {
	callee, setup := call.Func, stmts[:len(stmts)-1]
	// The items may only borrow what outlives them.
	owned := slices.ContainsFunc(call.Args, func(a ir.Expr) bool { return !isCopy(a.Type()) && !b.borrowable(a) })
	name := b.want(callee, owned)
	mapped := b.fn.ItemsFail && !callee.ItemsFail
	invoke := func() *node {
		for _, a := range call.Args {
			b.hoist(a)
			if ir.Failure(a) == ir.NoFailure {
				continue
			}
			// A failing argument reads better named.
			value, f := b.natural(a)
			if isCopy(a.Type()) {
				f = scalar
			}
			name := b.names.Unique("argument")
			b.statement("let "+name+" =", value, ";")
			b.temps[a] = &binding{name: name, form: f}
		}
		args := make([]*node, len(call.Args))
		for i, a := range call.Args {
			switch {
			case owned:
				args[i] = b.owned(a)
			default:
				args[i] = b.coerced(a)
			}
		}
		return callOf(name, args...)
	}
	// A box keeps the size of nested streams from multiplying.
	boxed := func(x *node) *node {
		x = callOf("Box::new", x)
		if mapped {
			x = method(x, "map", leaf("Ok"))
		}
		return x
	}
	if !callee.Fails && !ir.CanFail(setup) && !slices.ContainsFunc(call.Args, fallible) {
		b.stmts(setup, false)
		x := boxed(invoke())
		return func() { b.statement("", x, "") }
	}
	b.helpers["started"] = true
	captured := b.capture(stmts)
	return func() {
		b.started(captured, func() {
			b.stmts(setup, false)
			x := invoke()
			if callee.Fails {
				// rustfmt lays a lone fallible call out unevenly.
				name := b.names.Unique("called")
				b.statement("let "+name+" =", try(x), ";")
				x = leaf(name)
			}
			b.statement("", callOf("Ok", boxed(x)), "")
		})
	}
}

func fallible(e ir.Expr) bool { return ir.CanFail([]ir.Stmt{&ir.Return{Value: e}}) }

// choice chooses between two iterators, which need one boxed type.
func (b *body) choice(x *ir.If, later captures, hint string) (writer, string) {
	kind := "Box<dyn Iterator<Item = " + b.item() + ">"
	if l, _ := b.lifetime(); l != "" {
		kind += " + " + l
	}
	b.hoist(x.Cond)
	cond := b.value(x.Cond)
	arm := func(stmts []ir.Stmt) {
		defer b.restore()()
		b.open()
		write, annotation := b.sequence(stmts, later, "items")
		if annotation != "" {
			write()
		} else if expression := b.final(write); brief(expression, "") {
			b.line("Box::new(%s)", expression)
		} else {
			b.line("Box::new(%s)", b.bind("items", "", write))
		}
		b.close()
	}
	then := b.printed(func() { arm(x.Then) })
	other := b.printed(func() { arm(x.Else) })
	if then == other {
		b.discard(cond)
		return b.sequence(x.Then, later, hint)
	}
	return func() {
		b.header("if ", cond)
		b.out.WriteString(then)
		b.line("} else {")
		b.out.WriteString(other)
		b.line("}")
	}, ": " + kind + ">"
}

// captures are the outer variables that a closure reads.
type captures []*ir.Var

func (c captures) move() string {
	if len(c) == 0 {
		return ""
	}
	return "move "
}

func (b *body) capture(stmts []ir.Stmt) captures {
	inside := map[*ir.Var]bool{}
	var out captures
	seen := map[*ir.Var]bool{}
	ir.Walk(stmts, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Let:
			inside[s.Var] = true
		case *ir.NewList:
			inside[s.Var] = true
		case *ir.LetResults:
			for _, v := range s.Vars {
				if v != nil {
					inside[v] = true
				}
			}
		case *ir.ForEach:
			if s.Item != nil {
				inside[s.Item] = true
			}
		case *ir.ForRange:
			inside[s.Var] = true
		}
	}, func(e ir.Expr) {
		if r, ok := e.(*ir.Ref); ok && !inside[r.Var] && !seen[r.Var] && b.vars[r.Var] != nil {
			seen[r.Var] = true
			out = append(out, r.Var)
		}
	})
	return out
}

// rebind borrows owned captures, which a closure cannot give away.
func (b *body) rebind(c captures) {
	for _, v := range c {
		old := b.vars[v]
		if old.form != place {
			continue
		}
		b.statement("let "+old.name+" =", borrow(leaf(old.name)), ";")
		f := refOwned
		if v.Type.Kind == ir.Record {
			f = ref
		}
		b.vars[v] = &binding{name: old.name, form: f}
	}
}

// restore forgets the bindings and temporaries made since.
func (b *body) restore() func() {
	vars, temps := maps.Clone(b.vars), maps.Clone(b.temps)
	return func() { b.vars, b.temps = vars, temps }
}

// closure returns a call of open with a closure that ends with what body prints.
func (b *body) closure(open string, captured captures, body func()) string {
	text := b.final(func() {
		// A returned iterator cannot borrow what FnOnce owns.
		if !strings.HasPrefix(open, "started(") {
			b.rebind(captured)
		}
		body()
	})
	head, _, typed := strings.Cut(open, "-> ")
	switch {
	case !alone(text):
		return open + "{\n" + text + "\n})"
	case typed && strings.Contains(text, "?"):
		return open + "{ " + text + " })"
	}
	return head + text + ")"
}

// alone reports a block that is one expression.
func alone(text string) bool {
	return strings.HasPrefix(text, "match ") || strings.HasPrefix(text, "Ok(match ") ||
		!strings.Contains(text, "\n") && !strings.HasSuffix(text, ";")
}

// given prints the value of an item and how it succeeds.
func (b *body) given(value ir.Expr, fails bool, wrap string) *node {
	b.hoist(value)
	x := b.result(value)
	if !fails {
		if wrap != "" {
			return callOf(wrap, x)
		}
		return x
	}
	if wrap == "" && direct(value) && b.temps[value] == nil {
		return untried(x)
	}
	if wrap != "" {
		x = callOf(wrap, x)
	}
	return callOf("Ok", x)
}

// elements writes a list value, one arm for each element.
func (b *body) elements(stmts []ir.Stmt) {
	var parts [][]ir.Stmt
	start := 0
	for i, s := range stmts {
		if _, ok := s.(*ir.Yield); ok {
			parts = append(parts, stmts[start:i+1])
			start = i + 1
		}
	}
	captured := b.capture(stmts)
	result := ""
	if b.fn.ItemsFail {
		result = "-> " + b.item() + " "
	}
	segment := func(part []ir.Stmt, fails bool) {
		b.ending(part[:len(part)-1], part[len(part)-1].(*ir.Yield).Value, fails, func(value ir.Expr) {
			b.statement("", b.given(value, fails, ""), "")
		})
	}
	if len(parts) == 1 {
		b.line("%s", b.closure("std::iter::once_with("+captured.move()+"|| "+result, captured, func() {
			segment(parts[0], b.fn.ItemsFail)
		}))
		return
	}
	index := b.names.Unique("index")
	open := fmt.Sprintf("(0..%d).map(%s|%s| %s", len(parts), captured.move(), index, result)
	b.line("%s", b.closure(open, captured, func() {
		head, end := "match "+index+" {", "}"
		if b.fn.ItemsFail {
			head, end = "Ok("+head, "})"
		}
		b.line("%s", head)
		for i, part := range parts {
			label := strconv.Itoa(i)
			if i == len(parts)-1 {
				label = "_"
			}
			b.line("%s => {", label)
			b.out.WriteString(b.printed(func() {
				value := part[len(part)-1].(*ir.Yield).Value
				b.ending(part[:len(part)-1], value, b.fn.ItemsFail, func(value ir.Expr) {
					b.hoist(value)
					b.statement("", b.result(value), "")
				})
			}))
			b.line("}")
		}
		b.line("%s", end)
	}))
}

// walk writes the loop of a stream as adapters over its source.
func (b *body) walk(s ir.Stmt) {
	var source *node
	var adapters []string
	var stmts []ir.Stmt
	var bind func(filtering bool) string
	var item *ir.Var
	owned := false
	switch s := s.(type) {
	case *ir.ForRange:
		b.emptyRange(s)
		count := b.value(s.Count)
		source = leaf(fmt.Sprintf("(%d..%s)", s.Start, atLeast(count, precAdd).flat()))
		stmts, item, owned = inlined(s.Body), s.Var, true
		bind = func(bool) string {
			if !b.reads[s.Var] {
				return "_"
			}
			v := &binding{name: b.names.Unique(ident(snake(s.Var.Name)))}
			b.vars[s.Var] = v
			return v.name
		}
	case *ir.ForEach:
		x, f := b.natural(s.List)
		if l, ok := s.List.(*ir.ListValue); ok && b.temps[s.List] == nil {
			x, f = &node{shape: array, text: "[", prec: precAtom, kids: b.items(l)}, temp
		}
		_, local := s.List.(*ir.Ref)
		// A field of a borrowed record is only walked.
		stmts, item, owned = inlined(s.Body), s.Item, f == temp || f == place && local
		source = receiver(x)
		// A field of a local would be borrowed for as long as the items.
		if v := root(s.List); v != nil && !local && b.temps[s.List] == nil && b.vars[v].form == place {
			source, owned = method(source, "clone"), true
		}
		// The closure may read what the loop walks.
		if r, ok := s.List.(*ir.Ref); ok && owned && f == place && slices.Contains(b.capture(s.Body), r.Var) {
			source = method(source, "clone")
		}
		if owned {
			adapters = append(adapters, ".into_iter()")
		} else {
			adapters = append(adapters, ".iter()")
		}
		bind = func(filtering bool) string {
			if s.Item == nil || !b.reads[s.Item] {
				return "_"
			}
			v := &binding{name: b.names.Unique(ident(snake(s.Item.Name)))}
			b.vars[s.Item] = v
			t := s.Item.Type
			pattern := v.name
			switch {
			case isCopy(t):
				v.form = scalar
				// filter lends what it was given.
				if !owned {
					pattern = "&" + pattern
				}
				if filtering {
					pattern = "&" + pattern
				}
			case owned && !filtering:
				v.form = place
			default:
				v.form = refOwned
				if t.Kind == ir.Record {
					v.form = ref
				}
				if filtering && !owned {
					pattern = "&" + pattern
				}
			}
			return pattern
		}
	}

	fails := ir.CanFail(stmts)
	captured := b.capture(stmts)
	captured = slices.DeleteFunc(captured, func(v *ir.Var) bool { return v == item })
	isItem := func(e ir.Expr) bool {
		if c, ok := e.(*ir.Clone); ok {
			e = c.X
		}
		r, ok := e.(*ir.Ref)
		_, each := s.(*ir.ForEach)
		return ok && each && r.Var == item
	}
	passed := func() {
		if each, ok := s.(*ir.ForEach); ok && !owned {
			if isCopy(*each.List.Type().Elem) {
				adapters = append(adapters, ".copied()")
			} else {
				adapters = append(adapters, ".cloned()")
			}
		}
	}

	whole, plain := stmts[len(stmts)-1].(*ir.Yield)
	switch {
	case len(stmts) == 1 && plain && isItem(whole.Value):
		passed()
	case len(stmts) == 1 && onlyFilters(stmts[0], isItem) && !fails:
		x := stmts[0].(*ir.If)
		restore := b.restore()
		pattern := bind(true)
		bound := b.vars[item]
		restore()
		if !tested(x)[item] {
			pattern = "_"
		}
		adapters = append(adapters, b.closure(".filter("+captured.move()+"|"+pattern+"| ", captured, func() {
			b.vars[item] = bound
			cond, _ := b.conjunction(x)
			b.statement("", cond, "")
		}))
		passed()
	default:
		restore := b.restore()
		b.names.Push()
		pattern := bind(false)
		bound := b.vars[item]
		b.names.Pop()
		restore()
		filtering := !plain || slices.ContainsFunc(stmts[:len(stmts)-1], yields)
		name, result := "map", ""
		switch {
		case fails && filtering:
			result = "-> Result<Option<" + b.typeName(*b.fn.Result.Elem) + ">, Error> "
		case fails:
			result = "-> " + b.item() + " "
		case filtering:
			name = "filter_map"
		}
		adapters = append(adapters, b.closure("."+name+"("+captured.move()+"|"+pattern+"| "+result, captured, func() {
			if bound != nil {
				b.vars[item] = bound
				b.names.Unique(bound.name)
			}
			if !filtering {
				b.ending(stmts[:len(stmts)-1], whole.Value, fails, func(value ir.Expr) {
					b.statement("", b.given(value, fails, ""), "")
				})
				return
			}
			b.some = "Some"
			b.fallible = fails
			b.stmts(stmts, false)
			b.some = ""
			if fails {
				b.line("Ok(None)")
			} else {
				b.line("None")
			}
		}))
		if fails && filtering {
			adapters = append(adapters, ".filter_map(Result::transpose)")
		}
	}
	if b.fn.ItemsFail && !fails {
		adapters = append(adapters, ".map(Ok)")
	}
	b.chain(source, adapters)
}

// onlyFilters reports a condition that keeps or drops the item itself.
func onlyFilters(s ir.Stmt, isItem func(ir.Expr) bool) bool {
	x, ok := s.(*ir.If)
	if !ok || len(x.Else) != 0 || len(x.Then) != 1 || ir.CanFail([]ir.Stmt{&ir.Return{Value: x.Cond}}) {
		return false
	}
	if y, ok := x.Then[0].(*ir.Yield); ok {
		return isItem(y.Value)
	}
	return onlyFilters(x.Then[0], isItem)
}

func (b *body) chain(source *node, adapters []string) {
	b.line("%s", source.flat()+strings.Join(adapters, ""))
}

// inlined drops a local that only names the item given next.
func inlined(stmts []ir.Stmt) []ir.Stmt {
	out := slices.Clone(stmts)
	for i, s := range out {
		if x, ok := s.(*ir.If); ok {
			out[i] = &ir.If{Cond: x.Cond, Then: inlined(x.Then), Else: inlined(x.Else)}
		}
	}
	n := len(out)
	if n < 2 {
		return out
	}
	let, ok := out[n-2].(*ir.Let)
	y, yield := out[n-1].(*ir.Yield)
	if !ok || !yield || let.Value == nil {
		return out
	}
	value := y.Value
	if c, ok := value.(*ir.Clone); ok {
		value = c.X
	}
	if r, ok := value.(*ir.Ref); !ok || r.Var != let.Var {
		return out
	}
	return append(out[:n-2], &ir.Yield{Value: let.Value})
}

// tested returns the variables that the conditions of filters read.
func tested(x *ir.If) map[*ir.Var]bool {
	var conds []ir.Stmt
	ir.Walk([]ir.Stmt{x}, func(s ir.Stmt) {
		if x, ok := s.(*ir.If); ok {
			conds = append(conds, &ir.Return{Value: x.Cond})
		}
	}, func(ir.Expr) {})
	return emit.Reads(conds)
}
