// Package lower turns checked CEL into the IR.
package lower

import (
	"fmt"
	"math/big"
	"slices"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/types"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
)

// The error is load.Problems, including loading problems.
func File(f *load.File) (*ir.File, error) {
	out := &ir.File{Source: f.Source, Name: f.Name, Package: f.Package, Messages: f.Messages, Hosts: f.Hosts, NativeImports: f.NativeImports}
	problems := slices.Clone(f.Problems)
	p := &program{
		file: out, functions: map[*load.Function]*ir.Function{}, done: map[*load.Function]bool{},
		failures: map[*load.Function]*rejection{}, recursive: recursive(f.Functions), scopes: map[prefixKey]*scope{},
	}
	for _, c := range f.Constants {
		out.Constants = append(out.Constants, c.Constant)
		if r := p.constant(c); r != nil {
			problems = append(problems, c.Problem(r.at, r.message))
		}
	}
	for _, fn := range f.Functions {
		p.lower(fn)
	}
	for _, fn := range f.Functions {
		if r := p.failures[fn]; r != nil {
			problems = append(problems, fn.Problem(r.at, r.message))
		}
		out.Functions = append(out.Functions, p.function(fn))
		for _, f := range []struct {
			kind    ir.Kind
			feature ir.Feature
		}{{ir.Map, ir.Maps}, {ir.Set, ir.Sets}} {
			used := uses(fn, f.kind) || builds(out.Functions[len(out.Functions)-1], f.kind)
			if used && !slices.Contains(out.Features, f.feature) {
				out.Features = append(out.Features, f.feature)
			}
		}
		if fn.Stream && !slices.Contains(out.Features, ir.Streams) {
			out.Features = append(out.Features, ir.Streams)
		}
	}
	if len(problems) == 0 {
		problems = append(uncalled(f, out), clashes(f, out)...)
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return out, nil
}

// builds reports a kind that only the body holds.
func builds(fn *ir.Function, kind ir.Kind) (found bool) {
	ir.Walk(fn.All(), func(ir.Stmt) {}, func(e ir.Expr) {
		found = found || e.Type().Kind == kind
	})
	return found
}

// uncalled rejects private functions, which targets would warn about.
func uncalled(f *load.File, out *ir.File) load.Problems {
	called := map[*ir.Function]bool{}
	for _, fn := range out.Functions {
		ir.Walk(fn.All(), func(ir.Stmt) {}, func(e ir.Expr) {
			if c, ok := e.(*ir.FuncCall); ok {
				called[c.Func] = true
			}
		})
	}
	var problems load.Problems
	for i, fn := range out.Functions {
		if fn.Private && !called[fn] {
			problems = append(problems, f.Functions[i].Problem(load.Position{}, "a private function that nothing calls"))
		}
	}
	return problems
}

type program struct {
	file      *ir.File
	functions map[*load.Function]*ir.Function
	done      map[*load.Function]bool
	failures  map[*load.Function]*rejection
	recursive map[*load.Function]bool
	scopes    map[prefixKey]*scope
}

// function has no body or Fails until fn is lowered.
func (p *program) function(fn *load.Function) *ir.Function {
	out := p.functions[fn]
	if out == nil {
		out = &ir.Function{
			Service: fn.Service, Name: fn.Name, Doc: fn.Doc, Result: fn.Result, Private: fn.Private, Stream: fn.Stream,
			Natives: fn.Natives,
		}
		for _, param := range fn.Params {
			out.Params = append(out.Params, &ir.Var{Name: param.Name, Type: param.Type})
		}
		p.functions[fn] = out
	}
	return out
}

// lower takes callees first, since Fails and Host depend on them.
func (p *program) lower(fn *load.Function) {
	if p.done[fn] || fn.Body == nil {
		return
	}
	p.done[fn] = true
	if p.recursive[fn] {
		p.failures[fn] = &rejection{message: "recursion is not supported: " + strings.Join(recursion(fn), " calls ")}
		return
	}
	for _, callee := range callees(fn) {
		p.lower(callee)
	}
	p.failures[fn] = p.folded(fn, p.define)
	if p.failures[fn] == nil && fn.Natives != nil {
		p.failures[fn] = p.folded(fn, p.guard)
	}
}

// folded retries when folding stranded a value that can fail.
func (p *program) folded(fn *load.Function, lower func(*load.Function, *lowerer) *rejection) *rejection {
	before := *p.function(fn)
	attempt := func(careful, tolerant bool) (*lowerer, *rejection) {
		*p.function(fn) = before
		l := newLowerer(p)
		l.careful, l.tolerant = careful, tolerant
		return l, lower(fn, l)
	}
	l, failed := attempt(false, false)
	if failed == nil && !l.refold {
		return nil
	}
	// Keeping every read decides whether the function is accepted.
	if _, failed := attempt(true, false); failed != nil {
		return failed
	}
	// Folded again, a stranded local is discarded.
	if _, failed := attempt(false, true); failed != nil {
		_, failed = attempt(true, false)
		return failed
	}
	return nil
}

// guard lowers what a function with blocks runs before them.
func (p *program) guard(fn *load.Function, l *lowerer) (failed *rejection) {
	l.peers, l.locate = fn.Peers, fn.Locate
	defer l.recover(&failed)

	out := p.function(fn)
	env := p.constants(fn.Constants)
	for _, v := range out.Params {
		l.borrowed[v] = true
		env = env.with(v.Name, &ir.Ref{Var: v})
	}
	for i, s := range fn.Statements {
		l.ast, l.label = s.AST.NativeRep(), fmt.Sprintf("require %d", i+1)
		l.requirement(l.ast.Expr(), env, s.MessageAST == nil, l.failure(s, env, l.label))
	}
	out.Guard = l.simplify(l.out)
	l.refold = !l.careful && l.stranded(out.Guard)
	return nil
}

func callees(fn *load.Function) []*load.Function {
	var out []*load.Function
	var visit func(ast.Expr)
	visit = func(e ast.Expr) {
		if e.Kind() == ast.CallKind && !e.AsCall().IsMemberFunction() {
			if peer := fn.Peers[e.AsCall().FunctionName()]; peer != nil && !slices.Contains(out, peer) {
				out = append(out, peer)
			}
		}
		kids, _ := children(e)
		for _, c := range kids {
			visit(c)
		}
	}
	for _, s := range fn.Statements {
		if len(s.Names()) > 0 {
			visit(s.AST.NativeRep().Expr())
		}
	}
	if fn.Body != nil {
		visit(fn.Body.NativeRep().Expr())
	}
	return out
}

// recursive finds the functions on a cycle of calls, by Tarjan's method.
func recursive(functions []*load.Function) map[*load.Function]bool {
	out := map[*load.Function]bool{}
	index, low := map[*load.Function]int{}, map[*load.Function]int{}
	var stack []*load.Function
	open := map[*load.Function]bool{}
	var visit func(fn *load.Function)
	visit = func(fn *load.Function) {
		index[fn] = len(index) + 1
		low[fn] = index[fn]
		stack = append(stack, fn)
		open[fn] = true
		self := false
		for _, callee := range callees(fn) {
			self = self || callee == fn
			if index[callee] == 0 {
				visit(callee)
				low[fn] = min(low[fn], low[callee])
			} else if open[callee] {
				low[fn] = min(low[fn], index[callee])
			}
		}
		if low[fn] != index[fn] {
			return
		}
		cycle := self || stack[len(stack)-1] != fn
		for {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			open[top] = false
			if cycle {
				out[top] = true
			}
			if top == fn {
				return
			}
		}
	}
	for _, fn := range functions {
		if index[fn] == 0 {
			visit(fn)
		}
	}
	return out
}

// recursion returns the names on a path from fn to itself, if any.
func recursion(fn *load.Function) []string {
	seen := map[*load.Function]bool{}
	var find func(from *load.Function) []string
	find = func(from *load.Function) []string {
		for _, callee := range callees(from) {
			if callee == fn {
				return []string{from.Name, fn.Name}
			}
			if seen[callee] {
				continue
			}
			seen[callee] = true
			if rest := find(callee); rest != nil {
				return append([]string{from.Name}, rest...)
			}
		}
		return nil
	}
	return find(fn)
}

type rejection struct {
	at      load.Position
	message string
}

type scope struct {
	name   string
	value  ir.Expr
	parent *scope
}

func (s *scope) with(name string, value ir.Expr) *scope { return &scope{name, value, s} }

type lowerer struct {
	// locate finds a node of an AST in its file.
	locate func(*ast.AST, int64) (int, int)
	ast    *ast.AST
	// label names the CEL source in messages.
	label string
	at    int64
	out   []ir.Stmt

	// ranges bounds integer variables.
	ranges map[*ir.Var]interval
	// sizeVars maps a variable to the size it holds.
	sizeVars map[*ir.Var]ir.Expr
	// counters maps a loop counter to the path whose size bounds it.
	counters map[*ir.Var]string
	// sizes unites the paths known to have equal sizes.
	sizes map[string]string
	// keys holds the map behind each list of keys.
	keys map[*ir.Var]ir.Expr
	// present holds the map entries known to exist here.
	present map[string]bool
	// fresh holds results of comprehensions that a binding may rename.
	fresh map[*ir.Var]bool
	// splits holds locals that are the result of split.
	splits map[*ir.Var]bool
	// program is what the functions of the file share.
	program *program
	peers   map[string]*load.Function
	// host names the methods the caller implements.
	host map[string]*ir.HostMethod
	// result is the result type of the function.
	result ir.Type
	// results types the expressions that are the result itself.
	results      map[int64]ir.Type
	unsafeLocals map[*ir.Var]bool
	// careful keeps every read of an unsafe local.
	careful bool
	// tolerant accepts a stranded local, to be discarded.
	tolerant bool
	// refold asks for a careful second attempt.
	refold bool
	// borrowed holds locals that may alias an input buffer.
	borrowed map[*ir.Var]bool
	// fallibleStages remembers which fused loops can fail.
	fallibleStages map[node]bool
	// safe marks operations that every lowering proved infallible.
	safe map[node]bool
}

type node struct {
	ast *ast.AST
	id  int64
}

func newLowerer(p *program) *lowerer {
	return &lowerer{
		ranges: map[*ir.Var]interval{}, sizeVars: map[*ir.Var]ir.Expr{}, counters: map[*ir.Var]string{},
		sizes: map[string]string{}, keys: map[*ir.Var]ir.Expr{}, present: map[string]bool{}, fresh: map[*ir.Var]bool{}, borrowed: map[*ir.Var]bool{},
		results: map[int64]ir.Type{}, fallibleStages: map[node]bool{}, safe: map[node]bool{},
		splits: map[*ir.Var]bool{}, program: p,
	}
}

// constants puts the named values in scope, shared between callers.
func (p *program) constants(declared []*load.Constant) *scope {
	if len(declared) == 0 {
		return nil
	}
	key := prefixKey{&declared[0], len(declared)}
	env := p.scopes[key]
	if env == nil {
		c := declared[len(declared)-1]
		env = p.constants(declared[:len(declared)-1]).with(c.Name, &ir.Const{T: c.Type, Value: c.Value, Named: c.Constant})
		p.scopes[key] = env
	}
	return env
}

type prefixKey struct {
	first **load.Constant
	n     int
}

// constant holds a value to the rules of a body.
func (p *program) constant(c *load.Constant) (failed *rejection) {
	l := newLowerer(p)
	defer l.recover(&failed)
	l.ast, l.label, l.locate = c.AST.NativeRep(), "value", c.Locate
	l.lower(l.ast.Expr(), p.constants(c.Earlier))
	return nil
}

func (l *lowerer) recover(failed **rejection) {
	if r := recover(); r != nil {
		rejected, ok := r.(rejection)
		if !ok {
			panic(r)
		}
		*failed = &rejected
	}
}

func (p *program) define(fn *load.Function, l *lowerer) (failed *rejection) {
	l.peers, l.locate = fn.Peers, fn.Locate
	defer l.recover(&failed)

	out := p.function(fn)
	if fn.Host != nil {
		l.host = map[string]*ir.HostMethod{}
		for _, m := range fn.Host.Methods {
			l.host[m.Name] = m
		}
	}
	env := p.constants(fn.Constants)
	for _, v := range out.Params {
		l.borrowed[v] = true
		env = env.with(v.Name, &ir.Ref{Var: v})
	}
	if s, name := unusedLet(fn); s != nil {
		l.ast, l.label = s.AST.NativeRep(), "let "+name
		l.at = l.ast.Expr().ID()
		l.fail("%s is not used", name)
	}
	var lets []namedLet
	var results []resultLet
	requires := 0
	for _, s := range fn.Statements {
		l.ast = s.AST.NativeRep()
		if s.Bindings != nil {
			l.label = "let (...)"
			var bound *ir.LetResults
			env, bound = l.letResults(s.Bindings, env)
			l.replaced(l.ast.Expr())
			results = append(results, resultLet{bound, s.Names(), l.ast, l.label})
			continue
		}
		if s.Name != "" {
			l.label = "let " + s.Name
			before := len(l.out)
			env = l.let(s.Name, env)
			l.replaced(l.ast.Expr())
			lets = append(lets, namedLet{s.Name, declarations(l.out[before:]), l.ast, l.label})
			continue
		}
		requires++
		l.label = fmt.Sprintf("require %d", requires)
		l.requirement(l.ast.Expr(), env, s.MessageAST == nil, l.failure(s, env, l.label))
		l.replaced(l.ast.Expr())
	}
	l.ast, l.label = fn.Body.NativeRep(), "body"
	guarded := len(l.out)
	l.result = out.Result
	resultIDs(l.ast.Expr(), out.Result, l.results)
	if fn.Stream {
		// The empty Yield splits what runs at the call from the items.
		start := &ir.Yield{}
		l.emit(start)
		l.items(l.ast.Expr(), env)
		out.Body = l.simplify(l.out)
		if i := slices.Index(out.Body, ir.Stmt(start)); i >= 0 {
			out.Body, out.Items = out.Body[:i:i], append([]ir.Stmt{}, out.Body[i+1:]...)
		}
	} else {
		l.tail(l.ast.Expr(), env)
		if fn.Natives != nil && ir.CanFail(l.out[guarded:]) {
			l.at = l.ast.Expr().ID()
			l.fail("a function with native blocks cannot fail outside require")
		}
		out.Body = l.simplify(l.out)
	}
	l.replaced(l.ast.Expr())
	l.refold = !l.careful && l.stranded(out.All())
	if k := out.Result.Kind; k == ir.Map || k == ir.Set {
		note := "\n\nThe returned " + k.String() + " has no guaranteed order."
		out.Doc = strings.TrimPrefix(out.Doc+note, "\n\n")
	} else if m := out.Result.Message; m != nil && m.Results && unordered(m) {
		out.Doc = strings.TrimPrefix(out.Doc+"\n\nReturned maps and sets have no guaranteed order.", "\n\n")
	}
	l.checkRead(out.All(), lets)
	l.checkResults(results)
	ir.Walk(out.All(), func(ir.Stmt) {}, func(e ir.Expr) {
		switch e := e.(type) {
		case *ir.HostCall:
			out.Host = fn.Host
		case *ir.FuncCall:
			if e.Func.Host != nil {
				out.Host = fn.Host
			}
		}
	})
	if fn.Natives != nil && out.Host != nil {
		l.at = l.ast.Expr().ID()
		l.fail("a function with native blocks cannot reach a host method")
	}
	if out.Stream && out.Host != nil {
		l.at = l.ast.Expr().ID()
		l.fail("a stream function cannot reach a host method yet")
	}
	out.Fails, out.ItemsFail = ir.CanFail(out.Body), ir.CanFail(out.Items)
	return nil
}

// unordered reports a field that is a map or a set.
func unordered(m *ir.Message) bool {
	return slices.ContainsFunc(m.Fields, func(f *ir.Field) bool {
		return f.Type.Kind == ir.Map || f.Type.Kind == ir.Set
	})
}

// failure builds new statements at each call: a Var is declared once.
func (l *lowerer) failure(r load.Statement, env *scope, label string) func() []ir.Stmt {
	if r.MessageAST == nil {
		return func() []ir.Stmt { return []ir.Stmt{&ir.Fail{Kind: ir.RequireFailed, Message: r.Message}} }
	}
	return func() []ir.Stmt {
		outer, outerLabel := l.ast, l.label
		defer func() { l.ast, l.label = outer, outerLabel }()
		l.ast, l.label = r.MessageAST.NativeRep(), label+" message_cel"
		stmts, text := l.captured(l.ast.Expr(), env)
		if canFail(stmts, text) {
			l.at = l.ast.Expr().ID()
			l.fail("a failure message cannot fail itself")
		}
		if c, ok := text.(*ir.Const); ok {
			return append(stmts, &ir.Fail{Kind: ir.RequireFailed, Message: c.Value.(string)})
		}
		return append(stmts, &ir.Fail{Kind: ir.RequireFailed, Text: text})
	}
}

func (l *lowerer) fail(format string, args ...any) {
	line, column := l.locate(l.ast, l.at)
	panic(rejection{load.Position{Label: l.label, Line: line, Column: column}, fmt.Sprintf(format, args...)})
}

func (l *lowerer) emit(s ...ir.Stmt) { l.out = append(l.out, s...) }

// capture returns the statements that f emits instead of emitting them.
func (l *lowerer) capture(f func()) []ir.Stmt {
	outer := l.out
	l.out = nil
	f()
	inner := l.out
	l.out = outer
	return inner
}

func (l *lowerer) captured(e ast.Expr, env *scope) ([]ir.Stmt, ir.Expr) {
	var x ir.Expr
	stmts := l.capture(func() { x = l.lower(e, env) })
	return stmts, x
}

func canFail(stmts []ir.Stmt, x ir.Expr) bool {
	return ir.CanFail(append(slices.Clip(stmts), &ir.Return{Value: x}))
}

func (l *lowerer) declare(name string, value ir.Expr) *ir.Var {
	v := &ir.Var{Name: name, Type: value.Type()}
	l.emit(&ir.Let{Var: v, Value: value})
	l.borrowed[v] = l.aliases(value)
	l.splits[v] = l.isSplit(value)
	if k := v.Type.Kind; k.Integer() || k == ir.Index {
		l.ranges[v] = l.bounds(value)
	}
	return v
}

// requirement tests each part of an && alone when split.
func (l *lowerer) requirement(e ast.Expr, env *scope, split bool, failure func() []ir.Stmt) {
	l.at = e.ID()
	if split && e.Kind() == ast.CallKind && e.AsCall().FunctionName() == operators.LogicalAnd {
		args := e.AsCall().Args()
		l.leftOperand(args[0], env, "&&", func(stmts []ir.Stmt, x ir.Expr) {})
		l.requirement(args[0], env, split, failure)
		l.requirement(args[1], env, split, failure)
		return
	}
	if e.Kind() == ast.ComprehensionKind {
		if c := e.AsComprehension(); quantifier(c) == "all" {
			l.quantify(c, env, failure()...)
			return
		}
	}
	cond := l.lower(e, env)
	denied := l.not(cond)
	if !split {
		denied = l.deny(cond)
	}
	l.emit(&ir.If{Cond: denied, Then: failure()})
	l.learn(cond)
	for _, e := range found(cond, true) {
		l.present[e] = true
	}
}

// learn unites the sizes that a true condition equates.
func (l *lowerer) learn(cond ir.Expr) {
	b, ok := cond.(*ir.Binary)
	switch {
	case ok && b.Op == ir.And:
		l.learn(b.X)
		l.learn(b.Y)
	case ok && b.Op == ir.Eq:
		x, xok := b.X.(*ir.Len)
		y, yok := b.Y.(*ir.Len)
		if xok && yok {
			l.unite(path(x.X), path(y.X))
		}
	}
}

// items lowers the body of a stream function, or a part of it.
func (l *lowerer) items(e ast.Expr, env *scope) {
	l.at = e.ID()
	yield := func(x ir.Expr) {
		if !same(*l.result.Elem, x.Type()) {
			l.at = e.ID()
			l.fail("the elements of a list must have one type, found %s and %s", l.result.Elem, x.Type())
		}
		l.emit(&ir.Yield{Value: l.owned(x)})
	}
	switch e.Kind() {
	case ast.ListKind:
		literal := e.AsList()
		if len(literal.OptionalIndices()) > 0 {
			l.fail("the optional syntax ? is not supported in a list")
		}
		for _, element := range literal.Elements() {
			yield(l.lower(element, env))
		}
		return
	case ast.CallKind:
		call := e.AsCall()
		args := call.Args()
		if peer := l.peers[call.FunctionName()]; peer != nil && peer.Stream && !call.IsMemberFunction() {
			l.emit(&ir.YieldAll{Value: l.newCall(peer, args, env)})
			return
		}
		switch call.FunctionName() {
		case operators.Conditional:
			cond := l.lower(args[0], env)
			var then, other []ir.Stmt
			l.assume(cond, true, func() { then = l.capture(func() { l.items(args[1], env) }) })
			l.assume(cond, false, func() { other = l.capture(func() { l.items(args[2], env) }) })
			l.emit(&ir.If{Cond: cond, Then: then, Else: other})
			return
		case operators.Add:
			l.items(args[0], env)
			l.items(args[1], env)
			return
		}
	case ast.ComprehensionKind:
		c := e.AsComprehension()
		if _, ok := mapping(c, env); ok {
			l.iterate(l.chain(e, env), c.IterVar(), true, yield)
			return
		}
	}
	l.iterate(l.source(e, env, false), "item", true, yield)
}

// chain fuses every stage: a stream takes one item through all of them.
func (l *lowerer) chain(e ast.Expr, env *scope) loop {
	if e.Kind() == ast.ComprehensionKind {
		c := e.AsComprehension()
		if s, ok := mapping(c, env); ok {
			p := l.chain(c.IterRange(), env)
			p.stages = append(p.stages, s)
			return p
		}
	}
	return l.source(e, env, false)
}

// tail lowers an expression whose value the function returns.
func (l *lowerer) tail(e ast.Expr, env *scope) {
	l.at = e.ID()
	switch e.Kind() {
	case ast.CallKind:
		call := e.AsCall()
		args := call.Args()
		if m, ok := l.host[call.FunctionName()]; ok && !call.IsMemberFunction() {
			l.emit(&ir.Return{Value: &ir.HostCall{Method: m, Args: l.arguments(args, env)}})
			return
		}
		if peer := l.peers[call.FunctionName()]; peer != nil && !call.IsMemberFunction() {
			l.emit(&ir.Return{Value: l.funcCall(peer, args, env)})
			return
		}
		switch call.FunctionName() {
		case operators.Conditional:
			cond := l.lower(args[0], env)
			l.assume(cond, true, func() {
				then := l.capture(func() { l.tail(args[1], env) })
				l.emit(&ir.If{Cond: cond, Then: then})
			})
			l.assume(cond, false, func() { l.tail(args[2], env) })
			return
		case operators.LogicalAnd, operators.LogicalOr:
			and := call.FunctionName() == operators.LogicalAnd
			var x ir.Expr
			l.leftOperand(args[0], env, call.FunctionName(), func(stmts []ir.Stmt, left ir.Expr) {
				l.emit(stmts...)
				x = left
			})
			var rest []ir.Stmt
			l.assume(x, and, func() { rest = l.capture(func() { l.tail(args[1], env) }) })
			if ret, ok := rest[0].(*ir.Return); ok && len(rest) == 1 && !canFail(nil, ret.Value) {
				op := ir.Or
				if and {
					op = ir.And
				}
				l.emit(&ir.Return{Value: &ir.Binary{Op: op, X: x, Y: ret.Value}})
				return
			}
			if and {
				x = l.not(x)
			}
			l.emit(&ir.If{Cond: x, Then: []ir.Stmt{&ir.Return{Value: boolConst(!and)}}})
			l.emit(rest...)
			return
		}
	case ast.ComprehensionKind:
		c := e.AsComprehension()
		if isBind(c) {
			l.tail(c.Result(), l.bind(c, env))
			return
		}
		if q := quantifier(c); q != "" {
			l.quantify(c, env, &ir.Return{Value: boolConst(q == "exists")})
			l.emit(&ir.Return{Value: boolConst(q == "all")})
			return
		}
	}
	l.emit(&ir.Return{Value: l.owned(l.lower(e, env))})
}

// arguments lowers call arguments so that they fail left to right.
func (l *lowerer) arguments(args []ast.Expr, env *scope) []ir.Expr {
	values := make([]ir.Expr, len(args))
	for i, arg := range args {
		stmts, x := l.captured(arg, env)
		if canFail(stmts, x) {
			for j, earlier := range values[:i] {
				if canFail(nil, earlier) {
					values[j] = &ir.Ref{Var: l.declare("arg", earlier)}
				}
			}
		}
		l.emit(stmts...)
		values[i] = x
	}
	return values
}

// owned copies a buffer that would otherwise alias an input.
func (l *lowerer) owned(x ir.Expr) ir.Expr {
	k := x.Type().Kind
	if (k == ir.List || k == ir.Bytes || k == ir.Map || k == ir.Set) && l.aliases(x) {
		return &ir.Clone{X: x}
	}
	return x
}

func (l *lowerer) aliases(x ir.Expr) bool {
	switch x := x.(type) {
	case *ir.Ref:
		return l.borrowed[x.Var]
	case *ir.Select, *ir.At, *ir.CheckedAt, *ir.Lookup:
		return true
	case *ir.Cond:
		return l.aliases(x.Then) || l.aliases(x.Else)
	}
	return false
}

func (l *lowerer) lower(e ast.Expr, env *scope) ir.Expr {
	l.at = e.ID()
	switch e.Kind() {
	case ast.LiteralKind:
		switch v := e.AsLiteral().(type) {
		case types.Int:
			return &ir.Const{T: ir.Scalar(ir.Int64), Value: int64(v)}
		case types.Uint:
			return &ir.Const{T: ir.Scalar(ir.Uint64), Value: uint64(v)}
		case types.Double:
			return &ir.Const{T: ir.Scalar(ir.Float64), Value: float64(v)}
		case types.Bool:
			return boolConst(bool(v))
		case types.String:
			return &ir.Const{T: ir.Scalar(ir.String), Value: string(v)}
		case types.Bytes:
			return &ir.Const{T: ir.Scalar(ir.Bytes), Value: []byte(v)}
		}
		l.fail("null is not supported")
	case ast.IdentKind:
		for s := env; s != nil; s = s.parent {
			if s.name == e.AsIdent() {
				if c, ok := s.value.(*ir.Const); ok && c.Named != nil {
					named := *c
					return &named
				}
				return s.value
			}
		}
		l.fail("%s is not supported as a value", e.AsIdent())
	case ast.SelectKind:
		sel := e.AsSelect()
		x := l.lower(sel.Operand(), env)
		l.at = e.ID()
		switch x.(type) {
		case *ir.Ref, *ir.Select, *ir.At, *ir.CheckedAt, *ir.Lookup:
		default:
			// Go and TypeScript need a typed name here.
			if x.Type().Kind == ir.Record {
				x = &ir.Ref{Var: l.declare("record", x)}
			}
		}
		if x.Type().Kind == ir.Record {
			for _, f := range x.Type().Message.Fields {
				if f.Name != sel.FieldName() {
					continue
				}
				if !sel.IsTestOnly() {
					return &ir.Select{X: x, Field: f}
				}
				if !f.Optional {
					l.fail("has needs an optional field, %s is not one", f.Name)
				}
				return &ir.Has{X: x, Field: f}
			}
		}
		if x.Type().Kind == ir.Map {
			l.fail("a map is read with m[%q], not m.%s", sel.FieldName(), sel.FieldName())
		}
		l.fail("field %s is not supported", sel.FieldName())
	case ast.CallKind:
		x := l.call(e, env)
		l.note(e, x)
		return x
	case ast.ComprehensionKind:
		return l.comprehension(e.AsComprehension(), env)
	case ast.ListKind:
		return l.list(e, env)
	case ast.MapKind:
		return l.mapLiteral(e, env)
	case ast.StructKind:
		return l.construct(e, env)
	}
	l.fail("unsupported expression")
	return nil
}

// list lowers a list literal; items fail in the order written.
func (l *lowerer) list(e ast.Expr, env *scope) ir.Expr {
	literal := e.AsList()
	if len(literal.OptionalIndices()) > 0 {
		l.fail("the optional syntax ? is not supported in a list")
	}
	items := l.arguments(literal.Elements(), env)
	l.at = e.ID()
	var item ir.Type
	if len(items) == 0 {
		item = l.emptyItem(e)
	}
	for i, x := range items {
		if i == 0 {
			item = x.Type()
		} else if !same(item, x.Type()) {
			l.fail("the elements of a list must have one type, found %s and %s", item, x.Type())
		}
		items[i] = l.owned(x)
	}
	switch item.Kind {
	case ir.List:
		l.fail("a list of lists is not supported yet")
	case ir.Map:
		l.fail("a list of maps is not supported yet")
	case ir.Set:
		l.fail("a list of sets is not supported yet")
	}
	return &ir.ListValue{T: ir.ListOf(item), Items: items}
}

// newSet lowers set(items).
func (l *lowerer) newSet(e ast.Expr, args []ast.Expr, env *scope) ir.Expr {
	var t ir.Type
	// A literal [] takes its item type from the set.
	if args[0].Kind() == ast.ListKind && len(args[0].AsList().Elements()) == 0 {
		t = l.emptySet(e)
		l.results[args[0].ID()] = ir.ListOf(*t.Elem)
	}
	x := l.lower(args[0], env)
	l.at = e.ID()
	item := *x.Type().Elem
	if !item.Kind.Integer() && item.Kind != ir.String {
		l.fail("a set item is a string or an integer, not %s", item)
	}
	return &ir.NewSet{T: ir.SetOf(item), X: x}
}

// emptySet is the type that the context gives set([]).
func (l *lowerer) emptySet(e ast.Expr) ir.Type {
	if t := l.ast.GetType(e.ID()); t.Kind() == types.OpaqueKind && len(t.Parameters()) == 1 {
		if item, ok := l.program.typeOf(t.Parameters()[0]); ok {
			return ir.SetOf(item)
		}
	}
	if t, ok := l.results[e.ID()]; ok && t.Kind == ir.Set {
		return t
	}
	l.fail("the type of this empty set cannot be told")
	return ir.Type{}
}

// mapLiteral computes entries in the order written.
func (l *lowerer) mapLiteral(e ast.Expr, env *scope) ir.Expr {
	entries := e.AsMap().Entries()
	keys := make([]ast.Expr, len(entries))
	seen := map[any]bool{}
	fixed := true
	for i, entry := range entries {
		m := entry.AsMapEntry()
		if m.IsOptional() {
			l.fail("the optional syntax ? is not supported in a map")
		}
		keys[i] = m.Key()
		value, ok := fixedValue(m.Key(), env)
		if !ok {
			fixed = false
			continue
		}
		if seen[value] {
			l.at = m.Key().ID()
			l.fail("a map literal repeats a key")
		}
		seen[value] = true
	}
	var key, item ir.Type
	check := func(k, v ir.Expr, first bool) {
		l.at = e.ID()
		if first {
			key, item = k.Type(), v.Type()
			l.mapOf(key, item)
			return
		}
		if !same(key, k.Type()) {
			l.fail("the keys of a map must have one type, found %s and %s", key, k.Type())
		}
		if !same(item, v.Type()) {
			l.fail("the values of a map must have one type, found %s and %s", item, v.Type())
		}
	}
	// Keys known to differ need no check.
	if fixed || len(entries) < 2 {
		var parts []ast.Expr
		for i, entry := range entries {
			parts = append(parts, keys[i], entry.AsMapEntry().Value())
		}
		lowered := l.arguments(parts, env)
		out := &ir.MapValue{}
		for i := range entries {
			k, v := lowered[2*i], lowered[2*i+1]
			check(k, v, i == 0)
			out.Keys, out.Values = append(out.Keys, l.owned(k)), append(out.Values, l.owned(v))
		}
		l.at = e.ID()
		if len(entries) == 0 {
			out.T = l.emptyMap(e)
		} else {
			out.T = ir.MapOf(key, item)
		}
		return out
	}
	var out *ir.Var
	for i, entry := range entries {
		pair := l.arguments([]ast.Expr{keys[i], entry.AsMapEntry().Value()}, env)
		check(pair[0], pair[1], i == 0)
		if i == 0 {
			// The entry runs before the map is made.
			t := ir.MapOf(key, item)
			out = &ir.Var{Name: "entries", Type: t}
			l.emit(&ir.Let{Var: out, Value: &ir.MapValue{T: t}})
		}
		l.emit(&ir.Insert{Var: out, Key: l.owned(pair[0]), Value: l.owned(pair[1])})
	}
	l.at = e.ID()
	return &ir.Ref{Var: out}
}

// mapOf holds a literal to the types that a map may have.
func (l *lowerer) mapOf(key, value ir.Type) {
	if !key.Kind.Integer() && key.Kind != ir.String {
		l.fail("a map key is a string or an integer, not %s", key)
	}
	switch value.Kind {
	case ir.List:
		l.fail("a map of lists is not supported yet")
	case ir.Map:
		l.fail("a map of maps is not supported yet")
	case ir.Set:
		l.fail("a map of sets is not supported yet")
	}
}

// emptyMap is the type that the context gives {}.
func (l *lowerer) emptyMap(e ast.Expr) ir.Type {
	if t := l.ast.GetType(e.ID()); t.Kind() == types.MapKind && len(t.Parameters()) == 2 {
		key, okKey := l.program.typeOf(t.Parameters()[0])
		value, okValue := l.program.typeOf(t.Parameters()[1])
		if okKey && okValue {
			l.mapOf(key, value)
			return ir.MapOf(key, value)
		}
	}
	if t, ok := l.results[e.ID()]; ok && t.Kind == ir.Map {
		return t
	}
	l.fail("the type of this empty map cannot be told")
	return ir.Type{}
}

// buildsList reports a list made where it stands.
func buildsList(x ir.Expr) bool {
	switch x := x.(type) {
	case *ir.ListValue:
		return true
	case *ir.Binary:
		return x.Type().Kind == ir.List
	case *ir.Cond:
		return buildsList(x.Then) || buildsList(x.Else)
	}
	return false
}

// buildsMap reports a map made where it stands.
func buildsMap(x ir.Expr) bool {
	switch x := x.(type) {
	case *ir.MapValue:
		return true
	case *ir.Cond:
		return buildsMap(x.Then) || buildsMap(x.Else)
	}
	return false
}

// emptyItem is the element type that the context gives [].
func (l *lowerer) emptyItem(e ast.Expr) ir.Type {
	if t := l.ast.GetType(e.ID()); t.Kind() == types.ListKind && len(t.Parameters()) == 1 {
		if item, ok := l.program.typeOf(t.Parameters()[0]); ok {
			return item
		}
	}
	if t, ok := l.results[e.ID()]; ok && t.Kind == ir.List {
		return *t.Elem
	}
	l.fail("the type of this empty list cannot be told")
	return ir.Type{}
}

func (p *program) typeOf(t *types.Type) (ir.Type, bool) {
	name := t.String()
	for _, kind := range conversions {
		if load.CELType(ir.Scalar(kind)).String() == name {
			return ir.Scalar(kind), true
		}
	}
	if load.CELType(ir.Scalar(ir.Bool)).String() == name {
		return ir.Scalar(ir.Bool), true
	}
	for _, m := range p.file.Messages {
		if m.FullName == t.TypeName() {
			return ir.RecordOf(m), true
		}
	}
	return ir.Type{}, false
}

func same(a, b ir.Type) bool {
	if a.Kind != b.Kind || a.Message != b.Message {
		return false
	}
	if a.Key != nil && !same(*a.Key, *b.Key) {
		return false
	}
	return a.Elem == nil || same(*a.Elem, *b.Elem)
}

// resultIDs marks the expressions that are the result itself.
func resultIDs(e ast.Expr, t ir.Type, out map[int64]ir.Type) {
	out[e.ID()] = t
	if e.Kind() == ast.ComprehensionKind && isBind(e.AsComprehension()) {
		resultIDs(e.AsComprehension().Result(), t, out)
	}
	if e.Kind() == ast.CallKind && e.AsCall().FunctionName() == operators.Conditional {
		for _, branch := range e.AsCall().Args()[1:] {
			resultIDs(branch, t, out)
		}
	}
}

// message finds a struct, or the named results of this function.
func (l *lowerer) message(name string) *ir.Message {
	if m := l.result.Message; m != nil && m.Results && m.FullName == name {
		return m
	}
	for _, m := range l.program.file.Messages {
		if !m.Results && m.FullName == name {
			return m
		}
	}
	return nil
}

// construct lowers a message literal; fields fail in the order written.
func (l *lowerer) construct(e ast.Expr, env *scope) ir.Expr {
	name := l.ast.GetType(e.ID()).TypeName()
	message := l.message(name)
	if message == nil {
		l.fail("%s cannot be constructed", name)
	}
	var positions []int
	var values []ast.Expr
	for _, entry := range e.AsStruct().Fields() {
		field := entry.AsStructField()
		i := slices.IndexFunc(message.Fields, func(f *ir.Field) bool { return f.Name == field.Name() })
		switch {
		case field.IsOptional():
			l.fail("the optional syntax ?%s is not supported", field.Name())
		case i < 0 || slices.Contains(positions, i):
			l.fail("field %s is unknown or repeated", field.Name())
		}
		positions, values = append(positions, i), append(values, field.Value())
	}
	out := &ir.NewRecord{Message: message, Fields: make([]ir.Expr, len(message.Fields))}
	for i, x := range l.arguments(values, env) {
		out.Fields[positions[i]] = l.owned(x)
	}
	l.at = e.ID()
	for i, f := range message.Fields {
		if out.Fields[i] == nil && !f.Optional {
			l.fail("%s needs the field %s", message.Name, f.Name)
		}
	}
	return out
}

var arithmeticOps = map[string]ir.BinaryOp{
	operators.Add: ir.Add, operators.Subtract: ir.Sub, operators.Multiply: ir.Mul,
	operators.Divide: ir.Div, operators.Modulo: ir.Rem,
}

var comparisonOps = map[string]ir.BinaryOp{
	operators.Equals: ir.Eq, operators.NotEquals: ir.Ne, operators.Less: ir.Lt,
	operators.LessEquals: ir.Le, operators.Greater: ir.Gt, operators.GreaterEquals: ir.Ge,
}

var conversions = map[string]ir.Kind{
	"int8": ir.Int8, "int16": ir.Int16, "int32": ir.Int32, "int64": ir.Int64,
	"uint8": ir.Uint8, "uint16": ir.Uint16, "uint32": ir.Uint32, "uint64": ir.Uint64,
	"float32": ir.Float32, "float64": ir.Float64, "bytes": ir.Bytes, "string": ir.String,
}

func (l *lowerer) call(e ast.Expr, env *scope) ir.Expr {
	call := e.AsCall()
	name := call.FunctionName()
	args := call.Args()
	if call.IsMemberFunction() {
		args = append([]ast.Expr{call.Target()}, args...)
	} else {
		// A declared name hides the method of the same name.
		if _, ok := l.host[name]; ok {
			l.fail("the host method %s can only be the whole result of a body", name)
		}
		if l.peers[name] != nil {
			l.fail("the function %s can only be the whole result of a body or a let", name)
		}
	}
	operand := func(i int) ir.Expr {
		x := l.lower(args[i], env)
		l.at = e.ID()
		return x
	}

	both := func() (ir.Expr, ir.Expr) {
		x, y := l.next(operand(0), args[1], env)
		l.at = e.ID()
		return x, y
	}
	if op, ok := arithmeticOps[name]; ok {
		x, y := both()
		return l.arithmetic(op, x, y)
	}
	if op, ok := comparisonOps[name]; ok {
		x, y := both()
		return l.compare(op, x, y)
	}
	switch name {
	case "set":
		return l.newSet(e, args, env)
	case "list":
		x := operand(0)
		if x.Type().Kind != ir.Set {
			l.fail("list() on %s is not supported", x.Type())
		}
		return &ir.SortedKeys{X: x}
	case operators.LogicalAnd, operators.LogicalOr:
		return l.logical(name, args, env)
	case operators.Conditional:
		return l.conditional(args, env)
	case operators.LogicalNot:
		x := operand(0)
		if _, ok := constant(x); ok {
			return l.not(x)
		}
		return &ir.Unary{Op: ir.Not, X: x}
	case operators.Negate:
		return l.negate(operand(0))
	case operators.Index, "at":
		x, y := both()
		return l.index(x, y)
	case ir.StartsWith, ir.EndsWith, ir.Contains:
		x, y := both()
		return l.stringTest(name, x, y)
	case ir.Matches, ir.Split, ir.Strip, ir.Rstrip:
		return l.stringLibrary(name, operand(0), args[1:], env)
	case ir.LowerASCII:
		return l.lowerASCII(operand(0))
	case ir.Replace:
		return l.replace(operand(0), args[1:], env)
	case "size":
		x := operand(0)
		if buildsList(x) {
			x = l.stable("items", x)
		}
		switch x.Type().Kind {
		case ir.List, ir.Bytes, ir.Map, ir.Set:
			return &ir.IndexToInt64{X: &ir.Len{X: x}}
		case ir.String:
			return &ir.IndexToInt64{X: &ir.RuneCount{X: x}}
		}
		l.fail("size of %s is not supported", x.Type())
	case ir.Sqrt, ir.Abs:
		return l.math(name, operand(0))
	case "math.@min":
		return l.extreme(ir.Least, args, env)
	case "math.@max":
		return l.extreme(ir.Greatest, args, env)
	case "lists.range":
		return l.materialize(l.count(operand(0)))
	case "int", "uint", "double":
		wider := map[string]string{"int": "int64", "uint": "uint64", "double": "float64"}[name]
		l.fail("%s() is not supported, use %s()", name, wider)
	}
	if to, ok := conversions[name]; ok && len(args) == 1 {
		x := operand(0)
		from := x.Type().Kind
		text := from == ir.String || from == ir.Bytes
		if from != to && text != (to == ir.String || to == ir.Bytes) || !text && !from.Numeric() {
			l.fail("function %s on %s is not supported", name, x.Type())
		}
		return l.convert(to, x)
	}
	if name == operators.In {
		k, m := both()
		switch m.Type().Kind {
		case ir.Map:
			l.key(m, k)
		case ir.Set:
			if !same(*m.Type().Elem, k.Type()) {
				l.fail("%s cannot hold %s", m.Type(), k.Type())
			}
		default:
			l.fail("in needs a map or a set, not %s", m.Type())
		}
		return &ir.HasKey{X: m, Key: k}
	}
	if symbol, ok := operators.FindReverse(name); ok && symbol != "" {
		l.fail("operator %s is not supported", symbol)
	}
	l.fail("function %s is not supported", name)
	return nil
}

// next lowers e after x, keeping x's failure ahead of e's.
func (l *lowerer) next(x ir.Expr, e ast.Expr, env *scope) (ir.Expr, ir.Expr) {
	stmts, y := l.captured(e, env)
	return l.after(x, stmts), y
}

// after emits stmts behind x, keeping x's failure ahead.
func (l *lowerer) after(x ir.Expr, stmts []ir.Stmt) ir.Expr {
	if ir.CanFail(stmts) && canFail(nil, x) {
		x = &ir.Ref{Var: l.declare("left", x)}
	}
	l.emit(stmts...)
	return x
}

func (l *lowerer) leftOperand(e ast.Expr, env *scope, op string, use func([]ir.Stmt, ir.Expr)) {
	stmts, x := l.captured(e, env)
	if canFail(stmts, x) {
		l.at = e.ID()
		symbol := "&&"
		if op == operators.LogicalOr {
			symbol = "||"
		}
		l.fail("the left side of %s can fail, and CEL would ignore that failure when the right side decides", symbol)
	}
	use(stmts, x)
}

func (l *lowerer) logical(name string, args []ast.Expr, env *scope) ir.Expr {
	var x ir.Expr
	l.leftOperand(args[0], env, name, func(stmts []ir.Stmt, left ir.Expr) {
		l.emit(stmts...)
		x = left
	})
	op := ir.And
	if name == operators.LogicalOr {
		op = ir.Or
	}
	var stmts []ir.Stmt
	var y ir.Expr
	l.assume(x, op == ir.And, func() { stmts, y = l.captured(args[1], env) })
	if len(stmts) == 0 && !canFail(nil, y) {
		return &ir.Binary{Op: op, X: x, Y: y}
	}
	v := l.declare("ok", x)
	var cond ir.Expr = &ir.Ref{Var: v}
	if op == ir.Or {
		cond = l.not(cond)
	}
	l.emit(&ir.If{Cond: cond, Then: append(stmts, &ir.Assign{Var: v, Value: y})})
	return &ir.Ref{Var: v}
}

func (l *lowerer) conditional(args []ast.Expr, env *scope) ir.Expr {
	cond := l.lower(args[0], env)
	var thenStmts, elseStmts []ir.Stmt
	var then, other ir.Expr
	l.assume(cond, true, func() { thenStmts, then = l.captured(args[1], env) })
	l.assume(cond, false, func() { elseStmts, other = l.captured(args[2], env) })
	if len(thenStmts)+len(elseStmts) == 0 && !canFail(nil, then) && !canFail(nil, other) {
		return &ir.Cond{If: cond, Then: then, Else: other}
	}
	v := &ir.Var{Name: "result", Type: then.Type()}
	l.borrowed[v] = l.aliases(then) || l.aliases(other)
	l.fresh[v] = true
	l.emit(&ir.Let{Var: v}, &ir.If{
		Cond: cond,
		Then: append(thenStmts, &ir.Assign{Var: v, Value: then}),
		Else: append(elseStmts, &ir.Assign{Var: v, Value: other}),
	})
	return &ir.Ref{Var: v}
}

func path(e ir.Expr) string {
	switch e := e.(type) {
	case *ir.Ref:
		return fmt.Sprintf("%p", e.Var)
	case *ir.Select:
		if p := path(e.X); p != "" {
			return p + "." + e.Field.Name
		}
	}
	return ""
}

func (l *lowerer) class(p string) string {
	for l.sizes[p] != "" {
		p = l.sizes[p]
	}
	return p
}

func (l *lowerer) unite(a, b string) {
	if a != "" && b != "" && l.class(a) != l.class(b) {
		l.sizes[l.class(a)] = l.class(b)
	}
}

func (l *lowerer) index(x, i ir.Expr) ir.Expr {
	if x.Type().Kind == ir.Map {
		l.key(x, i)
		if buildsMap(x) {
			x = l.stable("entries", x)
		}
		return &ir.Lookup{X: x, Key: i, Checked: !l.present[entry(x, i)]}
	}
	// Rust borrows the item, so the list needs a local.
	if _, keys := x.(*ir.SortedKeys); keys || buildsList(x) {
		x = l.stable("items", x)
	}
	if k := x.Type().Kind; k != ir.List && k != ir.Bytes {
		l.fail("indexing %s is not supported", x.Type())
	}
	if c, ok := asIndex(i).(*ir.Ref); ok {
		if bound := l.counters[c.Var]; bound != "" && path(x) != "" && l.class(bound) == l.class(path(x)) {
			return &ir.At{X: x, Index: c}
		}
	}
	if isZero(i) && l.isSplit(x) {
		return &ir.At{X: x, Index: &ir.Const{T: ir.Scalar(ir.Index), Value: int64(0)}}
	}
	return &ir.CheckedAt{X: x, Index: i}
}

// extreme lowers math.least and math.greatest, over arguments or one list.
func (l *lowerer) extreme(name string, args []ast.Expr, env *scope) ir.Expr {
	if len(args) == 1 && args[0].Kind() == ast.ListKind {
		args = args[0].AsList().Elements()
	}
	if len(args) == 0 {
		l.fail("%s needs an argument", name)
	}
	best := l.lower(args[0], env)
	if len(args) == 1 && best.Type().Kind == ir.List {
		return l.extremeOfList(name, best)
	}
	if !best.Type().Kind.Numeric() {
		l.fail("%s of %s is not supported", name, best.Type())
	}
	type argument struct {
		stmts []ir.Stmt
		value ir.Expr
	}
	rest := make([]argument, len(args)-1)
	for i, a := range args[1:] {
		rest[i].stmts, rest[i].value = l.captured(a, env)
	}
	// cel-go evaluates every argument before comparing any.
	early := best.Type().Kind.Float() && slices.ContainsFunc(rest[min(1, len(rest)):], func(a argument) bool {
		return canFail(a.stmts, a.value)
	})
	values := []ir.Expr{best}
	for _, a := range rest {
		last := len(values) - 1
		values[last] = l.after(values[last], a.stmts)
		values = append(values, a.value)
	}
	for i, v := range values {
		if early && canFail(nil, v) {
			v = &ir.Ref{Var: l.declare("value", v)}
		}
		if i == 0 {
			best = v
			continue
		}
		best = l.pick(name, best, v)
	}
	return best
}

func (l *lowerer) stable(name string, x ir.Expr) ir.Expr {
	if path(x) != "" {
		return x
	}
	return &ir.Ref{Var: l.declare(name, x)}
}

func (l *lowerer) extremeOfList(name string, list ir.Expr) ir.Expr {
	list = l.stable("items", list)
	size := &ir.Len{X: list}
	zero := &ir.Const{T: ir.Scalar(ir.Index), Value: int64(0)}
	l.emit(&ir.If{
		Cond: &ir.Binary{Op: ir.Eq, X: size, Y: zero},
		Then: []ir.Stmt{&ir.Fail{Kind: ir.EmptyList, Message: ir.EmptyList.Message()}},
	})
	short := "smallest"
	if name == ir.Greatest {
		short = "largest"
	}
	best := l.declare(short, &ir.At{X: list, Index: zero})
	l.fresh[best] = true
	i := &ir.Var{Name: "i", Type: ir.Scalar(ir.Index)}
	item := &ir.At{X: list, Index: &ir.Ref{Var: i}}
	l.emit(&ir.ForRange{Var: i, Start: 1, Count: size, Body: []ir.Stmt{
		&ir.Assign{Var: best, Value: l.pick(name, &ir.Ref{Var: best}, item)},
	}})
	return &ir.Ref{Var: best}
}

// Fused map and filter stages allocate no list.
type loop struct {
	list, count ir.Expr
	stages      []stage
}

type stage struct {
	name          string
	filter, value ast.Expr
	env           *scope
}

func (p loop) filtered() bool {
	return slices.ContainsFunc(p.stages, func(s stage) bool { return s.filter != nil })
}

func (p loop) size() ir.Expr {
	if p.list != nil {
		return &ir.Len{X: p.list}
	}
	return p.count
}

// sized is the path whose size the loop follows.
func (l *lowerer) sized(p loop) string {
	if p.list != nil {
		return path(p.list)
	}
	count := p.count
	if r, ok := count.(*ir.Ref); ok && l.sizeVars[r.Var] != nil {
		count = l.sizeVars[r.Var]
	}
	if n, ok := count.(*ir.Len); ok {
		return path(n.X)
	}
	return ""
}

// mapping returns the stage of a map or filter call.
func mapping(c ast.ComprehensionExpr, env *scope) (stage, bool) {
	if isBind(c) || isReduce(c) || c.AccuInit().Kind() != ast.ListKind {
		return stage{}, false
	}
	step := c.LoopStep().AsCall()
	s := stage{name: c.IterVar(), env: env}
	if step.FunctionName() == operators.Conditional {
		s.filter, step = step.Args()[0], step.Args()[1].AsCall()
	}
	s.value = step.Args()[1].AsList().Elements()[0]
	return s, true
}

func (s stage) keeps() bool { return s.value.Kind() == ast.IdentKind && s.value.AsIdent() == s.name }

// source fuses e into the loop when the consumer reads every item.
func (l *lowerer) source(e ast.Expr, env *scope, fuse bool) loop {
	l.at = e.ID()
	if fuse && e.Kind() == ast.ComprehensionKind {
		c := e.AsComprehension()
		if s, ok := mapping(c, env); ok && (s.keeps() || refs(s.value, s.name)) {
			p := l.source(c.IterRange(), env, true)
			p.stages = append(p.stages, s)
			return p
		}
	}
	if e.Kind() == ast.CallKind && e.AsCall().FunctionName() == "lists.range" {
		return loop{count: l.fixed(l.count(l.lower(e.AsCall().Args()[0], env)))}
	}
	x := l.lower(e, env)
	if x.Type().Kind == ir.Map {
		v := l.declare("keys", &ir.SortedKeys{X: x})
		l.keys[v] = x
		return loop{list: &ir.Ref{Var: v}}
	}
	if x.Type().Kind == ir.Set {
		l.fail("loop over list(s), not the set itself")
	}
	if x.Type().Kind != ir.List {
		l.fail("iterating %s is not supported", x.Type())
	}
	name := "items"
	if l.isSplit(x) {
		name = "parts"
	}
	return loop{list: l.stable(name, x)}
}

// consume fuses only infallible stages, keeping cel-go's failure order.
func (l *lowerer) consume(e ast.Expr, env *scope, name string, used bool) loop {
	key := node{l.ast, e.ID()}
	fallible, known := l.fallibleStages[key]
	if !used || fallible {
		return l.source(e, env, false)
	}
	var p loop
	setup := l.capture(func() { p = l.source(e, env, true) })
	// Trying twice per level takes exponential time.
	if !known {
		dry := l.capture(func() { l.iterate(p, name, true, func(ir.Expr) {}) })
		l.fallibleStages[key] = ir.CanFail(dry)
		if l.fallibleStages[key] {
			return l.source(e, env, false)
		}
	}
	l.emit(setup...)
	return p
}

// fixed gives a count a variable unless reading it again is trivial.
func (l *lowerer) fixed(count ir.Expr) ir.Expr {
	switch c := count.(type) {
	case *ir.Const, *ir.Ref:
		return count
	case *ir.Len:
		if path(c.X) != "" {
			return count
		}
	}
	return &ir.Ref{Var: l.declare("count", count)}
}

// iterate emits a loop whose body sees the current item; used says whether it reads it.
func (l *lowerer) iterate(p loop, name string, used bool, body func(item ir.Expr)) ir.Stmt {
	var apply func(i int, item ir.Expr)
	apply = func(i int, item ir.Expr) {
		if i == len(p.stages) {
			body(item)
			return
		}
		s := p.stages[i]
		inner := s.env.with(s.name, item)
		next := func() {
			out := item
			if !s.keeps() {
				target := name
				if i+1 < len(p.stages) {
					target = p.stages[i+1].name
				}
				out = l.lower(s.value, inner)
				if !trivial(out) {
					out = &ir.Ref{Var: l.declare(target, out)}
				}
			}
			apply(i+1, out)
		}
		if s.filter == nil {
			next()
			return
		}
		cond := l.lower(s.filter, inner)
		l.emit(&ir.If{Cond: cond, Then: l.capture(next)})
	}
	first := name
	if len(p.stages) > 0 {
		first, used = p.stages[0].name, true
	}
	if p.list != nil {
		v := &ir.Var{Name: first, Type: *p.list.Type().Elem}
		l.borrowed[v] = true
		// A key of the walked map is present.
		known := ""
		if r, ok := p.list.(*ir.Ref); ok && l.keys[r.Var] != nil {
			known = entry(l.keys[r.Var], &ir.Ref{Var: v})
		}
		if known != "" {
			l.present[known] = true
		}
		stmts := l.capture(func() { apply(0, &ir.Ref{Var: v}) })
		delete(l.present, known)
		if !used {
			v = nil
		}
		each := &ir.ForEach{Item: v, List: p.list, Body: stmts}
		l.emit(each)
		return each
	}
	i := &ir.Var{Name: first, Type: ir.Scalar(ir.Index)}
	bound := l.bounds(p.count)
	l.ranges[i] = interval{new(big.Int), new(big.Int).Sub(bound.hi, big.NewInt(1))}
	l.counters[i] = l.sized(p)
	stmts := l.capture(func() { apply(0, &ir.IndexToInt64{X: &ir.Ref{Var: i}}) })
	counting := &ir.ForRange{Var: i, Count: p.count, Body: stmts}
	l.emit(counting)
	return counting
}

// position is the filling loop's index variable.
func position(s ir.Stmt) *ir.Var {
	if each, ok := s.(*ir.ForEach); ok {
		each.Index = &ir.Var{Name: "i", Type: ir.Scalar(ir.Index)}
		return each.Index
	}
	return s.(*ir.ForRange).Var
}

func trivial(x ir.Expr) bool {
	switch x := x.(type) {
	case *ir.Const, *ir.Ref:
		return true
	case *ir.IndexToInt64:
		return trivial(x.X)
	}
	return false
}

// materialize builds the list that lists.range stands for outside a loop.
func (l *lowerer) materialize(count ir.Expr) ir.Expr {
	count = l.fixed(count)
	out := &ir.Var{Name: "out", Type: ir.ListOf(ir.Scalar(ir.Int64))}
	l.fresh[out] = true
	l.emit(&ir.NewList{Var: out, Cap: count})
	add := &ir.Append{Var: out}
	add.At = position(l.iterate(loop{count: count}, "i", true, func(item ir.Expr) {
		add.Value = item
		l.emit(add)
	}))
	return &ir.Ref{Var: out}
}

func quantifier(c ast.ComprehensionExpr) string {
	if isBind(c) || isReduce(c) || c.AccuInit().Kind() != ast.LiteralKind {
		return ""
	}
	switch c.AccuInit().AsLiteral() {
	case types.True:
		return "all"
	case types.False:
		return "exists"
	}
	return ""
}

// quantify runs decided at the deciding element.
func (l *lowerer) quantify(c ast.ComprehensionExpr, env *scope, decided ...ir.Stmt) {
	kind := quantifier(c)
	predicate := c.LoopStep().AsCall().Args()[1]
	used := refs(predicate, c.IterVar())
	p := l.consume(c.IterRange(), env, c.IterVar(), used)
	l.iterate(p, c.IterVar(), used, func(item ir.Expr) {
		x := l.lower(predicate, env.with(c.IterVar(), item))
		if canFail(l.out, x) {
			l.at = predicate.ID()
			l.fail("the predicate of %s() can fail, and CEL would ignore that failure when another element decides", kind)
		}
		if kind == "all" {
			x = l.not(x)
		}
		l.emit(&ir.If{Cond: x, Then: decided})
	})
}

func (l *lowerer) comprehension(c ast.ComprehensionExpr, env *scope) ir.Expr {
	switch {
	case isBind(c):
		env = l.bind(c, env)
		return l.lower(c.Result(), env)
	case isReduce(c):
		return l.reduce(c, env)
	}
	if kind := quantifier(c); kind != "" {
		name := map[string]string{"all": "ok", "exists": "found"}[kind]
		v := l.declare(name, boolConst(kind == "all"))
		l.fresh[v] = true
		l.quantify(c, env, &ir.Assign{Var: v, Value: boolConst(kind == "exists")}, &ir.Break{})
		return &ir.Ref{Var: v}
	}
	if c.AccuInit().Kind() != ast.ListKind {
		l.fail("function exists_one is not supported")
	}
	return l.transform(c, env)
}

func (l *lowerer) bind(c ast.ComprehensionExpr, env *scope) *scope {
	name, body := c.AccuVar(), c.Result()
	stmts, x := l.captured(c.AccuInit(), env)
	fails := canFail(stmts, x)
	if fails && !strict(body, name) {
		l.at = c.AccuInit().ID()
		l.fail("cel.bind of %s can fail but the body does not always use it, and CEL would ignore that failure", name)
	}
	// cel-go evaluates the value at its first read.
	if fails && l.precedes(failures(append(slices.Clip(stmts), &ir.Return{Value: x})), body, name) {
		l.at = c.AccuInit().ID()
		l.fail("cel.bind of %s can fail, and so can its body before it reads %s: CEL would report only one, so read %s first", name, name, name)
	}
	if !refs(body, name) {
		return env
	}
	l.emit(stmts...)
	return l.named(name, x, env)
}

// named gives a value the name that env looks up.
func (l *lowerer) named(name string, x ir.Expr, env *scope) *scope {
	if v, ok := x.(*ir.Ref); ok && l.fresh[v.Var] {
		v.Var.Name = name
		delete(l.fresh, v.Var)
	}
	switch size := asIndex(x).(type) {
	case *ir.Len, *ir.RuneCount:
		// A bound size stays an Index, so it can count a range.
		v := l.declare(name, size)
		l.sizeVars[v] = size
		x = &ir.IndexToInt64{X: &ir.Ref{Var: v}}
	}
	if !trivial(x) {
		x = &ir.Ref{Var: l.declare(name, x)}
	}
	return env.with(name, x)
}

func (l *lowerer) reduce(c ast.ComprehensionExpr, env *scope) ir.Expr {
	item, name, step := c.IterVar(), c.AccuVar(), c.LoopStep()
	used := refs(step, item)
	p := l.consume(c.IterRange(), env, item, used)
	initStmts, init := l.captured(c.AccuInit(), env)
	l.emit(initStmts...)
	acc := l.declare(name, init)
	delete(l.splits, acc)
	l.fresh[acc] = true
	start, integer := l.ranges[acc]
	delete(l.ranges, acc)
	fails := canFail(initStmts, init)
	initial := failures(append(slices.Clip(initStmts), &ir.Return{Value: init}))
	var proven *interval
	var whole []ir.Stmt
	l.iterate(p, item, used, func(x ir.Expr) {
		var sums []*ir.Binary
		body := l.capture(func() {
			l.assignInto(acc, step, env.with(item, x).with(name, &ir.Ref{Var: acc}), &sums)
		})
		if integer && additive(step, name) {
			proven = l.proveSums(acc, start, l.steps(p), sums)
		}
		fails = fails || ir.CanFail(body)
		if joins(body, acc) {
			l.at = step.ID()
			l.fail("the step of reduce cannot use + on a list: it copies the list each time")
		}
		whole = body
		l.emit(body...)
	})
	if len(initial) > 0 && l.precedes(initial, step, name) {
		l.at = step.ID()
		l.fail("the initial value of reduce can fail, and so can its step before it reads %s: CEL would report only one, so read %s first", name, name)
	}
	before, _ := l.orders(c)
	if all := failures(whole); replaces(before, all) {
		l.at = step.ID()
		l.fail("the step of reduce can fail before it reads %s, and in another way too: CEL lets a later item replace the failure, so read %s first", name, name)
	}
	if fails && !strict(step, name) {
		l.at = step.ID()
		l.fail("reduce can fail but its step does not always use %s, and CEL would drop that failure", name)
	}
	if proven != nil {
		l.ranges[acc] = *proven
	}
	return &ir.Ref{Var: acc}
}

// joins reports a list addition that reads acc or a value made from it.
func joins(body []ir.Stmt, acc *ir.Var) bool {
	tainted := map[*ir.Var]bool{acc: true}
	reads := func(e ir.Expr) bool {
		found := false
		ir.Walk([]ir.Stmt{&ir.Return{Value: e}}, func(ir.Stmt) {}, func(e ir.Expr) {
			r, ok := e.(*ir.Ref)
			found = found || ok && tainted[r.Var]
		})
		return found
	}
	found := false
	ir.Walk(body, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Let:
			if s.Value != nil && reads(s.Value) {
				tainted[s.Var] = true
			}
		case *ir.Assign:
			if reads(s.Value) {
				tainted[s.Var] = true
			}
		case *ir.ForEach:
			if s.Item != nil && reads(s.List) {
				tainted[s.Item] = true
			}
		case *ir.Append:
			if reads(s.Value) {
				tainted[s.Var] = true
			}
		}
	}, func(e ir.Expr) {
		if b, ok := e.(*ir.Binary); ok && b.Op == ir.Add && b.Type().Kind == ir.List && reads(b) {
			found = true
		}
	})
	return found
}

