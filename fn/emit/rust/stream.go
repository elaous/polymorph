package rust

import (
	"fmt"
	"maps"
	"regexp"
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
		write(slot{})
		return
	}
	expression := b.try(b.indent, write, slot{})
	switch {
	case annotation == "" && !strings.Contains(expression, "\n") && len(expression) < 40:
		expression = b.final(b.indent, write, slot{})
		if b.fn.ItemsFail {
			expression = "until_error(" + expression + ")"
		}
		b.wrap(expression)
	default:
		name := expression
		if !plainName(expression) {
			name = b.bind("items", annotation, write)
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

// slot is the space taken beside an expression.
type slot struct {
	lead, trail int
	// apart puts a closure below its call.
	apart bool
}

// writer prints an expression at the current indent.
type writer func(slot)

// final returns what write prints, without its first indent.
func (b *body) final(indent int, write writer, s slot) string {
	outer, at := b.out, b.indent
	b.out, b.indent = strings.Builder{}, indent
	write(s)
	text := strings.TrimSuffix(b.out.String(), "\n")
	b.out, b.indent = outer, at
	return strings.TrimPrefix(text, pad(indent*tab))
}

// try is final without taking any names.
func (b *body) try(indent int, write writer, s slot) string {
	temps := maps.Clone(b.temps)
	defer b.restore()()
	defer func() { b.temps = temps }()
	b.names.Push()
	defer b.names.Pop()
	return b.final(indent, write, s)
}

// bind declares a local, breaking after = as rustfmt does.
func (b *body) bind(hint, annotation string, write writer) string {
	b.names.Push()
	name := b.names.Unique(hint)
	b.names.Pop()
	lhs := "let " + name + annotation + " ="
	indent, s := b.indent, slot{lead: width(lhs) + 1, trail: 1}
	same := b.try(indent, write, s)
	first, rest, several := strings.Cut(same, "\n")
	// A brace moved down lets the header fill the line.
	braced := strings.HasPrefix(strings.TrimSpace(rest), "{\n")
	over := indent*tab+s.lead+width(first) > maxWidth ||
		indent*tab+s.lead+width(first) == maxWidth && !braced && !(several && strings.ContainsAny(first[len(first)-1:], "([{"))
	moved := false
	if over || several {
		moved = over || preferNext(same, b.try(indent+1, write, slot{trail: 1}))
	}
	if moved {
		expression := b.final(indent+1, write, slot{trail: 1})
		b.line("%s\n%s%s;", lhs, pad((indent+1)*tab), expression)
	} else {
		b.line("%s %s;", lhs, b.final(indent, write, s))
	}
	return b.names.Unique(hint)
}

// preferNext is rustfmt's prefer_next_line.
func preferNext(same, next string) bool {
	if !strings.Contains(next, "\n") || strings.Count(same, "\n") > strings.Count(next, "\n")+1 {
		return true
	}
	a, _, _ := strings.Cut(same, "\n")
	b, _, _ := strings.Cut(next, "\n")
	return slices.ContainsFunc([]string{"(", "{", "["}, func(end string) bool {
		return strings.HasSuffix(a, end) && !strings.HasSuffix(b, end)
	})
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
		return func(slot) { b.line("std::iter::empty()") }, ""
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
	links := make([]adapter, len(names)-1)
	for i, name := range names[1:] {
		links[i] = adapter{plain: "chain(" + name + ")"}
	}
	return func(s slot) { b.chain(leaf(names[0]), links, s) }, ""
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
		return func(s slot) { b.elements(stmts, s) }, ""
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
			return func(s slot) { b.walk(last, s) }, ""
		}
	}
	// A failure before the first item arrives as that item.
	b.helpers["started"] = true
	captured := b.capture(stmts)
	return func(s slot) {
		b.closure("started("+captured.move()+"|| -> Result<_, Error> ", ")", captured, s, func() {
			b.stmts(setup, false)
			var write writer
			var annotation string
			if x, ok := last.(*ir.If); ok {
				write, annotation = b.choice(x, later, "items")
			} else {
				b.source(last)
				write = func(s slot) { b.walk(last, s) }
			}
			expression := b.try(b.indent, write, slot{})
			switch {
			case plainName(expression), annotation == "" && !strings.Contains(expression, "\n") && len("Ok()"+expression) <= chainWidth:
				b.line("Ok(%s)", b.final(b.indent, write, slot{}))
			default:
				b.line("Ok(%s)", b.bind("items", annotation, write))
			}
		})
	}, ""
}

