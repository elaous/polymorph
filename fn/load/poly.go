package load

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/types"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/syntax"
)

const polyExt = ".poly"

var reserved = words("as break const continue else false for function if import in let loop",
	"namespace null package return true var void while")

// reservedHere are not CEL words; .proto still takes them.
var reservedHere = words("await case catch defer guard match mut switch throw try yield")

var reservedFunctions = words("list set")

var unreadable = words("in true false null")

func words(lists ...string) map[string]bool {
	out := map[string]bool{}
	for _, list := range lists {
		for _, word := range strings.Fields(list) {
			out[word] = true
		}
	}
	return out
}

// plain is how names compare: no language keeps them apart otherwise.
func plain(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "_", ""))
}

// globals are the names CEL calls without a receiver.
var globals = sync.OnceValue(func() map[string]bool {
	out := words("has reduce")
	env, err := cel.NewEnv(baseOptions()...)
	if err != nil {
		panic(err)
	}
	for name, function := range env.Functions() {
		for _, overload := range function.OverloadDecls() {
			if !overload.IsMemberFunction() {
				out[name] = true
			}
		}
	}
	return out
})

func called(name string) bool { return globals()[name] }

type polyFile struct {
	name string
	tree *syntax.File
	// visible holds the structs of the file and of its imports.
	visible map[string]*polyStruct
	imports []*polyFile
	loading bool
}

type polyStruct struct {
	decl    *syntax.Struct
	file    *polyFile
	message *ir.Message
	active  bool
}

type polyFunction struct {
	*Function
	decl  *syntax.Function
	file  *polyFile
	hosts map[*ir.HostService]bool
}

type polyLoader struct {
	*loader
	roots []string
	read  map[string]*polyFile
	// opened holds the parsed files in the order read.
	opened  []*polyFile
	structs map[string]*polyStruct
	// visible caches visibleMessages by file.
	visible map[*polyFile]map[string]*ir.Message
	emitted map[*ir.Message]bool
}

func (p *polyLoader) fail(file string, at syntax.Pos, format string, args ...any) {
	p.loader.add(Problem{file, at.Line, at.Column, fmt.Sprintf(format, args...)})
}

