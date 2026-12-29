package format

import "strings"

type result struct {
	text string
	ok   bool
}

type listing struct {
	head        string
	items       []*node
	open, close string
	// limit is the greatest width of the items on one line.
	limit int
	print func(*node, shape) (string, bool)
	// inner says the items are expressions, macro ones when plain is false.
	inner, plain bool
	// overflows says the last item may start on the line of the list.
	overflows bool
	// comma always ends the list.
	comma bool
}

type tactic int

const (
	horizontal tactic = iota
	vertical
	mixed
)

func arrange(items []result, limit int) tactic {
	total := 2 * max(0, len(items)-1)
	for _, r := range items {
		if !single(r.text) {
			return vertical
		}
		total += width(r.text)
	}
	if total <= limit {
		return horizontal
	}
	return vertical
}

// overflow prints a bracketed list after its head.
func (p *printer) overflow(l listing, s shape) (string, bool) {
	line := max(0, s.width-extra(l.head, s)-2)
	inside := s.blocked().indent(tab).full()
	inside.width = max(0, inside.width-1)
	items := make([]result, len(l.items))
	for i, x := range l.items {
		if i < len(l.items)-1 {
			items[i].text, items[i].ok = l.print(x, inside)
		}
	}
	how := p.arrangeLast(l, items, s, line, inside)
	var body string
	for i, r := range items {
		if !r.ok {
			return "", false
		}
		last := i == len(items)-1
		switch how {
		case horizontal:
			body += r.text
			if !last || l.comma {
				body += ","
			}
			if !last {
				body += " "
			}
		case vertical:
			body += r.text + ","
			if !last {
				body += inside.newline()
			}
		case mixed:
			size := width(r.text)
			if !last || strings.Contains(body, "\n") {
				size++
			}
			if used := lastWidth(body); used > 0 {
				if !single(body) {
					used -= inside.block
				}
				if used+1+size > inside.width {
					body += inside.newline()
				} else {
					body += " "
				}
			}
			body += r.text + ","
		}
	}
	room := max(0, s.width-lastWidth(l.head))
	need := firstWidth(body) + 1
	if body == "" {
		need = 2
	}
	switch {
	case how == horizontal && need <= room:
		return l.head + l.open + body + l.close, true
	case body == "":
		return l.head + l.open + s.blocked().newline() + l.close, true
	}
	return l.head + l.open + inside.newline() + body + s.blocked().newline() + l.close, true
}

// arrangeLast prints the last item where it leaves the list shortest.
func (p *printer) arrangeLast(l listing, items []result, s shape, line int, inside shape) tactic {
	if len(items) == 0 {
		return horizontal
	}
	last := &items[len(items)-1]
	x := l.items[len(items)-1]
	merged := l.inner && len(items) == 1 && len(l.head) < tab
	overflows := merged || l.overflows
	var over result
	if overflows {
		forced := p.oneLine
		if !merged && l.plain && called(x, method) {
			p.oneLine = true
		}
		at := s.left(lastWidth(l.head) + 1).sub(1)
		if !at.ok() {
			at = s
			at.width = 0
		}
		if len(items) > 1 || l.inner && called(x, call, vector, repeated) {
			at.width = min(l.limit, at.width)
			for _, r := range items[:len(items)-1] {
				at = at.left(2 + len(r.text))
			}
		}
		if at.ok() {
			over.text, over.ok = p.overflowing(l, x, at)
		}
		if over.ok {
			*last = result{firstLine(over.text), true}
		}
		p.oneLine = forced
	}
	limit := min(l.limit, line)
	if overflows && over.ok && arrange(items, limit) == horizontal {
		if len(items) == 1 && lines(over.text) == 2 {
			if text, ok := l.print(x, inside); ok && single(text) {
				over.text = text
			}
		}
		*last = over
		return horizontal
	}
	last.text, last.ok = l.print(x, inside)
	if !last.ok {
		last.text = ""
	}
	if len(items) == 1 && line != 0 && single(last.text) && width(last.text) <= line {
		return horizontal
	}
	how := arrange(items, limit)
	if how == vertical && l.inner && short(l.items, items) {
		return mixed
	}
	return how
}

func short(items []*node, texts []result) bool {
	for i, x := range items {
		if !simple(x) || len(texts[i].text) > shortWidth {
			return false
		}
	}
	return true
}

// overflowing prints the last item of a list on the line of its bracket.
func (p *printer) overflowing(l listing, x *node, s shape) (string, bool) {
	if !l.plain {
		return l.print(x, s)
	}
	switch x.kind {
	case closure:
		for _, other := range l.items[:len(l.items)-1] {
			if other.kind == closure {
				return "", false
			}
		}
		return p.lastClosure(x, s)
	case branch, loop, match:
		if cond, ok := p.condition(x, s); ok && !single(cond) {
			return "", false
		}
	}
	return l.print(x, s)
}

// called looks for one of the kinds under prefixes, casts and ?.
func called(x *node, kinds ...kind) bool {
	for {
		for _, k := range kinds {
			if x.kind == k {
				return true
			}
		}
		if x.kind != prefixed && x.kind != try && x.kind != cast {
			return false
		}
		x = x.x
	}
}

func simple(x *node) bool {
	switch x.kind {
	case literal:
		return true
	case path:
		return len(x.segments) == 1
	case prefixed, cast, member, try:
		return simple(x.x)
	case index:
		return simple(x.x) && simple(x.y)
	}
	return false
}

// spills says an argument may overflow, given how many there are.
func spills(x *node, count int) bool {
	switch x.kind {
	case closure, block:
		return true
	case match, branch, loop, array, vector, repeated, record, call, method, tuple:
		return count == 1
	case prefixed, try, cast:
		return spills(x.x, count)
	}
	return false
}
