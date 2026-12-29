package format

import "strings"

// path prints names with their generic arguments, after separator if any.
func (p *printer) path(n *node, separator string, s shape) (string, bool) {
	s = s.visual()
	text := ""
	for i, part := range n.segments {
		if i > 0 {
			text += "::"
		}
		at := s.shrink(extra(text, s)).left(len(part.name))
		if !at.ok() {
			return "", false
		}
		text += part.name
		if part.args != nil {
			args, ok := p.generics("", part.args, at)
			if !ok {
				return "", false
			}
			text += separator + args
		}
	}
	return text, true
}

func (p *printer) generics(head string, args []*node, s shape) (string, bool) {
	return p.overflow(listing{
		head: head, items: args, open: "<", close: ">", limit: maxWidth, print: p.typed, overflows: spillsType(args),
	}, s)
}

func spillsType(args []*node) bool {
	if len(args) != 1 {
		return false
	}
	x := args[0]
	for x.kind == reference {
		x = x.x
	}
	return x.kind == tuple
}

// typed prints a type, a bound or a generic argument.
func (p *printer) typed(n *node, s shape) (string, bool) {
	if !s.ok() {
		return "", false
	}
	switch n.kind {
	case literal, mutable:
		return n.text, true
	case path:
		return p.path(n, "", s)
	case reference:
		text, ok := p.typed(n.x, s.legacy(s.width-len(n.text), len(n.text)))
		return n.text + text, ok
	case paren:
		text, ok := p.typed(n.x, s.legacy(s.width-2, 1))
		return "(" + text + ")", ok
	case slice:
		text, ok := p.typed(n.x, s.legacy(s.width-4, 1))
		return "[" + text + "]", ok
	case tuple:
		return p.overflow(listing{
			items: n.list, open: "(", close: ")", limit: listWidth, print: p.typed,
			overflows: spillsType(n.list), comma: len(n.list) == 1,
		}, s)
	case binding:
		text, ok := p.typed(n.y, s.legacy(s.width-len(n.text), len(n.text)))
		return n.text + text, ok
	case bounds:
		if n.text == "dyn " {
			s = s.left(len(n.text))
		}
		text, ok := p.bounds(n.list, s, false)
		return n.text + text, ok
	case function:
		return p.function(n, s)
	}
	return "", false
}

func (p *printer) bounds(items []*node, s shape, apart bool) (string, bool) {
	if !s.ok() {
		return "", false
	}
	at := s
	if apart {
		at = s.indent(tab).full()
	}
	text, extends, ordered := "", false, true
	for i, x := range items {
		ordered = ordered && (x.kind != literal || i == len(items)-1 || items[i+1].kind == literal)
	}
	for i, x := range items {
		bound, ok := p.typed(x, at)
		if !ok {
			return "", false
		}
		if i > 0 {
			if apart && (!extends || !ordered) {
				text += at.newline() + "+ "
			} else {
				text += " + "
			}
		}
		text += bound
		extends = x.kind == literal || extendable(bound)
	}
	if !apart && len(items) > 1 && (!single(text) || len(text) > s.width) {
		return p.bounds(items, s, true)
	}
	return text, true
}

// function prints a function type or an Fn bound.
func (p *printer) function(n *node, s shape) (string, bool) {
	at := s.left(len(n.text))
	returned := ""
	if n.result != nil {
		text, ok := p.typed(n.result, at.left(4))
		if !ok {
			return "", false
		}
		returned = " -> " + text
	}
	inside := at.blocked().nested()
	var items []result
	var texts []string
	for _, x := range n.list {
		text, ok := p.typed(x, inside)
		if !ok {
			return "", false
		}
		items, texts = append(items, result{text, true}), append(texts, text)
	}
	args := "(" + strings.Join(texts, ", ") + ")"
	if !single(returned) || arrange(items, max(0, at.width-2-len(returned))) == vertical {
		args = "()"
		if len(items) > 0 {
			args = "(" + inside.newline() + strings.Join(texts, ","+inside.newline()) + "," + at.blocked().newline() + ")"
		}
	}
	if lastWidth(args)+firstWidth(returned) > at.width && returned != "" {
		returned = inside.newline() + returned[1:]
	}
	return n.text + args + returned, at.ok()
}

func (p *printer) pattern(n *node, s shape) (string, bool) {
	if !s.ok() {
		return "", false
	}
	switch n.kind {
	case mutable:
		if name, ok := strings.CutPrefix(n.text, "mut "); ok && len(n.text) > s.width {
			return "mut" + s.newline() + name, true
		}
		return n.text, true
	case literal:
		return n.text, s.fits(n.text)
	case prefixed:
		text, ok := p.pattern(n.x, s.left(len(n.text)))
		return n.text + text, ok
	case path:
		return p.path(n, "::", s)
	case tuple:
		return p.patterns("", n.list, len(n.list) == 1, s)
	case call:
		head, ok := p.path(n.x, "::", s)
		if !ok {
			return "", false
		}
		return p.patterns(head, n.list, false, s)
	}
	return "", false
}

func (p *printer) patterns(head string, items []*node, comma bool, s shape) (string, bool) {
	if len(items) == 0 {
		return head + "()", true
	}
	l := listing{head: head, items: items, open: "(", close: ")", limit: maxWidth, print: p.pattern, comma: comma}
	if len(items) == 1 {
		x := items[0]
		for x.kind == prefixed {
			x = x.x
		}
		l.overflows = x.kind == path || x.kind == tuple || x.kind == call
	}
	return p.overflow(l, s)
}