// assignInto lowers e into acc and collects the additions assigned.
func (l *lowerer) assignInto(acc *ir.Var, e ast.Expr, env *scope, sums *[]*ir.Binary) {
	l.at = e.ID()
	if e.Kind() == ast.CallKind && e.AsCall().FunctionName() == operators.Conditional {
		args := e.AsCall().Args()
		setup, cond := l.captured(args[0], env)
		var then, other []ir.Stmt
		l.assume(cond, true, func() { then = l.capture(func() { l.assignInto(acc, args[1], env, sums) }) })
		l.assume(cond, false, func() { other = l.capture(func() { l.assignInto(acc, args[2], env, sums) }) })
		if len(then)+len(other) == 0 && !canFail(setup, cond) {
			return
		}
		l.emit(setup...)
		switch {
		case len(then) > 0:
			l.emit(&ir.If{Cond: cond, Then: then, Else: other})
		case len(other) > 0:
			l.emit(&ir.If{Cond: l.not(cond), Then: other})
		default:
			same := &ir.Ref{Var: acc}
			l.emit(&ir.Assign{Var: acc, Value: &ir.Cond{If: cond, Then: same, Else: same}})
		}
		return
	}
	x := l.lower(e, env)
	if r, ok := x.(*ir.Ref); ok && r.Var == acc {
		return
	}
	if rest := appended(x, acc); rest != nil {
		x = &ir.Binary{Op: ir.Add, X: &ir.Ref{Var: acc}, Y: rest}
	}
	if sum, ok := x.(*ir.Binary); ok && (sum.Op == ir.Add || sum.Op == ir.Sub) {
		*sums = append(*sums, sum)
	}
	l.borrowed[acc] = l.borrowed[acc] || l.aliases(x)
	l.emit(&ir.Assign{Var: acc, Value: x})
}

