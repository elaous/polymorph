package rust

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

// Lists a loop walks instead of indexing.
type plan struct {
	// Each proven as long as the loop.
	lists []ir.Expr
	// counter says whether the index is used for anything else.
	counter bool
}

func placeOf(e ir.Expr) string {
	switch e := e.(type) {
	case *ir.Ref:
		return fmt.Sprintf("%p", e.Var)
	case *ir.Select:
		if p := placeOf(e.X); p != "" {
			return p + "." + e.Field.Name
		}
	}
	return ""
}

func root(e ir.Expr) *ir.Var {
	switch e := e.(type) {
	case *ir.Ref:
		return e.Var
	case *ir.Select:
		return root(e.X)
	}
	return nil
}

func changing(body []ir.Stmt) map[*ir.Var]bool {
	out := map[*ir.Var]bool{}
	ir.Walk(body, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Let:
			out[s.Var] = true
		case *ir.LetResults:
			for _, v := range s.Vars {
				if v != nil {
					out[v] = true
				}
			}
		case *ir.NewList:
			out[s.Var] = true
		case *ir.Assign:
			out[s.Var] = true
		case *ir.Append:
			out[s.Var] = true
		case *ir.Insert:
			out[s.Var] = true
		case *ir.ForEach:
			if s.Item != nil {
				out[s.Item] = true
			}
		}
	}, func(ir.Expr) {})
	return out
}

func planLoop(s *ir.ForRange) *plan {
	p := &plan{}
	local := changing(s.Body)
	seen := map[string]bool{}
	indexed := map[ir.Expr]int{}
	refs := 0
	ir.Walk(s.Body, func(ir.Stmt) {}, func(e ir.Expr) {
		switch e := e.(type) {
		case *ir.Ref:
			if e.Var == s.Var {
				refs++
			}
		case *ir.At:
			r, ok := e.Index.(*ir.Ref)
			key := placeOf(e.X)
			if !ok || r.Var != s.Var || key == "" || local[root(e.X)] {
				return
			}
			indexed[e]++
			if !seen[key] {
				seen[key] = true
				p.lists = append(p.lists, e.X)
			}
		}
	})
	for _, n := range indexed {
		refs -= n
	}
	p.counter = refs > 0
	return p
}

func (b *body) element(e *ir.At) (*binding, bool) {
	r, ok := e.Index.(*ir.Ref)
	if !ok {
		return nil, false
	}
	item, ok := b.counters[r.Var][placeOf(e.X)]
	return item, ok
}

func itemHint(list ir.Expr, position int) string {
	name := ""
	switch e := list.(type) {
	case *ir.Ref:
		name = snake(e.Var.Name)
	case *ir.Select:
		name = snake(e.Field.Name)
	}
	if len(name) > 2 && len(name) <= 20 && strings.HasSuffix(name, "s") && !strings.HasSuffix(name, "ss") {
		return strings.TrimSuffix(name, "s")
	}
	return []string{"x", "y", "z", "item"}[min(position, 3)]
}

func itemForm(t ir.Type) form {
	switch {
	case isCopy(t):
		return scalar
	case t.Kind == ir.Record:
		return ref
	}
	return refOwned
}

func (b *body) forEach(s *ir.ForEach) {
	b.hoist(s.List)
	list := b.coerced(s.List)
	b.open()
	pattern := "_"
	if s.Item != nil && b.reads[s.Item] {
		v := &binding{name: b.names.Unique(ident(snake(s.Item.Name))), form: itemForm(s.Item.Type)}
		b.vars[s.Item] = v
		pattern = v.name
		if isCopy(s.Item.Type) {
			pattern = "&" + v.name
		}
	}
	b.indent--
	b.header("for "+pattern+" in ", list)
	b.indent++
	b.stmts(s.Body, false)
	b.close()
	b.end()
}

// emptyRange allows the 0..0 that lists.range(0) asks for.
func (b *body) emptyRange(s *ir.ForRange) {
	if c, ok := s.Count.(*ir.Const); ok && c.Value == int64(0) {
		b.allow("clippy::reversed_empty_ranges")
	}
}

