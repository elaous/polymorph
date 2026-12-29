package csharp

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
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
	// parts follow the accumulator in what is read.
	parts []ir.Expr
	// text reads the content, without search state.
	text, lowered bool
}

// viewOf matches v plus parts, or that in lower case.
func viewOf(e ir.Expr, v *ir.Var) (parts []ir.Expr, lowered, ok bool) {
	x := unlowered(e)
	head, parts := chain(x)
	ok = isRef(head, v) && !slices.ContainsFunc(parts, func(p ir.Expr) bool { return reads(p, v) })
	return parts, x != e, ok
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

// inert reports whether evaluating the parts cannot fail.
func inert(parts []ir.Expr) bool {
	return !slices.ContainsFunc(parts, func(p ir.Expr) bool {
		switch p.(type) {
		case *ir.Ref, *ir.Const:
			return false
		}
		return true
	})
}

// comparison matches a view of v on either side.
func comparison(e *ir.Binary, v *ir.Var) (parts []ir.Expr, lowered, swapped bool, other ir.Expr, ok bool) {
	if !e.Op.Comparison() {
		return
	}
	if parts, lowered, ok = viewOf(e.X, v); ok && !reads(e.Y, v) {
		return parts, lowered, false, e.Y, true
	}
	parts, lowered, ok = viewOf(e.Y, v)
	// The other side must still be evaluated first.
	return parts, lowered, true, e.X, ok && !reads(e.X, v) && inert(parts)
}

func readOf(e ir.Expr, v *ir.Var) (read, bool) {
	if b, ok := e.(*ir.Binary); ok && v.Type.Kind == ir.Bytes {
		parts, _, _, other, ok := comparison(b, v)
		if !ok || len(parts) == 0 {
			return read{}, false
		}
		return read{text: true, parts: parts, operands: []ir.Expr{other}}, true
	}
	if v.Type.Kind != ir.String {
		return read{}, false
	}
	state := func(kind watchKind, arg string, parts []ir.Expr, lowered bool, operands ...ir.Expr) (read, bool) {
		w := &watch{kind, arg, lowered}
		return read{state: w, parts: parts, lowered: lowered, operands: operands}, true
	}
	content := func(parts []ir.Expr, lowered bool, operand ir.Expr) (read, bool) {
		if lowered {
			return state(watchLower, "", parts, true, operand)
		}
		return read{text: true, parts: parts, operands: []ir.Expr{operand}}, true
	}
	switch e := e.(type) {
	case *ir.Binary:
		parts, lowered, _, other, ok := comparison(e, v)
		// Plain equality is the builder's own.
		if !ok || !lowered && len(parts) == 0 && (e.Op == ir.Eq || e.Op == ir.Ne) {
			break
		}
		return content(parts, lowered, other)
	case *ir.Call:
		if len(e.Args) == 0 {
			break
		}
		parts, lowered, ok := viewOf(e.Args[0], v)
		if !ok {
			break
		}
		switch e.Func {
		case ir.StartsWith, ir.EndsWith:
			if !lowered && len(parts) == 0 {
				break
			}
			return content(parts, lowered, e.Args[1])
		case ir.Contains:
			if c, constant := e.Args[1].(*ir.Const); constant && c.Value != "" {
				return state(watchFind, c.Value.(string), parts, lowered)
			}
			return state(watchSearch, "", parts, lowered, e.Args[1])
		case ir.Matches:
			return state(watchMatch, emit.PatternOf(e), parts, lowered)
		}
	case *ir.Len:
		if c, ok := e.X.(*ir.Call); ok && c.Func == ir.Split {
			if parts, lowered, ok := viewOf(c.Args[0], v); ok {
				return state(watchFind, c.Args[1].(*ir.Const).Value.(string), parts, lowered)
			}
		}
	case *ir.RuneCount:
		c, ok := e.X.(*ir.Call)
		if !ok || len(c.Args) == 0 {
			break
		}
		parts, lowered, ok := viewOf(c.Args[0], v)
		if !ok || c.Func == ir.LowerASCII {
			// Lowering keeps the count.
			parts, _, ok = viewOf(c, v)
			return read{count: true, operands: parts}, ok
		}
		switch c.Func {
		case ir.Replace:
			r, _ := state(watchFind, c.Args[1].(*ir.Const).Value.(string), parts, lowered)
			r.count = true
			return r, true
		case ir.Strip, ir.Rstrip:
			return state(watchMargins, c.Args[1].(*ir.Const).Value.(string), parts, lowered)
		}
	}
	return read{}, false
}

// watches lists the state that loop needs for v, in order of use.
func watches(loop ir.Stmt, v *ir.Var) []watch {
	var out []watch
	var visit func(e ir.Expr)
	visit = func(e ir.Expr) {
		if r, ok := readOf(e, v); ok && r.state != nil {
			need := []watch{*r.state}
			// The joined text ends in a copy kept in lower case.
			if r.lowered && len(r.parts) > 0 && (r.state.kind == watchSearch || r.state.kind == watchFind) {
				need = append(need, watch{kind: watchLower, lowered: true})
			}
			for _, w := range need {
				if !slices.Contains(out, w) {
					out = append(out, w)
				}
			}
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
	for v := range b.builders {
		r, ok := readOf(e, v)
		if !ok || r.state == nil && !r.text {
			continue
		}
		if len(r.parts) > 0 {
			s, prec := b.joinedRead(e, v, r)
			return s, prec, true
		}
		if r.text || r.state.kind == watchLower {
			// Builders answer the rest themselves.
			if binary, ok := e.(*ir.Binary); ok && binary.Op != ir.Eq && binary.Op != ir.Ne {
				s, prec := b.joinedRead(e, v, r)
				return s, prec, true
			}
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
			s, prec := b.sized(e, v, r, name)
			return s, prec, true
		}
	}
	return "", 0, false
}

// sized is the size of a stripped or replaced view.
func (b *body) sized(e *ir.RuneCount, v *ir.Var, r read, state string) (string, int) {
	c := e.X.(*ir.Call)
	if c.Func == ir.Strip {
		return state + ".Stripped", precAtom
	}
	if c.Func == ir.Rstrip {
		return state + ".StrippedEnd", precAtom
	}
	total, prec := b.counts[v], precAtom
	if len(r.parts) > 0 {
		total, _ = b.size(c.Args[0])
		prec = precAdd
	}
	change := utf8.RuneCountInString(c.Args[2].(*ir.Const).Value.(string)) - utf8.RuneCountInString(r.state.arg)
	switch {
	case change == 0:
		return total, prec
	case change < 0:
		return total + " - " + state + ".Count * " + strconv.Itoa(-change), precAdd
	}
	return total + " + " + state + ".Count * " + strconv.Itoa(change), precAdd
}

// joinedRead reads an accumulator plus parts without joining them.
func (b *body) joinedRead(e ir.Expr, v *ir.Var, r read) (string, int) {
	bytes := v.Type.Kind == ir.Bytes
	texts := make([]string, len(r.parts))
	for i, p := range r.parts {
		if bytes {
			texts[i] = b.value(p, repArray)
			continue
		}
		texts[i] = b.lowered(b.expr(p), r.lowered)
	}
	builder := b.builders[v]
	if r.lowered {
		builder = b.watched[v][watch{kind: watchLower, lowered: true}]
	}
	parts := "new string[] { " + strings.Join(texts, ", ") + " }"
	if bytes {
		parts = "new byte[][] { " + strings.Join(texts, ", ") + " }"
		builder += ".WrittenSpan"
	}
	var state string
	if r.state != nil && r.state.kind != watchLower {
		state = b.watched[v][*r.state]
	}
	with := func() string { return state + ".With(" + strings.Join(texts, ", ") + ")" }
	switch e := e.(type) {
	case *ir.Len:
		return with() + ".Count + 1", precAdd
	case *ir.RuneCount:
		return b.sized(e, v, r, with())
	case *ir.Call:
		call := func(h helper, first ...string) (string, int) {
			name := b.use(h)
			args := append(first, builder, parts, b.expr(e.Args[1]))
			return name + "(" + strings.Join(args, ", ") + ")", precAtom
		}
		switch e.Func {
		case ir.StartsWith:
			return call(partsStart)
		case ir.EndsWith:
			return call(partsEnd)
		case ir.Contains:
			if r.state.kind == watchSearch {
				return call(partsContain, state)
			}
			b.usings["System"] = true
			keep := strconv.Itoa(len(utf16.Encode([]rune(r.state.arg))) - 1)
			return state + ".Count > 0 || " + b.use(partsSuffix) + "(" + builder + ", " + parts + ", " + keep + ")" +
				".Contains(" + b.expr(e.Args[1]) + ", " + b.framework("StringComparison") + ".Ordinal)", precOr
		}
		return with() + ".IsMatch()", precAtom
	}
	binary := e.(*ir.Binary)
	_, _, swapped, other, _ := comparison(binary, v)
	equals, compare := partsEqual, partsCompare
	if bytes {
		equals, compare = bytesEqual, bytesCompare
	}
	args := "(" + builder + ", " + parts + ", " + b.expr(other) + ")"
	switch binary.Op {
	case ir.Eq:
		return b.use(equals) + args, precAtom
	case ir.Ne:
		return "!" + b.use(equals) + args, precUnary
	}
	op := binary.Op
	if swapped {
		op = map[ir.BinaryOp]ir.BinaryOp{ir.Lt: ir.Gt, ir.Gt: ir.Lt, ir.Le: ir.Ge, ir.Ge: ir.Le}[op]
	}
	return b.use(compare) + args + " " + operators[op].text + " 0", operators[op].prec
}
