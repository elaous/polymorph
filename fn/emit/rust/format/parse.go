package format

import (
	"fmt"
	"slices"
	"strings"
)

type kind int

const (
	literal kind = iota
	path
	prefixed
	binary
	cast
	between
	paren
	tuple
	array
	vector
	repeated
	record
	closure
	block
	branch
	match
	loop
	call
	method
	member
	await
	try
	index
	assign
	leave
	// The rest are parts of types and patterns.
	reference
	slice
	bounds
	binding
	function
	// mutable is a name that any width accepts.
	mutable
	alternatives
)

// node is an expression, a type or a pattern.
type node struct {
	kind kind
	// text is the literal, operator, prefix, name or keyword.
	text     string
	segments []segment
	// x and y are the operands in source order; either may be nil.
	x, y *node
	list []*node
	// types are the arguments of a generic method.
	types []*node
	// pattern is that of a loop or of an if let.
	pattern *node
	// result is the declared type of a closure.
	result *node
	arms   []arm
	// source is the text of a vec or of the body of a closure.
	source string
	stmts  []stmt
	// from, open and to are byte offsets of an if.
	from, open, to int
}

type segment struct {
	name string
	args []*node
}

type arm struct {
	pattern, guard, body *node
}

type stmt struct {
	// name is nil unless the statement is a let.
	name, typed, value *node
	// ended says a semicolon follows.
	ended bool
	// apart says a blank line comes before.
	apart bool
	text  string
}

type parser struct {
	src  string
	toks []token
	at   int
	// tails holds the rewrites of short ifs that end a block.
	tails map[*node]edit
}

type syntaxError struct{ error }

func (p *parser) fail(want string) {
	line := 1 + strings.Count(p.src[:p.peek().from], "\n")
	panic(syntaxError{fmt.Errorf("line %d: want %s, not %q", line, want, p.peek().text)})
}

func (p *parser) peek() token { return p.toks[p.at] }

func (p *parser) ahead(n int) token { return p.toks[min(p.at+n, len(p.toks)-1)] }

func (p *parser) is(text string) bool {
	t := p.peek()
	return t.text == text && (t.class == punctuation || t.class == word)
}

func (p *parser) accept(text string) bool {
	if p.is(text) {
		p.at++
		return true
	}
	return false
}

func (p *parser) expect(text string) {
	if !p.accept(text) {
		p.fail(text)
	}
}

func (p *parser) name() string {
	if p.peek().class != word {
		p.fail("a name")
	}
	p.at++
	return p.toks[p.at-1].text
}

// listed parses items up to the closing token, with commas between them.
func (p *parser) listed(end string, item func() *node) (out []*node, comma bool) {
	for !p.accept(end) {
		out = append(out, item())
		comma = p.accept(",")
		if !comma {
			p.expect(end)
			return out, false
		}
	}
	return out, comma
}

var precedence = map[string]int{
	"||": 1, "&&": 2, "==": 3, "!=": 3, "<": 3, ">": 3, "<=": 3, ">=": 3,
	"|": 4, "^": 5, "&": 6, "<<": 7, ">>": 7, "+": 8, "-": 8, "*": 9, "/": 9, "%": 9,
}

var assignments = []string{"=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^="}

// expr parses an expression; a bare one stops at a brace, as in a condition.
func (p *parser) expr(bare bool) *node {
	switch t := p.peek(); {
	case p.is("return") || p.is("break"):
		p.at++
		n := &node{kind: leave, text: t.text}
		if !p.is(";") && !p.is("}") && !p.is(",") && !p.is(")") {
			n.x = p.expr(bare)
		}
		return n
	case p.is("move") || p.is("|") || p.is("||"):
		return p.closure()
	}
	x := p.ranged(bare)
	if t := p.peek(); t.class == punctuation && slices.Contains(assignments, t.text) {
		p.at++
		return &node{kind: assign, text: t.text, x: x, y: p.expr(bare)}
	}
	return x
}

func (p *parser) ranged(bare bool) *node {
	var x *node
	if !p.is("..") && !p.is("..=") {
		x = p.operation(1, bare)
	}
	if !p.is("..") && !p.is("..=") {
		return x
	}
	n := &node{kind: between, text: p.peek().text, x: x}
	p.at++
	if !p.is(")") && !p.is("]") && !p.is(",") && !p.is(";") && !(bare && p.is("{")) {
		n.y = p.operation(1, bare)
	}
	return n
}

