package lower

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
)

type taken struct {
	language string
	// feature limits the rule to files that use it.
	feature ir.Feature
	names   []string
}

// Public names that a backend would otherwise rename.
var (
	takenTypes = []taken{
		{"C#", "", []string{"IEnumerable", "KeyNotFoundException", "ReadOnlyMemory"}},
		{"C#", ir.Sets, []string{"IReadOnlySet", "SortedSet"}},
		{"C++", ir.Streams, []string{"Stream"}},
		{"Python", ir.Sets, []string{"AbstractSet"}},
		{"Python", "", []string{"Final", "Iterator", "LookupError", "Mapping", "NamedTuple"}},
		{"Rust", ir.Sets, []string{"BTreeSet"}},
		{"Rust", ir.Maps, []string{"BTreeMap"}},
		{"Rust", ir.Streams, []string{"FnOnce", "Iterator"}},
		{"TypeScript", ir.Sets, []string{"ReadonlySet", "Set"}},
		{"TypeScript", "", []string{"Generator", "Map", "ReadonlyMap"}},
	}
	takenFields    = []taken{{"Python", "", []string{"dict"}}}
	takenFunctions = []taken{{"Rust", ir.Streams, []string{"started", "until_error"}}}
	takenResults   = []taken{
		{"C#", "", []string{"CompareTo", "Deconstruct", "Equals", "GetHashCode", "Rest", "ToString"}},
		{"C++", "", strings.Fields(`alignas alignof and and_eq asm auto bitand bitor bool break case catch char
			char8_t char16_t char32_t class compl concept const consteval constexpr constinit const_cast continue
			co_await co_return co_yield decltype default delete do double dynamic_cast else enum explicit export
			extern false float for friend goto if inline int long mutable namespace new noexcept not not_eq nullptr
			operator or or_eq private protected public register reinterpret_cast requires return short signed sizeof
			static static_assert static_cast struct switch template this thread_local throw true try typedef typeid
			typename union unsigned using virtual void volatile wchar_t while xor xor_eq
			std assert errno offsetof stdin stdout stderr main`)},
		{"Python", "", strings.Fields(`and as assert async await break class continue def del elif else except
			finally for from global if import in is lambda nonlocal not or pass raise return try while with yield
			bool bytes count dict float index int list str`)},
		{"Python", ir.Sets, []string{"set"}},
	}
	// C# constants take the PascalCase of their name.
	takenConstants = []taken{{"C#", "", []string{
		"ArgumentException", "ArgumentOutOfRangeException", "ArithmeticException", "ArrayBufferWriter",
		"CancellationToken", "DecoderFallbackException", "DivideByZeroException", "Encoding", "Equals", "Finalize",
		"Func", "GeneratedRegex", "GetHashCode", "GetType", "IBinaryInteger", "IEnumerable", "IMinMaxValue",
		"INumber", "IReadOnlyList", "IndexOutOfRangeException", "InvalidOperationException",
		"KeyNotFoundException", "List", "Math", "MathF", "MemberwiseClone", "OverflowException", "ReadOnlyMemory",
		"ReadOnlySpan", "ReferenceEquals", "Regex", "RegexOptions", "Rune", "StringBuilder", "StringComparison",
		"System", "Task", "ToString", "Utf8",
	}}}
	tupleItem = regexp.MustCompile(`^Item[0-9]+$`)
)

func pascalName(name string) string {
	var out strings.Builder
	for _, w := range emit.Words(name) {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		out.WriteString(string(r))
	}
	return out.String()
}

func snakeName(name string) string { return strings.Join(emit.Words(name), "_") }

// clash returns the message for a taken name, or "".
func clash(out *ir.File, rules []taken, kind, name, written string) string {
	var languages []string
	for _, r := range rules {
		if (r.feature == "" || slices.Contains(out.Features, r.feature)) && slices.Contains(r.names, written) {
			languages = append(languages, r.language)
		}
	}
	if kind == "result" && tupleItem.MatchString(written) {
		languages = append([]string{"C#"}, languages...)
	}
	if len(languages) == 0 {
		return ""
	}
	return fmt.Sprintf("%s %s clashes with a built-in name in %s; rename it", kind, name, strings.Join(languages, " and "))
}

// clashes rejects public names that a target cannot keep.
func clashes(f *load.File, out *ir.File) load.Problems {
	var problems load.Problems
	file := func(message string) {
		if message != "" {
			problems = append(problems, load.Problem{File: f.Source, Message: message})
		}
	}
	for _, m := range out.Messages {
		if m.Results {
			continue
		}
		file(clash(out, takenTypes, "type", m.Name, pascalName(m.Name)))
		for _, field := range m.Fields {
			if message := clash(out, takenFields, "field", field.Name, snakeName(field.Name)); message != "" {
				file(m.Name + ": " + message)
			}
		}
	}
	var services []string
	for i, fn := range out.Functions {
		if fn.Private {
			continue
		}
		at := func(message string) {
			if message != "" {
				problems = append(problems, f.Functions[i].Problem(load.Position{}, message))
			}
		}
		if !slices.Contains(services, fn.Service) {
			services = append(services, fn.Service)
			file(clash(out, takenTypes[:1], "service", fn.Service, pascalName(fn.Service)))
		}
		at(clash(out, takenFunctions, "function", fn.Name, snakeName(fn.Name)))
		if m := fn.Result.Message; m != nil && m.Results {
			for _, field := range m.Fields {
				written := snakeName(field.Name)
				// C# rules match the PascalCase spelling.
				message := clash(out, takenResults[1:], "result", field.Name, written)
				if message == "" {
					message = clash(out, takenResults[:1], "result", field.Name, pascalName(field.Name))
				}
				at(message)
			}
		}
	}
	for i, c := range f.Constants {
		if !c.Constant.Private {
			if message := clash(out, takenConstants, "constant", c.Constant.Name, pascalName(c.Constant.Name)); message != "" {
				problems = append(problems, f.Constants[i].Problem(load.Position{}, message))
			}
		}
	}
	return problems
}