// transform lowers map and filter.
func (l *lowerer) transform(c ast.ComprehensionExpr, env *scope) ir.Expr {
	item := c.IterVar()
	own, _ := mapping(c, env)
	used := refs(own.value, item) || own.filter != nil && refs(own.filter, item)
	p := l.consume(c.IterRange(), env, item, used)

	out := &ir.Var{Name: "out"}
	l.fresh[out] = true
	declared := &ir.NewList{Var: out}
	sized := own.filter == nil && !p.filtered()
	if sized {
		declared.Cap = p.size()
	}
	l.emit(declared)
	var appended *ir.Append
	filling := l.iterate(p, item, used, func(x ir.Expr) {
		inner := env.with(item, x)
		add := func() {
			v := l.lower(own.value, inner)
			if v.Type().Kind == ir.List && hasList(own.value) {
				l.fail("a list of lists is not supported yet")
			}
			out.Type = ir.ListOf(v.Type())
			if v.Type().Kind == ir.Bytes {
				v = l.owned(v)
			}
			appended = &ir.Append{Var: out, Value: v}
			l.emit(appended)
		}
		if own.filter == nil {
			add()
			return
		}
		cond := l.lower(own.filter, inner)
		l.emit(&ir.If{Cond: cond, Then: l.capture(add)})
	})
	if sized {
		appended.At = position(filling)
		l.unite(path(&ir.Ref{Var: out}), l.sized(p))
	}
	return &ir.Ref{Var: out}
}

