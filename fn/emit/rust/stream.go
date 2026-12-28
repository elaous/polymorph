package rust

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

// yields reports whether s gives items.
func yields(s ir.Stmt) bool {
	found := false
	ir.Walk([]ir.Stmt{s}, func(x ir.Stmt) {
		switch x.(type) {
		case *ir.Yield, *ir.YieldAll:
			found = true
		}
	}, func(ir.Expr) {})
	return found
}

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
	expression, annotation := b.sequence(b.fn.Items, nil)
	ind := pad(b.indent * tab)
	if b.fn.ItemsFail {
		b.helpers["until_error"] = true
	}
	switch {
	case !b.fn.Fails && !b.fn.ItemsFail && annotation == "":
		b.out.WriteString(ind + expression + "\n")
	case annotation == "" && !strings.Contains(expression, "\n") && len(expression) < 40:
		if b.fn.ItemsFail {
			expression = "until_error(" + expression + ")"
		}
		b.wrap(expression)
	default:
		name := expression
		if !plainName(expression) {
			name = b.names.Unique("items")
			b.out.WriteString(ind + "let " + name + annotation + " = " + expression + ";\n")
		}
		if b.fn.ItemsFail {
			name = "until_error(" + name + ")"
		}
		b.wrap(name)
	}
}

func plainName(s string) bool {
	return s != "" && !strings.ContainsAny(s, "(.: \n{")
}

// wrap returns an expression that needs no local.
func (b *body) wrap(x string) {
	if b.fn.Fails {
		x = "Ok(" + x + ")"
	}
	b.line("%s", x)
}

// render returns what write prints, without its first indent.
func (b *body) render(write func()) string {
	outer := b.out
	b.out = strings.Builder{}
	write()
	text := strings.TrimSuffix(b.out.String(), "\n")
	b.out = outer
	return strings.TrimPrefix(text, pad(b.indent*tab))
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
	return out
}

