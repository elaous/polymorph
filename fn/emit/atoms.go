package emit

import (
	"regexp/syntax"
	"slices"
	"unicode"

	"github.com/elaous/polymorph/fn/ir"
)

const (
	surrogateMin = 0xd800
	surrogateMax = 0xdfff
)

// Atom is a code point set repeated Min to Max times.
type Atom struct {
	// Ranges holds inclusive low and high pairs, without surrogates.
	Ranges []rune
	Min    int
	// Max is -1 when unbounded.
	Max int
	// Wide sets reach surrogates or code points above them in UTF-16.
	Wide bool
}

// Atoms splits a portable pattern, which has no groups or alternation.
func Atoms(pattern string) []Atom {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		panic("emit: pattern " + err.Error())
	}
	var out []Atom
	var add func(re *syntax.Regexp, low, high int)
	add = func(re *syntax.Regexp, low, high int) {
		set := func(ranges []rune) {
			out = append(out, Atom{withoutSurrogates(ranges), low, high, wide(ranges)})
		}
		switch re.Op {
		case syntax.OpEmptyMatch:
		case syntax.OpConcat:
			for _, sub := range re.Sub {
				add(sub, low, high)
			}
		case syntax.OpLiteral:
			for _, r := range re.Rune {
				set(folded(r, re.Flags&syntax.FoldCase != 0))
			}
		case syntax.OpCharClass:
			set(re.Rune)
		case syntax.OpNoMatch:
			set(nil)
		case syntax.OpAnyChar:
			set([]rune{0, unicode.MaxRune})
		case syntax.OpAnyCharNotNL:
			set([]rune{0, '\n' - 1, '\n' + 1, unicode.MaxRune})
		case syntax.OpStar:
			add(re.Sub[0], 0, -1)
		case syntax.OpPlus:
			add(re.Sub[0], 1, -1)
		case syntax.OpQuest:
			add(re.Sub[0], 0, 1)
		case syntax.OpRepeat:
			add(re.Sub[0], re.Min, re.Max)
		default:
			panic("emit: pattern operator " + re.Op.String())
		}
	}
	add(re, 1, 1)
	return out
}

// folded lists the cases of r; the parser folds classes like [Aa].
func folded(r rune, fold bool) []rune {
	cases := []rune{r}
	if fold {
		for c := unicode.SimpleFold(r); c != r; c = unicode.SimpleFold(c) {
			cases = append(cases, c)
		}
	}
	slices.Sort(cases)
	var out []rune
	for _, c := range cases {
		out = append(out, c, c)
	}
	return out
}

func withoutSurrogates(ranges []rune) []rune {
	var out []rune
	for i := 0; i < len(ranges); i += 2 {
		low, high := ranges[i], ranges[i+1]
		if low < surrogateMin {
			out = append(out, low, min(high, surrogateMin-1))
		}
		if high > surrogateMax {
			out = append(out, max(low, surrogateMax+1), high)
		}
	}
	return out
}

// Excluded returns the ranges outside a, when they are fewer.
func (a Atom) Excluded() ([]rune, bool) {
	var out []rune
	next := rune(0)
	for i := 0; i < len(a.Ranges); i += 2 {
		if a.Ranges[i] > next {
			out = append(out, next, a.Ranges[i]-1)
		}
		next = a.Ranges[i+1] + 1
	}
	if next <= unicode.MaxRune {
		out = append(out, next, unicode.MaxRune)
	}
	out = withoutSurrogates(out)
	return out, len(out) < len(a.Ranges)
}

func wide(ranges []rune) bool {
	for i := 0; i < len(ranges); i += 2 {
		if ranges[i+1] > 0xffff || ranges[i] <= surrogateMax && ranges[i+1] >= surrogateMin {
			return true
		}
	}
	return false
}

// Appended returns what a chain of concatenations adds to v.
func Appended(x ir.Expr, v *ir.Var) ([]ir.Expr, bool) {
	if v.Type.Kind != ir.String && v.Type.Kind != ir.Bytes {
		return nil, false
	}
	var parts []ir.Expr
	var flatten func(x ir.Expr)
	flatten = func(x ir.Expr) {
		if b, ok := x.(*ir.Binary); ok && b.Op == ir.Add && b.Type().Kind == v.Type.Kind {
			flatten(b.X)
			flatten(b.Y)
			return
		}
		parts = append(parts, x)
	}
	flatten(x)
	reads := func(e ir.Expr) bool {
		found := false
		ir.Walk([]ir.Stmt{&ir.Return{Value: e}}, func(ir.Stmt) {}, func(e ir.Expr) {
			r, ok := e.(*ir.Ref)
			found = found || ok && r.Var == v
		})
		return found
	}
	first, ok := parts[0].(*ir.Ref)
	if !ok || first.Var != v || len(parts) < 2 || slices.ContainsFunc(parts[1:], reads) {
		return nil, false
	}
	return parts[1:], true
}

// Joined lists the parts of a chain of list additions.
func Joined(e *ir.Binary) []ir.Expr {
	var parts []ir.Expr
	for _, x := range []ir.Expr{e.X, e.Y} {
		if sum, ok := x.(*ir.Binary); ok && sum.Op == ir.Add {
			parts = append(parts, Joined(sum)...)
			continue
		}
		parts = append(parts, x)
	}
	return parts
}

// Uncloned skips a copy that a concatenation makes anyway.
func Uncloned(x ir.Expr) ir.Expr {
	if c, ok := x.(*ir.Clone); ok {
		return c.X
	}
	return x
}

// Computed reports whether a require message of the file is computed.
func Computed(f *ir.File) bool {
	return slices.ContainsFunc(f.Functions, func(f *ir.Function) bool { return ComputesMessage(f.All()) })
}

// ComputesMessage reports whether the statements compute a failure message.
func ComputesMessage(body []ir.Stmt) bool {
	found := false
	ir.Walk(body, func(s ir.Stmt) {
		fail, ok := s.(*ir.Fail)
		found = found || ok && fail.Text != nil
	}, func(ir.Expr) {})
	return found
}