// hasList reports a list literal or sum that e can yield.
func hasList(e ast.Expr) bool {
	switch e.Kind() {
	case ast.ListKind:
		return true
	case ast.CallKind:
		call := e.AsCall()
		if call.FunctionName() == operators.Add {
			return true
		}
		return call.FunctionName() == operators.Conditional && slices.ContainsFunc(call.Args()[1:], hasList)
	case ast.ComprehensionKind:
		c := e.AsComprehension()
		return isBind(c) && (hasList(c.AccuInit()) || hasList(c.Result()))
	}
	return false
}

// let evaluates its value where it stands, even if nothing needs it.
func (l *lowerer) let(name string, env *scope) *scope {
	e := l.ast.Expr()
	l.at = e.ID()
	if peer := l.peerCall(e); peer != nil {
		call := l.funcCall(peer, e.AsCall().Args(), env)
		l.at = e.ID()
		if m := call.Func.Result.Message; m != nil && m.Results {
			l.fail("%s returns several results, so a let cannot hold it", call.Func.Name)
		}
		if call.Func.Host != nil {
			l.fail("a let cannot call %s: it reaches a host method", call.Func.Name)
		}
		return l.named(name, call, env)
	}
	stmts, x := l.captured(e, env)
	l.emit(stmts...)
	return l.named(name, x, env)
}

