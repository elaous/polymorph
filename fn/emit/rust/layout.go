package rust

import (
	"slices"
	"strings"
	"unicode"
)

// rustfmt's default widths.
const (
	maxWidth   = 100
	chainWidth = 60
	argsWidth  = 60
	ifWidth    = 50
	// attributeWidth is attr_fn_like_width.
	attributeWidth = 70
	structWidth    = 18
	// movedWidth is measured from rustfmt's set literals.
	movedWidth = 67
	tab        = 4
)

const (
	precOr = iota + 1
	precAnd
	precCompare
	precAdd
	precMul
	precCast
	precUnary
	precAtom
)

type shape int

const (
	atom shape = iota
	prefix
	paren
	cast
	index
	binary
	chain
	call
	array
	choice
	// structure is a struct literal; its kids are bindings.
	structure
	initializer
	tuple
	// entry is a key and value; unlike results, it breaks.
	entry
)

type node struct {
	shape shape
	// text is the atom, operator, type, callee or array opener.
	text  string
	prec  int
	kids  []*node
	links []link
	// try appends ? to a call.
	try bool
}

type link struct {
	name string
	args []*node
	try  bool
}

func leaf(text string) *node { return &node{shape: atom, text: text, prec: precAtom} }

func unary(op string, x *node) *node {
	return &node{shape: prefix, text: op, prec: precUnary, kids: []*node{x}}
}

func atLeast(x *node, prec int) *node {
	if x.prec >= prec {
		return x
	}
	return &node{shape: paren, prec: precAtom, kids: []*node{x}}
}

func callOf(callee string, args ...*node) *node {
	return &node{shape: call, text: callee, prec: precAtom, kids: args}
}

func method(x *node, name string, args ...*node) *node {
	if args == nil {
		args = []*node{}
	}
	return extend(x, link{name: name, args: args})
}

func field(x *node, name string) *node { return extend(x, link{name: name}) }

func extend(x *node, l link) *node {
	if x.shape == chain {
		links := append(append([]link{}, x.links...), l)
		return &node{shape: chain, prec: precAtom, kids: x.kids, links: links}
	}
	return &node{shape: chain, prec: precAtom, kids: []*node{atLeast(x, precAtom)}, links: []link{l}}
}

func structOf(name string, fields []*node) *node {
	return &node{shape: structure, text: name, prec: precAtom, kids: fields}
}

func tupleOf(items []*node) *node { return &node{shape: tuple, prec: precAtom, kids: items} }

func initialize(name string, value *node) *node {
	if value.flat() == name {
		return leaf(name)
	}
	return &node{shape: initializer, text: name, prec: precAtom, kids: []*node{value}}
}

func try(x *node) *node {
	out := *x
	if x.shape == chain {
		out.links = append([]link{}, x.links...)
		out.links[len(out.links)-1].try = true
		return &out
	}
	out.try = true
	return &out
}

func question(on bool) string {
	if on {
		return "?"
	}
	return ""
}

func (n *node) flat() string {
	switch n.shape {
	case prefix:
		return n.text + n.kids[0].flat()
	case paren:
		return "(" + n.kids[0].flat() + ")"
	case cast:
		return n.kids[0].flat() + " as " + n.text
	case index:
		return n.kids[0].flat() + "[" + n.kids[1].flat() + "]"
	case binary:
		return n.kids[0].flat() + " " + n.text + " " + n.kids[1].flat()
	case chain:
		out := n.kids[0].flat()
		for _, l := range n.links {
			out += l.flat()
		}
		return out
	case call:
		return n.text + "(" + joined(n.kids) + ")" + question(n.try)
	case tuple, entry:
		return "(" + joined(n.kids) + ")"
	case array:
		return n.text + joined(n.kids) + "]"
	case choice:
		other := "{ " + n.kids[2].flat() + " }"
		if n.kids[2].shape == choice {
			other = n.kids[2].flat()
		}
		return "if " + n.kids[0].flat() + " { " + n.kids[1].flat() + " } else " + other
	case structure:
		if len(n.kids) == 0 {
			return n.text + " {}"
		}
		return n.text + " { " + joined(n.kids) + " }"
	case initializer:
		return n.text + ": " + n.kids[0].flat()
	}
	return n.text
}

