package csharp

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

type watchKind int

const (
	// lowered copies are compared; the others keep search state.
	watchLower watchKind = iota
	watchSearch
	watchFind
	watchMatch
	watchMargins
)

// watch is state that each append to an accumulator updates.
type watch struct {
	kind    watchKind
	arg     string
	lowered bool
}

var watchNames = [...]string{"Lower", "Search", "Find", "Match", "Margins"}

// read is how a loop reads an accumulator without copying it.
type read struct {
	state *watch
	// count asks for the code point count.
	count    bool
	operands []ir.Expr
}

// viewOf matches v, or v in lower case.
func viewOf(e ir.Expr, v *ir.Var) (lowered, ok bool) {
	x := unlowered(e)
	return x != e, isRef(x, v)
}

// unlowered strips lowerAscii calls; repeating it changes nothing.
func unlowered(e ir.Expr) ir.Expr {
	for {
		c, ok := e.(*ir.Call)
		if !ok || c.Func != ir.LowerASCII {
			return e
		}
		e = c.Args[0]
	}
}

func readOf(e ir.Expr, v *ir.Var) (read, bool) {
	if v.Type.Kind != ir.String {
		return read{}, false
	}
	state := func(kind watchKind, arg string, lowered bool, operands ...ir.Expr) (read, bool) {
		return read{state: &watch{kind, arg, lowered}, operands: operands}, true
	}
	copied := func(x ir.Expr, operands ...ir.Expr) (read, bool) {
		if lowered, ok := viewOf(x, v); ok && lowered {
			return state(watchLower, "", true, operands...)
		}
		return read{}, false
	}
	switch e := e.(type) {
	case *ir.Binary:
		if e.Op != ir.Eq && e.Op != ir.Ne {
			break
		}
		if r, ok := copied(e.X, e.Y); ok && !reads(e.Y, v) {
			return r, true
		}
		if r, ok := copied(e.Y, e.X); ok && !reads(e.X, v) {
			return r, true
		}
	case *ir.Call:
		switch e.Func {
		case ir.StartsWith, ir.EndsWith:
			return copied(e.Args[0], e.Args[1])
		case ir.Contains:
			lowered, ok := viewOf(e.Args[0], v)
			if !ok {
				break
			}
			if c, constant := e.Args[1].(*ir.Const); constant && c.Value != "" {
				return state(watchFind, c.Value.(string), lowered)
			}
			return state(watchSearch, "", lowered, e.Args[1])
		case ir.Matches:
			if lowered, ok := viewOf(e.Args[0], v); ok {
				return state(watchMatch, emit.PatternOf(e), lowered)
			}
		}
	case *ir.Len:
		if c, ok := e.X.(*ir.Call); ok && c.Func == ir.Split {
			if lowered, ok := viewOf(c.Args[0], v); ok {
				return state(watchFind, c.Args[1].(*ir.Const).Value.(string), lowered)
			}
		}
	case *ir.RuneCount:
		c, ok := e.X.(*ir.Call)
		if !ok || len(c.Args) == 0 {
			break
		}
		lowered, ok := viewOf(c.Args[0], v)
		if !ok {
			// Lowering keeps the count.
			_, ok = viewOf(c, v)
			return read{count: true}, ok
		}
		switch c.Func {
		case ir.Replace:
			r, _ := state(watchFind, c.Args[1].(*ir.Const).Value.(string), lowered)
			r.count = true
			return r, true
		case ir.Strip, ir.Rstrip:
			return state(watchMargins, c.Args[1].(*ir.Const).Value.(string), lowered)
		case ir.LowerASCII:
			return read{count: true}, true
		}
	}
	return read{}, false
}

// watches lists the state that loop needs for v, in order of use.
func watches(loop ir.Stmt, v *ir.Var) []watch {
	var out []watch
	var visit func(e ir.Expr)
	visit = func(e ir.Expr) {
		if r, ok := readOf(e, v); ok && r.state != nil && !slices.Contains(out, *r.state) {
			out = append(out, *r.state)
		}
		for _, o := range ir.Operands(e) {
			visit(o)
		}
	}
	ir.Walk([]ir.Stmt{loop}, func(s ir.Stmt) {
		for _, e := range ir.Exprs(s) {
			visit(e)
		}
	}, func(ir.Expr) {})
	return out
}

