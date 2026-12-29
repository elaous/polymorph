package rust

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

const patternHelper = `/// A character set repeated min to max times.
type Atom = (fn(char) -> bool, usize, usize);

/// Whether the atoms match the whole text, in time linear in it.
fn matches_pattern(text: &str, atoms: &[Atom]) -> bool {
    let chars: Vec<char> = text.chars().collect();
    let mut reached = vec![false; chars.len() + 1];
    reached[0] = true;
    for &(contains, min, max) in atoms {
        let mut next = vec![false; reached.len()];
        let mut run = 0;
        let mut latest = None;
        for (end, out) in next.iter_mut().enumerate() {
            if end > 0 && !contains(chars[end - 1]) {
                run = end;
            }
            if end >= min && reached[end - min] {
                latest = Some(end - min);
            }
            *out = latest.is_some_and(|start| start >= run && end - start <= max);
        }
        reached = next;
    }
    reached[chars.len()]
}`

func (g *generator) declarePatterns() {
	names := emit.NewNamer()
	for _, c := range g.consts {
		names.Unique(c)
	}
	for _, p := range emit.Patterns(g.file) {
		name := strings.ToUpper(emit.Snake(p.Subject))
		if name == "" || name[0] >= '0' && name[0] <= '9' {
			name = "TEXT"
		}
		g.patterns[p.Source] = names.Unique(name + "_PATTERN")
	}
}

func (g *generator) patternSource() string {
	var out strings.Builder
	for _, p := range emit.Patterns(g.file) {
		atoms := emit.Atoms(p.Source)
		// Tables keep one atom per line.
		out.WriteString("\n#[rustfmt::skip]\n")
		if slices.ContainsFunc(atoms, asciiClass) {
			out.WriteString("#[allow(clippy::manual_is_ascii_check)]\n")
		}
		name := g.patterns[p.Source]
		if len(atoms) == 0 {
			fmt.Fprintf(&out, "const %s: &[Atom] = &[];\n", name)
			continue
		}
		fmt.Fprintf(&out, "const %s: &[Atom] = &[\n", name)
		for _, a := range atoms {
			most := "usize::MAX"
			if a.Max >= 0 {
				most = strconv.Itoa(a.Max)
			}
			fmt.Fprintf(&out, "    (%s, %d, %s),\n", atomTest(a), a.Min, most)
		}
		out.WriteString("];\n")
	}
	return out.String()
}

func asciiClass(a emit.Atom) bool {
	for i := 0; i < len(a.Ranges); i += 2 {
		switch [2]rune{a.Ranges[i], a.Ranges[i+1]} {
		case [2]rune{'a', 'z'}, [2]rune{'A', 'Z'}, [2]rune{'0', '9'}, [2]rune{'a', 'f'}, [2]rune{'A', 'F'}:
			return true
		}
	}
	return false
}

func charLiteral(r rune) string {
	switch {
	case r == '\n':
		return `'\n'`
	case r == '\t':
		return `'\t'`
	case r == '\r':
		return `'\r'`
	case r == '\'' || r == '\\':
		return `'\` + string(r) + `'`
	case r == '"':
		return `'"'`
	case r < unicode.MaxASCII && unicode.IsPrint(r):
		return "'" + string(r) + "'"
	}
	return fmt.Sprintf(`'\u{%x}'`, r)
}

// atomTest is a closure that tests membership.
func atomTest(a emit.Atom) string {
	ranges, negated := a.Excluded()
	if !negated {
		ranges = a.Ranges
	}
	switch {
	case len(ranges) == 0:
		return "|_| " + strconv.FormatBool(negated)
	case len(ranges) == 2 && ranges[0] == ranges[1]:
		op := " == "
		if negated {
			op = " != "
		}
		return "|c| c" + op + charLiteral(ranges[0])
	}
	var parts []string
	for i := 0; i < len(ranges); i += 2 {
		part := charLiteral(ranges[i])
		if ranges[i+1] != ranges[i] {
			dots := "..="
			part += dots + charLiteral(ranges[i+1])
		}
		parts = append(parts, part)
	}
	test := "matches!(c, " + strings.Join(parts, " | ") + ")"
	if negated {
		test = "!" + test
	}
	return "|c| " + test
}

// stringCall renders the functions of the string library.
func (b *body) stringCall(c *ir.Call) (*node, form) {
	subject, held := b.natural(c.Args[0])
	x := receiver(subject)
	text := func(i int) string { return c.Args[i].(*ir.Const).Value.(string) }
	// A single character is a char pattern.
	pattern := func(s string) *node {
		if r := []rune(s); len(r) == 1 {
			return leaf(charLiteral(r[0]))
		}
		return leaf(quote(s))
	}
	switch c.Func {
	case ir.StartsWith:
		return method(x, "starts_with", b.substring(c.Args[1])), scalar
	case ir.EndsWith:
		return method(x, "ends_with", b.substring(c.Args[1])), scalar
	case ir.Contains:
		return method(x, "contains", b.substring(c.Args[1])), scalar
	case ir.Matches:
		b.helpers["matches_pattern"] = true
		return callOf("matches_pattern", b.coerced(c.Args[0]), leaf(b.patterns[emit.PatternOf(c)])), scalar
	case ir.Split:
		parts := method(method(x, "split", pattern(text(1))), "map", leaf("str::to_string"))
		return method(parts, "collect::<Vec<_>>"), temp
	case ir.Strip, ir.Rstrip:
		name := "trim_matches"
		if c.Func == ir.Rstrip {
			name = "trim_end_matches"
		}
		var set []string
		for _, r := range text(1) {
			set = append(set, charLiteral(r))
		}
		cutset := set[0]
		if len(set) > 1 {
			cutset = "[" + strings.Join(set, ", ") + "]"
		}
		trimmed := method(x, name, leaf(cutset))
		// A slice of a temporary cannot outlive it.
		if held == temp {
			return method(trimmed, "to_string"), temp
		}
		return trimmed, ref
	case ir.Replace:
		return method(x, "replace", pattern(text(1)), leaf(quote(text(2)))), temp
	}
	return method(x, "to_ascii_lowercase"), temp
}

// substring is a &str or &String argument.
func (b *body) substring(e ir.Expr) *node {
	if c, ok := e.(*ir.Const); ok {
		if r := []rune(c.Value.(string)); len(r) == 1 {
			return leaf(charLiteral(r[0]))
		}
	}
	return b.coerced(e)
}

var stringLibrary = []string{
	ir.StartsWith, ir.EndsWith, ir.Contains, ir.Matches, ir.Split, ir.Strip, ir.Rstrip, ir.Replace, ir.LowerASCII,
}
