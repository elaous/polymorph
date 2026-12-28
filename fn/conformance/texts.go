package conformance

import (
	"math/rand/v2"
	"regexp/syntax"
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

var stringFunctions = map[string]bool{
	ir.StartsWith: true, ir.EndsWith: true, ir.Contains: true, ir.Matches: true, ir.Split: true, ir.Strip: true,
	ir.Rstrip: true, ir.LowerASCII: true, ir.Replace: true,
}

// texts makes strings near what a function looks for.
type texts struct {
	pieces, separators []string
	patterns           []*syntax.Regexp
}

// textsOf returns nil when fn does not look inside strings.
func textsOf(fn *ir.Function) *texts {
	out := &texts{pieces: []string{"", "a", "b", "Z", "5", " ", "\n", "\r", "é", "日", "😀", "😁", "\u2028", "\ufffd"}}
	found := false
	reached(fn, func(e ir.Expr) {
		switch e := e.(type) {
		case *ir.Call:
			found = found || stringFunctions[e.Func]
			switch e.Func {
			case ir.Split:
				out.separators = append(out.separators, e.Args[1].(*ir.Const).Value.(string))
			case ir.Matches:
				parsed, err := syntax.Parse(emit.PatternOf(e), syntax.Perl)
				if err != nil {
					panic(err)
				}
				out.patterns = append(out.patterns, parsed)
			}
		case *ir.Const:
			if s, ok := e.Value.(string); ok && e.T.Kind == ir.String {
				out.pieces = append(out.pieces, s)
				out.pieces = append(out.pieces, strings.Split(s, "")...)
			}
		}
	})
	if !found {
		return nil
	}
	return out
}

func (t *texts) piece(r *rand.Rand) string { return t.pieces[r.IntN(len(t.pieces))] }

func (t *texts) random(r *rand.Rand) string {
	if len(t.patterns) > 0 && r.IntN(2) == 0 {
		s := sample(r, t.patterns[r.IntN(len(t.patterns))])
		if r.IntN(3) == 0 {
			s += t.piece(r)
		}
		return s
	}
	// Few distinct pieces make repeated separators and long runs.
	parts := []string{t.piece(r), t.piece(r), t.piece(r)}
	if len(t.separators) > 0 {
		parts[0] = t.separators[r.IntN(len(t.separators))]
	}
	var out strings.Builder
	for range r.IntN(8) {
		out.WriteString(parts[r.IntN(len(parts))])
	}
	return out.String()
}

// sample returns a string that the expression matches.
func sample(r *rand.Rand, e *syntax.Regexp) string {
	switch e.Op {
	case syntax.OpLiteral:
		return string(e.Rune)
	case syntax.OpCharClass:
		if len(e.Rune) == 0 {
			return ""
		}
		i := 2 * r.IntN(len(e.Rune)/2)
		c := e.Rune[i] + rune(r.IntN(min(int(e.Rune[i+1]-e.Rune[i]), 300)+1))
		if c >= 0xd800 && c < 0xe000 {
			return "\ue000"
		}
		return string(c)
	case syntax.OpConcat:
		out := ""
		for _, sub := range e.Sub {
			out += sample(r, sub)
		}
		return out
	}
	low, high := e.Min, e.Max
	switch e.Op {
	case syntax.OpStar:
		low, high = 0, -1
	case syntax.OpPlus:
		low, high = 1, -1
	case syntax.OpQuest:
		low, high = 0, 1
	case syntax.OpRepeat:
	case syntax.OpNoMatch, syntax.OpEmptyMatch:
		return ""
	default:
		// Any character, which negated classes can simplify to.
		return "\n"
	}
	if high < 0 {
		high = low + 3
	}
	out := ""
	for range low + r.IntN(high-low+1) {
		out += sample(r, e.Sub[0])
	}
	return out
}
