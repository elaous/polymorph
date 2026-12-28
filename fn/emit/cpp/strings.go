package cpp

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

var stringHelpers = map[string]helper{
	"strCat": {name: "StrCat", includes: []string{"cstddef", "initializer_list", "string", "string_view"}, source: `std::string StrCat(std::initializer_list<std::string_view> parts) {
  std::size_t size = 0;
  for (std::string_view part : parts) {
    size += part.size();
  }
  std::string out;
  out.reserve(size);
  for (std::string_view part : parts) {
    out.append(part);
  }
  return out;
}
`},
	"split": {name: "Split", includes: []string{"cstddef", "string", "string_view", "vector"}, source: `std::vector<std::string> Split(std::string_view text,
                               std::string_view separator) {
  std::vector<std::string> parts;
  std::size_t start = 0;
  for (std::size_t end = text.find(separator); end != std::string_view::npos;
       end = text.find(separator, start)) {
    parts.emplace_back(text.substr(start, end - start));
    start = end + separator.size();
  }
  parts.emplace_back(text.substr(start));
  return parts;
}
`},
	// Compare whole UTF-8 sequences: a cutset holds code points.
	"stripEnd": {name: "StripEnd", includes: []string{"cstddef", "string", "string_view"}, source: `std::string StripEnd(std::string_view text, std::string_view cutset) {
  while (!text.empty()) {
    std::size_t start = text.size() - 1;
    while (start > 0 && (static_cast<unsigned char>(text[start]) & 0xC0) == 0x80) {
      --start;
    }
    if (cutset.find(text.substr(start)) == std::string_view::npos) {
      break;
    }
    text.remove_suffix(text.size() - start);
  }
  return std::string(text);
}
`},
	"strip": {name: "Strip", needs: []string{"stripEnd"}, includes: []string{"cstddef", "string", "string_view"}, source: `std::string Strip(std::string_view text, std::string_view cutset) {
  while (!text.empty()) {
    std::size_t width = 1;
    while (width < text.size() &&
           (static_cast<unsigned char>(text[width]) & 0xC0) == 0x80) {
      ++width;
    }
    if (cutset.find(text.substr(0, width)) == std::string_view::npos) {
      break;
    }
    text.remove_prefix(width);
  }
  return StripEnd(text, cutset);
}
`},
	"replaceAll": {name: "ReplaceAll", includes: []string{"cstddef", "string", "string_view"}, source: `std::string ReplaceAll(std::string_view text, std::string_view from,
                       std::string_view to) {
  std::string out;
  std::size_t start = 0;
  for (std::size_t end = text.find(from); end != std::string_view::npos;
       end = text.find(from, start)) {
    out.append(text.substr(start, end - start)).append(to);
    start = end + from.size();
  }
  return out.append(text.substr(start));
}
`},
	"lowerAscii": {name: "LowerAscii", includes: []string{"string", "string_view"}, source: `std::string LowerAscii(std::string_view text) {
  std::string out(text);
  for (char& c : out) {
    if (c >= 'A' && c <= 'Z') {
      c = static_cast<char>(c - 'A' + 'a');
    }
  }
  return out;
}
`},
	"matches": {name: "MatchesPattern", includes: []string{"cstddef", "optional", "span", "string_view", "vector"}, source: `// A code point set repeated min to max times.
struct PatternAtom {
  bool (*contains)(char32_t);
  std::size_t min;
  std::size_t max;
};

// Matches the whole text, in time linear in it.
bool MatchesPattern(std::string_view text, std::span<const PatternAtom> atoms) {
  std::vector<char32_t> points;
  for (std::size_t i = 0; i < text.size();) {
    const unsigned lead = static_cast<unsigned char>(text[i]);
    const std::size_t width =
        lead < 0x80 ? 1 : lead < 0xE0 ? 2 : lead < 0xF0 ? 3 : 4;
    char32_t point = width == 1 ? lead : lead & (0x7Fu >> width);
    for (std::size_t j = 1; j < width && i + j < text.size(); ++j) {
      point = (point << 6) | (static_cast<unsigned char>(text[i + j]) & 0x3Fu);
    }
    points.push_back(point);
    i += width;
  }
  std::vector<bool> reached(points.size() + 1, false);
  reached[0] = true;
  for (const PatternAtom& atom : atoms) {
    std::vector<bool> next(reached.size(), false);
    std::size_t run = 0;
    std::optional<std::size_t> latest;
    for (std::size_t end = 0; end < next.size(); ++end) {
      if (end > 0 && !atom.contains(points[end - 1])) {
        run = end;
      }
      if (end >= atom.min && reached[end - atom.min]) {
        latest = end - atom.min;
      }
      next[end] = latest && *latest >= run && end - *latest <= atom.max;
    }
    reached = next;
  }
  return reached[points.size()];
}
`},
}

func init() {
	for key, h := range stringHelpers {
		helpers[key] = h
	}
}

const requirementError = `// what() stops at a NUL; message() does not.
class RequirementError : public std::invalid_argument {
 public:
  explicit RequirementError(const std::string& message)
      : std::invalid_argument(message), message_(message) {}
  std::string message() const { return message_; }

 private:
  std::string message_;
};
`

