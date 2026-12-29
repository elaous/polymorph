package load

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/types"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/syntax"
)

// Constant is a declared constant and the CEL that gave its value.
type Constant struct {
	*ir.Constant
	AST *cel.Ast
	// Earlier are the constants its CEL can name.
	Earlier []*Constant
	// Problem returns an error at this constant.
	Problem func(at Position, message string) Problem

	// source holds where its CEL starts.
	source *Function
}

// Locate returns the line and column of a node of a.
func (c *Constant) Locate(a *ast.AST, id int64) (line, column int) { return c.source.Locate(a, id) }

// Bounds what a constant expression can cost the compiler.
const (
	maxConstantText = syntax.MaxSize
	maxConstantCost = 10_000_000
)

// constants evaluates the constants of each input, in the order written.
func (p *polyLoader) constants(inputs []*polyFile) map[*polyFile][]*Constant {
	out := map[*polyFile][]*Constant{}
	registry, err := types.NewRegistry()
	if err != nil {
		p.loader.add(Problem{File: inputs[0].name, Message: err.Error()})
		return out
	}
	base, err := newEnv(&provider{Registry: registry, pkg: p.file.Package}, &Function{}, nil,
		cel.ParserExpressionSizeLimit(-1))
	if err != nil {
		p.loader.add(Problem{File: inputs[0].name, Message: err.Error()})
		return out
	}
	service := p.className(inputs)
	names := map[string]string{}
	for _, f := range inputs {
		for _, decl := range f.tree.Constants {
			if first, ok := names[decl.Name]; ok {
				p.fail(f.name, decl.Pos, "%s: this name is already declared in %s", decl.Name, first)
				continue
			}
			names[decl.Name] = f.name
			c := &Constant{
				Constant: &ir.Constant{Service: service, Name: decl.Name, Doc: decl.Doc, Private: decl.Private},
				Earlier:  slices.Clip(out[f]),
				Problem: func(at Position, message string) Problem {
					line, column := at.Line, at.Column
					if line == 0 {
						line, column = decl.Pos.Line, decl.Pos.Column
					}
					return Problem{f.name, line, column, decl.Name + ": " + message}
				},
			}
			if !p.evaluate(base, f, decl, c) {
				// Later constants and bodies cannot be checked without it.
				return out
			}
			out[f] = append(out[f], c)
			p.file.Constants = append(p.file.Constants, c)
		}
	}
	return out
}

func (p *polyLoader) evaluate(base *cel.Env, f *polyFile, decl *syntax.Constant, c *Constant) bool {
	at := Position{Line: decl.Value.Start.Line, Column: decl.Value.Start.Column}
	fail := func(format string, args ...any) bool {
		p.loader.add(c.Problem(at, fmt.Sprintf(format, args...)))
		return false
	}
	var want ir.Type
	if decl.Type != nil {
		kind, ok := kinds[decl.Type.Name]
		if !ok || decl.Type.Elem != nil || kind == ir.Bytes {
			p.fail(f.name, decl.Type.Pos, "%s: a constant is a number, bool or string", decl.Name)
			return false
		}
		want = ir.Scalar(kind)
	}
	source, origin := f.tree.Text(decl.Value), originOf(decl.Value)
	c.source = &Function{Problem: c.Problem}
	parsed, issues := base.Parse(source)
	if issues.Err() != nil {
		p.compile(c.source, base, "value", source, origin)
		return false
	}
	var options []cel.EnvOption
	values := map[string]any{}
	referred, text := false, 0
	root := ast.NavigateAST(parsed.NativeRep())
	for _, e := range ast.MatchDescendants(root, func(ast.NavigableExpr) bool { return true }) {
		switch e.Kind() {
		case ast.ComprehensionKind, ast.ListKind, ast.MapKind, ast.StructKind:
			if e.Kind() == ast.ListKind && isExtreme(e) {
				continue
			}
			return fail("a constant cannot build a list, map or struct")
		case ast.CallKind:
			switch name := e.AsCall().FunctionName(); name {
			case "range", "split":
				return fail("a constant cannot build a list, map or struct")
			}
		case ast.IdentKind:
			i := slices.IndexFunc(c.Earlier, func(o *Constant) bool { return o.Name == e.AsIdent() })
			if i < 0 {
				continue
			}
			referred = true
			o := c.Earlier[i]
			if s, ok := o.Value.(string); ok {
				text += len(s)
			}
			if _, seen := values[o.Name]; !seen {
				options = append(options, cel.Variable(o.Name, CELType(o.Type)))
				values[o.Name] = Value(o.Type.Kind, o.Value)
			}
		}
	}
	if text > maxConstantText {
		return fail("the constant is longer than 1 MiB")
	}
	env, err := base.Extend(options...)
	if err != nil {
		return fail("%v", err)
	}
	compiled := p.compile(c.source, env, "value", source, origin)
	if compiled == nil {
		return false
	}
	c.AST = compiled
	program, err := env.Program(compiled, cel.CostLimit(maxConstantCost))
	if err != nil {
		return fail("%v", err)
	}
	v, _, err := program.Eval(values)
	if err != nil {
		return fail("constant expression always fails: %v", err)
	}
	got, ok := scalarType(compiled.OutputType())
	if !ok || got.Kind == ir.Bytes {
		return fail("a constant is a number, bool or string")
	}
	value := GoValue(v)
	literalNumber := compiled.NativeRep().Expr().Kind() == ast.LiteralKind && got.Kind.Numeric()
	switch {
	case decl.Type == nil:
		// A u suffix alone does not make a constant unsigned.
		u, unsigned := value.(uint64)
		if unsigned && !referred && !converts(compiled) && u <= math.MaxInt64 {
			got, value = ir.Scalar(ir.Int64), int64(u)
		}
		want = got
	case literalNumber && want.Kind.Integer() && got.Kind.Integer():
		if types.IsError(Convert(want.Kind, v)) {
			return fail("%s does not hold the value", want)
		}
		value = GoValue(Convert(want.Kind, v))
	case literalNumber && want.Kind.Float() && got.Kind.Integer():
		return fail("an integer literal is not a float: write %s.0", strings.TrimSuffix(f.tree.Text(decl.Value), "u"))
	case literalNumber && want.Kind == ir.Float32:
		value = GoValue(Convert(want.Kind, v))
	case got.Kind != want.Kind:
		return fail("the value has type %s, not %s", got, want)
	}
	if x, ok := value.(float64); ok && (math.IsNaN(x) || math.IsInf(x, 0) || x == 0 && math.Signbit(x)) {
		return fail("a constant cannot be NaN, infinite or -0.0")
	}
	if s, ok := value.(string); ok && len(s) > maxConstantText {
		return fail("the constant is longer than 1 MiB")
	}
	c.Type, c.Value = want, value
	return true
}