func (l *lowerer) letResults(bindings []load.Binding, env *scope) (*scope, *ir.LetResults) {
	e := l.ast.Expr()
	l.at = e.ID()
	call := l.funcCall(l.peerCall(e), e.AsCall().Args(), env)
	l.at = e.ID()
	fields := call.Func.Result.Message.Fields
	out := &ir.LetResults{Vars: make([]*ir.Var, len(fields)), Value: call}
	for _, b := range bindings {
		v := &ir.Var{Name: b.Name, Type: fields[b.Index].Type}
		out.Vars[b.Index] = v
		env = env.with(b.Name, &ir.Ref{Var: v})
	}
	l.emit(out)
	return env, out
}

// peerCall returns the function of the service that e calls.
func (l *lowerer) peerCall(e ast.Expr) *load.Function {
	if e.Kind() != ast.CallKind || e.AsCall().IsMemberFunction() {
		return nil
	}
	if _, host := l.host[e.AsCall().FunctionName()]; host {
		return nil
	}
	return l.peers[e.AsCall().FunctionName()]
}

func (l *lowerer) funcCall(peer *load.Function, args []ast.Expr, env *scope) *ir.FuncCall {
	if peer.Stream {
		l.fail("a stream call can only be a part of the body of a stream function")
	}
	return l.newCall(peer, args, env)
}

