package format

// maxStrain bounds a nesting that rustfmt takes exponential time on.
// At this strain it needs about 0.1s; each further level multiplies that.
const maxStrain = 16

// strain weighs the operators and branches on the deepest path of a tree.
func strain(n *node) int {
	if n == nil {
		return 0
	}
	deepest := max(strain(n.x), strain(n.y))
	for _, x := range n.list {
		deepest = max(deepest, strain(x))
	}
	for _, a := range n.arms {
		deepest = max(deepest, strain(a.guard), strain(a.body))
	}
	for _, s := range n.stmts {
		deepest = max(deepest, strain(s.value))
	}
	switch {
	case n.kind == branch:
		return deepest + 2
	case n.kind != binary:
		return deepest
	// A run of one operator is laid out flat.
	case n.x.kind == binary && n.x.text == n.text:
		return max(strain(n.x), strain(n.y)+1)
	}
	return deepest + 1
}
