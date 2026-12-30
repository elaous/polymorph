package format

import (
	"slices"
	"strings"
)

// block prints statements on lines of their own between braces.
func (p *printer) block(n *node, s shape) (string, bool) {
	if len(n.stmts) == 0 && s.width >= 2 {
		return "{}", true
	}
	at := s.nested()
	var out strings.Builder
	out.WriteString("{")
	for _, x := range n.stmts {
		if x.apart {
			out.WriteString("\n")
		}
		out.WriteString(at.newline())
		text, ok := p.statement(x, at)
		if !ok {
			// rustfmt also keeps a statement it cannot lay out.
			text = gaveUp + nest(x.text, at)
		}
		out.WriteString(text)
	}
	return out.String() + s.newline() + "}", true
}

// nest indents the lines of source that keeps its line breaks, if they still fit.
func nest(source string, s shape) string {
	toks, err := lex(source)
	if err != nil || single(source) {
		return source
	}
	before := strings.Split(source, "\n")
	text := slices.Clone(before)
	line, end := 0, len(before[0])
	var open []int
	starts := true
	for _, t := range toks {
		for t.from > end {
			line++
			end += 1 + len(before[line])
			starts = true
		}
		opens := t.class == punctuation && strings.Contains("([{", t.text)
		if t.class == punctuation && strings.Contains(")]}", t.text) && len(open) > 0 {
			open = open[:len(open)-1]
		}
		if starts && line > 0 {
			levels := len(slices.Compact(slices.Clone(open)))
			text[line] = strings.Repeat(" ", s.block+s.align+tab*levels) + strings.TrimLeft(text[line], " ")
			if width(text[line]) > maxWidth {
				return source
			}
		}
		starts = false
		if opens {
			open = append(open, line)
		}
	}
	return strings.Join(text, "\n")
}

func (p *printer) inlineBlock(n *node, s shape) (string, bool) {
	text, ok := p.block(n, s)
	if x := sole(n); ok && x != nil && lines(text) <= 3 {
		if inner, ok := p.print(x, s, true); ok && single(inner) && len(inner)+4 <= s.width {
			return "{ " + inner + " }", true
		}
	}
	return text, ok
}

// sole is the expression that alone makes up a block.
func sole(n *node) *node {
	if n.kind != block || len(n.stmts) != 1 || n.stmts[0].ended || n.stmts[0].name != nil {
		return nil
	}
	return n.stmts[0].value
}

func (p *printer) statement(x stmt, s shape) (string, bool) {
	if x.name == nil {
		end := ""
		if x.ended && x.value.kind != loop {
			end = ";"
		}
		text, ok := p.print(x.value, s.sub(len(end)), true)
		return text + end, ok
	}
	name, ok := p.pattern(x.name, s.left(4).sub(1))
	if !ok {
		return "", false
	}
	head := "let " + name
	if x.typed != nil {
		at := s
		if !single(name) {
			at = s.full()
		}
		typed, ok := p.typed(x.typed, at.left(lastWidth(head)+2).sub(2))
		if !ok {
			return "", false
		}
		head += ": " + typed
	}
	text, ok := p.assigned(head+" =", x.value, p.expr, s.sub(1))
	return text + ";", ok
}

// heading prints an if, for, while or loop up to its brace.
func (p *printer) heading(n *node, s shape, inline, nested bool) (text string, used int, ok bool) {
	at := s.fresh()
	if nested {
		at = at.left(7)
	}
	offset := len(n.text) + 1
	cond := ""
	if n.x != nil {
		if cond, ok = p.subject(n, at, offset); !ok {
			return "", 0, false
		}
	}
	apart := !single(cond) || len(cond) > max(0, maxWidth-at.used()-offset-2)
	apart = apart && (!extendable(cond) || lastIndent(cond) > s.used())
	if inline && n.kind == branch {
		if text, ok := p.inlineBranch(n, cond, s.width); ok && len(text) <= chosenWidth {
			return text, 0, true
		}
	}
	used = lastWidth(cond)
	if single(cond) {
		used = len(n.text) + len(cond) + 2
	}
	text = n.text
	if cond != "" && cond[0] != '\n' {
		text += " "
	}
	if apart {
		return text + cond + s.newline(), used, true
	}
	return text + cond + " ", used, true
}

// lastIndent counts the spaces that start a last line.
func lastIndent(text string) int {
	line := lastLine(text)
	return len(line) - len(strings.TrimLeft(line, " "))
}

// subject prints a condition, or a pattern with what it matches.
func (p *printer) subject(n *node, s shape, offset int) (string, bool) {
	at := s.left(offset)
	if n.pattern != nil {
		start, connector := "", " in"
		if n.kind == branch {
			start, connector = "let ", " ="
		}
		name, ok := p.pattern(n.pattern, at.left(len(start)).sub(len(connector)))
		if !ok {
			return "", false
		}
		return p.assigned(start+name+connector, n.x, p.expr, at)
	}
	text, ok := p.expr(n.x, at)
	if ok || n.kind == branch {
		return text, ok
	}
	below := s.indent(tab).full()
	text, ok = p.expr(n.x, below)
	return below.newline() + text, ok
}