func (g *generator) declarePatterns() {
	names := emit.NewNamer()
	for _, p := range emit.Patterns(g.file) {
		subject := pascal(p.Subject)
		g.patterns[p.Source] = names.Unique("k" + subject + "Pattern")
	}
}

func charLiteral(r rune) string {
	switch {
	case r == '\'' || r == '\\':
		return `U'\` + string(r) + `'`
	case r < unicode.MaxASCII && unicode.IsPrint(r):
		return "U'" + string(r) + "'"
	}
	return fmt.Sprintf(`U'\x%X'`, r)
}

// atomTest is a lambda that tests membership.
func atomTest(a emit.Atom) string {
	ranges, negated := a.Excluded()
	if !negated {
		ranges = a.Ranges
	}
	if len(ranges) == 0 {
		return fmt.Sprintf("[](char32_t) { return %t; }", negated)
	}
	var parts []string
	for i := 0; i < len(ranges); i += 2 {
		low, high := ranges[i], ranges[i+1]
		var part string
		switch {
		case low == high:
			part = "c == " + charLiteral(low)
		case low == 0:
			part = "c <= " + charLiteral(high)
		case high == unicode.MaxRune:
			part = "c >= " + charLiteral(low)
		default:
			part = "c >= " + charLiteral(low) + " && c <= " + charLiteral(high)
			if len(ranges) > 2 {
				part = "(" + part + ")"
			}
		}
		parts = append(parts, part)
	}
	test := strings.Join(parts, " || ")
	if negated {
		test = "!(" + test + ")"
	}
	return "[](char32_t c) { return " + test + "; }"
}

func (g *generator) patternSource() string {
	var out strings.Builder
	for _, p := range emit.Patterns(g.file) {
		name := g.patterns[p.Source]
		atoms := emit.Atoms(p.Source)
		g.include("span")
		if len(atoms) == 0 {
			fmt.Fprintf(&out, "\nconstexpr std::span<const PatternAtom> %s;\n", name)
			continue
		}
		fmt.Fprintf(&out, "\nconstexpr PatternAtom %s[] = {\n", name)
		for _, a := range atoms {
			most := "static_cast<std::size_t>(-1)"
			if a.Max >= 0 {
				most = fmt.Sprint(a.Max)
			}
			fmt.Fprintf(&out, "    {%s, %d, %s},\n", atomTest(a), a.Min, most)
		}
		out.WriteString("};\n")
	}
	return strings.ReplaceAll(out.String(), "PatternAtom", g.renamed["PatternAtom"])
}

// stringCall renders the functions of the string library.
func (b *body) stringCall(c *ir.Call) (string, int) {
	args := func() string {
		out := make([]string, len(c.Args))
		for i, a := range c.Args {
			out[i] = b.argument(a)
		}
		return strings.Join(out, ", ")
	}
	receiver := func() string {
		x := b.argument(c.Args[0])
		if _, ok := c.Args[0].(*ir.Const); ok && !strings.HasPrefix(x, "std::string_view(") {
			b.include("string_view")
			return "std::string_view(" + x + ")"
		}
		if _, ok := c.Args[0].(*ir.Cond); ok {
			return "(" + x + ")"
		}
		return b.operand(c.Args[0], precAtom)
	}
	method := func(name string) string {
		x := receiver()
		return x + "." + name + "(" + b.argument(c.Args[1]) + ")"
	}
	switch c.Func {
	case ir.StartsWith:
		return method("starts_with"), precAtom
	case ir.EndsWith:
		return method("ends_with"), precAtom
	case ir.Contains:
		b.include("string_view")
		return method("find") + " != std::string_view::npos", precEquality
	case ir.Matches:
		x := b.argument(c.Args[0])
		return b.helper("matches") + "(" + x + ", " + b.patterns[emit.PatternOf(c)] + ")", precAtom
	}
	key := map[string]string{
		ir.Split: "split", ir.Strip: "strip", ir.Rstrip: "stripEnd", ir.Replace: "replaceAll",
		ir.LowerASCII: "lowerAscii",
	}[c.Func]
	name := b.helper(key)
	return name + "(" + args() + ")", precAtom
}

// concatenation joins a chain in one allocation.
func (b *body) concatenation(e *ir.Binary) string {
	var parts []string
	var flatten func(x ir.Expr)
	flatten = func(x ir.Expr) {
		if sum, ok := x.(*ir.Binary); ok && sum.Op == ir.Add && b.hoisted[x] == "" {
			flatten(sum.X)
			flatten(sum.Y)
			return
		}
		parts = append(parts, b.expr(x))
	}
	flatten(e)
	// Braced lists evaluate left to right.
	return b.helper("strCat") + "({" + strings.Join(parts, ", ") + "})"
}

// UsesRequirementError reports whether what() would lose part of a message.
func UsesRequirementError(f *ir.File) bool {
	if emit.Computed(f) {
		return true
	}
	found := false
	for _, fn := range f.Functions {
		ir.Walk(fn.All(), func(s ir.Stmt) {
			fail, ok := s.(*ir.Fail)
			found = found || ok && cutShort(fail)
		}, func(ir.Expr) {})
	}
	return found
}

func cutShort(fail *ir.Fail) bool {
	return fail.Kind == ir.RequireFailed && strings.ContainsRune(fail.Message, 0)
}
