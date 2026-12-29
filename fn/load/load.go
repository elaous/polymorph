// Package load reads .proto or .poly files and type-checks their CEL.
package load

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/types"
	"github.com/bufbuild/protocompile"
	"github.com/bufbuild/protocompile/linker"
	"github.com/bufbuild/protocompile/reporter"
	"github.com/elaous/polymorph/fn/ir"
	protofiles "github.com/elaous/polymorph/proto"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/dynamicpb"
)

const optionsFile = "polymorph/v1/function.proto"

// Problem is an error at a position of a source file.
type Problem struct {
	File         string
	Line, Column int
	Message      string
}

func (p Problem) Error() string {
	if p.Line == 0 {
		return p.File + ": " + p.Message
	}
	return fmt.Sprintf("%s:%d:%d: %s", p.File, p.Line, p.Column, p.Message)
}

// Problems is every error of one file.
type Problems []Problem

func (ps Problems) Error() string {
	lines := make([]string, len(ps))
	for i, p := range ps {
		lines[i] = p.Error()
	}
	return strings.Join(lines, "\n")
}

type File struct {
	// Source lists the base names of the files.
	Source string
	// Name is the base name of the outputs.
	Name     string
	Package  string
	Messages []*ir.Message
	Hosts    []*ir.HostService
	// Constants are in the order declared.
	Constants []*Constant
	// NativeImports are the imports of function blocks, by language.
	NativeImports map[string][]ir.Code
	// Functions holds those without problems.
	Functions []*Function
	Problems  Problems
}

type Function struct {
	Service, Name, Doc string
	// Private keeps the function out of the public API.
	Private bool
	Params  []Param
	Result  ir.Type
	// Stream marks stream<T>; Result is then list(T).
	Stream bool
	// Natives holds the blocks by language.
	Natives map[string]ir.Code
	// Constants are those its CEL can name.
	Constants []*Constant
	named     map[string]*Constant
	// Statements are in the order they run.
	Statements []Statement
	Body       *cel.Ast
	Env        *cel.Env
	// Host is the service's host interface, or nil.
	Host *ir.HostService
	// Peers are the functions of the service, by name.
	Peers map[string]*Function
	// Problem returns an error at this function.
	Problem func(at Position, message string) Problem

	// methods are the host methods its CEL can name.
	methods []*ir.HostMethod
	owner   map[*ir.HostMethod]*ir.HostService
	// origins are where the sources of the ASTs start in their file.
	origins map[*ast.AST]Position
}

func (f *Function) record(a *cel.Ast, origin Position) {
	if f.origins == nil {
		f.origins = map[*ast.AST]Position{}
	}
	f.origins[a.NativeRep()] = origin
}

// Locate returns the line and column of a node of a.
func (f *Function) Locate(a *ast.AST, id int64) (line, column int) {
	at := a.SourceInfo().GetStartLocation(id)
	return shift(f.origins[a], at.Line(), at.Column()+1)
}

// shift moves a position in a CEL source into its file.
func shift(origin Position, line, column int) (int, int) {
	if origin.Line == 0 || line < 1 {
		return line, column
	}
	if line == 1 {
		column += origin.Column - 1
	}
	return line + origin.Line - 1, column
}

// Position is a place in a CEL source; the zero value is the function.
type Position struct {
	// Label names the source: "body", "require 1".
	Label        string
	Line, Column int
}

// Declare makes the function callable in CEL; it has no binding by default.
func (f *Function) Declare(opts ...cel.OverloadOpt) cel.EnvOption {
	args := make([]*cel.Type, len(f.Params))
	for i, p := range f.Params {
		args[i] = CELType(p.Type)
	}
	return cel.Function(f.Name, cel.Overload(f.OverloadID(), args, CELType(f.Result), opts...))
}

// HostOverloadID names the overload of a host method.
func HostOverloadID(name string) string { return "host_" + name }

// OverloadID names the overload that Declare adds.
func (f *Function) OverloadID() string { return "function_" + f.Name }

