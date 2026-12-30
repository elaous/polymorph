package format

import (
	"slices"
	"strings"
)

type printer struct {
	// oneLine refuses to break a chain of methods.
	oneLine bool
	seen    map[request]result
}

// request identifies a node and all that its layout depends on.
type request struct {
	n         *node
	s         shape
	statement bool
	oneLine   bool
}

func (p *printer) expr(n *node, s shape) (string, bool) { return p.print(n, s, false) }

// print lays out an expression; a statement never keeps an if on one line.
func (p *printer) print(n *node, s shape, statement bool) (string, bool) {
	if !s.ok() {
		return "", false
	}
	r := request{n, s, statement, p.oneLine}
	if old, ok := p.seen[r]; ok {
		return old.text, old.ok
	}
	text, ok := p.layout(n, s, statement)
	if !ok {
		text = ""
	}
	p.seen[r] = result{text, ok}
	return text, ok
}

func (p *printer) layout(n *node, s shape, statement bool) (string, bool) {
	switch n.kind {
	case literal:
		return n.text, s.fits(n.text) || overlong(n.text, s)
	case path:
		return p.path(n, "::", s)
	case prefixed:
		text, ok := p.expr(n.x, s.left(len(n.text)))
		return n.text + text, ok
	case leave:
		if statement {
			// rustfmt reserves its semicolon twice.
			s = s.sub(1)
		}
		if n.x == nil {
			return n.text, s.ok()
		}
		text, ok := p.expr(n.x, s.left(len(n.text)+1))
		return n.text + " " + text, ok
	case paren:
		x := n.x
		for x.kind == paren {
			x = x.x
		}
		text, ok := p.expr(x, s.left(1).sub(1))
		return "(" + text + ")", ok
	case binary:
		if text, ok := p.operands(n, s); ok {
			return text, true
		}
		return p.pair(n.x, n.y, " "+n.text+" ", p.expr, s)
	case between:
		switch {
		case n.x == nil && n.y == nil:
			return n.text, true
		case n.x == nil:
			text, ok := p.expr(n.y, s.left(len(n.text)))
			return n.text + text, ok
		case n.y == nil:
			text, ok := p.expr(n.x, s.sub(len(n.text)))
			return text + n.text, ok
		}
		return p.pair(n.x, n.y, n.text, p.expr, s)
	case cast:
		return p.pair(n.x, n.y, " as ", p.typed, s)
	case assign:
		x, ok := p.expr(n.x, s.sub(len(n.text)+1))
		if !ok {
			return "", false
		}
		return p.assigned(x+" "+n.text, n.y, p.expr, s)
	case call:
		head, ok := p.expr(n.x, s)
		if !ok {
			return "", false
		}
		return p.overflow(p.arguments(head, n.list), s)
	case tuple:
		l := p.arguments("", n.list)
		l.comma = len(n.list) == 1
		return p.overflow(l, s)
	case array:
		l := p.arguments("", n.list)
		l.open, l.close = "[", "]"
		return p.overflow(l, s)
	case vector:
		if len(n.list) == 0 {
			return "vec![]", true
		}
		l := p.arguments("vec!", n.list)
		l.open, l.close, l.plain = "[", "]", false
		if text, ok := p.overflow(l, s); ok {
			if len(n.list) == 1 && (splits(n.list[0], text, s) || bare(text)) {
				elements := &node{kind: array, list: n.list}
				from := &node{kind: literal, text: "Vec::from"}
				return p.expr(&node{kind: call, x: from, list: []*node{elements}}, s)
			}
			return text, true
		}
		return gaveUp + n.source, s.fits(n.source)
	case repeated:
		return p.repeated(n, s)
	case record:
		return p.record(n, s)
	case index:
		return p.index(n, s)
	case method, member, await, try:
		return p.chain(n, s)
	case closure:
		return p.closure(n, s)
	case block:
		if statement {
			return p.block(n, s)
		}
		return p.inlineBlock(n, s)
	case branch, loop:
		return p.flow(n, s, !statement, false)
	case match:
		return p.match(n, s)
	}
	return "", false
}

