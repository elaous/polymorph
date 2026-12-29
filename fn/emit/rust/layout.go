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
	// nested braces an else that is itself an if.
	nested bool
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
		if n.kids[2].shape == choice && !n.nested {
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
	return len(args) == 1 && (args[0].shape == atom || args[0].shape == tuple || args[0].shape == cast ||
		args[0].shape == chain && len(args[0].links) == 1 || args[0].shape == prefix && borrowed(args[0].kids[0]))
}

// borrowed reports an operand rustfmt keeps beside its callee.
func borrowed(x *node) bool {
	return x.shape == atom || x.shape == chain && x.kids[0].shape == array && width(joined(x.kids[0].kids)) <= argsWidth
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
		if width(n.flat()) > ifWidth || n.kids[1].shape == choice || n.kids[2].shape == choice {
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
		x := n.kids[0].render(ind, col, trail)
		if !strings.Contains(x, "\n") && col+width(x+" as "+n.text)+trail > maxWidth {
			return x + "\n" + pad(ind+tab) + "as " + n.text
		}
		return x + " as " + n.text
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
		x, at := n.kids[0], col+width(n.text)+2
		if !x.fits(at, trail) && x.fits(ind+tab, trail) && !opensArray(x) {
			return n.text + ":\n" + pad(ind+tab) + x.flat()
		}
		return n.text + ": " + x.render(ind, at, trail)
	}
	return n.text
}

func (n *node) renderChoice(ind, col int) string {
	head := n.kids[0].header("if ", ind, col)
	out := head + "\n" + pad(ind+tab) + n.kids[1].tail(ind+tab) + "\n" + pad(ind) + "} else "
	if n.kids[2].shape == choice && !n.nested {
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
	// rustfmt keeps a head of up to tab_spaces columns.
	if len(operands) == 2 {
		head := operands[0].flat() + " " + operators[0] + " "
		if width(head) <= tab {
			last := operands[1].render(ind, col+width(head), trail)
			if !strings.HasPrefix(last, "(") && fitsAfter(head+last, col, trail) {
				return head + last
			}
		}
	}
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
	// A lone call overflows beside its root.
	if len(links) == 1 && links[0].args != nil && !strings.Contains(out, "\n") &&
		col+width(out+"."+links[0].name+"(")+trail <= maxWidth &&
		(at+width(links[0].flat())+trail > maxWidth || strings.Contains(links[0].render(at, at, trail), "\n")) {
		return out + links[0].render(ind, col+width(out), trail)
	}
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
		for len(links) > 0 && !strings.Contains(out, "\n") && col-ind+width(out) <= tab {
			out += links[0].render(ind, col+width(out), 0)
			links = links[1:]
		}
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
		out += l.render(at, column(out, col), 0)
	}
	return out
}

func (l link) render(ind, col, trail int) string {
	if l.args == nil {
		return "." + l.name + question(l.try)
	}
	wide := slices.ContainsFunc(l.args, (*node).tooWide)
	if !wide && col+width(l.flat())+trail <= maxWidth && (width(joined(l.args)) <= argsWidth || unbreakable(l.args)) {
		return l.flat()
	}
	return renderArgs("."+l.name+"(", l.args, ")"+question(l.try), ind, col, trail)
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
			// A nested call is held to the arguments' width.
			if width(a.text) >= argsWidth {
				if col+width(open+a.flat()+end)+trail <= maxWidth {
					return open + a.flat() + end
				}
				break
			}
			inner := open + a.text + "("
			// The outer call's limit opens a map literal.
			if entries(a.kids) && (width(a.flat()) > argsWidth || col+width(open+a.flat()+end)+trail > maxWidth) {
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
				// An overlong outer call forces these open.
				if len(a.kids) == 1 && a.kids[0].shape == choice {
					return inner + a.kids[0].renderChoice(ind, col+width(inner)) + ")" + question(a.try) + end
				}
				if k := a.kids[0]; len(a.kids) == 1 && k.shape == call && entries(k.kids) && len(k.kids[0].kids) == 1 {
					return inner + k.text + "(" + vertical("[(", k.kids[0].kids[0].kids, ")]", ind) + ")" + question(k.try) + ")" + question(a.try) + end
				}
				// Nesting limits each level, so the innermost call breaks.
				if len(a.kids) == 1 && a.kids[0].shape == call && len(a.kids[0].kids) > 0 {
					k := a.kids[0]
					// Each level takes its callee from that width.
					if width(inner[strings.Index(inner, "(")+1:]+k.text) >= argsWidth && strings.Contains(open, "(") {
						return vertical(inner, a.kids, ")"+question(a.try)+end, ind)
					}
					if width(k.flat()) <= argsWidth {
						return vertical(inner+k.text+"(", k.kids, ")"+question(k.try)+")"+question(a.try)+end, ind)
					}
				}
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
		case binary, prefix, paren, choice, structure, tuple, entry:
			if a.shape == prefix && a.kids[0].shape == chain && a.kids[0].kids[0].shape == array && !borrowed(a.kids[0]) {
				break
			}
			if a.shape == choice && width("if "+a.kids[0].flat()+" {") > argsWidth {
				break
			}
			if a.shape == binary || a.shape == paren || a.shape == prefix && a.kids[0].shape == paren {
				// A binary argument must also fit vertically, before its comma.
				fits := a.shape != binary || ind+tab+width(a.flat()) < maxWidth
				if flat := open + a.flat() + end; fits && !a.tooWide() && col+width(flat)+trail <= maxWidth {
					return flat
				}
				if s, ok := overflowed(open, a, end, ind, col, trail); ok {
					return s
				}
				break
			}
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
			if a.kids[0].shape == array && short && combines(open) || cloned ||
				combines(open) && a.kids[0].shape == atom && len(a.links) > 1 ||
				overflows(open, a, ind, col, trail+len(end)) && !a.fits(col+width(open), trail+len(end)) {
				return open + a.render(ind, col+width(open), trail+len(end)) + end
			}
		}
	}
	return vertical(open, args, end, ind)
}

