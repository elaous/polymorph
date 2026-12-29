package lower

import (
	"fmt"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/emit/typescript"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
)

type taken struct {
	language string
	// spell writes a source name as the rule's names are spelled.
	spell func(string) string
	// when limits the rule to files that need it; nil is always.
	when  func(*ir.File) bool
	names []string
}

// Public names that a backend would otherwise rename or fail to compile.
var (
	csharpTypes = []taken{
		{"C#", pascalName, nil, emit.CSharpFramework},
		{"C#", pascalName, with(ir.Sets), []string{"IReadOnlySet", "SortedSet"}},
	}
	takenTypes = slices.Concat(csharpTypes, []taken{
		// A record struct declares members of these names.
		{"C#", pascalName, nil, words("Deconstruct Equals GetHashCode PrintMembers ToString")},
		{"C++", pascalName, with(ir.Streams), []string{"Stream"}},
		{"C++", pascalName, requirementError, []string{"RequirementError"}},
		{"Python", pascalName, nil, words(`ArithmeticError Exception False Final IndexError Iterator LookupError Mapping
			NamedTuple None OverflowError Protocol Sequence True TypeVar UnicodeDecodeError ValueError
			ZeroDivisionError`)},
		{"Python", pascalName, with(ir.Sets), []string{"AbstractSet"}},
		{"Rust", pascalName, nil, emit.RustPrelude},
		{"Rust", pascalName, with(ir.Sets), []string{"BTreeSet"}},
		{"Rust", pascalName, with(ir.Maps), []string{"BTreeMap"}},
		{"Rust", pascalName, with(ir.Streams), []string{"FnOnce", "Iterator"}},
		{"Rust", pascalName, patterned, []string{"Atom"}},
		{"Rust", pascalName, hostFails, []string{"From"}},
		{"Rust", pascalName, extremes, []string{"PartialOrd"}},
		{"TypeScript", pascalName, nil, emit.TypeScriptGlobals},
		{"TypeScript", pascalName, with(ir.Sets), []string{"ReadonlySet", "Set"}},
	})

	pythonMembers = words("bool bytes dataclass dict float int list str")
	takenFields   = []taken{
		{"C#", pascalName, nil, words("Clone Deconstruct Equals GetHashCode PrintMembers ToString")},
		{"C++", snakeName, nil, emit.CppKeywords},
		{"Python", snakeName, nil, slices.Concat(emit.PythonKeywords, pythonMembers)},
		{"Python", snakeName, with(ir.Sets), []string{"set"}},
		{"Rust", snakeName, nil, emit.RustUnraw},
	}
	takenResults = []taken{
		{"C#", pascalName, nil, words("CompareTo Deconstruct Equals GetHashCode Rest ToString")},
		{"C++", snakeName, nil, emit.CppKeywords},
		{"Python", snakeName, nil, slices.Concat(emit.PythonKeywords, pythonMembers, []string{"count", "index"})},
		{"Python", snakeName, with(ir.Sets), []string{"set"}},
	}
	takenFunctions = []taken{
		{"C++", pascalName, with(ir.Streams), []string{"Stream"}},
		{"C++", pascalName, requirementError, []string{"RequirementError"}},
		{"Python", snakeName, nil, slices.Concat(emit.PythonKeywords, emit.PythonReserved)},
		{"Rust", snakeName, nil, slices.Concat(emit.RustUnraw, slices.DeleteFunc(emit.RustHelpers(), streamHelper))},
		{"Rust", snakeName, with(ir.Streams), []string{"started", "until_error"}},
		{"TypeScript", camelName, nil, emit.TypeScriptKeywords},
	}
	// Callers name arguments in C# and Python only.
	takenParams = []taken{
		{"C#", camelName, nil, words("await dynamic nameof nint nuint out var")},
		{"Python", snakeName, nil, slices.Concat(emit.PythonKeywords, emit.PythonReserved)},
	}
	// A function with a host also declares these parameters.
	takenHosted = []taken{
		{"C#", camelName, nil, []string{"cancellationToken", "host"}},
		{"Python", snakeName, nil, []string{"host"}},
	}
	takenMethods = []taken{
		{"Python", snakeName, nil, slices.Concat(emit.PythonKeywords, pythonMembers)},
		{"Python", snakeName, with(ir.Sets), []string{"set"}},
		{"Rust", snakeName, nil, emit.RustUnraw},
		{"TypeScript", camelName, nil, []string{"constructor"}},
	}
	takenMethodParams = []taken{
		{"C#", camelName, nil, []string{"cancellationToken"}},
		{"Python", snakeName, nil, slices.Concat(emit.PythonKeywords, []string{"self"})},
	}
	// C# constants take the PascalCase of their name.
	takenConstants = []taken{{"C#", pascalName, nil, slices.Concat(emit.CSharpFramework,
		words("Equals Finalize GetHashCode GetType MemberwiseClone ReferenceEquals ToString"))}}
	tupleItem = regexp.MustCompile(`^Item[0-9]+$`)
)

