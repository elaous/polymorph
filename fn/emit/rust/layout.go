package rust

import "strings"

const (
	maxWidth = 100
	// attributeWidth is rustfmt's attr_fn_like_width.
	attributeWidth = 70
	tab            = 4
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
	case tuple:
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

func pad(n int) string { return strings.Repeat(" ", n) }
