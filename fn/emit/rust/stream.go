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
		_, ok := x.(*ir.Yield)
		found = found || ok
	}, func(ir.Expr) {})
	return found
}

// lifetime is the one that the items of a stream borrow for.
func lifetime(f *ir.Function) (string, bool) {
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
	if l, _ := lifetime(b.fn); l != "" {
		out += " + " + l
	}
	return out
}

// items writes the iterator that ends the function.
func (b *body) streamItems() {
	stmts := b.fn.Items
	if stmts == nil {
		return
	}
	if len(stmts) == 0 {
		b.wrap("std::iter::empty()")
		return
	}
	last := stmts[len(stmts)-1]
	if _, ok := last.(*ir.Yield); ok {
		b.iterator(func() { b.elements(stmts) })
		return
	}
	setup := stmts[:len(stmts)-1]
	if !ir.CanFail(setup) {
		b.stmts(setup, false)
		b.iterator(func() { b.walk(last, false) })
		return
	}
	// A failure before the loop is the first item.
	b.helpers["started"] = true
	b.iterator(func() {
		captured := b.capture(stmts)
		b.line("started(%s|| -> Result<_, Error> {", captured.move())
		b.open()
		b.rebind(captured)
		b.stmts(setup, false)
		b.walk(last, true)
		b.close()
		b.line("})")
	})
}

// wrap returns an expression that needs no local.
func (b *body) wrap(x string) {
	if b.fn.Fails {
		x = "Ok(" + x + ")"
	}
	b.line("%s", x)
}

// iterator writes what write prints as the value of the function.
func (b *body) iterator(write func()) {
	outer := b.out
	b.out = strings.Builder{}
	write()
	text := strings.TrimSuffix(b.out.String(), "\n")
	b.out = outer
	ind := pad(b.indent * tab)
	text = strings.TrimPrefix(text, ind)
	if b.fn.ItemsFail {
		b.helpers["until_error"] = true
	}
	switch {
	case !b.fn.Fails && !b.fn.ItemsFail:
		b.out.WriteString(ind + text + "\n")
	case !strings.Contains(text, "\n") && len(text) < 40:
		if b.fn.ItemsFail {
			text = "until_error(" + text + ")"
		}
		b.wrap(text)
	default:
		name := b.names.Unique("items")
		b.out.WriteString(ind + "let " + name + " = " + text + ";\n")
		if b.fn.ItemsFail {
			name = "until_error(" + name + ")"
		}
		b.wrap(name)
	}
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
func (b *body) walk(s ir.Stmt, wrapped bool) {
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
	b.chain(source, adapters, wrapped)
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
func (b *body) chain(source string, adapters []adapter, wrapped bool) {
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
	if wrapped {
		line = "Ok(" + line + ")"
	}
	if !strings.Contains(line, "\n") && len(line) <= chainWidth {
		b.line("%s", line)
		return
	}
	if wrapped {
		name := b.names.Unique("items")
		b.chainLines("let "+name+" = "+source, links, ";")
		b.line("Ok(%s)", name)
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