func (p *parser) operation(least int, bare bool) *node {
	x := p.unary(bare)
	for {
		op := p.peek()
		size := 1
		if op.text == ">" && p.ahead(1).text == ">" && p.ahead(1).from == op.to {
			op.text, size = ">>", 2
		}
		level := precedence[op.text]
		if op.class != punctuation || level < least || level == 0 {
			return x
		}
		p.at += size
		x = &node{kind: binary, text: op.text, x: x, y: p.operation(level+1, bare)}
	}
}

func (p *parser) unary(bare bool) *node {
	var x *node
	switch {
	case p.accept("&&"):
		return &node{kind: prefixed, text: "&", x: p.borrowed(bare)}
	case p.accept("&"):
		x = p.borrowed(bare)
	case p.is("-") || p.is("!") || p.is("*"):
		text := p.peek().text
		p.at++
		x = &node{kind: prefixed, text: text, x: p.operand(bare)}
	default:
		x = p.postfix(p.primary(bare))
	}
	for p.accept("as") {
		x = &node{kind: cast, x: x, y: p.typed()}
	}
	return x
}

func (p *parser) borrowed(bare bool) *node {
	text := "&"
	if p.accept("mut") {
		text = "&mut "
	}
	return &node{kind: prefixed, text: text, x: p.operand(bare)}
}

// operand is what a prefix operator applies to; as binds less.
func (p *parser) operand(bare bool) *node {
	switch {
	case p.accept("&"):
		return p.borrowed(bare)
	case p.is("-") || p.is("!") || p.is("*"):
		text := p.peek().text
		p.at++
		return &node{kind: prefixed, text: text, x: p.operand(bare)}
	}
	return p.postfix(p.primary(bare))
}

func (p *parser) postfix(x *node) *node {
	for {
		switch {
		case p.accept("?"):
			x = &node{kind: try, x: x}
		case p.accept("("):
			args, _ := p.listed(")", p.whole)
			x = &node{kind: call, x: x, list: args}
		case p.accept("["):
			x = &node{kind: index, x: x, y: p.expr(false)}
			p.expect("]")
		case p.accept("."):
			x = p.member(x)
		default:
			return x
		}
	}
}

func (p *parser) member(x *node) *node {
	if t := p.peek(); t.class == number {
		p.at++
		for part := range strings.SplitSeq(t.text, ".") {
			x = &node{kind: member, text: part, x: x}
		}
		return x
	}
	name := p.name()
	if name == "await" {
		return &node{kind: await, x: x}
	}
	var types []*node
	if p.accept("::") {
		p.expect("<")
		types, _ = p.listed(">", p.typed)
	}
	if !p.accept("(") {
		return &node{kind: member, text: name, x: x}
	}
	args, _ := p.listed(")", p.whole)
	return &node{kind: method, text: name, x: x, types: types, list: args}
}

func (p *parser) whole() *node { return p.expr(false) }

func (p *parser) primary(bare bool) *node {
	t := p.peek()
	switch {
	case t.class == number || t.class == quoted || p.is("true") || p.is("false"):
		p.at++
		return &node{kind: literal, text: t.text}
	case p.accept("("):
		items, comma := p.listed(")", p.whole)
		if len(items) == 1 && !comma {
			return &node{kind: paren, x: items[0]}
		}
		return &node{kind: tuple, list: items}
	case p.accept("["):
		return p.elements(array)
	case p.is("{"):
		return p.block()
	case p.accept("if"):
		return p.branch()
	case p.accept("match"):
		return p.match()
	case p.accept("for"):
		n := &node{kind: loop, text: "for", pattern: p.pattern()}
		p.expect("in")
		n.x = p.expr(true)
		n.y = p.block()
		return n
	case p.accept("while"):
		return &node{kind: loop, text: "while", x: p.expr(true), y: p.block()}
	case p.accept("loop"):
		return &node{kind: loop, text: "loop", y: p.block()}
	case p.is("move") || p.is("|") || p.is("||"):
		return p.closure()
	case t.class != word:
		p.fail("an expression")
	}
	if p.ahead(1).text == "!" && p.ahead(2).text == "[" && t.text == "vec" {
		p.at += 3
		n := p.elements(vector)
		n.source = p.src[t.from:p.toks[p.at-1].to]
		return n
	}
	if p.ahead(1).text == "!" && p.ahead(2).text == "(" {
		p.fail("no macro but vec")
	}
	n := p.path(true)
	if !bare && p.is("{") && p.fields() {
		p.at++
		n = &node{kind: record, segments: n.segments}
		n.list, _ = p.listed("}", func() *node {
			field := &node{kind: binding, text: p.name()}
			if p.accept(":") {
				field.x = p.expr(false)
			}
			return field
		})
	}
	return n
}