func (l link) flat() string {
	if l.args == nil {
		return "." + l.name + question(l.try)
	}
	return "." + l.name + "(" + joined(l.args) + ")" + question(l.try)
}

func joined(nodes []*node) string {
	parts := make([]string, len(nodes))
	for i, n := range nodes {
		parts[i] = n.flat()
	}
	return strings.Join(parts, ", ")
}

// simple is rustfmt's test for items that tuples may pack.
func (n *node) simple() bool {
	switch n.shape {
	case atom:
		return !strings.ContainsAny(n.text, "([ ") || strings.HasPrefix(n.text, `"`)
	case prefix, cast:
		return n.kids[0].simple()
	case chain:
		return n.kids[0].simple() && !slices.ContainsFunc(n.links, func(l link) bool { return l.args != nil })
	}
	return false
}

// East Asian characters take two columns.
func width(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case unicode.In(r, unicode.Mn, unicode.Me):
		case unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana),
			r >= 0x3000 && r <= 0x303f, r >= 0xff00 && r <= 0xff60, r >= 0x1f300 && r <= 0x1f9ff:
			n += 2
		default:
			n++
		}
	}
	return n
}

func unbreakable(args []*node) bool {
	return len(args) == 1 && (args[0].shape == atom || args[0].shape == tuple || args[0].shape == cast || args[0].shape == chain && len(args[0].links) == 1)
}

func (n *node) tooWide() bool {
	switch n.shape {
	case chain:
		// rustfmt charges a trailing ? twice.
		line := n.flat()
		if len(n.links) > 1 && width(line)+strings.Count(line[len(line)-1:], "?") > chainWidth {
			return true
		}
		for _, l := range n.links {
			if width(joined(l.args)) > argsWidth && !unbreakable(l.args) {
				return true
			}
		}
	case call:
		// Entries have the array's limit, not the call's.
		if width(joined(n.kids)) > argsWidth && !unbreakable(n.kids) && !entries(n.kids) && !setOf(n) {
			return true
		}
	case array:
		// A sole entry is held to its own limit.
		if width(joined(n.kids)) > argsWidth && !unbreakable(n.kids) && !(len(n.kids) == 1 && n.kids[0].shape == entry) {
			return true
		}
	case tuple, entry:
		if width(joined(n.kids)) > argsWidth {
			return true
		}
	case choice:
		if width(n.flat()) > ifWidth || n.kids[2].shape == choice {
			return true
		}
	case structure:
		if width(joined(n.kids)) > structWidth {
			return true
		}
	}
	for _, k := range n.kids {
		if k.tooWide() {
			return true
		}
	}
	for _, l := range n.links {
		for _, a := range l.args {
			if a.tooWide() {
				return true
			}
		}
	}
	return false
}

func (n *node) fits(col, trail int) bool {
	return !n.tooWide() && col+width(n.flat())+trail <= maxWidth
}

func pad(n int) string { return strings.Repeat(" ", n) }

func column(s string, col int) int {
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return width(s[i+1:])
	}
	return col + width(s)
}

func (n *node) render(ind, col, trail int) string {
	if n.fits(col, trail) {
		return n.flat()
	}
	switch n.shape {
	case prefix:
		return n.text + n.kids[0].render(ind, col+len(n.text), trail)
	case paren:
		return "(" + n.kids[0].render(ind, col+1, trail+1) + ")"
	case cast:
		return n.kids[0].render(ind, col, trail) + " as " + n.text
	case index:
		x := n.kids[0].render(ind, col, trail)
		return x + "[" + n.kids[1].render(ind, column(x, col)+1, trail+1) + "]"
	case binary:
		return n.renderBinary(ind, col, trail)
	case chain:
		return n.renderChain(ind, col, trail)
	case call:
		return renderArgs(n.text+"(", n.kids, ")"+question(n.try), ind, col, trail)
	case array:
		return n.opened(ind, col, trail)
	case tuple, entry:
		if short(n.kids) && !slices.ContainsFunc(n.kids, func(k *node) bool { return !k.simple() }) {
			return packed("(", n.kids, ")", ind)
		}
		return vertical("(", n.kids, ")", ind)
	case choice:
		return n.renderChoice(ind, col)
	case structure:
		return vertical(n.text+" {", n.kids, "}", ind)
	case initializer:
		return n.text + ": " + n.kids[0].render(ind, col+width(n.text)+2, trail)
	}
	return n.text
}