// sequence writes what the parts need first and returns their iterator.
func (b *body) sequence(stmts []ir.Stmt, later captures) (string, string) {
	all := parts(stmts)
	switch len(all) {
	case 0:
		return "std::iter::empty()", ""
	case 1:
		return b.part(all[0], later)
	}
	names := make([]string, len(all))
	for i, part := range all {
		rest := later
		for _, next := range all[i+1:] {
			rest = append(rest, b.capture(next)...)
		}
		restore := b.restore()
		b.keep(part, rest)
		expression, annotation := b.part(part, rest)
		restore()
		names[i] = b.names.Unique("part")
		b.out.WriteString(pad(b.indent*tab) + "let " + names[i] + annotation + " = " + expression + ";\n")
	}
	links := make([]adapter, len(names)-1)
	for i, name := range names[1:] {
		links[i] = adapter{plain: "chain(" + name + ")"}
	}
	return b.render(func() { b.chain(names[0], links) }), ""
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
func (b *body) part(stmts []ir.Stmt, later captures) (string, string) {
	last := stmts[len(stmts)-1]
	setup := stmts[:len(stmts)-1]
	switch x := last.(type) {
	case *ir.Yield:
		return b.render(func() { b.elements(stmts) }), ""
	case *ir.YieldAll:
		return b.called(stmts, x.Value), ""
	case *ir.If:
		if !ir.CanFail(setup) && !ir.CanFail([]ir.Stmt{&ir.Return{Value: x.Cond}}) {
			b.stmts(setup, false)
			return b.choice(x, later)
		}
	default:
		if !ir.CanFail(setup) {
			b.stmts(setup, false)
			return b.render(func() { b.walk(last) }), ""
		}
	}
	// A failure before the first item arrives as that item.
	b.helpers["started"] = true
	captured := b.capture(stmts)
	return b.render(func() {
		defer b.restore()()
		b.line("started(%s|| -> Result<_, Error> {", captured.move())
		b.open()
		b.rebind(captured)
		b.stmts(setup, false)
		var expression, annotation string
		if x, ok := last.(*ir.If); ok {
			expression, annotation = b.choice(x, later)
		} else {
			expression = b.render(func() { b.walk(last) })
		}
		switch {
		case plainName(expression), annotation == "" && !strings.Contains(expression, "\n") && len("Ok()"+expression) <= chainWidth:
			b.line("Ok(%s)", expression)
		default:
			name := b.names.Unique("items")
			b.out.WriteString(pad(b.indent*tab) + "let " + name + annotation + " = " + expression + ";\n")
			b.line("Ok(%s)", name)
		}
		b.close()
		b.line("})")
	}), ""
}

// called gives the items of another stream, run where it is reached.
func (b *body) called(stmts []ir.Stmt, call *ir.FuncCall) string {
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
		return b.render(func() { b.statement("", x, "") })
	}
	b.helpers["started"] = true
	captured := b.capture(stmts)
	return b.render(func() {
		b.closure("started("+captured.move()+"|| -> Result<_, Error> ", ")", captured, func() {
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
	})
}

func fallible(e ir.Expr) bool { return ir.CanFail([]ir.Stmt{&ir.Return{Value: e}}) }

// choice chooses between two iterators, which need one boxed type.
func (b *body) choice(x *ir.If, later captures) (string, string) {
	kind := "Box<dyn Iterator<Item = " + b.item() + ">"
	if l, _ := b.lifetime(); l != "" {
		kind += " + " + l
	}
	b.hoist(x.Cond)
	cond := b.value(x.Cond)
	arm := func(stmts []ir.Stmt) {
		defer b.restore()()
		b.open()
		expression, annotation := b.sequence(stmts, later)
		switch {
		case annotation != "":
			b.out.WriteString(pad(b.indent*tab) + expression + "\n")
		case !strings.Contains(expression, "\n") && len(expression) < 40:
			b.line("Box::new(%s)", expression)
		default:
			name := b.names.Unique("items")
			b.out.WriteString(pad(b.indent*tab) + "let " + name + " = " + expression + ";\n")
			b.line("Box::new(%s)", name)
		}
		b.close()
	}
	return b.render(func() {
		b.header("if ", cond)
		arm(x.Then)
		b.line("} else {")
		arm(x.Else)
		b.line("}")
	}), ": " + kind + ">"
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
		b.line("let %s = &%s;", old.name, old.name)
		f := refOwned
		if v.Type.Kind == ir.Record {
			f = ref
		}
		b.vars[v] = &binding{name: old.name, form: f}
	}
}

// restore undoes rebind once the closure is written.
func (b *body) restore() func() {
	saved := map[*ir.Var]*binding{}
	for v, x := range b.vars {
		saved[v] = x
	}
	return func() { b.vars = saved }
}

// closure writes a closure that ends with what body prints.
func (b *body) closure(open, end string, captured captures, body func()) {
	defer b.restore()()
	outer := b.out
	b.out = strings.Builder{}
	b.open()
	b.rebind(captured)
	body()
	b.close()
	text := b.out.String()
	b.out = outer
	// rustfmt drops the braces around a lone expression.
	if expression, ok := alone(text, (b.indent+1)*tab); ok {
		bare := open
		if i := strings.Index(open, "-> "); i >= 0 && !strings.Contains(expression, "?") {
			bare = open[:i]
		}
		if bare != open && strings.HasPrefix(expression, "Ok(match ") {
			b.line("%s{", bare)
			b.out.WriteString(text)
			b.line("}%s", end)
			return
		}
		first, _, several := strings.Cut(expression, "\n")
		last := expression[strings.LastIndex(expression, "\n")+1:]
		if !strings.Contains(bare, "->") &&
			b.indent*tab+width(bare+first) <= maxWidth && (several || b.indent*tab+width(bare+last+end) <= maxWidth) {
			b.line("%s%s%s", bare, expression, end)
			return
		}
	}
	b.line("%s{", open)
	b.out.WriteString(text)
	b.line("}%s", end)
}

// alone returns a block that is one expression, moved out of its braces.
func alone(text string, ind int) (string, bool) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	first := strings.TrimPrefix(lines[0], pad(ind))
	if first == "" || strings.HasPrefix(first, "let ") || strings.HasPrefix(first, "if ") || strings.HasPrefix(first, "return") {
		return "", false
	}
	out := []string{first}
	for i, line := range lines[1:] {
		rest := strings.TrimPrefix(line, pad(ind))
		closing := i == len(lines)-2
		// A broken method chain keeps its braces.
		if rest == "" || strings.HasPrefix(rest, pad(tab)+".") || !strings.HasPrefix(rest, " ") && !(closing && strings.ContainsRune("})]", rune(rest[0]))) {
			return "", false
		}
		out = append(out, strings.TrimPrefix(line, pad(tab)))
	}
	joined := strings.Join(out, "\n")
	return joined, !strings.HasSuffix(joined, ";")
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
		b.stmts(part[:len(part)-1], false)
		b.statement("", b.given(part[len(part)-1].(*ir.Yield).Value, fails, ""), "")
	}
	if len(parts) == 1 {
		b.closure("std::iter::once_with("+captured.move()+"|| "+result, ")", captured, func() {
			segment(parts[0], b.fn.ItemsFail)
		})
		return
	}
	index := b.names.Unique("index")
	open := fmt.Sprintf("(0..%d).map(%s|%s| %s", len(parts), captured.move(), index, result)
	arms := func() {
		b.open()
		for i, part := range parts {
			label := strconv.Itoa(i)
			if i == len(parts)-1 {
				label = "_"
			}
			b.arm(label, func() {
				b.stmts(part[:len(part)-1], false)
				value := part[len(part)-1].(*ir.Yield).Value
				b.hoist(value)
				b.statement("", b.result(value), "")
			})
		}
		b.close()
	}
	b.closure(open, ")", captured, func() {
		head := "match " + index + " {"
		if b.fn.ItemsFail {
			head = "Ok(" + head
		}
		b.line("%s", head)
		arms()
		if b.fn.ItemsFail {
			b.line("})")
		} else {
			b.line("}")
		}
	})
}