// fields tells a record from the block that follows an expression.
func (p *parser) fields() bool {
	after := p.ahead(2).text
	return p.ahead(1).text == "}" || p.ahead(1).class == word && (after == ":" || after == "," || after == "}")
}

func (p *parser) elements(k kind) *node {
	if p.accept("]") {
		return &node{kind: k}
	}
	first := p.expr(false)
	if k == vector && p.accept(";") {
		n := &node{kind: repeated, text: "vec!", x: first, y: p.expr(false)}
		p.expect("]")
		return n
	}
	n := &node{kind: k, list: []*node{first}}
	if p.accept(",") {
		rest, _ := p.listed("]", p.whole)
		n.list = append(n.list, rest...)
	} else {
		p.expect("]")
	}
	return n
}

func (p *parser) branch() *node {
	n := &node{kind: branch, text: "if", from: p.toks[p.at-1].from}
	if p.accept("let") {
		n.pattern = p.pattern()
		p.expect("=")
	}
	n.x = p.expr(true)
	n.open = p.peek().from
	n.list = []*node{p.block()}
	if p.accept("else") {
		if p.accept("if") {
			n.y = p.branch()
		} else {
			n.y = p.block()
		}
	}
	n.to = p.toks[p.at-1].to
	return n
}

func (p *parser) match() *node {
	n := &node{kind: match, x: p.expr(true)}
	p.expect("{")
	for !p.accept("}") {
		a := arm{pattern: p.pattern()}
		if p.accept("if") {
			a.guard = p.expr(true)
		}
		p.expect("=>")
		a.body = p.expr(false)
		if x := sole(a.body); x != nil {
			// Both editions keep this one broken.
			delete(p.tails, x)
		}
		if !p.accept(",") && !p.is("}") && a.body.kind != block {
			p.fail("a comma")
		}
		n.arms = append(n.arms, a)
	}
	return n
}

func (p *parser) closure() *node {
	n := &node{kind: closure}
	if p.accept("move") {
		n.text = "move "
	}
	if !p.accept("||") {
		p.expect("|")
		n.list, _ = p.listed("|", func() *node {
			name := p.single()
			if p.accept(":") {
				return &node{kind: binding, text: ": ", x: name, y: p.typed()}
			}
			return name
		})
	}
	if p.accept("->") {
		n.result = p.typed()
		n.x = p.block()
		return n
	}
	from := p.peek().from
	n.x = p.expr(false)
	n.source = p.src[from:p.toks[p.at-1].to]
	return n
}

func (p *parser) block() *node {
	p.expect("{")
	n := &node{kind: block}
	last := p.toks[p.at-1].to
	for !p.accept("}") {
		from := p.peek().from
		s := stmt{apart: len(n.stmts) > 0 && strings.Count(p.src[last:from], "\n") > 1}
		if p.accept("let") {
			s.name = p.pattern()
			if p.accept(":") {
				s.typed = p.typed()
			}
			p.expect("=")
			s.value = p.expr(false)
			p.expect(";")
			s.ended = true
		} else {
			s.value = p.statement()
			s.ended = p.accept(";")
			if !s.ended && !p.is("}") && !blockLike(s.value) {
				p.fail("a semicolon")
			}
		}
		last = p.toks[p.at-1].to
		s.text = p.src[from:last]
		n.stmts = append(n.stmts, s)
	}
	if i := len(n.stmts) - 1; i >= 0 && n.stmts[i].name == nil && !n.stmts[i].ended {
		p.tail(n.stmts[i].value)
	}
	return n
}