func (n *node) renderChoice(ind, col int) string {
	head := n.kids[0].header("if ", ind, col)
	out := head + "\n" + pad(ind+tab) + n.kids[1].tail(ind+tab) + "\n" + pad(ind) + "} else "
	if n.kids[2].shape == choice {
		return out + n.kids[2].renderChoice(ind, ind+len("} else "))
	}
	return out + "{\n" + pad(ind+tab) + n.kids[2].tail(ind+tab) + "\n" + pad(ind) + "}"
}

// An if that is a block's value is never on one line.
func (n *node) tail(ind int) string {
	if n.shape == choice {
		return n.renderChoice(ind, ind)
	}
	return n.render(ind, ind, 0)
}

func (n *node) renderBinary(ind, col, trail int) string {
	var operands []*node
	var operators []string
	var flatten func(x *node)
	flatten = func(x *node) {
		if x.shape == binary && x.text == n.text {
			flatten(x.kids[0])
			operators = append(operators, x.text)
			flatten(x.kids[1])
			return
		}
		operands = append(operands, x)
	}
	flatten(n)
	// A closing delimiter narrows every line, not only the last.
	out := operands[0].render(ind, col, trail)
	for i, op := range operators {
		after := trail
		// rustfmt keeps a short head on its line.
		last := column(out, col)
		if last <= ind+tab {
			next := " " + op + " " + operands[i+1].render(ind, last+len(op)+2, after)
			if fitsAfter(next, last, after) {
				out += next
				continue
			}
		}
		out += "\n" + pad(ind+tab) + op + " " + operands[i+1].render(ind+tab, ind+tab+len(op)+1, after)
	}
	return out
}

// fitsAfter reports whether text stays within the width from col.
func fitsAfter(text string, col, trail int) bool {
	lines := strings.Split(text, "\n")
	lines[0] = pad(col) + lines[0]
	lines[len(lines)-1] += pad(trail)
	return !slices.ContainsFunc(lines, func(l string) bool { return width(l) > maxWidth })
}

// blockLike follows rustfmt's is_block_expr.
func (n *node) blockLike() bool {
	switch n.shape {
	case call, structure, choice, array:
		return true
	case chain:
		return slices.ContainsFunc(n.links, func(l link) bool { return l.args != nil })
	case paren, prefix, binary, index:
		return n.kids[len(n.kids)-1].blockLike()
	}
	return false
}

func (n *node) renderChain(ind, col, trail int) string {
	out := n.kids[0].render(ind, col, trail)
	links, at := n.links, ind+tab
	// A closing line that starts a link is not dedented.
	linked := n.kids[0].shape == paren && strings.HasPrefix(strings.TrimSpace(out[strings.LastIndexByte(out, '\n')+1:]), ".")
	switch {
	case strings.Contains(out, "\n") && linked:
		out += "\n" + pad(at)
	case strings.Contains(out, "\n"):
		if n.kids[0].blockLike() {
			at = ind
		}
		out += "\n" + pad(at)
	case col-ind+width(out) <= tab:
		// A link on the root's line indents from the statement.
		out += links[0].render(ind, col+width(out))
		links = links[1:]
		if strings.Contains(out, "\n") {
			at = ind
		}
		if len(links) > 0 {
			out += "\n" + pad(at)
		}
	default:
		out += "\n" + pad(at)
	}
	for i, l := range links {
		if i > 0 {
			out += "\n" + pad(at)
		}
		out += l.render(at, column(out, col))
	}
	return out
}

func (l link) render(ind, col int) string {
	if l.args == nil {
		return "." + l.name + question(l.try)
	}
	wide := slices.ContainsFunc(l.args, (*node).tooWide)
	if !wide && col+width(l.flat()) <= maxWidth && (width(joined(l.args)) <= argsWidth || unbreakable(l.args)) {
		return l.flat()
	}
	return renderArgs("."+l.name+"(", l.args, ")"+question(l.try), ind, col, 0)
}