// failing gives no item, only the failure of the statements.
func (b *body) failing(stmts []ir.Stmt) writer {
	b.helpers["started"] = true
	captured := b.capture(stmts)
	return func(s slot) {
		b.closure("started("+captured.move()+"|| -> Result<_, Error> ", ")", captured, s, func() {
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
		return func(s slot) { b.expression(x, s) }
	}
	b.helpers["started"] = true
	captured := b.capture(stmts)
	return func(s slot) {
		b.closure("started("+captured.move()+"|| -> Result<_, Error> ", ")", captured, s, func() {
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

func (b *body) expression(x *node, s slot) {
	ind := b.indent * tab
	b.line("%s", x.render(ind, ind+s.lead, s.trail))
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
			write(slot{})
		} else if expression := b.try(b.indent, write, slot{}); !strings.Contains(expression, "\n") && len(expression) < 40 {
			b.line("Box::new(%s)", b.final(b.indent, write, slot{}))
		} else {
			b.line("Box::new(%s)", b.bind("items", "", write))
		}
		b.close()
	}
	at := b.indent
	then := b.printed(func() { arm(x.Then) })
	other := b.printed(func() { arm(x.Else) })
	if then == other {
		b.discard(cond)
		return b.sequence(x.Then, later, hint)
	}
	// Reprinting nested choices would take exponential time.
	reuse := func(text string, stmts []ir.Stmt) {
		if b.indent == at {
			b.out.WriteString(text)
			return
		}
		arm(stmts)
	}
	return func(s slot) {
		b.condition(cond, s)
		reuse(then, x.Then)
		b.line("} else {")
		reuse(other, x.Else)
		b.line("}")
	}, ": " + kind + ">"
}

// condition opens an if, moving the brace down when needed.
func (b *body) condition(cond *node, s slot) {
	ind := b.indent * tab
	col := ind + s.lead + len("if ")
	switch {
	case cond.fits(col, len(" {")):
		b.line("if %s {", cond.flat())
	case cond.fits(col, 0):
		b.line("if %s\n%s{", cond.flat(), pad(ind))
	default:
		b.line("%s", cond.header("if ", ind, ind+s.lead))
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
		b.statement("let "+old.name+" =", borrow(leaf(old.name)), ";")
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
func (b *body) closure(open, end string, captured captures, s slot, body func()) {
	if call := strings.Index(open, "("); strings.HasPrefix(open, ".") && (s.apart || width(b.headerOf(open, body)[call+1:]+"{") > argsWidth) {
		b.apart(open, end, captured, body)
		return
	}
	defer b.restore()()
	outer := b.out
	b.out = strings.Builder{}
	b.open()
	// A returned iterator cannot borrow what FnOnce owns.
	if !strings.HasPrefix(open, "started(") {
		b.rebind(captured)
	}
	// Temporaries must be declared again if body reruns.
	temps := maps.Clone(b.temps)
	body()
	b.close()
	text := b.out.String()
	b.out = outer
	// rustfmt drops the braces around a lone expression.
	expression, ok := alone(text, (b.indent+1)*tab, false)
	if ok && strings.HasPrefix(expression, "match ") && !strings.Contains(open, "-> ") {
		// Arms are laid out one level out.
		b.temps = temps
		expression = b.unbraced(captured, body)
	}
	typed := strings.Contains(open, "-> ") && strings.HasPrefix(expression, "Ok(match ")
	call := strings.Index(open, "(")
	if first, _, _ := strings.Cut(expression, "\n"); ok && structHead.MatchString(expression) && strings.HasPrefix(open, ".") && width(open[call+1:]+first) > argsWidth {
		b.apart(open, end, captured, body)
		return
	}
	if ok && (!strings.Contains(expression, "\n") || blockLike(expression) || typed) {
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
		if typed := open + "{ " + expression + " }"; strings.Contains(bare, "->") && !several &&
			b.indent*tab+s.lead+width(typed+end)+s.trail <= maxWidth {
			b.line("%s%s", typed, end)
			return
		}
		last := expression[strings.LastIndex(expression, "\n")+1:]
		if !strings.Contains(bare, "->") &&
			b.indent*tab+s.lead+width(bare+first) <= maxWidth && (several || b.indent*tab+s.lead+width(bare+last+end)+s.trail <= maxWidth) {
			b.line("%s%s%s", bare, expression, end)
			return
		}
	}
	b.line("%s{", open)
	b.out.WriteString(text)
	b.line("}%s", end)
}

var structHead = regexp.MustCompile(`^[A-Z]\w* \{\n`)

// Other expressions need braces once they span lines.
func blockLike(x string) bool {
	x = strings.TrimLeft(x, "&!*-")
	return strings.HasPrefix(x, "match ") || structHead.MatchString(x)
}

// unbraced prints a closure body without its braces.
func (b *body) unbraced(captured captures, body func()) string {
	defer b.restore()()
	outer := b.out
	b.out = strings.Builder{}
	b.names.Push()
	b.rebind(captured)
	body()
	b.names.Pop()
	text := b.out.String()
	b.out = outer
	return strings.TrimSuffix(strings.TrimPrefix(text, pad(b.indent*tab)), "\n")
}

// apart writes the closure below its call.
func (b *body) apart(open, end string, captured captures, body func()) {
	call := strings.Index(open, "(")
	b.line("%s", open[:call+1])
	b.indent++
	b.closure(open[call+1:], ",", captured, slot{trail: 1}, body)
	b.indent--
	b.line("%s", end)
}

// headerOf is open without the return type a lone expression drops.
func (b *body) headerOf(open string, body func()) string {
	i := strings.Index(open, "-> ")
	if i < 0 {
		return open
	}
	text := b.try(b.indent+1, func(slot) { body() }, slot{})
	if expression, ok := alone(pad((b.indent+1)*tab)+text+"\n", (b.indent+1)*tab, false); ok && !strings.ContainsAny(expression, "?\n") &&
		(b.indent+1)*tab+width(open[strings.Index(open, "(")+1:i]+expression+",") <= maxWidth {
		return open[:i]
	}
	return open
}

// alone returns a block that is one expression, moved out of its braces.
func alone(text string, ind int, arm bool) (string, bool) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	first := strings.TrimPrefix(lines[0], pad(ind))
	if first == "" || strings.HasPrefix(first, "let ") || strings.HasPrefix(first, "if ") && len(lines) > 1 || strings.HasPrefix(first, "return") {
		return "", false
	}
	out := []string{first}
	// Links inside the braces of a match are its own.
	block := arm || strings.HasSuffix(first, "{")
	for i, line := range lines[1:] {
		rest := strings.TrimPrefix(line, pad(ind))
		closing := i == len(lines)-2 || i+2 < len(lines) && strings.HasPrefix(lines[i+2], pad(ind)+".")
		// A broken method chain keeps its braces.
		// A chain on a bracketed root closes at its indent.
		after := i > 0 && strings.HasPrefix(rest, ".")
		operator := strings.HasPrefix(rest, pad(tab)+"&& ") || strings.HasPrefix(rest, pad(tab)+"|| ")
		if rest == "" || !strings.HasSuffix(first, "{") && operator || !block && strings.HasPrefix(rest, pad(tab)+".") || !after && !strings.HasPrefix(rest, " ") && !(closing && strings.ContainsRune("})]", rune(rest[0]))) {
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
func (b *body) elements(stmts []ir.Stmt, s slot) {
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
			b.tail(b.given(value, fails, ""))
		})
	}
	if len(parts) == 1 {
		b.closure("std::iter::once_with("+captured.move()+"|| "+result, ")", captured, s, func() {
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
				value := part[len(part)-1].(*ir.Yield).Value
				b.ending(part[:len(part)-1], value, b.fn.ItemsFail, func(value ir.Expr) {
					b.hoist(value)
					x := b.result(value)
					// An if in an arm never stays one line.
					if x.shape == choice {
						ind := b.indent * tab
						b.line("%s", x.renderChoice(ind, ind))
						return
					}
					b.tail(x)
				})
			})
		}
		b.close()
	}
	b.closure(open, ")", captured, s, func() {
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
	print := func(indent int) string {
		outer, at := b.out, b.indent
		b.out, b.indent = strings.Builder{}, indent
		b.names.Push()
		body()
		b.names.Pop()
		text := b.out.String()
		b.out, b.indent = outer, at
		return text
	}
	braced := print(b.indent + 1)
	// A lone expression sits at the arm's own indent.
	if !strings.Contains(braced, ";\n") {
		x := strings.TrimSuffix(strings.TrimPrefix(print(b.indent), pad(b.indent*tab)), "\n")
		first, _, several := strings.Cut(x, "\n")
		trail := 1
		if several {
			trail = 0
		}
		better := several && strings.Count(braced, "\n") == 1
		if !better && !(several && strings.HasPrefix(x, "if ")) && b.indent*tab+width(label+" => "+first)+trail <= maxWidth {
			b.line("%s => %s,", label, x)
			return
		}
	}
	b.line("%s => {", label)
	b.out.WriteString(braced)
	b.line("}")
}

// tail ends a block, where only a sole if stays one line.
func (b *body) tail(x *node) {
	if x.shape == choice && b.out.Len() > 0 {
		ind := b.indent * tab
		b.line("%s", x.renderChoice(ind, ind))
		return
	}
	b.statement("", x, "")
}

// oneLine reports a link that fits where a broken chain puts it.
func (b *body) oneLine(trail int, link func() string) bool {
	b.indent++
	defer func() { b.indent-- }()
	text := link()
	return !strings.Contains(text, "\n") && b.indent*tab+width(text)+trail <= maxWidth
}

type adapter struct {
	// plain is a link without a closure.
	plain string
	open  string
	body  func()
	// captured are read by the closure.
	captured captures
}

// heading is the first line a closure has below the chain.
func (b *body) heading(a adapter, render func(adapter, slot) string) string {
	b.indent++
	below, _, _ := strings.Cut(render(a, slot{}), "\n")
	b.indent--
	if strings.Contains(below, "-> ") {
		return "." + a.open + "{"
	}
	return "." + b.headerOf(a.open, a.body) + "{"
}

// walk writes the loop of a stream as adapters over its source.
func (b *body) walk(s ir.Stmt, space slot) {
	var source *node
	var adapters []adapter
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
		if !tested(x)[item] {
			pattern = "_"
		}
		adapters = append(adapters, adapter{
			open: "filter(" + captured.move() + "|" + pattern + "| ", captured: captured,
			body: func() {
				b.vars[item] = bound
				cond, _ := b.conjunction(x)
				b.statement("", cond, "")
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
					b.ending(stmts[:len(stmts)-1], whole.Value, fails, func(value ir.Expr) {
						b.tail(b.given(value, fails, ""))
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
			},
		})
		if fails && filtering {
			adapters = append(adapters, adapter{plain: "filter_map(Result::transpose)"})
		}
	}
	if b.fn.ItemsFail && !fails {
		adapters = append(adapters, adapter{plain: "map(Ok)"})
	}
	b.chain(source, adapters, space)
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

// chain lays the adapters out as rustfmt does.
func (b *body) chain(source *node, adapters []adapter, s slot) {
	ind := b.indent * tab
	root, links := source, []link(nil)
	if source.shape == chain {
		root, links = source.kids[0], source.links
	}
	render := func(a adapter, s slot) string {
		if a.plain != "" {
			return "." + a.plain
		}
		return b.try(b.indent, func(s slot) {
			b.closure("."+a.open, ")", a.captured, s, a.body)
		}, s)
	}
	head := root.flat()
	for _, l := range links {
		head += l.flat()
	}
	short := func(line string) bool {
		return len(links)+len(adapters) == 1 || width(line) <= chainWidth
	}
	last := len(adapters) - 1
	broken := false
	if last >= 0 {
		for _, a := range adapters[:last] {
			text := render(a, slot{})
			broken = broken || strings.Contains(text, "\n")
			head += text
		}
	}
	// A closure that ends a short chain hangs from its first line.
	if !broken && last >= 0 {
		end := render(adapters[last], slot{lead: s.lead + width(head), trail: s.trail})
		first, _, several := strings.Cut(end, "\n")
		if several && strings.HasSuffix(first, "{") && short(head) && ind+s.lead+width(head+b.heading(adapters[last], render)+")")+s.trail > maxWidth {
			end = render(adapters[last], slot{apart: true})
			first, _, _ = strings.Cut(end, "\n")
		}
		line := head + first
		// rustfmt breaks the chain before adding braces.
		if (strings.HasSuffix(first, "(") || strings.HasSuffix(first, "{") && strings.Count(end, "\n") == 2 && !strings.Contains(end, ";\n")) &&
			b.oneLine(s.trail, func() string { return render(adapters[last], slot{trail: s.trail}) }) {
			first = ""
		}
		// A long closure header drops below its call.
		if first != "" && short(line) && ind+s.lead+width(line) <= maxWidth && (several || ind+s.lead+width(line)+s.trail <= maxWidth) {
			b.line("%s", line+strings.TrimPrefix(end, first))
			return
		}
	} else if !broken && short(head) && ind+s.lead+width(head)+s.trail <= maxWidth {
		b.line("%s", head)
		return
	}
	out := root.render(ind, ind+s.lead, 0)
	b.open()
	at := b.indent * tab
	sep := "\n" + pad(at)
	if strings.Contains(out, "\n") {
		at, sep = ind, "\n"+pad(ind)
	}
	var rest []string
	for _, l := range links {
		rest = append(rest, l.render(at, at, 0))
	}
	for i, a := range adapters {
		trail := slot{}
		if i == last {
			trail.trail = s.trail
		}
		rest = append(rest, render(a, trail))
	}
	b.close()
	// A link on the root's line indents from the statement.
	if s.lead+width(out) <= tab && len(rest) > 0 {
		out, rest = out+rest[0], rest[1:]
	}
	for _, l := range rest {
		out += sep + l
	}
	b.line("%s", out)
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
