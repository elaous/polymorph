package csharp

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

var lowerASCII = helper{name: "LowerAscii", source: `private static string $LowerAscii(string text) =>
    string.Create(text.Length, text, static (output, input) =>
    {
        for (var i = 0; i < input.Length; i++)
        {
            var c = input[i];
            output[i] = c is >= 'A' and <= 'Z' ? (char)(c + ('a' - 'A')) : c;
        }
    });`}

func builderAffix(name, offset string) helper {
	return helper{name: name, source: `private static bool $` + name + `(
    global::System.Text.StringBuilder text, string part)
{
    if (part.Length > text.Length)
    {
        return false;
    }
    for (var i = 0; i < part.Length; i++)
    {
        if (text[` + offset + `i] != part[i])
        {
            return false;
        }
    }
    return true;
}`}
}

var (
	builderStarts = builderAffix("BuilderStartsWith", "")
	builderEnds   = builderAffix("BuilderEndsWith", "text.Length - part.Length + ")
)

// String.Trim works on UTF-16 units, so it splits surrogate pairs.
var stripRunes = helper{name: "StripRunes", usings: []string{"System", "System.Text"},
	source: `private static string $StripRunes(string text, string cutset, bool leading)
{
    var start = 0;
    var end = text.Length;
    while (leading && start < end)
    {
        Rune.DecodeFromUtf16(text.AsSpan(start), out var rune, out var width);
        if (!cutset.Contains(rune.ToString(), StringComparison.Ordinal))
        {
            break;
        }
        start += width;
    }
    while (end > start)
    {
        Rune.DecodeLastFromUtf16(text.AsSpan(0, end), out var rune, out var width);
        if (!cutset.Contains(rune.ToString(), StringComparison.Ordinal))
        {
            break;
        }
        end -= width;
    }
    return text[start..end];
}`}

// Regex counts UTF-16 units, so wider sets are matched here.
var matchesPattern = helper{name: "MatchesPattern", usings: []string{"System", "System.Collections.Generic"},
	source: `private static bool $MatchesPattern(
    string text, ReadOnlySpan<(Func<int, bool> Contains, int Min, int Max)> atoms)
{
    var points = new List<int>(text.Length);
    foreach (var rune in text.EnumerateRunes())
    {
        points.Add(rune.Value);
    }
    var reached = new bool[points.Count + 1];
    reached[0] = true;
    foreach (var (contains, min, max) in atoms)
    {
        var next = new bool[reached.Length];
        var run = 0;
        var latest = -1;
        for (var end = 0; end < next.Length; end++)
        {
            if (end > 0 && !contains(points[end - 1]))
            {
                run = end;
            }
            if (end >= min && reached[end - min])
            {
                latest = end - min;
            }
            next[end] = latest >= run && end - latest <= max;
        }
        reached = next;
    }
    return reached[points.Count];
}`}

// exact reports whether Regex gives the reference result.
func exact(source string) bool {
	// Regex cannot read a surrogate pair inside a class.
	astral := strings.ContainsFunc(source, func(r rune) bool { return r > 0xffff })
	return !astral && !slices.ContainsFunc(emit.Atoms(source), func(a emit.Atom) bool { return a.Wide })
}

// declarePatterns names the members a class holds for its expressions.
func (c *class) declarePatterns(taken *emit.Namer) {
	for _, f := range c.file.Functions {
		if f.Service != c.service {
			continue
		}
		ir.Walk(f.All(), func(ir.Stmt) {}, func(e ir.Expr) {
			call, ok := e.(*ir.Call)
			if !ok || call.Func != ir.Matches || c.patterns[emit.PatternOf(call)] != "" {
				return
			}
			source := emit.PatternOf(call)
			for _, p := range emit.Patterns(c.file) {
				if p.Source == source {
					name := taken.Unique(identifier(pascal(p.Subject), "X") + "Pattern")
					c.patterns[source] = name
					c.members[name] = true
					c.used = append(c.used, source)
				}
			}
		})
	}
}

func intLiteral(r rune) string {
	switch {
	case r == '\'' || r == '\\':
		return `'\` + string(r) + `'`
	case r < unicode.MaxASCII && unicode.IsPrint(r):
		return "'" + string(r) + "'"
	}
	return fmt.Sprintf("0x%X", r)
}

// atomTest is a lambda that tests membership.
func atomTest(a emit.Atom) string {
	ranges, negated := a.Excluded()
	if !negated {
		ranges = a.Ranges
	}
	if len(ranges) == 0 {
		return "static _ => " + strconv.FormatBool(negated)
	}
	var parts []string
	for i := 0; i < len(ranges); i += 2 {
		low, high := ranges[i], ranges[i+1]
		if low == high {
			parts = append(parts, intLiteral(low))
			continue
		}
		parts = append(parts, ">= "+intLiteral(low)+" and <= "+intLiteral(high))
	}
	test := strings.Join(parts, " or ")
	if negated {
		test = "not (" + test + ")"
	}
	return "static c => c is " + test
}