func (l *lowerer) newCall(peer *load.Function, args []ast.Expr, env *scope) *ir.FuncCall {
	return &ir.FuncCall{Func: l.program.function(peer), Args: l.arguments(args, env)}
}

func unusedLet(fn *load.Function) (*load.Statement, string) {
	read := func(a *cel.Ast, name string) bool { return a != nil && refs(a.NativeRep().Expr(), name) }
	for i, s := range fn.Statements {
		for _, name := range s.Names() {
			if read(fn.Body, name) {
				continue
			}
			if !slices.ContainsFunc(fn.Statements[i+1:], func(next load.Statement) bool {
				return read(next.AST, name) || read(next.MessageAST, name)
			}) {
				return &fn.Statements[i], name
			}
		}
	}
	return nil, ""
}

type resultLet struct {
	stmt  *ir.LetResults
	names []string
	ast   *ast.AST
	label string
}

// checkResults rejects a let (...) that must run but binds nothing read.
func (l *lowerer) checkResults(lets []resultLet) {
	for _, let := range lets {
		unbound := !slices.ContainsFunc(let.stmt.Vars, func(v *ir.Var) bool { return v != nil })
		if unbound && canFail(nil, let.stmt.Value) {
			l.ast, l.label, l.at = let.ast, let.label, let.ast.Expr().ID()
			l.fail("%s can fail, and nothing reads it once constants are folded", strings.Join(let.names, ", "))
		}
	}
}

