package golang

import (
	"go/token"
	"slices"
	"strings"
	"unicode"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

var predeclared = strings.Fields(`any append bool byte cap clear close comparable complex complex64 complex128
	copy delete error false float32 float64 imag int int8 int16 int32 int64 iota len make max min new nil
	panic print println real recover rune string true uint uint8 uint16 uint32 uint64 uintptr
	break case chan const continue default defer else fallthrough for func go goto if import interface
	map package range return select struct switch type var _ init main
	bytes cmp errors maps math slices utf8 err`)

var helperNames = strings.Fields(`addInt subInt mulInt divInt remInt negInt absInt addUint subUint mulUint
	divUint remUint convert toInt8 toInt16 toInt32 toInt64 toUint8 toUint16 toUint32 toUint64 decode concat join sortedKeys toSet
	at lookup hasKey rangeLen least greatest orZero ref lowerASCII signed unsigned integer
	errOverflow errDivisionByZero errModulusByZero errIndex errKey errDuplicate errRange errConversion errNaN errUTF8`)

// privateReserved are imports and the fixed parameters of host calls.
var privateReserved = strings.Fields(`context ctx host iter regexp strings`)

var initialisms = map[string]string{"api": "API", "id": "ID", "url": "URL", "uri": "URI", "http": "HTTP", "json": "JSON"}

func camel(name string, exported bool) string {
	var out strings.Builder
	for i, w := range emit.Words(name) {
		if i == 0 && !exported {
			out.WriteString(w)
			continue
		}
		if up, ok := initialisms[w]; ok {
			out.WriteString(up)
			continue
		}
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		out.WriteString(string(r))
	}
	s := out.String()
	if s == "" || unicode.IsDigit([]rune(s)[0]) {
		if exported {
			return "X" + s
		}
		return "x" + s
	}
	return s
}

func packageName(pkg, base string) string {
	name := pkg
	if name == "" {
		name = base
	}
	name = strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return unicode.ToLower(r)
		}
		return -1
	}, name)
	if name == "" || unicode.IsDigit(rune(name[0])) || token.IsKeyword(name) || name == "main" {
		name = "pkg" + name
	}
	return name
}

func (g *generator) declareNames() {
	// Private functions are unexported, so they share the lower-case names.
	top := emit.NewNamer(slices.Concat(helperNames, predeclared, privateReserved, nativePackages(g.file))...)
	for _, m := range g.file.Messages {
		if m.Results {
			continue
		}
		g.types[m] = top.Unique(camel(m.Name, true))
		fields := emit.NewNamer()
		for _, f := range m.Fields {
			g.fields[f] = fields.Unique(camel(f.Name, true))
		}
	}
	count := map[string]int{}
	for _, f := range g.file.Functions {
		count[camel(f.Name, true)]++
	}
	for _, f := range g.file.Functions {
		name := camel(f.Name, true)
		if count[name] > 1 {
			name = camel(f.Service, true) + name
		}
		if f.Private {
			name = camel(f.Name, false)
		}
		g.funcs[f] = top.Unique(name)
	}
	for _, c := range g.file.Constants {
		g.consts[c] = top.Unique(camel(c.Name, !c.Private))
	}
	for _, f := range g.file.Functions {
		if _, ok := f.Natives["go"]; ok {
			g.blocks[f] = top.Unique(camel(f.Name, false) + "Native")
		}
	}
	for _, p := range emit.Patterns(g.file) {
		g.patterns[p.Source] = top.Unique(camel(p.Subject, false) + "Pattern")
		g.packages = []string{"regexp"}
	}
	if slices.Contains(g.file.Features, ir.Streams) {
		g.packages = append(g.packages, "iter")
	}
	if usesText(g.file) {
		g.packages = append(g.packages, "strings")
	}
	for _, h := range g.file.Hosts {
		g.hosts[h] = top.Unique(camel(h.Service, true) + "Host")
		methods := emit.NewNamer()
		for _, m := range h.Methods {
			g.methods[m] = methods.Unique(camel(m.Name, true))
		}
	}
	for _, h := range emit.Natives(g.file, "go") {
		g.natives[h] = top.Unique(camel(h.Service, true) + "Native")
	}
}

func (g *generator) namer() *emit.Namer {
	if g.reserved != nil {
		return g.reserved.Fork()
	}
	reserved := append(append(g.packages[:len(g.packages):len(g.packages)], predeclared...), helperNames...)
	for _, n := range g.patterns {
		reserved = append(reserved, n)
	}
	for _, n := range g.consts {
		reserved = append(reserved, n)
	}
	for _, n := range g.types {
		reserved = append(reserved, n)
	}
	for _, n := range g.funcs {
		reserved = append(reserved, n)
	}
	for _, n := range g.hosts {
		reserved = append(reserved, n)
	}
	for _, n := range g.blocks {
		reserved = append(reserved, n)
	}
	g.reserved = emit.NewNamer(reserved...)
	return g.reserved.Fork()
}

// FunctionNames returns the Go name of each function of the file, in order.
func FunctionNames(file *ir.File) []string {
	g := newGenerator(file)
	names := make([]string, len(file.Functions))
	for i, f := range file.Functions {
		names[i] = g.funcs[f]
	}
	return names
}

// usesText reports whether names must leave the strings package free.
func usesText(file *ir.File) bool {
	found := emit.Computed(file)
	for _, f := range file.Functions {
		ir.Walk(f.All(), func(ir.Stmt) {}, func(e ir.Expr) {
			switch e := e.(type) {
			case *ir.FuncCall:
				found = true
			case *ir.Call:
				found = found || !strings.HasPrefix(e.Func, "math.")
			case *ir.Binary:
				found = found || e.Op == ir.Add && e.Type().Kind == ir.String
			}
		})
	}
	return found
}