// loadPoly is Load for .poly files, given in sorted order.
func loadPoly(dir string, names []string) (*File, error) {
	p := &polyLoader{
		emitted: map[*ir.Message]bool{},
		loader: &loader{
			file: &File{Source: strings.Join(names, ", "), Name: strings.TrimSuffix(names[0], filepath.Ext(names[0]))},
		},
		roots:   []string{dir, "."},
		read:    map[string]*polyFile{},
		structs: map[string]*polyStruct{},
		visible: map[*polyFile]map[string]*ir.Message{},
	}
	var inputs []*polyFile
	for _, name := range names {
		f, err := p.open(name, filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		if f != nil {
			inputs = append(inputs, f)
		}
	}
	if len(p.file.Problems) > 0 {
		return nil, p.file.Problems
	}
	p.file.Package = inputs[0].tree.Package
	if len(inputs) > 1 {
		for _, f := range inputs {
			if f.tree.Package != p.file.Package {
				return nil, Problems{{File: f.name, Message: "files compiled together must share one package"}}
			}
		}
		p.file.Name = packageSegment(p.file.Package)
	}
	p.records(inputs)
	constants := p.constants(inputs)
	functions := p.declarations(inputs)
	if len(p.file.Problems) == 0 {
		// One index for each file keeps lookups linear.
		indexes := map[*polyFile]map[string]*Constant{}
		for _, fn := range functions {
			fn.Constants = constants[fn.file]
			if indexes[fn.file] == nil {
				indexes[fn.file] = make(map[string]*Constant, len(fn.Constants))
				for _, c := range fn.Constants {
					indexes[fn.file][c.Name] = c
				}
			}
			fn.named = indexes[fn.file]
			p.define(fn)
		}
		p.reach(functions)
		p.unused(functions, constants)
	}
	for _, fn := range functions {
		p.file.Functions = append(p.file.Functions, fn.Function)
		if m := fn.Result.Message; m != nil && m.Results {
			for _, field := range m.Fields {
				p.emit(element(field.Type).Message)
			}
			p.file.Messages = append(p.file.Messages, m)
		}
	}
	if len(p.file.Problems) == 0 {
		p.collisions(functions)
	}
	p.nativeImports()
	written := slices.ContainsFunc(p.file.Hosts, func(h *ir.HostService) bool { return h.Natives != nil })
	if len(functions) == 0 && len(p.file.Constants) == 0 && !written && len(p.file.Problems) == 0 {
		p.loader.add(Problem{File: inputs[0].name, Message: "the files declare no function"})
	}
	if len(p.file.Problems) > 0 {
		return nil, p.file.Problems
	}
	return p.file, nil
}

// nativeImports gathers the imports of function blocks.
func (p *polyLoader) nativeImports() {
	blocks := map[string]bool{}
	for _, fn := range p.file.Functions {
		for language := range fn.Natives {
			blocks[language] = true
		}
	}
	for _, f := range p.opened {
		for _, b := range f.tree.NativeImports {
			if !blocks[b.Lang] {
				p.fail(f.name, b.Pos, "no function has a %s block; a host's imports go inside the host", b.Lang)
			}
			if p.file.NativeImports == nil {
				p.file.NativeImports = map[string][]ir.Code{}
			}
			p.file.NativeImports[b.Lang] = append(p.file.NativeImports[b.Lang], nativeCode(f.name, b))
		}
	}
}

// functionBlocks gathers the blocks of a function by language.
func (p *polyLoader) functionBlocks(f *polyFile, decl *syntax.Function) map[string]ir.Code {
	if len(decl.Blocks) == 0 {
		return nil
	}
	fail := func(at syntax.Pos, what string) {
		p.fail(f.name, at, "%s: a function with native blocks cannot %s", decl.Name, what)
	}
	if decl.Stream {
		fail(decl.Pos, "return a stream")
	}
	if decl.Results != nil {
		fail(decl.Pos, "name its results")
	}
	for _, s := range decl.Statements {
		if s.Name != "" || s.Bindings != nil {
			fail(s.Pos, "use let")
		}
	}
	out := map[string]ir.Code{}
	for _, b := range decl.Blocks {
		out[b.Lang] = nativeCode(f.name, b)
	}
	return out
}

func nativeCode(file string, b *syntax.Block) ir.Code {
	return ir.Code{Text: b.Code, File: file, Line: b.Start.Line, Column: b.Start.Column}
}

// natives gathers the blocks of a host by language.
func natives(file string, h *syntax.Host, methods map[*syntax.Signature]*ir.HostMethod) map[string]*ir.Native {
	var out map[string]*ir.Native
	of := func(language string) *ir.Native {
		if out == nil {
			out = map[string]*ir.Native{}
		}
		if out[language] == nil {
			out[language] = &ir.Native{Bodies: map[*ir.HostMethod]ir.Code{}}
		}
		return out[language]
	}
	for _, m := range h.Methods {
		for _, b := range m.Blocks {
			of(b.Lang).Bodies[methods[m]] = nativeCode(file, b)
		}
	}
	for _, c := range h.Clients {
		of(c.Lang).Client = ir.Code{Text: c.Type, File: file, Line: c.Pos.Line, Column: c.Pos.Column}
	}
	for _, b := range h.Imports {
		of(b.Lang).Imports = append(of(b.Lang).Imports, nativeCode(file, b))
	}
	return out
}

// open parses a file and what it imports, once.
func (p *polyLoader) open(name, path string) (*polyFile, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if f, ok := p.read[path]; ok {
		return f, nil
	}
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	tree, err := syntax.Parse(string(source))
	var errs syntax.Errors
	if errors.As(err, &errs) {
		for _, e := range errs {
			p.loader.add(Problem{name, e.Line, e.Column, e.Message})
		}
		p.read[path] = nil
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f := &polyFile{name: name, tree: tree, visible: map[string]*polyStruct{}, loading: true}
	p.read[path] = f
	p.opened = append(p.opened, f)
	defer func() { f.loading = false }()
	for _, s := range tree.Structs {
		if first, ok := p.structs[s.Name]; ok {
			p.fail(name, s.Pos, "%s: a struct of this name is already declared in %s", s.Name, first.file.name)
			continue
		}
		p.structs[s.Name] = &polyStruct{decl: s, file: f}
		f.visible[s.Name] = p.structs[s.Name]
	}
	for _, i := range tree.Imports {
		imported, err := p.follow(f, i)
		if err != nil {
			return nil, err
		}
		if imported != nil {
			f.imports = append(f.imports, imported)
		}
	}
	for _, imported := range f.imports {
		for _, s := range imported.tree.Structs {
			f.visible[s.Name] = p.structs[s.Name]
		}
	}
	return f, nil
}

func (p *polyLoader) follow(from *polyFile, i *syntax.Import) (*polyFile, error) {
	switch {
	case !strings.EqualFold(filepath.Ext(i.Path), polyExt):
		p.fail(from.name, i.Pos, "%s: only .poly files can be imported", i.Path)
		return nil, nil
	case !filepath.IsLocal(i.Path):
		p.fail(from.name, i.Pos, "%s: an import is a relative path without ..", i.Path)
		return nil, nil
	}
	for _, root := range p.roots {
		path, err := filepath.Abs(filepath.Join(root, i.Path))
		if err != nil {
			return nil, err
		}
		if f, ok := p.read[path]; ok {
			if f != nil && f.loading {
				p.fail(from.name, i.Pos, "%s: import cycle", i.Path)
				return nil, nil
			}
			return f, nil
		}
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		return p.open(i.Path, path)
	}
	p.fail(from.name, i.Pos, "%s: file not found", i.Path)
	return nil, nil
}

// records orders structs by first use by a signature, then the unused.
func (p *polyLoader) records(inputs []*polyFile) {
	use := func(f *polyFile, t *syntax.Type) {
		for t.Elem != nil {
			t = t.Elem
		}
		if s := f.visible[t.Name]; s != nil {
			p.emit(p.record(s))
		}
	}
	signature := func(f *polyFile, s *syntax.Signature) {
		for _, param := range s.Params {
			use(f, param.Type)
		}
		if s.Result != nil {
			use(f, s.Result)
		}
		for _, r := range s.Results {
			use(f, r.Type)
		}
	}
	for _, f := range inputs {
		for _, h := range f.tree.Hosts {
			for _, m := range h.Methods {
				signature(f, m)
			}
		}
		for _, fn := range f.tree.Functions {
			signature(f, &fn.Signature)
		}
	}
	for _, f := range inputs {
		for _, s := range f.tree.Structs {
			if found := f.visible[s.Name]; found != nil && found.decl == s {
				p.emit(p.record(found))
			}
		}
	}
	// Imported structs are checked even when nothing uses them.
	for _, f := range p.opened {
		for _, s := range f.tree.Structs {
			if found := f.visible[s.Name]; found != nil && found.decl == s {
				p.record(found)
			}
		}
	}
}

// emit writes a struct out, after the structs it holds.
func (p *polyLoader) emit(m *ir.Message) {
	if m == nil || p.emitted[m] {
		return
	}
	p.emitted[m] = true
	for _, field := range m.Fields {
		p.emit(element(field.Type).Message)
	}
	p.file.Messages = append(p.file.Messages, m)
}

func element(t ir.Type) ir.Type {
	for t.Elem != nil {
		t = *t.Elem
	}
	return t
}

// record builds a struct after the structs it holds.
func (p *polyLoader) record(s *polyStruct) *ir.Message {
	if s.active {
		p.fail(s.file.name, s.decl.Pos, "%s: a struct cannot contain itself", s.decl.Name)
		return nil
	}
	if s.message != nil {
		return s.message
	}
	s.active = true
	defer func() { s.active = false }()
	m := &ir.Message{FullName: p.file.Package + "." + s.decl.Name, Name: s.decl.Name, Doc: s.decl.Doc}
	seen := map[string]bool{}
	for _, f := range s.decl.Fields {
		if seen[plain(f.Name)] {
			p.fail(s.file.name, f.Pos, "%s: field %s is declared twice", s.decl.Name, f.Name)
		}
		seen[plain(f.Name)] = true
		if unreadable[f.Name] {
			p.fail(s.file.name, f.Pos, "%s: a field cannot be named %s, CEL cannot read it", s.decl.Name, f.Name)
		}
		t, ok := p.typeOf(s.file, f.Type)
		if !ok {
			continue
		}
		if f.Optional && (t.Kind == ir.List || t.Kind == ir.Record || t.Kind == ir.Bytes || t.Kind == ir.Map || t.Kind == ir.Set) {
			p.fail(s.file.name, f.Pos, "%s: only a number, bool or string field can be optional", f.Name)
		}
		m.Fields = append(m.Fields, &ir.Field{Name: f.Name, Doc: f.Doc, Type: t, Optional: f.Optional})
	}
	s.message = m
	return m
}

var kinds = map[string]ir.Kind{
	"int8": ir.Int8, "int16": ir.Int16, "int32": ir.Int32, "int64": ir.Int64,
	"uint8": ir.Uint8, "uint16": ir.Uint16, "uint32": ir.Uint32, "uint64": ir.Uint64,
	"float32": ir.Float32, "float64": ir.Float64, "bool": ir.Bool, "string": ir.String, "bytes": ir.Bytes,
}

func (p *polyLoader) typeOf(f *polyFile, t *syntax.Type) (ir.Type, bool) {
	if t.Key != nil {
		key, found := p.typeOf(f, t.Key)
		value, ok := p.typeOf(f, t.Elem)
		return ir.MapOf(key, value), ok && found
	}
	if t.Name == "set" {
		elem, ok := p.typeOf(f, t.Elem)
		return ir.SetOf(elem), ok
	}
	if t.Elem != nil {
		elem, ok := p.typeOf(f, t.Elem)
		return ir.ListOf(elem), ok
	}
	if kind, ok := kinds[t.Name]; ok {
		return ir.Scalar(kind), true
	}
	s := f.visible[t.Name]
	if s == nil {
		p.fail(f.name, t.Pos, "there is no struct %s here", t.Name)
		return ir.Type{}, false
	}
	m := p.record(s)
	if m == nil {
		return ir.Type{}, false
	}
	return ir.RecordOf(m), true
}

func (p *polyLoader) signature(f *polyFile, s *syntax.Signature) (params []Param, result ir.Type, ok bool) {
	ok = true
	seen := map[string]bool{}
	for _, param := range s.Params {
		if seen[param.Name] {
			p.fail(f.name, param.Pos, "%s: parameter %s is declared twice", s.Name, param.Name)
		}
		seen[param.Name] = true
		p.name(f, param.Pos, s.Name, param.Name)
		t, found := p.typeOf(f, param.Type)
		ok = ok && found
		params = append(params, Param{param.Name, t})
	}
	if s.Results == nil {
		result, found := p.typeOf(f, s.Result)
		return params, result, ok && found
	}
	result, found := p.resultType(f, s)
	return params, result, ok && found
}

// resultType builds the message that stands for named results.
func (p *polyLoader) resultType(f *polyFile, s *syntax.Signature) (ir.Type, bool) {
	m := &ir.Message{Name: resultName(s.Name), Results: true}
	ok, seen := true, map[string]bool{}
	var shape []string
	for _, r := range s.Results {
		if seen[plain(r.Name)] {
			p.fail(f.name, r.Pos, "%s: result %s is declared twice", s.Name, r.Name)
			ok = false
		}
		seen[plain(r.Name)] = true
		ok = p.name(f, r.Pos, s.Name, r.Name) && ok
		t, found := p.typeOf(f, r.Type)
		if !found {
			ok = false
			continue
		}
		m.Fields = append(m.Fields, &ir.Field{Name: r.Name, Type: t})
		shape = append(shape, r.Name+": "+p.shown(t))
	}
	// Equal signatures share one CEL type, so calls can be returned.
	m.FullName = "(" + strings.Join(shape, ", ") + ")"
	return ir.RecordOf(m), ok
}

func (p *polyLoader) shown(t ir.Type) string {
	switch t.Kind {
	case ir.List:
		return "list<" + p.shown(*t.Elem) + ">"
	case ir.Set:
		return "set<" + p.shown(*t.Elem) + ">"
	case ir.Map:
		return "map<" + p.shown(*t.Key) + ", " + p.shown(*t.Elem) + ">"
	case ir.Record:
		return t.Message.Name
	}
	return t.Kind.String()
}

// resultName is the type that C++ and Python declare for named results.
func resultName(function string) string {
	var b strings.Builder
	for _, word := range strings.Split(function, "_") {
		if word != "" {
			b.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}
	return b.String() + "Result"
}

// name reports a parameter or let name that is reserved.
func (p *polyLoader) name(f *polyFile, at syntax.Pos, owner, name string) bool {
	switch {
	case reserved[name]:
		p.fail(f.name, at, "%s: %s is a CEL reserved word", owner, name)
	case reservedHere[name]:
		p.fail(f.name, at, "%s: %s is a reserved word", owner, name)
	default:
		return true
	}
	return false
}

// className names the C# class of the functions, as an identifier.
func (p *polyLoader) className(inputs []*polyFile) string {
	name := strings.Map(func(r rune) rune {
		if r < utf8.RuneSelf && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return r
		}
		return '_'
	}, p.file.Name)
	bare := plain(name)
	if bare == "" {
		return "functions"
	}
	if p.declared(inputs, bare) {
		return name + "_functions"
	}
	return name
}

// declared reports a public name that a C# class cannot share.
func (p *polyLoader) declared(inputs []*polyFile, name string) bool {
	for taken := range p.structs {
		if strings.EqualFold(taken, name) {
			return true
		}
	}
	for _, f := range inputs {
		if slices.ContainsFunc(f.tree.Functions, func(fn *syntax.Function) bool { return strings.EqualFold(plain(fn.Name), name) }) ||
			slices.ContainsFunc(f.tree.Constants, func(c *syntax.Constant) bool { return strings.EqualFold(plain(c.Name), name) }) {
			return true
		}
	}
	return false
}

// declarations reads all signatures, so that bodies can call ahead.
func (p *polyLoader) declarations(inputs []*polyFile) []*polyFunction {
	var out []*polyFunction
	names := map[string]string{}
	hosts := map[string]string{}
	claim := func(taken map[string]string, f *polyFile, at syntax.Pos, name string) bool {
		if first, ok := taken[name]; ok {
			p.fail(f.name, at, "%s: this name is already declared in %s", name, first)
			return false
		}
		taken[name] = f.name
		return true
	}
	service := p.className(inputs)
	for _, f := range inputs {
		var methods []*ir.HostMethod
		owner := map[*ir.HostMethod]*ir.HostService{}
		for _, h := range f.tree.Hosts {
			if !claim(hosts, f, h.Pos, h.Name) {
				continue
			}
			host := &ir.HostService{Service: h.Name}
			members := map[string]string{}
			loaded := map[*syntax.Signature]*ir.HostMethod{}
			for _, m := range h.Methods {
				if !claim(names, f, m.Pos, m.Name) || !claim(members, f, m.Pos, plain(m.Name)) {
					continue
				}
				if reserved[m.Name] || called(m.Name) {
					p.fail(f.name, m.Pos, "%s: a host method cannot take the name of a CEL function, macro or reserved word", m.Name)
					continue
				}
				if reservedHere[m.Name] || reservedFunctions[m.Name] {
					p.fail(f.name, m.Pos, "%s: a host method cannot take a reserved word as its name", m.Name)
					continue
				}
				params, result, ok := p.signature(f, m)
				if !ok {
					continue
				}
				method := &ir.HostMethod{Name: m.Name, Doc: m.Doc, Result: result}
				for _, param := range params {
					method.Params = append(method.Params, &ir.Var{Name: param.Name, Type: param.Type})
				}
				host.Methods = append(host.Methods, method)
				methods = append(methods, method)
				owner[method] = host
				loaded[m] = method
			}
			host.Natives = natives(f.name, h, loaded)
			for _, m := range h.Methods {
				if len(h.Clients) > 0 && plain(m.Name) == "client" {
					p.fail(f.name, m.Pos, "%s: a host with a native client cannot have a method with its name", m.Name)
				}
			}
			p.file.Hosts = append(p.file.Hosts, host)
		}
		peers := map[string]*Function{}
		for _, decl := range f.tree.Functions {
			if !claim(names, f, decl.Pos, decl.Name) {
				continue
			}
			if reserved[decl.Name] || called(decl.Name) {
				p.fail(f.name, decl.Pos, "%s: a function cannot take the name of a CEL function, macro or reserved word", decl.Name)
				continue
			}
			if reservedHere[decl.Name] || reservedFunctions[decl.Name] {
				p.fail(f.name, decl.Pos, "%s: a function cannot take a reserved word as its name", decl.Name)
				continue
			}
			params, result, ok := p.signature(f, &decl.Signature)
			if !ok {
				continue
			}
			fn := &polyFunction{decl: decl, file: f, hosts: map[*ir.HostService]bool{}}
			fn.Function = &Function{
				Service: service, Name: decl.Name, Doc: decl.Doc, Private: decl.Private, Params: params, Result: result, Stream: decl.Stream, Peers: peers,
				methods: methods, owner: owner, Natives: p.functionBlocks(f, decl),
				Problem: func(at Position, message string) Problem {
					line, column := at.Line, at.Column
					if line == 0 {
						line, column = decl.Pos.Line, decl.Pos.Column
					}
					return Problem{f.name, line, column, decl.Name + ": " + message}
				},
			}
			peers[decl.Name] = fn.Function
			out = append(out, fn)
		}
	}
	return out
}

// visibleMessages are the structs a file can name, and all they hold.
func (p *polyLoader) visibleMessages(f *polyFile) map[string]*ir.Message {
	out := map[string]*ir.Message{}
	var add func(m *ir.Message)
	add = func(m *ir.Message) {
		if out[m.FullName] != nil {
			return
		}
		out[m.FullName] = m
		for _, field := range m.Fields {
			if held := element(field.Type).Message; held != nil {
				add(held)
			}
		}
	}
	for _, s := range f.visible {
		if m := p.record(s); m != nil {
			add(m)
		}
	}
	return out
}

func (p *polyLoader) define(fn *polyFunction) {
	registry, err := types.NewRegistry()
	if err != nil {
		p.loader.add(fn.Problem(Position{}, err.Error()))
		return
	}
	visible := p.visible[fn.file]
	if visible == nil {
		visible = p.visibleMessages(fn.file)
		p.visible[fn.file] = visible
	}
	messages := visible
	if m := fn.Result.Message; m != nil && m.Results {
		messages = maps.Clone(visible)
		messages[m.FullName] = m
	}
	provide := &provider{Registry: registry, pkg: p.file.Package, messages: messages}
	tree := fn.file.tree
	sources := []string{tree.Text(fn.decl.Body)}
	for _, s := range fn.decl.Statements {
		sources = append(sources, tree.Text(s.Value))
		if s.Message != nil {
			sources = append(sources, tree.Text(*s.Message))
		}
	}
	env, err := newEnv(provide, fn.Function, sources, cel.ParserExpressionSizeLimit(-1))
	if err != nil {
		p.loader.add(fn.Problem(Position{}, err.Error()))
		return
	}
	fn.Env = env
	compile := func(label string, x syntax.Expr, want string) *cel.Ast {
		out := p.compileNamed(fn, env, label, x)
		if out == nil {
			return nil
		}
		if got := out.OutputType().String(); want != "" && got != want && !emptyValue(got, want) {
			shown := strings.ReplaceAll(typeName(got), p.file.Package+".", "")
			expected := strings.ReplaceAll(typeName(want), p.file.Package+".", "")
			p.loader.add(fn.Problem(Position{Line: x.Start.Line, Column: x.Start.Column},
				fmt.Sprintf("%s has type %s, not %s", label, shown, expected)))
			return nil
		}
		p.collectHosts(fn, out)
		if !p.bindings(fn, out) || !p.emitBuilt(fn, provide, out) {
			return nil
		}
		return out
	}
	named := map[string]string{}
	for _, param := range fn.Params {
		named[param.Name] = "parameter"
	}
	let := func(s *syntax.Statement) bool {
		if kind, taken := named[s.Name]; taken {
			p.fail(fn.file.name, s.Pos, "%s: let %s: a %s already has this name", fn.Name, s.Name, kind)
			return false
		}
		if !p.name(fn.file, s.Pos, fn.Name, s.Name) {
			return false
		}
		named[s.Name] = "let"
		value := compile("let "+s.Name, s.Value, "")
		if value == nil {
			return false
		}
		if vague(value.OutputType()) {
			p.fail(fn.file.name, s.Pos, "%s: let %s has no single type", fn.Name, s.Name)
			return false
		}
		next, err := env.Extend(cel.Variable(s.Name, value.OutputType()))
		if err != nil {
			p.fail(fn.file.name, s.Pos, "%s: let %s: %v", fn.Name, s.Name, err)
			return false
		}
		env, fn.Env = next, next
		fn.Statements = append(fn.Statements, Statement{Name: s.Name, Source: tree.Text(s.Value), AST: value})
		return true
	}
	letResults := func(s *syntax.Statement) bool {
		value := compile("let (...)", s.Value, "")
		if value == nil {
			return false
		}
		m := calledResults(fn.Function, value)
		if m == nil {
			p.fail(fn.file.name, s.Pos, "%s: let (...) needs a call to a function with named results", fn.Name)
			return false
		}
		out := Statement{Source: tree.Text(s.Value), AST: value}
		var variables []cel.EnvOption
		taken := map[int]bool{}
		for _, b := range s.Bindings {
			i := slices.IndexFunc(m.Fields, func(f *ir.Field) bool { return f.Name == b.Result })
			switch kind := named[b.Name]; {
			case i < 0:
				p.fail(fn.file.name, b.Pos, "%s: there is no result %s in %s", fn.Name, b.Result, m.FullName)
				return false
			case taken[i]:
				p.fail(fn.file.name, b.Pos, "%s: result %s is bound twice", fn.Name, b.Result)
				return false
			case kind != "":
				p.fail(fn.file.name, b.Pos, "%s: let %s: a %s already has this name", fn.Name, b.Name, kind)
				return false
			case !p.name(fn.file, b.Pos, fn.Name, b.Name):
				return false
			}
			taken[i], named[b.Name] = true, "let"
			out.Bindings = append(out.Bindings, Binding{i, b.Name})
			variables = append(variables, cel.Variable(b.Name, CELType(m.Fields[i].Type)))
		}
		next, err := env.Extend(variables...)
		if err != nil {
			p.fail(fn.file.name, s.Pos, "%s: let (...): %v", fn.Name, err)
			return false
		}
		env, fn.Env = next, next
		fn.Statements = append(fn.Statements, out)
		return true
	}
	requires := 0
	for _, s := range fn.decl.Statements {
		if s.Bindings != nil {
			if !letResults(s) {
				return
			}
			continue
		}
		if s.Name != "" {
			// What follows cannot be checked without the name.
			if !let(s) {
				return
			}
			continue
		}
		requires++
		label := fmt.Sprintf("require %d", requires)
		condition := compile(label, s.Value, cel.BoolType.String())
		if condition == nil {
			continue
		}
		source := tree.Text(s.Value)
		r := Statement{Source: source, AST: condition, Message: "requirement failed: " + source}
		if s.Message != nil {
			text := compile(label+" message_cel", *s.Message, cel.StringType.String())
			if text == nil {
				continue
			}
			if value, ok := literal(text); ok {
				r.Message = value
			} else {
				r.Message, r.MessageAST = "", text
			}
		}
		fn.Statements = append(fn.Statements, r)
	}
	fn.Body = compile("body", fn.decl.Body, CELType(fn.Result).String())
}

// calledResults returns the named results of the peer that a calls.
func calledResults(fn *Function, a *cel.Ast) *ir.Message {
	e := a.NativeRep().Expr()
	if e.Kind() != ast.CallKind || e.AsCall().IsMemberFunction() {
		return nil
	}
	if peer := fn.Peers[e.AsCall().FunctionName()]; peer != nil && peer.Result.Message != nil && peer.Result.Message.Results {
		return peer.Result.Message
	}
	return nil
}

// vague reports a type that CEL left open.
func vague(t *types.Type) bool {
	switch t.Kind() {
	case types.DynKind, types.AnyKind, types.TypeParamKind, types.ErrorKind:
		return true
	}
	return slices.ContainsFunc(t.Parameters(), vague)
}

func literal(a *cel.Ast) (string, bool) {
	e := a.NativeRep().Expr()
	if e.Kind() != ast.LiteralKind {
		return "", false
	}
	s, ok := e.AsLiteral().Value().(string)
	return s, ok
}

// calls are the names an expression calls without a receiver.
func calls(a *cel.Ast) []string {
	var out []string
	root := ast.NavigateAST(a.NativeRep())
	for _, e := range ast.MatchDescendants(root, ast.KindMatcher(ast.CallKind)) {
		if call := e.AsCall(); !call.IsMemberFunction() {
			out = append(out, call.FunctionName())
		}
	}
	return out
}

// bindings rejects reserved loop and cel.bind names.
func (p *polyLoader) bindings(fn *polyFunction, a *cel.Ast) bool {
	ok := true
	root := ast.NavigateAST(a.NativeRep())
	for _, e := range ast.MatchDescendants(root, ast.KindMatcher(ast.ComprehensionKind)) {
		c := e.AsComprehension()
		for _, name := range []string{c.IterVar(), c.IterVar2(), c.AccuVar()} {
			taken := ""
			if reservedHere[name] {
				taken = " is a reserved word"
			}
			if fn.named[name] != nil {
				taken = " is a constant, so it cannot name a loop variable"
			}
			if taken != "" {
				line, column := fn.Locate(a.NativeRep(), e.ID())
				p.loader.add(fn.Problem(Position{Line: line, Column: column}, name+taken))
				ok = false
			}
		}
	}
	return ok
}

// emitBuilt writes out structs that only a body names.
func (p *polyLoader) emitBuilt(fn *polyFunction, provide *provider, a *cel.Ast) bool {
	ok := true
	root := ast.NavigateAST(a.NativeRep())
	for _, e := range ast.MatchDescendants(root, ast.KindMatcher(ast.StructKind)) {
		m, found := provide.message(e.AsStruct().TypeName())
		if !found || m.Results {
			continue
		}
		if fn.file.visible[m.Name] == nil {
			line, column := fn.Locate(a.NativeRep(), e.ID())
			p.loader.add(fn.Problem(Position{Line: line, Column: column},
				fmt.Sprintf("there is no struct %s here", m.Name)))
			ok = false
			continue
		}
		p.emit(m)
	}
	return ok
}

func (p *polyLoader) collectHosts(fn *polyFunction, a *cel.Ast) {
	for _, name := range calls(a) {
		for _, m := range fn.methods {
			if m.Name == name {
				fn.hosts[fn.owner[m]] = true
			}
		}
	}
}

// reach gives each function the one host it calls, itself or through peers.
func (p *polyLoader) reach(functions []*polyFunction) {
	callers := map[*Function][]*polyFunction{}
	for _, fn := range functions {
		if fn.Body == nil {
			continue
		}
		for _, name := range calls(fn.Body) {
			if peer := fn.Peers[name]; peer != nil {
				callers[peer] = append(callers[peer], fn)
			}
		}
	}
	found := map[*polyFunction][]*ir.HostService{}
	for _, h := range p.file.Hosts {
		seen := map[*polyFunction]bool{}
		var queue []*polyFunction
		visit := func(fn *polyFunction) {
			if !seen[fn] {
				seen[fn] = true
				queue = append(queue, fn)
				found[fn] = append(found[fn], h)
			}
		}
		for _, fn := range functions {
			if fn.hosts[h] {
				visit(fn)
			}
		}
		for i := 0; i < len(queue); i++ {
			for _, caller := range callers[queue[i].Function] {
				visit(caller)
			}
		}
	}
	for _, fn := range functions {
		switch hosts := found[fn]; {
		case len(hosts) > 1:
			hosts = p.discovered(fn, functions)
			p.loader.add(fn.Problem(Position{}, fmt.Sprintf("calls two hosts, %s and %s", hosts[0].Service, hosts[1].Service)))
		case len(hosts) == 1:
			fn.Host = hosts[0]
		}
	}
}

// collisions rejects public names that some language cannot keep apart.
func (p *polyLoader) collisions(functions []*polyFunction) {
	taken := map[string]string{}
	claim := func(file string, at syntax.Pos, kind, name string) {
		if first, ok := taken[plain(name)]; ok {
			p.fail(file, at, "%s %s: the same name as %s once case and _ are ignored", kind, name, first)
			return
		}
		taken[plain(name)] = kind + " " + name
	}
	for _, m := range p.file.Messages {
		if m.Results {
			continue
		}
		s := p.structs[m.Name]
		claim(s.file.name, s.decl.Pos, "struct", m.Name)
	}
	for _, f := range p.opened {
		for _, h := range f.tree.Hosts {
			i := slices.IndexFunc(p.file.Hosts, func(host *ir.HostService) bool { return host.Service == h.Name })
			if i < 0 {
				continue
			}
			claim(f.name, h.Pos, "host interface", h.Name+"Host")
			if p.file.Hosts[i].Natives != nil {
				claim(f.name, h.Pos, "host implementation", h.Name+"Native")
				claim(f.name, h.Pos, "host constructor", "New"+h.Name+"Native")
			}
		}
	}
	for _, fn := range functions {
		claim(fn.file.name, fn.decl.Pos, "function", fn.Name)
		if fn.Natives != nil {
			claim(fn.file.name, fn.decl.Pos, "native helper", fn.Name+"Native")
		}
	}
	for _, fn := range functions {
		if m := fn.Result.Message; m != nil && m.Results {
			claim(fn.file.name, fn.decl.Pos, "result type", m.Name)
		}
	}
	for _, c := range p.file.Constants {
		if first, ok := taken[plain(c.Name)]; ok {
			p.loader.add(c.Problem(Position{}, "the same name as "+first+" once case and _ are ignored"))
		}
		taken[plain(c.Name)] = "constant " + c.Name
	}
}

// discovered lists the hosts fn reaches, nearest call first.
func (p *polyLoader) discovered(fn *polyFunction, functions []*polyFunction) []*ir.HostService {
	byFunction := map[*Function]*polyFunction{}
	for _, f := range functions {
		byFunction[f.Function] = f
	}
	var found []*ir.HostService
	seen := map[*polyFunction]bool{}
	var visit func(*polyFunction)
	visit = func(at *polyFunction) {
		if seen[at] {
			return
		}
		seen[at] = true
		for _, h := range p.file.Hosts {
			if at.hosts[h] && !slices.Contains(found, h) {
				found = append(found, h)
			}
		}
		if at.Body == nil {
			return
		}
		for _, name := range calls(at.Body) {
			if peer := at.Peers[name]; peer != nil {
				visit(byFunction[peer])
			}
		}
	}
	visit(fn)
	return found
}

// compileNamed compiles x, reading "(name: value)" as named results.
func (p *polyLoader) compileNamed(fn *polyFunction, env *cel.Env, label string, x syntax.Expr) *cel.Ast {
	tree := fn.file.tree
	text, opens := syntax.Braced(tree.Text(x))
	if len(opens) == 0 {
		return p.compile(fn.Function, env, label, tree.Text(x), originOf(x))
	}
	at := func(line, column int, message string) *cel.Ast {
		p.loader.add(fn.Problem(Position{Label: label, Line: line, Column: column}, message))
		return nil
	}
	m := fn.Result.Message
	switch {
	case m == nil || !m.Results:
		return at(x.Start.Line, x.Start.Column, "(name: value) needs a function with named results")
	case label != "body":
		return at(x.Start.Line, x.Start.Column, "(name: value) can only be the result")
	}
	parsed, issues := env.Parse(text)
	if issues.Err() != nil {
		return p.compile(fn.Function, env, label, text, originOf(x))
	}
	native := parsed.NativeRep()
	tail := map[int64]bool{}
	resultPositions(native.Expr(), tail)
	var problem *cel.Ast
	ok := true
	ast.PostOrderVisit(native.Expr(), ast.NewExprVisitor(func(e ast.Expr) {
		offsets, found := native.SourceInfo().GetOffsetRange(e.ID())
		if !ok || !found || e.Kind() != ast.MapKind || !slices.Contains(opens, int(offsets.Start)) {
			return
		}
		where := native.SourceInfo().GetStartLocation(e.ID())
		line, column := shift(originOf(x), where.Line(), where.Column()+1)
		fields, matched := namedFields(e, m)
		switch {
		case !tail[e.ID()]:
			ok, problem = false, at(line, column, "(name: value) can only be the whole result or a branch of ?:")
		case !matched:
			var names []string
			for _, f := range m.Fields {
				names = append(names, f.Name)
			}
			ok, problem = false, at(line, column, "name each result once, in the order "+strings.Join(names, ", "))
		default:
			e.SetKindCase(ast.NewExprFactory().NewStruct(e.ID(), m.FullName, fields))
		}
	}))
	if !ok {
		return problem
	}
	checked, issues := env.Check(parsed)
	if issues.Err() != nil {
		p.loader.issues(fn.Function, label, issues, originOf(x))
		return nil
	}
	fn.record(checked, originOf(x))
	return checked
}

// resultPositions marks e and the branches of ?: below it.
func resultPositions(e ast.Expr, out map[int64]bool) {
	out[e.ID()] = true
	if e.Kind() == ast.CallKind && e.AsCall().FunctionName() == operators.Conditional {
		for _, branch := range e.AsCall().Args()[1:] {
			resultPositions(branch, out)
		}
	}
}

// namedFields turns map entries into the fields of m, in order.
func namedFields(e ast.Expr, m *ir.Message) ([]ast.EntryExpr, bool) {
	entries := e.AsMap().Entries()
	if len(entries) != len(m.Fields) {
		return nil, false
	}
	factory := ast.NewExprFactory()
	out := make([]ast.EntryExpr, len(entries))
	for i, entry := range entries {
		pair := entry.AsMapEntry()
		if pair.IsOptional() || pair.Key().Kind() != ast.IdentKind || pair.Key().AsIdent() != m.Fields[i].Name {
			return nil, false
		}
		out[i] = factory.NewStructField(entry.ID(), m.Fields[i].Name, pair.Value(), false)
	}
	return out, true
}

func originOf(x syntax.Expr) Position { return Position{Line: x.Start.Line, Column: x.Start.Column} }
