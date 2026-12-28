package python

import (
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

var keywords = set(`False None True and as assert async await break class continue def del elif else
	except finally for from global if import in is lambda nonlocal not or pass raise return try while
	with yield _`)

// reserved holds what generated code or a reader takes for granted.
var reserved = set(`abs all any bin bool bytearray bytes chr complex dict dir divmod enumerate eval exec
	filter float format hash hex id input int isinstance iter len list map max memoryview min next object
	oct open ord pow print range repr reversed round set slice sorted str sum super tuple type vars zip
	ArithmeticError Exception IndexError LookupError OverflowError UnicodeDecodeError ValueError ZeroDivisionError
	ctypes math operator re dataclass AbstractSet Iterator Mapping Sequence TypeVar Protocol Final NamedTuple`)

var fieldReserved = set(`bool bytes dict float int list str dataclass Mapping Sequence`)

// A NamedTuple field cannot replace a tuple method.
var tupleReserved = set(`bool bytes dict float int list str dataclass Mapping Sequence count index`)

func set(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

func snake(name string) string {
	s := strings.Join(emit.Words(name), "_")
	if s == "" || unicode.IsDigit([]rune(s)[0]) {
		return "x" + s
	}
	return s
}

func pascal(name string) string {
	var out strings.Builder
	for _, w := range emit.Words(name) {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		out.WriteString(string(r))
	}
	return out.String()
}

// escape adds the trailing underscore of PEP 8 to a taken name.
func escape(name string, taken ...map[string]bool) string {
	for _, t := range taken {
		if t[name] {
			return name + "_"
		}
	}
	return name
}

func moduleName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
			return r
		}
		return '_'
	}, name)
	if name == "" || unicode.IsDigit(rune(name[0])) {
		name = "_" + name
	}
	return escape(name, keywords)
}

func (g *generator) declareNames() {
	members, results := fieldReserved, tupleReserved
	// A member named set would shadow the builtin in hints.
	if slices.Contains(g.file.Features, ir.Sets) {
		members, results = maps.Clone(members), maps.Clone(results)
		members["set"], results["set"] = true, true
	}
	top := emit.NewNamer()
	for _, m := range g.file.Messages {
		g.types[m] = top.Unique(escape(pascal(m.Name), keywords, reserved))
		fields := emit.NewNamer()
		for _, f := range m.Fields {
			reserved := members
			if m.Results {
				reserved = results
			}
			g.fields[f] = fields.Unique(escape(snake(f.Name), keywords, reserved))
		}
	}
	count := map[string]int{}
	for _, f := range g.file.Functions {
		count[snake(f.Name)]++
	}
	// Private functions share the underscore names of the helpers.
	for _, name := range helperNames() {
		top.Unique(name)
	}
	for _, f := range g.file.Functions {
		name := snake(f.Name)
		if count[name] > 1 {
			name = snake(f.Service) + "_" + name
		}
		if f.Private {
			g.funcs[f] = top.Unique("_" + snake(f.Name))
			continue
		}
		g.funcs[f] = top.Unique(escape(name, keywords, reserved))
	}
	for _, c := range g.file.Constants {
		if c.Private {
			g.consts[c] = top.Unique("_" + c.Name)
			continue
		}
		g.consts[c] = top.Unique(escape(c.Name, keywords, reserved))
	}
	for _, p := range emit.Patterns(g.file) {
		g.patterns[p.Source] = top.Unique("_" + strings.ToUpper(snake(p.Subject)) + "_PATTERN")
	}
	for _, h := range g.file.Hosts {
		g.hosts[h] = top.Unique(escape(pascal(h.Service)+"Host", keywords, reserved))
		methods := emit.NewNamer()
		for _, m := range h.Methods {
			g.methods[m] = methods.Unique(escape(snake(m.Name), keywords, members))
		}
	}
}

// FunctionNames returns the Python name of each function of the file, in order.
func FunctionNames(file *ir.File) []string {
	g := newGenerator(file)
	names := make([]string, len(file.Functions))
	for i, f := range file.Functions {
		names[i] = g.funcs[f]
	}
	return names
}

// ClassNames returns the Python class of each message of the file.
func ClassNames(file *ir.File) map[*ir.Message]string { return newGenerator(file).types }