type Param struct {
	Name string
	Type ir.Type
}

// Statement is a let when Name or Bindings is set, else a require.
type Statement struct {
	Name string
	// Bindings take results of the call that AST is.
	Bindings        []Binding
	Source, Message string
	AST             *cel.Ast
	// MessageAST gives the message instead, or is nil.
	MessageAST *cel.Ast
}

// Binding names the local that holds the result at Index.
type Binding struct {
	Index int
	Name  string
}

// Names are the locals a let declares.
func (s Statement) Names() []string {
	if s.Name != "" {
		return []string{s.Name}
	}
	var out []string
	for _, b := range s.Bindings {
		out = append(out, b.Name)
	}
	return out
}

// Load reads files of one directory and one package as one.
// Imports resolve beside them, then in the working directory.
func Load(paths ...string) (*File, error) {
	names, err := baseNames(paths)
	if err != nil {
		return nil, err
	}
	path := paths[0]
	switch poly := countExt(names, polyExt); {
	case poly == len(names):
		return loadPoly(filepath.Dir(path), names)
	case poly > 0:
		return nil, errors.New("files compiled together must all be .poly or all .proto")
	}
	roots := []string{filepath.Dir(path), "."}
	resolver := protocompile.ResolverFunc(func(p string) (protocompile.SearchResult, error) {
		if data, err := protofiles.Files.Open(p); err == nil {
			return protocompile.SearchResult{Source: data}, nil
		}
		for _, root := range roots {
			f, err := os.Open(filepath.Join(root, p))
			if err == nil {
				return protocompile.SearchResult{Source: f}, nil
			}
			if !errors.Is(err, fs.ErrNotExist) {
				return protocompile.SearchResult{}, err
			}
		}
		return protocompile.SearchResult{}, protoregistry.NotFound
	})
	var problems Problems
	compiler := protocompile.Compiler{
		Resolver:       protocompile.WithStandardImports(resolver),
		SourceInfoMode: protocompile.SourceInfoStandard,
		Reporter: reporter.NewReporter(func(err reporter.ErrorWithPos) error {
			pos := err.GetPosition()
			problems = append(problems, Problem{pos.Filename, pos.Line, pos.Col, err.Unwrap().Error()})
			return nil
		}, nil),
	}
	compiled, err := compiler.Compile(context.Background(), append(slices.Clone(names), optionsFile)...)
	if len(problems) > 0 {
		return nil, problems
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	inputs, options := compiled[:len(names)], compiled[len(names)]
	l := &loader{
		file:     &File{Source: strings.Join(names, ", "), Name: strings.TrimSuffix(names[0], ".proto"), Package: string(inputs[0].Package())},
		messages: map[protoreflect.FullName]*ir.Message{},
		options:  new(protoregistry.Types),
	}
	for i := range options.Extensions().Len() {
		if err := l.options.RegisterExtension(dynamicpb.NewExtensionType(options.Extensions().Get(i))); err != nil {
			return nil, err
		}
	}
	if len(inputs) > 1 {
		for _, file := range inputs {
			if file.Package() != inputs[0].Package() || file.Package() == "" {
				return nil, Problems{{File: file.Path(), Message: "files compiled together must share one package"}}
			}
		}
		l.file.Name = packageSegment(l.file.Package)
	}
	l.unique(inputs)
	declared := 0
	for _, file := range inputs {
		declared += l.load(file)
	}
	if declared == 0 {
		l.file.Problems = append(l.file.Problems, Problem{File: inputs[0].Path(), Message: "no method has the (polymorph.v1.function) option"})
	}
	return l.file, nil
}

// baseNames sorts the files, so their order does not matter.
func baseNames(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, errors.New("no file to load")
	}
	names := make([]string, len(paths))
	for i, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return nil, err
		}
		if filepath.Clean(filepath.Dir(path)) != filepath.Clean(filepath.Dir(paths[0])) {
			return nil, fmt.Errorf("%s: files compiled together must share one directory", path)
		}
		names[i] = filepath.Base(path)
	}
	slices.Sort(names)
	if len(slices.Compact(slices.Clone(names))) != len(names) {
		return nil, errors.New("a file is named twice")
	}
	return names, nil
}