// statement ends a leading block unless a method follows it.
func (p *parser) statement() *node {
	if p.is("if") || p.is("match") || p.is("for") || p.is("while") || p.is("loop") || p.is("{") {
		x := p.primary(false)
		if !p.is(".") && !p.is("?") {
			return x
		}
		return p.postfix(x)
	}
	return p.expr(false)
}

func blockLike(n *node) bool {
	return n.kind == branch || n.kind == match || n.kind == loop || n.kind == block
}

func (p *parser) path(inExpr bool) *node {
	n := &node{kind: path}
	for {
		s := segment{name: p.name()}
		if inExpr && p.is("::") && p.ahead(1).text == "<" {
			p.at++
		}
		if (!inExpr || p.toks[p.at-1].text == "::") && p.accept("<") {
			s.args, _ = p.listed(">", p.argument)
		}
		n.segments = append(n.segments, s)
		if !p.accept("::") {
			return n
		}
	}
}

// argument is one generic argument.
func (p *parser) argument() *node {
	if p.peek().class == word && p.ahead(1).text == "=" {
		name := p.name()
		p.at++
		return &node{kind: binding, text: name + " = ", y: p.typed()}
	}
	return p.typed()
}

func (p *parser) typed() *node {
	t := p.peek()
	switch {
	case t.class == lifetime:
		p.at++
		return &node{kind: literal, text: t.text}
	case p.accept("&"):
		n := &node{kind: reference, text: "&"}
		if p.peek().class == lifetime {
			n.text += p.peek().text + " "
			p.at++
		}
		if p.accept("mut") {
			n.text += "mut "
		}
		n.x = p.typed()
		return n
	case p.accept("("):
		items, comma := p.listed(")", p.typed)
		if len(items) == 1 && !comma {
			return &node{kind: paren, x: items[0]}
		}
		return &node{kind: tuple, list: items}
	case p.accept("["):
		n := &node{kind: slice, x: p.typed()}
		p.expect("]")
		return n
	case p.is("impl") || p.is("dyn"):
		p.at++
		return p.bounds(t.text + " ")
	case p.accept("fn"):
		return p.signature("fn")
	}
	return p.path(false)
}

func (p *parser) bounds(prefix string) *node {
	n := &node{kind: bounds, text: prefix}
	for {
		b := p.bound()
		n.list = append(n.list, b)
		if !p.accept("+") {
			return n
		}
	}
}

func (p *parser) bound() *node {
	if p.peek().class == lifetime {
		return p.typed()
	}
	n := p.path(false)
	if p.is("(") {
		return p.signature(n.segments[0].name)
	}
	return n
}

// signature is a function type or an Fn trait.
func (p *parser) signature(name string) *node {
	p.expect("(")
	n := &node{kind: function, text: name}
	n.list, _ = p.listed(")", p.typed)
	if p.accept("->") {
		n.result = p.typed()
	}
	return n
}

func (p *parser) pattern() *node {
	n := p.single()
	if !p.is("|") {
		return n
	}
	n = &node{kind: alternatives, list: []*node{n}}
	for p.accept("|") {
		n.list = append(n.list, p.single())
	}
	return n
}

func (p *parser) single() *node {
	t := p.peek()
	switch {
	case p.accept("&&"):
		return &node{kind: prefixed, text: "&", x: &node{kind: prefixed, text: "&", x: p.single()}}
	case p.accept("&"):
		return &node{kind: prefixed, text: "&", x: p.single()}
	case p.accept("mut"):
		return &node{kind: mutable, text: "mut " + p.name()}
	case t.class == number || t.class == quoted || p.is("true") || p.is("false"):
		p.at++
		return &node{kind: literal, text: t.text}
	case p.accept("-"):
		return &node{kind: prefixed, text: "-", x: p.single()}
	case p.accept("("):
		items, _ := p.listed(")", p.pattern)
		return &node{kind: tuple, list: items}
	}
	n := p.path(true)
	if p.accept("(") {
		items, _ := p.listed(")", p.pattern)
		return &node{kind: call, x: n, list: items}
	}
	if len(n.segments) == 1 && n.segments[0].args == nil {
		first := n.segments[0].name
		if first == "_" || first[0] >= 'a' && first[0] <= 'z' || first[0] == '_' {
			return &node{kind: mutable, text: first}
		}
	}
	return n
}