func words(s string) []string { return strings.Fields(s) }

func with(feature ir.Feature) func(*ir.File) bool {
	return func(f *ir.File) bool { return slices.Contains(f.Features, feature) }
}

func streamHelper(name string) bool { return name == "started" || name == "until_error" }

func patterned(f *ir.File) bool { return len(emit.Patterns(f)) > 0 }

func hostFails(f *ir.File) bool {
	return slices.ContainsFunc(f.Functions, func(fn *ir.Function) bool {
		return fn.Host != nil && emit.FailsItself(fn)
	})
}

func extremes(f *ir.File) bool {
	found := false
	for _, fn := range f.Functions {
		ir.Walk(fn.All(), func(ir.Stmt) {}, func(e ir.Expr) {
			c, ok := e.(*ir.Call)
			found = found || ok && (c.Func == ir.Least || c.Func == ir.Greatest)
		})
	}
	return found
}

// requirementError reports that C++ declares its RequirementError.
func requirementError(f *ir.File) bool {
	found := emit.Computed(f)
	for _, fn := range f.Functions {
		ir.Walk(fn.All(), func(s ir.Stmt) {
			fail, ok := s.(*ir.Fail)
			found = found || ok && emit.CutShort(fail)
		}, func(ir.Expr) {})
	}
	return found
}

func pascalName(name string) string {
	var out strings.Builder
	for _, w := range emit.Words(name) {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		out.WriteString(string(r))
	}
	return out.String()
}

func camelName(name string) string {
	parts := emit.Words(name)
	if len(parts) == 0 {
		return ""
	}
	return parts[0] + pascalName(strings.Join(parts[1:], "_"))
}

func snakeName(name string) string { return strings.Join(emit.Words(name), "_") }

// languages lists the targets whose rules take name.
func languages(out *ir.File, rules []taken, name string) []string {
	var found []string
	for _, r := range rules {
		// when walks the whole file, so test names first.
		if slices.Contains(r.names, r.spell(name)) && (r.when == nil || r.when(out)) && !slices.Contains(found, r.language) {
			found = append(found, r.language)
		}
	}
	slices.Sort(found)
	return found
}

// message returns "" when no language takes the name.
func message(kind, name string, found []string) string {
	if len(found) == 0 {
		return ""
	}
	list := found[len(found)-1]
	if len(found) > 1 {
		list = strings.Join(found[:len(found)-1], ", ") + " and " + list
	}
	return fmt.Sprintf("%s %s clashes with a built-in name in %s; rename it", kind, name, list)
}

func clash(out *ir.File, rules []taken, kind, name string) string {
	return message(kind, name, languages(out, rules, name))
}