type namedLet struct {
	name string
	// locals are what lowering the let declared.
	locals []*ir.Var
	ast    *ast.AST
	label  string
}

func declarations(body []ir.Stmt) []*ir.Var {
	var out []*ir.Var
	ir.Walk(body, func(s ir.Stmt) {
		switch s := s.(type) {
		case *ir.Let:
			out = append(out, s.Var)
		case *ir.NewList:
			out = append(out, s.Var)
		}
	}, func(ir.Expr) {})
	return out
}

// checkRead rejects a let that must still run, but whose uses folded away.
func (l *lowerer) checkRead(body []ir.Stmt, lets []namedLet) {
	declared, used := map[*ir.Var]bool{}, consumed(body)
	for _, v := range declarations(body) {
		declared[v] = true
	}
	for _, let := range lets {
		if slices.ContainsFunc(let.locals, func(v *ir.Var) bool { return declared[v] && !used[v] && !(l.tolerant && l.unsafeLocals[v]) }) {
			l.ast, l.label, l.at = let.ast, let.label, let.ast.Expr().ID()
			l.fail("%s can fail, and nothing reads it once constants are folded", let.name)
		}
	}
}

func (l *lowerer) key(m, k ir.Expr) {
	if !same(*m.Type().Key, k.Type()) {
		l.fail("the key of %s cannot be %s", m.Type(), k.Type())
	}
}