var version = regexp.MustCompile(`^v[0-9]+[a-z0-9]*$`)

func countExt(names []string, ext string) int {
	n := 0
	for _, name := range names {
		if strings.EqualFold(filepath.Ext(name), ext) {
			n++
		}
	}
	return n
}

// packageSegment is the last segment that is not a version.
func packageSegment(pkg string) string {
	parts := strings.Split(pkg, ".")
	for len(parts) > 1 && version.MatchString(parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}
	return parts[len(parts)-1]
}

type loader struct {
	file     *File
	messages map[protoreflect.FullName]*ir.Message
	// active holds the messages being read, to find recursion.
	active  []protoreflect.FullName
	options *protoregistry.Types
}

// option returns the value of a polymorph extension of an options message.
func (l *loader) option(options proto.Message, name protoreflect.FullName) (protoreflect.Value, bool, error) {
	var out protoreflect.Value
	data, err := proto.Marshal(options)
	if err != nil {
		return out, false, err
	}
	decoded := options.ProtoReflect().New().Interface()
	if err := (proto.UnmarshalOptions{Resolver: l.options}).Unmarshal(data, decoded); err != nil {
		return out, false, err
	}
	found := false
	decoded.ProtoReflect().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if fd.FullName() == name {
			out, found = v, true
		}
		return !found
	})
	return out, found, nil
}

func problemAt(d protoreflect.Descriptor, format string, args ...any) Problem {
	loc := d.ParentFile().SourceLocations().ByDescriptor(d)
	return Problem{d.ParentFile().Path(), loc.StartLine + 1, loc.StartColumn + 1, fmt.Sprintf(format, args...)}
}

func (l *loader) report(d protoreflect.Descriptor, format string, args ...any) {
	l.add(problemAt(d, format, args...))
}

// add appends a problem once.
func (l *loader) add(p Problem) {
	for _, seen := range l.file.Problems {
		if seen == p {
			return
		}
	}
	l.file.Problems = append(l.file.Problems, p)
}

// unique rejects a function name two files share, which would rename both.
func (l *loader) unique(files linker.Files) {
	owner := map[protoreflect.Name]string{}
	for _, file := range files {
		for i := range file.Services().Len() {
			methods := file.Services().Get(i).Methods()
			for j := range methods.Len() {
				m := methods.Get(j)
				if _, ok, _ := l.option(m.Options(), "polymorph.v1.function"); !ok {
					continue
				}
				if first, taken := owner[m.Name()]; taken && first != file.Path() {
					l.report(m, "%s: a function of this name is already declared in %s", m.Name(), first)
					continue
				}
				owner[m.Name()] = file.Path()
			}
		}
	}
}

// load returns how many functions the file declares.
func (l *loader) load(file protoreflect.FileDescriptor) int {
	declared := 0
	for i := range file.Services().Len() {
		host := l.host(file.Services().Get(i))
		methods := file.Services().Get(i).Methods()
		peers := map[string]*Function{}
		var bodies []func()
		for j := range methods.Len() {
			m := methods.Get(j)
			value, ok, err := l.option(m.Options(), "polymorph.v1.function")
			if err != nil {
				l.report(m, "%s: %v", m.Name(), err)
				continue
			}
			if !ok {
				continue
			}
			declared++
			fn := l.declaration(m, host, peers)
			if fn == nil {
				continue
			}
			peers[fn.Name] = fn
			bodies = append(bodies, func() {
				before := len(l.file.Problems)
				l.define(fn, m, value.Message())
				if len(l.file.Problems) == before {
					l.file.Functions = append(l.file.Functions, fn)
				}
			})
		}
		for _, define := range bodies {
			define()
		}
	}
	return declared
}