// clashes rejects public names that a target cannot keep.
func clashes(f *load.File, out *ir.File) load.Problems {
	var problems load.Problems
	file := func(owner, message string) {
		if message != "" {
			problems = append(problems, load.Problem{File: f.Source, Message: owner + message})
		}
	}
	file("", packageClash(out))
	for _, m := range out.Messages {
		if m.Results {
			continue
		}
		name := pascalName(m.Name)
		file("", clash(out, takenTypes, "type", m.Name))
		for _, h := range out.Hosts {
			if name == "I"+pascalName(h.Service)+"Host" {
				file("", fmt.Sprintf("type %s clashes with the C# interface of host %s; rename it", m.Name, h.Service))
			}
		}
		for _, field := range m.Fields {
			file(m.Name+": ", clash(out, takenFields, "field", field.Name))
			if pascalName(field.Name) == name {
				file(m.Name+": ", fmt.Sprintf("field %s clashes with its struct's name in C#; rename it", field.Name))
			}
		}
	}
	hostClashes(out, file)

	var services []string
	service := func(name string) {
		if !slices.Contains(services, name) {
			services = append(services, name)
			file("", clash(out, csharpTypes, "service", name))
		}
	}
	helpers := typescript.HelperClashes(out)
	for i, fn := range out.Functions {
		if fn.Private {
			continue
		}
		at := func(message string) {
			if message != "" {
				problems = append(problems, f.Functions[i].Problem(load.Position{}, message))
			}
		}
		service(fn.Service)
		found := languages(out, takenFunctions, fn.Name)
		if slices.Contains(helpers, fn) && !slices.Contains(found, "TypeScript") {
			found = append(found, "TypeScript")
		}
		at(message("function", fn.Name, found))
		for _, p := range fn.Params {
			found := languages(out, takenParams, p.Name)
			if fn.Host != nil {
				found = append(found, languages(out, takenHosted, p.Name)...)
				slices.Sort(found)
				found = slices.Compact(found)
			}
			at(message("parameter", p.Name, found))
		}
		for _, called := range emit.Calls(fn.All()) {
			for _, p := range fn.Params {
				if !called.Private && snakeName(called.Name) == snakeName(p.Name) {
					at(fmt.Sprintf("parameter %s clashes with a function it calls in Python; rename it", p.Name))
				}
			}
		}
		if m := fn.Result.Message; m != nil && m.Results {
			for _, field := range m.Fields {
				found := languages(out, takenResults, field.Name)
				if tupleItem.MatchString(pascalName(field.Name)) {
					found = append([]string{"C#"}, found...)
				}
				at(message("result", field.Name, found))
			}
		}
	}
	for i, c := range f.Constants {
		if !c.Constant.Private {
			service(c.Constant.Service)
			if message := clash(out, takenConstants, "constant", c.Constant.Name); message != "" {
				problems = append(problems, f.Constants[i].Problem(load.Position{}, message))
			}
		}
	}
	return problems
}

func hostClashes(out *ir.File, file func(owner, message string)) {
	for _, h := range out.Hosts {
		for _, m := range h.Methods {
			owner := h.Service + "." + m.Name + ": "
			file(h.Service+": ", clash(out, takenMethods, "host method", m.Name))
			// C++ members hide the types of the namespace.
			name := pascalName(m.Name)
			if name == pascalName(h.Service)+"Host" || slices.ContainsFunc(out.Messages, func(t *ir.Message) bool {
				return !t.Results && pascalName(t.Name) == name
			}) {
				file(h.Service+": ", fmt.Sprintf("host method %s clashes with a type name in C++; rename it", m.Name))
			}
			for _, p := range m.Params {
				file(owner, clash(out, takenMethodParams, "parameter", p.Name))
			}
		}
	}
}

// packageClash finds a package or module name that would be renamed.
func packageClash(out *ir.File) string {
	var found []string
	kind, name := "package", out.Package
	if name != "" && slices.ContainsFunc(strings.Split(name, "."), func(s string) bool {
		return slices.Contains(emit.CppKeywords, s)
	}) {
		found = append(found, "C++")
	}
	if name == "" {
		kind, name = "file", out.Base()
	}
	joined := strings.Map(func(r rune) rune {
		if r == '.' || r == '_' {
			return -1
		}
		return unicode.ToLower(r)
	}, name)
	if token.IsKeyword(joined) || joined == "main" {
		found = append(found, "Go")
	}
	python := func(s string) bool { return slices.Contains(emit.PythonKeywords, strings.ReplaceAll(s, ".", "_")) }
	if out.Package != "" && python(out.Package) {
		found = append(found, "Python")
	}
	if text := message(kind, name, found); text != "" {
		return text
	}
	if python(out.Base()) {
		return message("file", out.Base(), []string{"Python"})
	}
	return ""
}