// combines reports a callee narrower than a tab, which keeps broken chains.
func combines(open string) bool {
	callee := strings.TrimSuffix(open, "(")
	return len(callee)-strings.LastIndex(callee, "(")-1 < tab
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

// overflows reports whether rustfmt keeps a sole argument beside its callee.
func overflows(open string, a *node, ind, col, trail int) bool {
	// Only callees shorter than tab_spaces take any expression.
	if len(strings.TrimSuffix(open, "(")) >= tab {
		return false
	}
	first, _, _ := strings.Cut(a.render(ind, col+width(open), trail), "\n")
	return width(first) <= argsWidth
}

// overflowed lays out a sole argument rustfmt does not move down.
func overflowed(open string, a *node, end string, ind, col, trail int) (string, bool) {
	if !overflows(open, a, ind, col, trail+len(end)) {
		return "", false
	}
	out := a.render(ind, col+width(open), trail+len(end))
	// Needing one line below, it moves down without a comma.
	if strings.Count(out, "\n") == 1 && ind+tab+width(a.flat()) < maxWidth {
		return open + "\n" + pad(ind+tab) + a.flat() + "\n" + pad(ind) + end, true
	}
	return open + out + end, true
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
	// The brace moves down before the condition breaks.
	if at := col + len(keyword); !n.fits(at, 2) && n.fits(at, 0) {
		return keyword + n.flat() + "\n" + pad(ind) + "{"
	}
	// A loop's iterator moves below "in".
	if strings.HasPrefix(keyword, "for ") && !n.fits(col+len(keyword), 2) && n.fits(ind+tab, 0) {
		return strings.TrimRight(keyword, " ") + "\n" + pad(ind+tab) + n.flat() + "\n" + pad(ind) + "{"
	}
	s := n.render(ind, col+len(keyword), 2)
	if strings.Contains(s, "\n") {
		// The brace moves to its own line and takes no width.
		s = n.render(ind, col+len(keyword), 0)
		return keyword + s + "\n" + pad(ind) + "{"
	}
	return keyword + s + " {"
}

// opensArray reports a chain that can break after its "[".
func opensArray(x *node) bool {
	if x.shape != chain {
		return false
	}
	root := x.kids[0]
	if arrayCall(root) {
		root = root.kids[0]
	}
	return root.shape == array && width(joined(root.kids)) > argsWidth
}

func statement(lhs string, rhs *node, end string, ind int) string {
	col, trail := ind, len(end)
	// rustfmt reserves one more column after return.
	if lhs == "return" {
		trail++
	}
	if lhs != "" {
		lhs += " "
		col = column(lhs, col)
	}
	charge := 0
	if rhs.shape == chain && (len(rhs.links) > 1 || rhs.kids[0].shape == call) && rhs.links[len(rhs.links)-1].try {
		// rustfmt charges a trailing ? beyond its width.
		charge = 2
	}
	if rhs.fits(col, trail+charge) {
		return pad(ind) + lhs + rhs.flat() + end
	}
	assigns := strings.HasSuffix(lhs, "= ")
	if assigns && rhs.fits(ind+tab, len(end)) && !opensArray(rhs) {
		return pad(ind) + strings.TrimRight(lhs, " ") + "\n" + pad(ind+tab) + rhs.flat() + end
	}
	// A callee that cannot start the line moves below.
	if lhs != "" && (rhs.shape == call && col+width(rhs.text)+1 > maxWidth ||
		rhs.shape == structure && col+width(rhs.text)+2 > maxWidth ||
		rhs.shape == chain && rhs.kids[0].shape != array && rhs.kids[0].shape != paren && !opensArray(rhs) && col+width(rhs.kids[0].flat()) > maxWidth) {
		return pad(ind) + strings.TrimRight(lhs, " ") + "\n" + pad(ind+tab) + rhs.render(ind+tab, ind+tab, len(end)) + end
	}
	// A condition that cannot share the line moves the whole if.
	if lhs != "" && rhs.shape == choice && rhs.kids[0].shape != binary && rhs.kids[0].shape != chain && !rhs.kids[0].fits(col+len("if "), 0) {
		return pad(ind) + strings.TrimRight(lhs, " ") + "\n" + pad(ind+tab) + rhs.render(ind+tab, ind+tab, len(end)) + end
	}
	same := rhs.render(ind, col, trail)
	if assigns {
		next := rhs.render(ind+tab, ind+tab, len(end))
		// Only the first line gives up room for the semicolon.
		head, _, _ := strings.Cut(next, "\n")
		if ind+tab+width(head) <= maxWidth-len(end) && !overlong(next, maxWidth) && prefersNextLine(same, next) {
			return pad(ind) + strings.TrimRight(lhs, " ") + "\n" + pad(ind+tab) + next + end
		}
	}
	return pad(ind) + lhs + same + end
}

func overlong(s string, limit int) bool {
	return slices.ContainsFunc(strings.Split(s, "\n"), func(l string) bool { return width(l) > limit })
}

// prefersNextLine is rustfmt's prefer_next_line.
func prefersNextLine(same, next string) bool {
	first, _, _ := strings.Cut(same, "\n")
	other, _, _ := strings.Cut(next, "\n")
	opens := func(c string) bool { return strings.HasSuffix(first, c) && !strings.HasSuffix(other, c) }
	return !strings.Contains(next, "\n") || strings.Count(same, "\n") > strings.Count(next, "\n")+1 ||
		opens("(") || opens("{") || opens("[")
}
