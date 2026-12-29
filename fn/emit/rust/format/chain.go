package format

import "strings"

// link is one step of a chain with the ? that follow it.
type link struct {
	n     *node
	tries int
}

func (p *printer) links(n *node) []link {
	var out []link
	tries := 0
	for {
		switch n.kind {
		case try:
			tries++
			n = n.x
			continue
		case method, member, await:
			out = append(out, link{n, tries})
			tries, n = 0, n.x
			continue
		}
		out = append(out, link{n, tries})
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
		return out
	}
}

func (p *printer) link(l link, s shape) (string, bool) {
	s = s.sub(l.tries)
	if !s.ok() {
		return "", false
	}
	var text string
	ok := true
	switch l.n.kind {
	case method:
		head := "." + l.n.text
		if len(l.n.types) > 0 {
			var types []string
			for _, t := range l.n.types {
				text, ok := p.typed(t, s)
				if !ok {
					return "", false
				}
				types = append(types, text)
			}
			head += "::<" + strings.Join(types, ", ") + ">"
		}
		text, ok = p.overflow(p.arguments(head, l.n.list), s)
	case member:
		text = "." + l.n.text
		if digits(l.n) && digits(l.n.x) {
			text = " " + text
		}
	case await:
		text = ".await"
	default:
		text, ok = p.expr(l.n, s)
	}
	return text + strings.Repeat("?", l.tries), ok
}

func digits(n *node) bool { return n.kind == member && n.text[0] >= '0' && n.text[0] <= '9' }

func (p *printer) chain(n *node, s shape) (string, bool) {
	links := p.links(n)
	root, ok := p.link(links[0], s)
	if !ok {
		return "", false
	}
	links = links[1:]
	count := len(links)
	closed := closes(chainRoot(n), root)
	// A root within the indentation takes the next step.
	for len(links) > 0 && len(root) <= tab-s.offset && single(root) {
		at := s.left(len(root))
		if !at.ok() {
			return "", false
		}
		text, ok := p.link(links[0], at)
		if !ok {
			break
		}
		root += text
		closed = extendable(root)
		links = links[1:]
	}
	if len(links) == 0 {
		return root, s.fits(root)
	}
	inside := s.indent(tab).full()
	if closed {
		inside = s.indent(0).full()
	}
	texts := []string{root}
	for _, l := range links[:len(links)-1] {
		text, ok := p.link(l, inside)
		if !ok {
			return "", false
		}
		texts = append(texts, text)
	}
	last, joined, ok := p.lastLink(links[len(links)-1], texts, count, s, inside)
	if !ok || !joined && p.oneLine {
		return "", false
	}
	connector := ""
	if !joined {
		connector = "\n" + strings.Repeat(" ", inside.block+inside.offset)
	}
	text := strings.Join(append(texts, last), connector)
	return text, s.fits(text)
}

// lastLink prints the end of a chain and says whether all is on one line.
func (p *printer) lastLink(l link, before []string, count int, s, inside shape) (string, bool, bool) {
	extends := extendable(before[0])
	used, flat := l.tries, true
	for _, text := range before {
		flat = flat && single(text)
		if !extends {
			used += width(text)
		}
	}
	room := s.width
	if count > 1 {
		room = min(room, chainWidth)
	}
	if extends {
		used += lastWidth(before[0])
	}
	room = max(0, room-used)
	flat = flat && room > 0
	alone := inside.sub(s.overhead() + l.tries)
	at := alone
	if flat {
		at = s.sub(l.tries)
	} else if extends {
		at = inside.sub(l.tries)
	}
	if !at.ok() {
		return "", false, false
	}
	// rustfmt gives up when the last step fails in this shape.
	fallback, ok := p.link(l, at)
	if !ok {
		return "", false, false
	}
	if !flat && !extends {
		return fallback, false, true
	}
	same, ok := p.link(l, at.left(used))
	if !at.left(used).ok() || !ok {
		return fallback, false, true
	}
	fits := firstWidth(same) <= room
	if fits && lines(same) >= 5 {
		return same, flat, true
	}
	if !alone.ok() {
		return "", false, false
	}
	below, ok := p.link(l, alone)
	if ok && (!fits || lines(below) < lines(same)) {
		return below, false, true
	}
	return same, fits && flat, true
}

func chainRoot(n *node) *node {
	for n.kind == try || n.kind == method || n.kind == member || n.kind == await {
		n = n.x
	}
	return n
}

// closes says the text of an expression ends in a block of its own.
func closes(n *node, text string) bool {
	for {
		switch n.kind {
		case call, method, array, vector, repeated, record, branch, loop, block, match:
			return !single(text)
		case paren, prefixed, try, closure:
			if n.kind == prefixed && n.text[0] == '&' {
				return false
			}
			n = n.x
		case binary, index:
			n = n.y
		case literal:
			return !single(text) && width(strings.TrimSpace(lastLine(text))) <= tab
		default:
			return false
		}
	}
}