// host reads the rpcs of a service that the caller implements.
func (l *loader) host(service protoreflect.ServiceDescriptor) *ir.HostService {
	out := &ir.HostService{Service: string(service.Name())}
	methods := service.Methods()
	for i := range methods.Len() {
		m := methods.Get(i)
		_, ok, err := l.option(m.Options(), "polymorph.v1.host")
		if err != nil {
			l.report(m, "%s: %v", m.Name(), err)
			continue
		}
		if !ok {
			continue
		}
		if builtin(string(m.Name())) {
			l.report(m, "%s: a host method cannot take the name of a CEL function or macro", m.Name())
			continue
		}
		if _, both, _ := l.option(m.Options(), "polymorph.v1.function"); both {
			l.report(m, "%s: a host method cannot also be a function", m.Name())
			continue
		}
		params, result, ok := l.signature(m, false)
		if !ok {
			continue
		}
		method := &ir.HostMethod{Name: string(m.Name()), Doc: comments(m), Result: result}
		for _, p := range params {
			method.Params = append(method.Params, &ir.Var{Name: p.Name, Type: p.Type})
		}
		out.Methods = append(out.Methods, method)
	}
	if len(out.Methods) == 0 {
		return nil
	}
	l.file.Hosts = append(l.file.Hosts, out)
	return out
}

var builtins = sync.OnceValue(func() map[string]bool {
	names := map[string]bool{"has": true, "reduce": true}
	env, err := cel.NewEnv(baseOptions()...)
	if err != nil {
		panic(err)
	}
	for name := range env.Functions() {
		names[name] = true
	}
	return names
})

func builtin(name string) bool { return builtins()[name] }

// signature reads the request fields and the one response field.
// A server stream is allowed only for a function.
func (l *loader) signature(m protoreflect.MethodDescriptor, function bool) (params []Param, result ir.Type, ok bool) {
	if m.IsStreamingClient() || m.IsStreamingServer() && !function {
		l.report(m, "%s: a function cannot stream its input, nor a host method anything", m.Name())
		return nil, result, false
	}
	before := len(l.file.Problems)
	if m.Input().ParentFile().Syntax() != protoreflect.Proto3 {
		l.report(m, "%s: messages must use proto3", m.Name())
		return nil, result, false
	}
	fields := m.Input().Fields()
	for i := range fields.Len() {
		f := fields.Get(i)
		if t, ok := l.fieldType(f, false); ok {
			params = append(params, Param{string(f.Name()), t})
		}
	}
	switch results := m.Output().Fields(); {
	case m.IsStreamingServer():
		if results.Len() != 1 {
			l.report(m, "%s: the response message of a stream has one field", m.Name())
		} else if t, ok := l.fieldType(results.Get(0), false); ok {
			switch t.Kind {
			case ir.List:
				l.report(m, "%s: a stream of lists is not supported", m.Name())
			case ir.Map:
				l.report(m, "%s: a stream of maps is not supported", m.Name())
			}
			result = ir.ListOf(t)
		}
	case results.Len() == 0:
		l.report(m, "%s: the response message %s has no field", m.Name(), m.Output().Name())
	case results.Len() == 1:
		if t, ok := l.fieldType(results.Get(0), false); ok {
			result = t
		}
	default:
		if record, ok := l.message(m, m.Output()); ok {
			result = ir.RecordOf(record)
		}
	}
	return params, result, len(l.file.Problems) == before
}

// declaration reads all but the expressions, which may call peers.
func (l *loader) declaration(m protoreflect.MethodDescriptor, host *ir.HostService, peers map[string]*Function) *Function {
	if builtin(string(m.Name())) {
		l.report(m, "%s: a function cannot take the name of a CEL function or macro", m.Name())
		return nil
	}
	fn := &Function{
		Host:    host,
		Peers:   peers,
		Service: string(m.Parent().Name()),
		Name:    string(m.Name()),
		Doc:     comments(m),
		Problem: func(at Position, message string) Problem {
			if at.Label != "" {
				message = fmt.Sprintf("%s:%d:%d: %s", at.Label, at.Line, at.Column, message)
			}
			return problemAt(m, "%s: %s", m.Name(), message)
		},
	}
	params, result, ok := l.signature(m, true)
	if !ok {
		return nil
	}
	fn.Params, fn.Result, fn.Stream = params, result, m.IsStreamingServer()
	return fn
}