func (p *printer) arguments(head string, args []*node) listing {
	return listing{
		head: head, items: args, open: "(", close: ")", limit: listWidth, print: p.expr, inner: true, plain: true,
		overflows: len(args) > 0 && spills(args[len(args)-1], len(args)),
	}
}

func (p *printer) repeated(n *node, s shape) (string, bool) {
	inside := s.left(len(n.text)).indent(tab)
	x, okX := p.expr(n.x, inside)
	y, okY := p.expr(n.y, inside)
	if !okX || !okY {
		return "", false
	}
	if single(x) && single(y) && len(x)+len(y)+8 <= s.width {
		return n.text + "[" + x + "; " + y + "]", true
	}
	return n.text + "[" + inside.newline() + x + ";" + inside.newline() + y + s.newline() + "]", true
}

type printing = func(*node, shape) (string, bool)

// pair joins two operands, the second one below when they do not fit.
func (p *printer) pair(x, y *node, infix string, second printing, s shape) (string, bool) {
	left, ok := p.expr(x, s.fresh())
	if !ok {
		return "", false
	}
	if right, ok := second(y, s.left(lastWidth(left)+len(infix))); ok {
		if single(right) || len(left) <= tab || strings.HasSuffix(firstLine(right), "{") {
			if lastWidth(left)+len(infix)+firstWidth(right) <= s.width {
				return left + infix + right, true
			}
		}
	}
	infix = strings.TrimLeft(infix, " ")
	below := s.nested().sub(s.overhead())
	right, ok := second(y, below.left(len(infix)))
	return left + below.newline() + infix + right, ok
}

// operands lays out a run of one binary operator.
func (p *printer) operands(n *node, s shape) (string, bool) {
	var items []*node
	for n.kind == binary && (len(items) == 0 || n.x != nil) {
		items = append(items, n.y)
		if n.x.kind != binary || n.x.text != n.text {
			items = append(items, n.x)
			break
		}
		n = n.x
	}
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
	op := n.text
	below := s.indent(tab).full().sub(s.overhead())
	texts := make([]result, len(items))
	for i, x := range items {
		at := s
		if i > 0 {
			at = below.left(len(op) + 1)
		}
		texts[i].text, texts[i].ok = p.expr(x, at)
	}
	if text, ok := p.operandsInline(items, texts, op, s); ok {
		return text, true
	}
	if !texts[0].ok || !below.ok() {
		return "", false
	}
	text := texts[0].text
	for i, x := range items[1:] {
		used := lastWidth(text)
		if single(text) {
			used += s.used()
		}
		if used <= below.used() {
			if same, ok := p.expr(x, s.left(len(op)+2+width(strings.TrimSpace(lastLine(text))))); ok {
				text += " " + op + " " + same
				continue
			}
		}
		if !texts[i+1].ok {
			return "", false
		}
		text += below.newline() + op + " " + texts[i+1].text
	}
	return text, true
}

func (p *printer) operandsInline(items []*node, texts []result, op string, s shape) (string, bool) {
	text := ""
	for _, r := range texts[:len(texts)-1] {
		if !r.ok || !single(r.text) || len(text) > s.width {
			return "", false
		}
		text += r.text + " " + op + " "
	}
	last, ok := p.expr(items[len(items)-1], s.blocked().left(lastWidth(text)))
	if !ok || firstWidth(text+last) > s.width {
		return "", false
	}
	if !single(last) && !strings.HasPrefix(last, "{") && (strings.HasPrefix(last, "(") || len(text) > tab) {
		return "", false
	}
	return text + last, s.fits(text + last)
}