func (b *body) forRange(s *ir.ForRange) {
	p := b.loops[s]
	if len(p.lists) == 0 {
		b.emptyRange(s)
		b.hoist(s.Count)
		count := b.value(s.Count)
		b.open()
		name := "_"
		if b.reads[s.Var] {
			v := &binding{name: b.names.Unique(ident(snake(s.Var.Name)))}
			b.vars[s.Var] = v
			name = v.name
		}
		b.indent--
		ind := b.indent * tab
		start := strconv.Itoa(s.Start)
		prefix := "for " + name + " in "
		from := atLeast(count, precAdd)
		b.out.WriteString(pad(ind) + prefix + start + ".." + from.render(ind, ind+len(prefix)+len(start)+2, 2) + " {\n")
		b.indent++
		b.stmts(s.Body, false)
		b.close()
		b.end()
		return
	}

	var sources []*node
	for _, list := range p.lists {
		x, f := b.natural(list)
		if f == place || f == temp {
			x = borrow(x)
		}
		sources = append(sources, x)
	}
	b.open()
	counter := ""
	if p.counter {
		v := &binding{name: b.names.Unique(ident(snake(s.Var.Name)))}
		b.vars[s.Var] = v
		counter = v.name
	}
	items := map[string]*binding{}
	var patterns []string
	for i, list := range p.lists {
		elem := ir.Scalar(ir.Uint8)
		if t := list.Type(); t.Kind == ir.List {
			elem = *t.Elem
		}
		v := &binding{name: b.names.Unique(itemHint(list, i)), form: itemForm(elem)}
		items[placeOf(list)] = v
		if isCopy(elem) {
			patterns = append(patterns, "&"+v.name)
		} else {
			patterns = append(patterns, v.name)
		}
	}
	b.counters[s.Var] = items

	if len(sources) == 1 && counter == "" && s.Start == 0 {
		b.loop(patterns[0], sources[0], s)
		return
	}
	walk := sources[0]
	if walk.shape == prefix {
		walk = walk.kids[0]
	}
	walk = method(receiver(walk), "iter")
	for _, other := range sources[1:] {
		walk = method(walk, "zip", other)
	}
	// Tuples nest to the left, one level for each zip.
	pattern := patterns[0]
	for _, next := range patterns[1:] {
		pattern = "(" + pattern + ", " + next + ")"
	}
	if counter != "" {
		walk = method(walk, "enumerate")
		pattern = "(" + counter + ", " + pattern + ")"
	}
	if s.Start != 0 {
		walk = method(walk, "skip", leaf(strconv.Itoa(s.Start)))
	}
	b.loop(pattern, walk, s)
}

func (b *body) loop(pattern string, over *node, s *ir.ForRange) {
	b.indent--
	b.header("for "+pattern+" in ", over)
	b.indent++
	b.stmts(s.Body, false)
	b.close()
	delete(b.counters, s.Var)
	b.end()
}

func (b *body) analyze() {
	var reading func(stmts []ir.Stmt)
	var expression func(e ir.Expr)
	expression = func(e ir.Expr) {
		if r, ok := e.(*ir.Ref); ok {
			b.reads[r.Var] = true
		}
		for _, o := range ir.Operands(e) {
			expression(o)
		}
	}
	reading = func(stmts []ir.Stmt) {
		for _, s := range stmts {
			replaced := false
			var walked *ir.ForRange
			switch s := s.(type) {
			case *ir.ForRange:
				p := planLoop(s)
				// The items of a stream are not walked by a for loop.
				if yields(s) {
					p = &plan{counter: true}
				}
				b.loops[s] = p
				if replaced = len(p.lists) > 0; replaced && !p.counter {
					walked = s
				}
			case *ir.Assign:
				if c, ok := selfChoice(s.Var, s.Value); ok {
					expression(c.If)
					continue
				}
				b.assigned[s.Var] = true
			case *ir.Append:
				b.assigned[s.Var] = true
			case *ir.Insert:
				b.assigned[s.Var] = true
			}
			if !replaced {
				for _, e := range ir.Exprs(s) {
					expression(e)
				}
			}
			for _, block := range ir.Blocks(s) {
				reading(block)
			}
			// Items stand in for every read of this index.
			if walked != nil {
				delete(b.reads, walked.Var)
			}
		}
	}
	reading(b.fn.All())
	ir.Walk(b.fn.All(), func(ir.Stmt) {}, func(e ir.Expr) {
		var x ir.Expr
		switch e := e.(type) {
		case *ir.Call:
			x = e.Args[0]
		case *ir.Binary:
			if e.Op.Comparison() {
				x = e.X
			}
		}
		if r, ok := x.(*ir.Ref); ok {
			b.receivers[r.Var] = true
		}
	})
	b.ownership()
}

// A local owns values that would not outlive it.
func (b *body) ownership() {
	for changed := true; changed; {
		changed = false
		mark := func(set map[*ir.Var]bool, v *ir.Var) {
			if !set[v] {
				set[v], changed = true, true
			}
		}
		give := func(v *ir.Var, value ir.Expr) {
			if value == nil || isCopy(v.Type) {
				return
			}
			if _, ok := selfChoice(v, value); !ok && !b.borrowable(value) {
				mark(b.ownedVars, v)
			}
		}
		ir.Walk(b.fn.All(), func(s ir.Stmt) {
			switch s := s.(type) {
			case *ir.Let:
				give(s.Var, s.Value)
			case *ir.Assign:
				give(s.Var, s.Value)
			case *ir.LetResults:
				for _, v := range s.Vars {
					if v != nil && !isCopy(v.Type) {
						mark(b.ownedVars, v)
					}
				}
			case *ir.NewList:
				mark(b.ownedVars, s.Var)
			case *ir.ForEach:
				if s.Item != nil && !isCopy(s.Item.Type) && !b.borrowable(s.List) {
					mark(b.pinned, s.Item)
				}
			}
		}, func(ir.Expr) {})
	}
}

// A reference to e lives through the function.
func (b *body) borrowable(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const:
		return true
	case *ir.Ref:
		return !b.ownedVars[e.Var] && !b.pinned[e.Var]
	case *ir.Select:
		return b.borrowable(e.X)
	case *ir.At:
		return b.borrowable(e.X)
	case *ir.CheckedAt:
		return b.borrowable(e.X)
	case *ir.Lookup:
		return b.borrowable(e.X)
	case *ir.Cond:
		return b.borrowable(e.Then) && b.borrowable(e.Else)
	case *ir.Convert:
		return e.To == ir.Bytes && b.borrowable(e.X)
	}
	return false
}
