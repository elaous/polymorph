package lower

import (
	"regexp"
	"strings"

	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/types"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
)

func stringConst(s string) ir.Expr { return &ir.Const{T: ir.Scalar(ir.String), Value: s} }

// appended returns what a chain of concatenations adds to v, or nil.
func appended(x ir.Expr, v *ir.Var) ir.Expr {
	b, ok := x.(*ir.Binary)
	if !ok || b.Op != ir.Add || b.X.Type().Kind != ir.String {
		return nil
	}
	if r, ok := b.X.(*ir.Ref); ok && r.Var == v {
		return b.Y
	}
	if rest := appended(b.X, v); rest != nil {
		return &ir.Binary{Op: ir.Add, X: rest, Y: b.Y}
	}
	return nil
}

var stringTests = map[string]func(s, t string) bool{
	ir.StartsWith: strings.HasPrefix, ir.EndsWith: strings.HasSuffix, ir.Contains: strings.Contains,
}

func (l *lowerer) stringTest(name string, x, y ir.Expr) ir.Expr {
	if a, ok := x.(*ir.Const); ok {
		if b, ok := y.(*ir.Const); ok {
			return boolConst(stringTests[name](a.Value.(string), b.Value.(string)))
		}
	}
	return &ir.Call{Func: name, Args: []ir.Expr{x, y}, T: ir.Scalar(ir.Bool)}
}

func (l *lowerer) isSplit(x ir.Expr) bool {
	switch x := x.(type) {
	case *ir.Call:
		return x.Func == ir.Split
	case *ir.Ref:
		return l.splits[x.Var]
	}
	return false
}

// fixedValue reads a literal or a constant.
func fixedValue(e ast.Expr, env *scope) (any, bool) {
	switch e.Kind() {
	case ast.LiteralKind:
		switch v := e.AsLiteral().Value().(type) {
		case int64, uint64, string:
			return v, true
		}
	case ast.CallKind:
		call := e.AsCall()
		to, ok := conversions[call.FunctionName()]
		if !ok || call.IsMemberFunction() || len(call.Args()) != 1 || !to.Integer() {
			break
		}
		value, ok := fixedValue(call.Args()[0], env)
		if _, text := value.(string); !ok || text {
			break
		}
		from := ir.Int64
		if _, unsigned := value.(uint64); unsigned {
			from = ir.Uint64
		}
		if v := load.Convert(to, load.Value(from, value)); !types.IsError(v) {
			return load.GoValue(v), true
		}
	case ast.IdentKind:
		for s := env; s != nil; s = s.parent {
			if s.name != e.AsIdent() {
				continue
			}
			c, ok := s.value.(*ir.Const)
			if !ok || c.Named == nil {
				break
			}
			return c.Value, true
		}
	}
	return nil, false
}

// fixedString reads a string literal or constant.
func fixedString(e ast.Expr, env *scope) (string, bool) {
	value, _ := fixedValue(e, env)
	text, ok := value.(string)
	return text, ok
}

// replace lowers s.replace(old, new), both literals or constants.
func (l *lowerer) replace(x ir.Expr, args []ast.Expr, env *scope) ir.Expr {
	if len(args) != 2 {
		l.fail("replace with a limit is not supported")
	}
	var texts [2]string
	for i, arg := range args {
		text, fixed := fixedString(arg, env)
		l.at = arg.ID()
		if !fixed || i == 0 && text == "" {
			l.fail("replace takes two string literals or constants, the first not empty")
		}
		texts[i] = text
	}
	if c, ok := x.(*ir.Const); ok {
		return stringConst(strings.ReplaceAll(c.Value.(string), texts[0], texts[1]))
	}
	return &ir.Call{Func: ir.Replace, Args: []ir.Expr{x, stringConst(texts[0]), stringConst(texts[1])}, T: ir.Scalar(ir.String)}
}

var literalArguments = map[string]string{
	ir.Matches: "pattern", ir.Split: "separator", ir.Strip: "cutset", ir.Rstrip: "cutset",
}

// stringLibrary lowers the functions whose argument is fixed.
func (l *lowerer) stringLibrary(name string, x ir.Expr, args []ast.Expr, env *scope) ir.Expr {
	if len(args) != 1 {
		l.fail("%s with a limit is not supported", name)
	}
	text, fixed := fixedString(args[0], env)
	l.at = args[0].ID()
	if !fixed || text == "" {
		l.fail("the %s of %s must be a non-empty string literal or constant", literalArguments[name], name)
	}
	c, folds := x.(*ir.Const)
	call := &ir.Call{Func: name, Args: []ir.Expr{x, stringConst(text)}, T: ir.Scalar(ir.String)}
	switch name {
	case ir.Matches:
		pattern, err := portablePattern(text)
		if err != nil {
			l.fail("the pattern of matches %v", err)
		}
		if folds {
			return boolConst(regexp.MustCompile(text).MatchString(c.Value.(string)))
		}
		call.Args[1], call.T = stringConst(pattern), ir.Scalar(ir.Bool)
	case ir.Split:
		call.T = ir.ListOf(ir.Scalar(ir.String))
	case ir.Strip:
		if folds {
			return stringConst(strings.Trim(c.Value.(string), text))
		}
	case ir.Rstrip:
		if folds {
			return stringConst(strings.TrimRight(c.Value.(string), text))
		}
	}
	return call
}

func (l *lowerer) lowerASCII(x ir.Expr) ir.Expr {
	if c, ok := x.(*ir.Const); ok {
		return stringConst(strings.Map(func(r rune) rune {
			if 'A' <= r && r <= 'Z' {
				return r + 'a' - 'A'
			}
			return r
		}, c.Value.(string)))
	}
	return &ir.Call{Func: ir.LowerASCII, Args: []ir.Expr{x}, T: ir.Scalar(ir.String)}
}