func (b *body) arm(label string, body func()) {
	defer b.restore()()
	outer := b.out
	b.out = strings.Builder{}
	b.open()
	body()
	b.close()
	text := b.out.String()
	b.out = outer
	line := strings.TrimSpace(text)
	if !strings.Contains(line, "\n") && !strings.HasSuffix(line, ";") && b.indent*tab+width(label+" => "+line+",") <= maxWidth {
		b.line("%s => %s,", label, line)
		return
	}
	b.line("%s => {", label)
	b.out.WriteString(text)
	b.line("}")
}

type adapter struct {
	// plain is a link without a closure.
	plain string
	open  string
	body  func()
	// captured are read by the closure.
	captured captures
}

// walk writes the loop of a stream as adapters over its source.
func (b *body) walk(s ir.Stmt) {
	var source string
	var adapters []adapter
	var stmts []ir.Stmt
	var bind func(filtering bool) string
	var item *ir.Var
	owned := false
	switch s := s.(type) {
	case *ir.ForRange:
		b.hoist(s.Count)
		count := b.value(s.Count)
		source = fmt.Sprintf("(%d..%s)", s.Start, atLeast(count, precAdd).flat())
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
		b.hoist(s.List)
		x, f := b.natural(s.List)
		if l, ok := s.List.(*ir.ListValue); ok && b.temps[s.List] == nil {
			x, f = &node{shape: array, text: "[", prec: precAtom, kids: b.items(l)}, temp
		}
		_, local := s.List.(*ir.Ref)
		// A field of a borrowed record is only walked.
		stmts, item, owned = inlined(s.Body), s.Item, f == temp || f == place && local
		source = receiver(x).flat()
		// A field of a local would be borrowed for as long as the items.
		if v := root(s.List); v != nil && !local && b.temps[s.List] == nil && b.vars[v].form == place {
			source, owned = source+".clone()", true
			// rustfmt breaks the fields as links of the chain.
			path := strings.Split(source, ".")
			source = path[0]
			for _, link := range path[1:] {
				adapters = append(adapters, adapter{plain: link})
			}
		}
		// The closure may read what the loop walks.
		if r, ok := s.List.(*ir.Ref); ok && owned && f == place && slices.Contains(b.capture(s.Body), r.Var) {
			source += ".clone()"
		}
		if owned {
			adapters = append(adapters, adapter{plain: "into_iter()"})
		} else {
			adapters = append(adapters, adapter{plain: "iter()"})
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
				adapters = append(adapters, adapter{plain: "copied()"})
			} else {
				adapters = append(adapters, adapter{plain: "cloned()"})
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
		adapters = append(adapters, adapter{
			open: "filter(" + captured.move() + "|" + pattern + "| ", captured: captured,
			body: func() {
				b.vars[item] = bound
				b.statement("", b.value(x.Cond), "")
			},
		})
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
		adapters = append(adapters, adapter{
			open: name + "(" + captured.move() + "|" + pattern + "| " + result, captured: captured,
			body: func() {
				if bound != nil {
					b.vars[item] = bound
				}
				if !filtering {
					b.stmts(stmts[:len(stmts)-1], false)
					b.statement("", b.given(whole.Value, fails, ""), "")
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
			},
		})
		if fails && filtering {
			adapters = append(adapters, adapter{plain: "filter_map(Result::transpose)"})
		}
	}
	if b.fn.ItemsFail && !fails {
		adapters = append(adapters, adapter{plain: "map(Ok)"})
	}
	b.chain(source, adapters)
}

// onlyFilters reports a condition that keeps or drops the item itself.
func onlyFilters(s ir.Stmt, isItem func(ir.Expr) bool) bool {
	x, ok := s.(*ir.If)
	if !ok || len(x.Else) != 0 || len(x.Then) != 1 || ir.CanFail([]ir.Stmt{&ir.Return{Value: x.Cond}}) {
		return false
	}
	y, ok := x.Then[0].(*ir.Yield)
	return ok && isItem(y.Value)
}

// chain lays the adapters out as rustfmt does.
func (b *body) chain(source string, adapters []adapter) {
	render := func(a adapter) string {
		if a.plain != "" {
			return "." + a.plain
		}
		outer := b.out
		b.out = strings.Builder{}
		b.closure("."+a.open, ")", a.captured, a.body)
		text := strings.TrimSpace(b.out.String())
		b.out = outer
		return text
	}
	b.open()
	links := make([]string, len(adapters))
	for i, a := range adapters {
		links[i] = render(a)
	}
	b.close()
	line := source + strings.Join(links, "")
	if !strings.Contains(line, "\n") && len(line) <= chainWidth {
		b.line("%s", line)
		return
	}
	b.chainLines(source, links, "")
}

func (b *body) chainLines(head string, links []string, end string) {
	// A closure that ends a short chain hangs from its first line.
	first, rest, _ := strings.Cut(strings.Join(links, ""), "\n")
	last := links[len(links)-1]
	if !strings.Contains(strings.Join(links[:len(links)-1], ""), "\n") && strings.Contains(last, "\n") &&
		width(strings.TrimLeft(head, " ")+first)-width(head[:strings.Index(head, "=")+1])-1 <= chainWidth {
		b.out.WriteString(pad(b.indent*tab) + head + first)
		lines := strings.Split(rest, "\n")
		for _, line := range lines {
			b.out.WriteString("\n" + strings.TrimPrefix(line, pad(tab)))
		}
		b.out.WriteString(end + "\n")
		return
	}
	inner := pad((b.indent + 1) * tab)
	b.out.WriteString(pad(b.indent*tab) + head)
	for _, l := range links {
		b.out.WriteString("\n" + inner + l)
	}
	b.out.WriteString(end + "\n")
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