func (l *loader) define(fn *Function, m protoreflect.MethodDescriptor, option protoreflect.Message) {
	field := func(msg protoreflect.Message, name protoreflect.Name) protoreflect.Value {
		return msg.Get(msg.Descriptor().Fields().ByName(name))
	}
	var sources []string
	rules := field(option, "require").List()
	for i := range rules.Len() {
		r := rules.Get(i).Message()
		sources = append(sources, field(r, "cel").String(), field(r, "message_cel").String())
	}
	env, err := l.env(fn, append(sources, field(option, "body").String()))
	if err != nil {
		l.report(m, "%s: %v", m.Name(), err)
		return
	}
	fn.Env = env
	requires := field(option, "require").List()
	for i := range requires.Len() {
		r := requires.Get(i).Message()
		source, message := field(r, "cel").String(), field(r, "message").String()
		label := fmt.Sprintf("require %d", i+1)
		ast := l.compile(fn, env, label, source, Position{})
		if ast == nil {
			continue
		}
		if t := ast.OutputType().String(); t != "bool" {
			l.report(m, "%s: %s has type %s, not bool", m.Name(), label, typeName(t))
			continue
		}
		dynamic := field(r, "message_cel").String()
		if dynamic != "" {
			if message != "" {
				l.report(m, "%s: %s has both message and message_cel", m.Name(), label)
				continue
			}
			label += " message_cel"
			text := l.compile(fn, env, label, dynamic, Position{})
			if text == nil {
				continue
			}
			if t := text.OutputType().String(); t != "string" {
				l.report(m, "%s: %s has type %s, not string", m.Name(), label, typeName(t))
				continue
			}
			fn.Statements = append(fn.Statements, Statement{Source: source, AST: ast, MessageAST: text})
			continue
		}
		if message == "" {
			message = "requirement failed: " + source
		}
		fn.Statements = append(fn.Statements, Statement{Source: source, Message: message, AST: ast})
	}
	if ast := l.compile(fn, env, "body", field(option, "body").String(), Position{}); ast != nil {
		if got, want := ast.OutputType().String(), CELType(fn.Result).String(); got != want && !emptyValue(got, want) {
			what := "the response field is"
			if fn.Result.Kind == ir.Record && m.Output().Fields().Len() > 1 {
				what = "the response is"
			}
			l.report(m, "%s: body has type %s, %s %s", m.Name(), typeName(got), what, short(m, fn.Result))
		}
		fn.Body = ast
	}
}

// emptyValue reports a [] or {} that only lowering can type.
func emptyValue(got, want string) bool {
	return got == "list(dyn)" && strings.HasPrefix(want, "list(") ||
		got == "set(dyn)" && strings.HasPrefix(want, "set(") ||
		got == "map(dyn, dyn)" && strings.HasPrefix(want, "map(")
}

var (
	celNames     = regexp.MustCompile(`\b(double|uint|int)\b([^(.'@]|$)`)
	indexedBytes = regexp.MustCompile(`'_\[_\]' applied to '\(bytes,`)
	celConvert   = regexp.MustCompile(`overload for '(int|uint|double)' applied`)
)

// typeName rewrites CEL type names into declared ones.
func typeName(s string) string {
	s = strings.ReplaceAll(s, "polymorph.", "")
	return celNames.ReplaceAllStringFunc(s, func(m string) string {
		parts := celNames.FindStringSubmatch(m)
		return map[string]string{"int": "int64", "uint": "uint64", "double": "float64"}[parts[1]] + parts[2]
	})
}

func (l *loader) compile(fn *Function, env *cel.Env, label, source string, origin Position) *cel.Ast {
	if strings.TrimSpace(source) == "" {
		l.add(fn.Problem(Position{}, label+" is empty"))
		return nil
	}
	out, issues := env.Compile(source)
	if issues.Err() == nil {
		fn.record(out, origin)
		return out
	}
	l.issues(fn, label, issues, origin)
	return nil
}