// opened writes an array over several lines.
func (n *node) opened(ind, col, trail int) string {
	// rustfmt overflows a sole struct or entry.
	if len(n.kids) == 1 && (n.kids[0].shape == structure || n.kids[0].shape == entry) {
		return n.text + n.kids[0].render(ind, col+len(n.text), trail+1) + "]"
	}
	if short(n.kids) {
		return packed(n.text, n.kids, "]", ind)
	}
	return vertical(n.text, n.kids, "]", ind)
}

// rustfmt overflows a sole breakable argument.
func renderArgs(open string, args []*node, end string, ind, col, trail int) string {
	if len(args) == 1 {
		switch a := args[0]; a.shape {
		case call:
			inner := open + a.text + "("
			// The outer call's limit opens a map literal.
			if entries(a.kids) && width(a.flat()) > argsWidth {
				list := a.kids[0]
				text := ""
				if len(list.kids) == 1 {
					text = list.text + vertical("(", list.kids[0].kids, ")", ind) + "]"
				} else {
					text = list.opened(ind, col+width(inner), trail+len(end)+1)
				}
				return inner + text + ")" + question(a.try) + end
			}
			if arrayCall(a) {
				if width(a.flat()) > argsWidth && !(setOf(a) && unbreakable(a.kids[0].kids)) {
					inner := open + a.text + "("
					text := a.kids[0].opened(ind, col+width(inner), trail+len(end)+1)
					return inner + text + ")" + question(a.try) + end
				}
				return open + a.render(ind, col+width(open), trail+len(end)) + end
			}
			if width(joined(a.kids)) > argsWidth || width(a.flat()) > argsWidth {
				if len(a.kids) == 1 && (a.kids[0].shape == call || a.kids[0].shape == structure) {
					return renderArgs(inner, a.kids, ")"+question(a.try)+end, ind, col, trail)
				}
				return vertical(inner, a.kids, ")"+question(a.try)+end, ind)
			}
			return open + a.render(ind, col+width(open), trail+len(end)) + end
		case array:
			if open == setFrom {
				// A short literal that fits below moves there whole.
				if !a.fits(col+width(open), trail+len(end)) && !a.tooWide() && width(a.flat()) <= movedWidth {
					return vertical(open, args, end, ind)
				}
				return open + a.render(ind, col+width(open), trail+len(end)) + end
			}
			// As an argument, the array as a whole has the limit.
			if width(a.flat()) > argsWidth {
				// A sole unbreakable element takes no trailing comma.
				if unbreakable(a.kids) {
					return open + a.text + "\n" + pad(ind+tab) + a.kids[0].render(ind+tab, ind+tab, 0) + "\n" + pad(ind) + "]" + end
				}
				return open + a.opened(ind, col+width(open), trail+len(end)) + end
			}
			return open + a.render(ind, col+width(open), trail+len(end)) + end
		case binary:
			return open + a.render(ind, col+width(open), trail+len(end)) + end
		case paren, prefix:
			if a.shape == prefix && a.kids[0].shape != paren {
				return open + a.render(ind, col+width(open), trail+len(end)) + end
			}
			// Kept only when the sole argument stays on the line.
			if flat := open + a.flat() + end; !a.tooWide() && col+width(flat)+trail <= maxWidth {
				return flat
			}
		case choice, structure, tuple, entry:
			return open + a.render(ind, col+width(open), trail+len(end)) + end
		case cast:
			if x := a.kids[0]; x.shape == chain && arrayCall(x.kids[0]) {
				return open + a.render(ind, col+width(open), trail+len(end)) + end
			}
		case chain:
			// A clone follows its overflowing call.
			cloned := len(a.links) == 1 && a.links[0].name == "clone" &&
				a.kids[0].shape == call && width(joined(a.kids[0].kids)) > argsWidth
			list := a.kids[0]
			short := len(a.links) == 1 || list.tooWide() || width(list.flat()) <= argsWidth
			if a.kids[0].shape == array && short || cloned {
				return open + a.render(ind, col+width(open), trail+len(end)) + end
			}
		}
	}
	return vertical(open, args, end, ind)
}

