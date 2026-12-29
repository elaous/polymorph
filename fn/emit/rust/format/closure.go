package format

import "strings"

func (p *printer) closure(n *node, s shape) (string, bool) {
	head, ok := p.parameters(n, s)
	if !ok {
		return "", false
	}
	at := s.left(lastWidth(head) + 1)
	if !at.ok() {
		return "", false
	}
	if n.x.kind != block {
		if text, ok := p.inlineBody(n.x, at); ok {
			return head + " " + text, true
		}
		return p.braced(head, stmt{value: n.x, text: n.source}, at)
	}
	if len(n.x.stmts) == 0 {
		text, ok := p.expr(n.x, s)
		return head + " " + text, ok
	}
	if n.result == nil {
		inner := stmt{value: n.x, text: n.source}
		for single(head) && sole(inner.value) != nil {
			inner = inner.value.stmts[0]
		}
		if forced(inner.value) {
			if text, ok := p.braced(head, inner, s); ok {
				return text, true
			}
		} else if text, ok := p.inlineBody(inner.value, at); ok {
			return head + " " + text, true
		}
	}
	text, ok := p.expr(n.x, at)
	return head + " " + text, ok
}

// parameters prints a closure up to its body.
func (p *printer) parameters(n *node, s shape) (string, bool) {
	inside := s.shrink(len(n.text)).sub(4)
	at := inside.left(1).visual()
	if !at.ok() {
		return "", false
	}
	returned := ""
	if n.result != nil {
		text, ok := p.typed(n.result, at.legacy(at.width-3, 3))
		if !ok {
			return "", false
		}
		returned = "-> " + text
	}
	items := make([]result, len(n.list))
	for i, x := range n.list {
		text, ok := p.parameter(x, at.legacy(at.width, 0))
		if !ok {
			return "", false
		}
		items[i] = result{text, true}
	}
	separator := ", "
	if arrange(items, max(0, inside.width-len(returned)-1)) == vertical {
		separator = "," + at.newline()
	} else if !at.sub(len(returned) + 1).ok() {
		return "", false
	}
	var texts []string
	for _, r := range items {
		texts = append(texts, r.text)
	}
	head := n.text + "|" + strings.Join(texts, separator) + "|"
	switch {
	case returned == "":
	case single(head):
		head += " " + returned
	default:
		inside.align++
		head += inside.newline() + returned
	}
	return head, true
}

func (p *printer) parameter(x *node, s shape) (string, bool) {
	if x.kind != binding {
		return p.pattern(x, s)
	}
	name, ok := p.pattern(x.x, s)
	if !ok {
		return "", false
	}
	typed, ok := p.typed(x.y, s.legacy(s.width-lastWidth(name)-2, 0))
	return name + ": " + typed, ok
}

// inlineBody prints a body without braces, if it needs none.
func (p *printer) inlineBody(x *node, s shape) (string, bool) {
	text, ok := p.expr(x, s)
	return text, ok && (single(text) || called(x, match, block, record) || called(x, loop) && loops(x))
}

func (p *printer) braced(head string, x stmt, s shape) (string, bool) {
	switch x.value.kind {
	case call, binary, cast, assign, member, index, between, try:
		if blockLike(leftmost(x.value)) {
			return "", false
		}
	}
	if !s.ok() {
		return "", false
	}
	text, ok := p.block(&node{kind: block, stmts: []stmt{{value: x.value, text: x.text}}}, s)
	return head + " " + text, ok
}

func leftmost(x *node) *node {
	for {
		switch x.kind {
		case call, binary, cast, assign, member, index, try:
		case between:
			if x.x == nil {
				return x
			}
		default:
			return x
		}
		x = x.x
	}
}

// forced says a body stands in braces even where it would fit.
func forced(x *node) bool {
	return called(x, branch) || called(x, loop) && !loops(x)
}

func loops(x *node) bool {
	for x.kind != loop {
		x = x.x
	}
	return x.text == "loop"
}

// lastClosure prints a closure on the line of the call that takes it.
func (p *printer) lastClosure(n *node, s shape) (string, bool) {
	body := stmt{value: n.x, text: n.source}
	if sole(n.x) != nil {
		body = n.x.stmts[0]
	}
	head, ok := p.parameters(n, s)
	if !ok || !single(head) {
		return "", false
	}
	at := s.left(lastWidth(head) + 1)
	if !at.ok() {
		return "", false
	}
	if forced(body.value) {
		text, ok := p.braced(head, body, at)
		if ok && n.result == nil && lines(text) <= 7 {
			if flat, ok := p.inlineBody(body.value, s); ok && single(flat) {
				return head + " " + flat, true
			}
		}
		return text, ok
	}
	if cond, ok := p.condition(body.value, at); ok && (!single(cond) || len(cond) > at.width) {
		return p.braced(head, body, at)
	}
	return p.expr(n, s)
}