// assigned puts a value after the text before it, or below.
func (p *printer) assigned(head string, x *node, print printing, s shape) (string, bool) {
	used := lastWidth(head)
	if !single(head) {
		used = max(0, used-s.block-s.align)
	}
	at := s.left(used + 1)
	if !at.ok() {
		at.width = 0
	}
	same, okSame := print(x, at)
	if okSame && single(same) && width(same) <= at.width {
		return head + " " + same, true
	}
	under := at.nested().sub(at.overhead())
	if !under.ok() {
		return "", false
	}
	below, okBelow := print(x, under)
	if x.kind == branch && disputed(x.x, s.block+s.align+lastWidth(head)+1) {
		head = gaveUp + head
	}
	switch {
	case !okSame && !okBelow:
		return "", false
	case okSame && (!okBelow || !under.fits(below) || !movesDown(same, below)):
		return head + " " + same, true
	}
	return head + under.newline() + below, true
}

// disputed says a condition has a string too long to follow the =.
// Edition 2024 may keep the if there all the same.
func disputed(x *node, column int) bool {
	switch {
	case x == nil:
		return false
	case x.kind == literal:
		return strings.HasPrefix(x.text, `"`) && column+len("if ")+width(x.text) > maxWidth
	}
	return disputed(x.x, column) || disputed(x.y, column) ||
		slices.ContainsFunc(x.list, func(item *node) bool { return disputed(item, column) })
}

// movesDown says the layout on the next line reads better.
func movesDown(same, below string) bool {
	if single(below) || lines(same) > lines(below)+1 {
		return true
	}
	first, moved := firstLine(same), firstLine(below)
	for _, open := range []string{"(", "{", "["} {
		if strings.HasSuffix(first, open) && !strings.HasSuffix(moved, open) {
			return true
		}
	}
	return false
}

func (p *printer) index(n *node, s shape) (string, bool) {
	x, ok := p.expr(n.x, s)
	if !ok {
		return "", false
	}
	at := s.left(lastWidth(x) + 1).sub(1)
	if !single(x) {
		at = s.legacy(maxWidth, 0).left(lastWidth(x) + 1).sub(1 + s.overhead())
	}
	same, okSame := p.expr(n.y, at)
	if okSame && single(same) {
		return x + "[" + same + "]", true
	}
	under := s.nested()
	line := under.newline()
	under = under.left(1).sub(1 + s.overhead())
	if !under.ok() {
		return "", false
	}
	below, okBelow := p.expr(n.y, under)
	switch {
	case okBelow && (single(below) || !okSame):
		return x + line + "[" + below + "]", true
	case okSame:
		return x + "[" + same + "]", true
	}
	return "", false
}

func (p *printer) record(n *node, s shape) (string, bool) {
	name, ok := p.path(&node{kind: path, segments: n.segments}, "::", s.sub(2))
	if !ok {
		return "", false
	}
	if len(n.list) == 0 {
		return name + " {}", true
	}
	room := max(0, min(s.width-len(name)-5, recordWidth))
	inside := s.indent(tab)
	inside.width = max(0, maxWidth-inside.block-inside.align)
	fields := make([]result, len(n.list))
	for i, f := range n.list {
		text, ok := p.field(f, inside.sub(1))
		if !ok {
			return "", false
		}
		fields[i] = result{text, true}
	}
	flat := s.width >= len(name)+5 && arrange(fields, room) == horizontal
	body := ""
	for i, f := range fields {
		body += f.text
		switch last := i == len(fields)-1; {
		case !flat && last:
			body += ","
		case !flat:
			body += "," + inside.newline()
		case !last:
			body += ", "
		}
	}
	if !single(body) || len(body) > room {
		return name + " {" + inside.newline() + body + s.newline() + "}", true
	}
	return name + " { " + body + " }", true
}

func (p *printer) field(f *node, s shape) (string, bool) {
	if f.x == nil {
		return f.text, true
	}
	at := s.left(len(f.text) + 2)
	if !at.ok() {
		return "", false
	}
	if text, ok := p.expr(f.x, at); ok {
		return f.text + ": " + text, true
	}
	text, ok := p.expr(f.x, s.nested())
	return f.text + ":" + s.nested().newline() + text, ok
}