func (l *loader) issues(fn *Function, label string, issues *cel.Issues, origin Position) {
	for _, e := range issues.Errors() {
		msg := e.Message
		switch {
		case indexedBytes.MatchString(msg):
			msg = "bytes cannot be indexed with [], use b.at(i)"
		case celConvert.MatchString(msg):
			name := celConvert.FindStringSubmatch(msg)[1]
			msg = fmt.Sprintf("%s() is not supported, use %s()", name, typeName(name))
		default:
			msg = typeName(msg)
		}
		line, column := shift(origin, e.Location.Line(), e.Location.Column()+1)
		l.add(fn.Problem(Position{label, line, column}, msg))
	}
}

func (l *loader) env(fn *Function, sources []string) (*cel.Env, error) {
	registry, err := types.NewRegistry()
	if err != nil {
		return nil, err
	}
	p := &provider{Registry: registry, pkg: l.file.Package, messages: map[string]*ir.Message{}}
	for _, m := range l.messages {
		p.messages[m.FullName] = m
	}
	if fn.Host != nil {
		fn.methods = fn.Host.Methods
	}
	return newEnv(p, fn, sources)
}

var identifier = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// newEnv declares only what the sources name, to stay linear.
func newEnv(p *provider, fn *Function, sources []string, extra ...cel.EnvOption) (*cel.Env, error) {
	opts := append([]cel.EnvOption{cel.CustomTypeProvider(p)}, baseOptions()...)
	for _, param := range fn.Params {
		opts = append(opts, cel.Variable(param.Name, CELType(param.Type)))
	}
	mentioned := map[string]bool{}
	var names []string
	for _, source := range sources {
		for _, name := range identifier.FindAllString(source, -1) {
			if !mentioned[name] {
				mentioned[name] = true
				names = append(names, name)
			}
		}
	}
	for _, name := range names {
		if c := fn.named[name]; c != nil {
			opts = append(opts, cel.Variable(c.Name, CELType(c.Type)))
		}
		if peer := fn.Peers[name]; peer != nil {
			opts = append(opts, peer.Declare())
		}
	}
	for _, m := range fn.methods {
		args := make([]*cel.Type, len(m.Params))
		for i, p := range m.Params {
			args[i] = CELType(p.Type)
		}
		opts = append(opts, cel.Function(m.Name, cel.Overload(HostOverloadID(m.Name), args, CELType(m.Result))))
	}
	return cel.NewEnv(append(opts, extra...)...)
}

var narrowed = map[protoreflect.Kind]map[protoreflect.EnumNumber]ir.Kind{
	protoreflect.Int32Kind:  {1: ir.Int8, 2: ir.Int16},
	protoreflect.Uint32Kind: {3: ir.Uint8, 4: ir.Uint16},
}

var scalars = map[protoreflect.Kind]ir.Kind{
	protoreflect.Int32Kind: ir.Int32, protoreflect.Int64Kind: ir.Int64,
	protoreflect.Uint32Kind: ir.Uint32, protoreflect.Uint64Kind: ir.Uint64,
	protoreflect.FloatKind: ir.Float32, protoreflect.DoubleKind: ir.Float64,
	protoreflect.BoolKind: ir.Bool, protoreflect.StringKind: ir.String, protoreflect.BytesKind: ir.Bytes,
}