// isExtreme reports the list argument of math.least or math.greatest.
func isExtreme(e ast.NavigableExpr) bool {
	parent, ok := e.Parent()
	if !ok || parent.Kind() != ast.CallKind {
		return false
	}
	name := parent.AsCall().FunctionName()
	return name == "math.@min" || name == "math.@max"
}

// converts reports a call that fixes a width.
func converts(a *cel.Ast) bool {
	root := ast.NavigateAST(a.NativeRep())
	return len(ast.MatchDescendants(root, func(e ast.NavigableExpr) bool {
		if e.Kind() != ast.CallKind {
			return false
		}
		_, ok := kinds[e.AsCall().FunctionName()]
		return ok || e.AsCall().FunctionName() == "uint"
	})) > 0
}

func scalarType(t *types.Type) (ir.Type, bool) {
	for _, kind := range kinds {
		if CELType(ir.Scalar(kind)).String() == t.String() {
			return ir.Scalar(kind), true
		}
	}
	return ir.Type{}, false
}

// unused rejects private constants that no function or public constant reads.
func (p *polyLoader) unused(functions []*polyFunction, constants map[*polyFile][]*Constant) {
	read := map[*Constant]bool{}
	mark := func(visible map[string]*Constant, a *cel.Ast) {
		if a == nil {
			return
		}
		root := ast.NavigateAST(a.NativeRep())
		for _, e := range ast.MatchDescendants(root, ast.KindMatcher(ast.IdentKind)) {
			if c := visible[e.AsIdent()]; c != nil {
				read[c] = true
			}
		}
	}
	for _, fn := range functions {
		mark(fn.named, fn.Body)
		for _, s := range fn.Statements {
			mark(fn.named, s.AST)
			mark(fn.named, s.MessageAST)
		}
	}
	// Later constants come first, so one pass follows the chains.
	for i := len(p.file.Constants) - 1; i >= 0; i-- {
		if c := p.file.Constants[i]; !c.Private || read[c] {
			earlier := map[string]*Constant{}
			for _, e := range ast.MatchDescendants(ast.NavigateAST(c.AST.NativeRep()), ast.KindMatcher(ast.IdentKind)) {
				if j := slices.IndexFunc(c.Earlier, func(o *Constant) bool { return o.Name == e.AsIdent() }); j >= 0 {
					earlier[e.AsIdent()] = c.Earlier[j]
				}
			}
			mark(earlier, c.AST)
		}
	}
	for _, c := range p.file.Constants {
		if c.Private && !read[c] {
			p.loader.add(c.Problem(Position{}, "a private constant that nothing reads"))
		}
	}
}