func (c *class) patternSource(out *strings.Builder) {
	for _, source := range c.used {
		// A pattern only run incrementally needs no member.
		if !c.matched[source] {
			continue
		}
		name, atoms := c.patterns[source], emit.Atoms(source)
		out.WriteString("\n")
		if exact(source) {
			c.usings["System.Text.RegularExpressions"] = true
			fmt.Fprintf(out, "    [GeneratedRegex(%s, %s.CultureInvariant)]\n",
				quote(`\A`+source+`\z`), c.framework("RegexOptions"))
			fmt.Fprintf(out, "    private static partial %s %s();\n", c.framework("Regex"), name)
			continue
		}
		c.usings["System"] = true
		fmt.Fprintf(out, "    private static readonly (Func<int, bool> Contains, int Min, int Max)[] %s =\n    [\n", name)
		for _, a := range atoms {
			most := "int.MaxValue"
			if a.Max >= 0 {
				most = strconv.Itoa(a.Max)
			}
			fmt.Fprintf(out, "        (%s, %d, %s),\n", atomTest(a), a.Min, most)
		}
		out.WriteString("    ];\n")
	}
}

var library = []string{
	ir.StartsWith, ir.EndsWith, ir.Contains, ir.Matches, ir.Split, ir.Strip, ir.Rstrip, ir.Replace, ir.LowerASCII,
}

func charOrString(s string) string {
	if r := []rune(s); len(r) == 1 && !utf16.IsSurrogate(r[0]) && r[0] <= 0xffff {
		return charArgument(r[0])
	}
	return quote(s)
}

func charArgument(r rune) string {
	if r == '\'' {
		return `'\''`
	}
	q := quote(string(r))
	q = q[1 : len(q)-1]
	if q == `\"` {
		q = `"`
	}
	return "'" + q + "'"
}

// stringCall renders the functions of the string library.
func (b *body) stringCall(c *ir.Call) (string, int) {
	if s, prec, ok := b.answered(c); ok {
		return s, prec
	}
	if c.Func == ir.Matches {
		source := emit.PatternOf(c)
		b.matched[source] = true
		if exact(source) {
			return b.patterns[source] + "().IsMatch(" + b.expr(c.Args[0]) + ")", precAtom
		}
		return b.use(matchesPattern) + "(" + b.expr(c.Args[0]) + ", " + b.patterns[source] + ")", precAtom
	}
	text := func(i int) string { return c.Args[i].(*ir.Const).Value.(string) }
	receiver := func() string { return b.operand(c.Args[0], precAtom) }
	ordinal := func(name string) (string, int) {
		b.usings["System"] = true
		x := receiver()
		return x + "." + name + "(" + b.expr(c.Args[1]) + ", " + b.framework("StringComparison") + ".Ordinal)", precAtom
	}
	switch c.Func {
	case ir.StartsWith:
		if text, ok := b.built(c.Args[0]); ok {
			return b.use(builderStarts) + "(" + text + ", " + b.expr(c.Args[1]) + ")", precAtom
		}
		return ordinal("StartsWith")
	case ir.EndsWith:
		if text, ok := b.built(c.Args[0]); ok {
			return b.use(builderEnds) + "(" + text + ", " + b.expr(c.Args[1]) + ")", precAtom
		}
		return ordinal("EndsWith")
	case ir.Contains:
		x := receiver()
		return x + ".Contains(" + b.expr(c.Args[1]) + ")", precAtom
	case ir.Split:
		return receiver() + ".Split(" + charOrString(text(1)) + ")", precAtom
	case ir.Strip, ir.Rstrip:
		cutset := []rune(text(1))
		if slices.ContainsFunc(cutset, func(r rune) bool { return r > 0xffff }) {
			leading := strconv.FormatBool(c.Func == ir.Strip)
			name := b.use(stripRunes)
			return name + "(" + b.expr(c.Args[0]) + ", " + quote(text(1)) + ", " + leading + ")", precAtom
		}
		method := "Trim"
		if c.Func == ir.Rstrip {
			method = "TrimEnd"
		}
		chars := make([]string, len(cutset))
		for i, r := range cutset {
			chars[i] = charArgument(r)
		}
		return receiver() + "." + method + "(" + strings.Join(chars, ", ") + ")", precAtom
	case ir.Replace:
		return receiver() + ".Replace(" + quote(text(1)) + ", " + quote(text(2)) + ")", precAtom
	}
	name := b.use(lowerASCII)
	return name + "(" + b.expr(c.Args[0]) + ")", precAtom
}

// framework also qualifies a type that a member or declaration hides.
func (c *class) framework(name string) string {
	if c.members[name] || c.declared(name) {
		return qualified(name)
	}
	return c.generator.framework(name)
}