func arrayCall(x *node) bool {
	return x.shape == call && len(x.kids) == 1 && x.kids[0].shape == array
}

const setFrom = "BTreeSet::from("

// setOf is a set literal, held to its array's limit.
func setOf(n *node) bool { return n.text+"(" == setFrom && arrayCall(n) }

// entries reports the sole argument of a map literal.
func entries(args []*node) bool {
	return len(args) == 1 && args[0].shape == array && len(args[0].kids) > 0 && args[0].kids[0].shape == entry
}

// shortElement is rustfmt's short_array_element_width_threshold.
const shortElement = 10

func short(args []*node) bool {
	return !slices.ContainsFunc(args, func(a *node) bool { return width(a.flat()) > shortElement })
}

// packed fills each line with as many short elements as fit.
func packed(open string, args []*node, end string, ind int) string {
	items := make([]string, len(args))
	for i, a := range args {
		items[i] = a.flat() + ","
	}
	// A sole line may take the last column.
	lines := []string{strings.Join(items, " ")}
	if ind+tab+width(lines[0]) > maxWidth {
		lines = lines[:1]
		lines[0] = items[0]
		for _, next := range items[1:] {
			if last := len(lines) - 1; ind+tab+width(lines[last])+1+width(next) < maxWidth {
				lines[last] += " " + next
			} else {
				lines = append(lines, next)
			}
		}
	}
	for _, line := range lines {
		open += "\n" + pad(ind+tab) + line
	}
	return open + "\n" + pad(ind) + end
}

func vertical(open string, args []*node, end string, ind int) string {
	out := open
	for _, a := range args {
		out += "\n" + pad(ind+tab) + a.render(ind+tab, ind+tab, 1) + ","
	}
	return out + "\n" + pad(ind) + end
}

func (n *node) header(keyword string, ind, col int) string {
	s := n.render(ind, col+len(keyword), 2)
	if strings.Contains(s, "\n") {
		// The brace moves to its own line and takes no width.
		s = n.render(ind, col+len(keyword), 0)
		return keyword + s + "\n" + pad(ind) + "{"
	}
	return keyword + s + " {"
}

func statement(lhs string, rhs *node, end string, ind int) string {
	col, trail := ind, len(end)
	// rustfmt reserves one more column after return.
	if lhs == "return" && rhs.shape == binary {
		trail++
	}
	if lhs != "" {
		lhs += " "
		col = column(lhs, col)
	}
	charge := 0
	if rhs.shape == chain && len(rhs.links) > 1 && rhs.links[len(rhs.links)-1].try {
		// rustfmt charges a trailing ? beyond its width.
		charge = 2
	}
	if rhs.fits(col, trail+charge) {
		return pad(ind) + lhs + rhs.flat() + end
	}
	splits := rhs.shape == chain && rhs.kids[0].shape == call
	assigns := strings.HasSuffix(lhs, "= ")
	if assigns && !splits && rhs.shape != choice && rhs.fits(ind+tab, len(end)) {
		return pad(ind) + strings.TrimRight(lhs, " ") + "\n" + pad(ind+tab) + rhs.flat() + end
	}
	// A callee that cannot start the line moves below.
	if lhs != "" && (rhs.shape == call && col+width(rhs.text)+1 > maxWidth ||
		rhs.shape == chain && col+width(rhs.kids[0].flat()) > maxWidth) {
		return pad(ind) + strings.TrimRight(lhs, " ") + "\n" + pad(ind+tab) + rhs.render(ind+tab, ind+tab, len(end)) + end
	}
	same := rhs.render(ind, col, trail)
	if assigns && rhs.shape == binary {
		next := rhs.render(ind+tab, ind+tab, len(end))
		if strings.Count(same, "\n") > strings.Count(next, "\n")+1 {
			return pad(ind) + strings.TrimRight(lhs, " ") + "\n" + pad(ind+tab) + next + end
		}
	}
	return pad(ind) + lhs + same + end
}