// entry names a key of a map, or is "" when it cannot be followed.
func entry(m, k ir.Expr) string {
	key := path(k)
	switch size := asIndex(k).(type) {
	case *ir.Ref:
		key = path(size)
	case *ir.Len:
		if p := path(size.X); p != "" {
			key = "size " + p
		}
	}
	if c, ok := k.(*ir.Const); ok {
		key = fmt.Sprintf("%T %#v", c.Value, c.Value)
	}
	if path(m) == "" || key == "" {
		return ""
	}
	return path(m) + "[" + key + "]"
}

// found lists the keys that are present when cond equals truth.
func found(cond ir.Expr, truth bool) []string {
	switch c := cond.(type) {
	case *ir.HasKey:
		if truth {
			if e := entry(c.X, c.Key); e != "" {
				return []string{e}
			}
		}
	case *ir.Unary:
		if c.Op == ir.Not {
			return found(c.X, !truth)
		}
	case *ir.Binary:
		if c.Op == ir.And && truth || c.Op == ir.Or && !truth {
			return append(found(c.X, truth), found(c.Y, truth)...)
		}
	}
	return nil
}

// assume lowers what runs only when cond equals truth.
func (l *lowerer) assume(cond ir.Expr, truth bool, lower func()) {
	var added []string
	for _, e := range found(cond, truth) {
		if !l.present[e] {
			l.present[e] = true
			added = append(added, e)
		}
	}
	lower()
	for _, e := range added {
		delete(l.present, e)
	}
}

// uses reports a kind in the signature, its records or the host.
func uses(fn *load.Function, kind ir.Kind) bool {
	types := []ir.Type{fn.Result}
	for _, p := range fn.Params {
		types = append(types, p.Type)
	}
	if fn.Host != nil {
		for _, m := range fn.Host.Methods {
			types = append(types, m.Result)
			for _, p := range m.Params {
				types = append(types, p.Type)
			}
		}
	}
	seen := map[*ir.Message]bool{}
	for len(types) > 0 {
		t := types[len(types)-1]
		types = types[:len(types)-1]
		switch {
		case t.Kind == kind:
			return true
		case t.Elem != nil:
			types = append(types, *t.Elem)
		case t.Message != nil && !seen[t.Message]:
			seen[t.Message] = true
			for _, f := range t.Message.Fields {
				types = append(types, f.Type)
			}
		}
	}
	return false
}