func (b *body) startWatch(v *ir.Var, w watch) {
	name := b.unique(strings.TrimPrefix(b.vars[v], "@") + watchNames[w.kind])
	if b.watched[v] == nil {
		b.watched[v] = map[watch]string{}
	}
	b.watched[v][w] = name
	seed := b.lowered(b.vars[v], w.lowered)
	var made string
	switch w.kind {
	case watchLower:
		b.usings["System.Text"] = true
		b.line("var %s = new %s(%s);", name, b.framework("StringBuilder"), seed)
		return
	case watchSearch:
		made = b.use(textSearch) + "()"
	case watchFind:
		made = b.use(occurrences) + "(" + quote(w.arg) + ")"
	case watchMargins:
		made = b.use(margins) + "(" + quote(w.arg) + ")"
	case watchMatch:
		made = b.use(patternRun) + "(" + steps(w.arg) + ")"
	}
	b.line("var %s = new %s;", name, made)
	b.line("%s.Append(%s);", name, seed)
}

func (b *body) lowered(text string, lowered bool) string {
	if !lowered {
		return text
	}
	return b.use(lowerASCII) + "(" + text + ")"
}

// feed passes appended texts to the state kept for v.
func (b *body) feed(v *ir.Var, texts []string) {
	var order []watch
	for w := range b.watched[v] {
		order = append(order, w)
	}
	slices.SortFunc(order, func(x, y watch) int {
		return strings.Compare(b.watched[v][x], b.watched[v][y])
	})
	for _, w := range order {
		for _, text := range texts {
			b.line("%s.Append(%s);", b.watched[v][w], b.lowered(text, w.lowered))
		}
	}
}

// steps writes a pattern as {min, max, low, high, ...} per atom.
func steps(pattern string) string {
	var atoms []string
	for _, a := range emit.Atoms(pattern) {
		values := []string{strconv.Itoa(a.Min), strconv.Itoa(a.Max)}
		for _, r := range a.Ranges {
			values = append(values, strconv.Itoa(int(r)))
		}
		atoms = append(atoms, "new[] { "+strings.Join(values, ", ")+" }")
	}
	if len(atoms) == 0 {
		return "new int[0][]"
	}
	return "new int[][] { " + strings.Join(atoms, ", ") + " }"
}

// answered renders a read that the state of an accumulator answers.
func (b *body) answered(e ir.Expr) (string, int, bool) {
	for v := range b.watched {
		r, ok := readOf(e, v)
		if !ok || r.state == nil || r.state.kind == watchLower {
			continue
		}
		name := b.watched[v][*r.state]
		switch e := e.(type) {
		case *ir.Call:
			switch r.state.kind {
			case watchSearch:
				return name + ".Contains(" + b.expr(e.Args[1]) + ")", precAtom, true
			case watchFind:
				return name + ".Count > 0", precRelational, true
			}
			return name + ".IsMatch()", precAtom, true
		case *ir.Len:
			return name + ".Count + 1", precAdd, true
		case *ir.RuneCount:
			c := e.X.(*ir.Call)
			if c.Func == ir.Strip {
				return name + ".Stripped", precAtom, true
			}
			if c.Func == ir.Rstrip {
				return name + ".StrippedEnd", precAtom, true
			}
			change := utf8.RuneCountInString(c.Args[2].(*ir.Const).Value.(string)) - utf8.RuneCountInString(r.state.arg)
			switch {
			case change == 0:
				return b.counts[v], precAtom, true
			case change < 0:
				return b.counts[v] + " - " + name + ".Count * " + strconv.Itoa(-change), precAdd, true
			}
			return b.counts[v] + " + " + name + ".Count * " + strconv.Itoa(change), precAdd, true
		}
	}
	return "", 0, false
}