func (p *printer) inlineBranch(n *node, cond string, room int) (string, bool) {
	if n.y == nil || n.y.kind != block || !single(cond) {
		return "", false
	}
	x, y := sole(n.list[0]), sole(n.y)
	if x == nil || y == nil {
		return "", false
	}
	room -= len(cond) + len("if  {  } else {  }")
	then, okThen := p.print(x, shape{width: room}, true)
	other, okOther := p.print(y, shape{width: room - len(then)}, true)
	if !okThen || !okOther || !single(then) || !single(other) {
		return "", false
	}
	return "if " + cond + " { " + then + " } else { " + other + " }", len(other) <= room-len(then)
}

func (p *printer) flow(n *node, s shape, inline, nested bool) (string, bool) {
	head, used, ok := p.heading(n, s, inline, nested)
	if !ok || used == 0 {
		return head, ok
	}
	body, at := n.y, s
	at.width = max(0, s.width-used)
	if n.kind == branch {
		body = n.list[0]
		if n.y != nil || nested {
			at.width = min(1, at.width)
		}
	}
	text, ok := p.block(body, at)
	if !ok || n.kind != branch || n.y == nil {
		return head + text, ok
	}
	rest := indented(s.block, s.align)
	var other string
	if n.y.kind == branch {
		other, ok = p.flow(n.y, rest, false, true)
	} else {
		rest.width = min(1, rest.width)
		other, ok = p.print(n.y, rest, true)
	}
	return head + text + " else " + other, ok
}

// condition prints what would stand before the brace of a branch or match.
func (p *printer) condition(n *node, s shape) (string, bool) {
	switch n.kind {
	case match:
		return p.expr(n.x, s.left(8))
	case branch, loop:
		text, _, ok := p.heading(n, s, true, false)
		return text, ok
	}
	return "", false
}

func (p *printer) match(n *node, s shape) (string, bool) {
	at := s.fresh().left(6)
	x, ok := p.expr(n.x, at)
	if !ok {
		return "", false
	}
	brace := " {"
	if !extendable(x) && (!single(x) || len(x)+2 > at.width) {
		brace = s.newline() + "{"
	}
	if len(n.arms) == 0 {
		return "match " + x + " {}", true
	}
	inside := s.indent(tab).full()
	text := "match " + x + brace
	for _, a := range n.arms {
		arm, ok := p.arm(a, inside)
		if !ok {
			return "", false
		}
		text += inside.newline() + arm
	}
	return text + s.newline() + "}", true
}

func (p *printer) arm(a arm, s shape) (string, bool) {
	head, ok := p.pattern(a.pattern, s.sub(5))
	if !ok {
		return "", false
	}
	guarded := false
	if a.guard != nil {
		guard, ok := p.guard(a.guard, head, s)
		if !ok {
			return "", false
		}
		guarded = !single(guard)
		head += guard
	}
	body, extends := p.flatten(a.body, s.left(extra(head, s)+4), true)
	comma := ","
	if body.kind == block {
		comma = ""
	}
	at := s.left(extra(head, s) + 4).sub(len(comma))
	var same string
	okSame := false
	if !guarded || single(head) || body.kind == block && len(body.stmts) == 0 {
		same, okSame = p.print(body, at, true)
	}
	if okSame && (body.kind == block || single(same) && width(same) <= at.width) {
		return head + " => " + same + comma, true
	}
	under := s
	if body.kind != block || len(body.stmts) == 0 {
		under = s.nested()
	}
	below, okBelow := p.print(body, indented(under.block, under.align), true)
	switch {
	case !okSame && !okBelow:
		return "", false
	case okSame && !(okBelow && movesDown(same, below)) &&
		(extends && firstWidth(same) <= at.width || single(same) || !okBelow):
		return head + " => " + same + comma, true
	case body.kind == block:
		return head + " =>" + under.newline() + below + comma, true
	}
	brace := " {"
	if guarded && !single(head) {
		brace = s.newline() + "{"
	}
	return head + " =>" + brace + under.newline() + below + s.newline() + "}", true
}

func (p *printer) guard(x *node, head string, s shape) (string, bool) {
	used := width(strings.TrimSpace(lastLine(head)))
	if single(head) || used <= tab {
		if text, ok := p.expr(x, s.left(used+4).sub(5)); ok && (single(text) || used <= tab) {
			return " if " + text, true
		}
	}
	under := s.nested()
	text, ok := p.expr(x, under.left(3).sub(5))
	return under.newline() + "if " + text, ok
}

// flatten takes the braces off the body of an arm where rustfmt would.
func (p *printer) flatten(body *node, s shape, outer bool) (*node, bool) {
	x := sole(body)
	if x == nil || x.kind == vector || x.kind == repeated {
		return body, joins(body)
	}
	if x.kind == block {
		return p.flatten(x, s, false)
	}
	if outer {
		if cond, ok := p.condition(x, s); ok && !single(cond) {
			return body, false
		}
	}
	return x, joins(x)
}

// joins says the start of a body may stay on the line of its arrow.
func joins(n *node) bool {
	switch n.kind {
	case match, block, closure, array, call, method, vector, repeated, record, tuple:
		return true
	case loop:
		return n.text == "loop"
	case prefixed, try, index, cast:
		return joins(n.x)
	}
	return false
}