// fieldType reads a field; only a message used as a value has optional ones.
func (l *loader) fieldType(f protoreflect.FieldDescriptor, member bool) (ir.Type, bool) {
	var t ir.Type
	fail := func(what string) (ir.Type, bool) {
		l.report(f, "field %s: %s is not supported", f.FullName(), what)
		return t, false
	}
	switch {
	case f.HasOptionalKeyword() && !member:
		return fail("an optional field")
	case f.HasOptionalKeyword() && (f.Kind() == protoreflect.MessageKind || f.Kind() == protoreflect.BytesKind):
		return fail("an optional " + f.Kind().String())
	case f.ContainingOneof() != nil && !f.HasOptionalKeyword():
		return fail("a oneof")
	}
	if f.IsMap() {
		return l.mapType(f, member)
	}
	kind, scalar := scalars[f.Kind()]
	option, ok, err := l.option(f.Options(), "polymorph.v1.type")
	if err != nil {
		l.report(f, "field %s: %v", f.FullName(), err)
		return t, false
	}
	if ok {
		if kind, scalar = narrowed[f.Kind()][option.Enum()]; !scalar {
			l.report(f, "field %s: (polymorph.v1.type) takes INT8 or INT16 on int32, and UINT8 or UINT16 on uint32", f.FullName())
			return t, false
		}
	}
	switch {
	case scalar:
		t = ir.Scalar(kind)
	case f.Kind() == protoreflect.MessageKind:
		m, ok := l.message(f, f.Message())
		if !ok {
			return t, false
		}
		t = ir.RecordOf(m)
	default:
		return fail("type " + f.Kind().String())
	}
	if f.IsList() {
		t = ir.ListOf(t)
	}
	return t, true
}

// mapType reads a map field, whose key is a string or an integer.
func (l *loader) mapType(f protoreflect.FieldDescriptor, member bool) (ir.Type, bool) {
	if _, ok, _ := l.option(f.Options(), "polymorph.v1.type"); ok {
		l.report(f, "field %s: (polymorph.v1.type) is not supported on a map", f.FullName())
		return ir.Type{}, false
	}
	if f.MapKey().Kind() == protoreflect.BoolKind {
		l.report(f, "field %s: a map with bool keys is not supported", f.FullName())
		return ir.Type{}, false
	}
	key, found := l.fieldType(f.MapKey(), member)
	value, ok := l.fieldType(f.MapValue(), member)
	return ir.MapOf(key, value), ok && found
}

func (l *loader) message(from protoreflect.Descriptor, d protoreflect.MessageDescriptor) (*ir.Message, bool) {
	name := d.FullName()
	if strings.HasPrefix(string(name), "google.protobuf.") {
		l.report(from, "%s: well-known type %s is not supported", from.FullName(), name)
		return nil, false
	}
	for _, active := range l.active {
		if active == name {
			l.report(from, "%s: recursive message %s is not supported", from.FullName(), name)
			return nil, false
		}
	}
	if m, ok := l.messages[name]; ok {
		return m, true
	}
	if d.ParentFile().Syntax() != protoreflect.Proto3 {
		l.report(from, "%s: messages must use proto3", from.FullName())
		return nil, false
	}
	l.active = append(l.active, name)
	defer func() { l.active = l.active[:len(l.active)-1] }()
	short := string(name)
	if pkg := string(d.ParentFile().Package()); pkg != "" {
		short = strings.TrimPrefix(short, pkg+".")
	}
	m := &ir.Message{FullName: string(name), Name: short, Doc: comments(d)}
	ok := true
	for i := range d.Fields().Len() {
		f := d.Fields().Get(i)
		t, fieldOK := l.fieldType(f, true)
		ok = ok && fieldOK
		m.Fields = append(m.Fields, &ir.Field{
			Name: string(f.Name()), Doc: comments(f), Type: t, Optional: f.HasOptionalKeyword(),
		})
	}
	if !ok {
		return nil, false
	}
	l.messages[name] = m
	l.file.Messages = append(l.file.Messages, m)
	return m, true
}

func comments(d protoreflect.Descriptor) string {
	text := d.ParentFile().SourceLocations().ByDescriptor(d).LeadingComments
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(strings.TrimPrefix(line, " "), " \t")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// short drops the package from a message type.
func short(m protoreflect.MethodDescriptor, t ir.Type) string {
	if pkg := string(m.ParentFile().Package()); pkg != "" {
		return strings.TrimPrefix(t.String(), pkg+".")
	}
	return t.String()
}
