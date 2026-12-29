package lower

import (
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"github.com/elaous/polymorph/fn/ir"
)

// children returns the subexpressions of e with the names each one hides.
func children(e ast.Expr) (out []ast.Expr, hidden []map[string]bool) {
	add := func(c ast.Expr, names ...string) {
		m := map[string]bool{}
		for _, n := range names {
			m[n] = true
		}
		out, hidden = append(out, c), append(hidden, m)
	}
	switch e.Kind() {
	case ast.SelectKind:
		add(e.AsSelect().Operand())
	case ast.CallKind:
		if e.AsCall().IsMemberFunction() {
			add(e.AsCall().Target())
		}
		for _, a := range e.AsCall().Args() {
			add(a)
		}
	case ast.ListKind:
		for _, a := range e.AsList().Elements() {
			add(a)
		}
	case ast.MapKind:
		for _, entry := range e.AsMap().Entries() {
			add(entry.AsMapEntry().Key())
			add(entry.AsMapEntry().Value())
		}
	case ast.StructKind:
		for _, f := range e.AsStruct().Fields() {
			add(f.AsStructField().Value())
		}
	case ast.ComprehensionKind:
		c := e.AsComprehension()
		add(c.IterRange())
		add(c.AccuInit())
		add(c.LoopCondition(), c.IterVar(), c.AccuVar())
		add(c.LoopStep(), c.IterVar(), c.AccuVar())
		add(c.Result(), c.AccuVar())
	}
	return out, hidden
}

// refs reports whether e reads the variable.
func refs(e ast.Expr, name string) bool {
	if e.Kind() == ast.IdentKind {
		return e.AsIdent() == name
	}
	kids, hidden := children(e)
	for i, c := range kids {
		if !hidden[i][name] && refs(c, name) {
			return true
		}
	}
	return false
}

// additive reports whether every outcome of a step is acc or acc±t.
func additive(e ast.Expr, acc string) bool {
	isAcc := func(x ast.Expr) bool { return x.Kind() == ast.IdentKind && x.AsIdent() == acc }
	if e.Kind() != ast.CallKind {
		return isAcc(e)
	}
	args := e.AsCall().Args()
	switch e.AsCall().FunctionName() {
	case operators.Conditional:
		return additive(args[1], acc) && additive(args[2], acc)
	case operators.Add:
		return isAcc(args[0]) && !refs(args[1], acc) || isAcc(args[1]) && !refs(args[0], acc)
	case operators.Subtract:
		return isAcc(args[0]) && !refs(args[1], acc)
	}
	return false
}

// strict reports whether a failed value of the variable always makes e fail in CEL.
func strict(e ast.Expr, name string) bool {
	return strictness{}.of(e, name)
}

// strictness remembers answers; cel.bind asks twice per level.
type strictness map[struct {
	e    ast.Expr
	name string
}]bool

func (s strictness) of(e ast.Expr, name string) bool {
	key := struct {
		e    ast.Expr
		name string
	}{e, name}
	found, ok := s[key]
	if !ok {
		found = s.decide(e, name)
		s[key] = found
	}
	return found
}

func (s strictness) decide(e ast.Expr, name string) bool {
	switch e.Kind() {
	case ast.IdentKind:
		return e.AsIdent() == name
	case ast.CallKind:
		args := e.AsCall().Args()
		switch e.AsCall().FunctionName() {
		case operators.LogicalAnd, operators.LogicalOr:
			return false
		case operators.Conditional:
			return s.of(args[0], name) || s.of(args[1], name) && s.of(args[2], name)
		}
	case ast.ComprehensionKind:
		c := e.AsComprehension()
		acc := c.AccuVar()
		switch {
		case isBind(c):
			return acc != name && s.of(c.Result(), name) ||
				s.of(c.Result(), acc) && s.of(c.AccuInit(), name)
		case s.of(c.IterRange(), name):
			return true
		case isReduce(c):
			return s.of(c.AccuInit(), name) && s.of(c.LoopStep(), acc)
		}
		return false
	}
	kids, _ := children(e)
	for _, c := range kids {
		if s.of(c, name) {
			return true
		}
	}
	return false
}

func isBind(c ast.ComprehensionExpr) bool { return c.IterVar() == "#unused" }

func isReduce(c ast.ComprehensionExpr) bool {
	return !isBind(c) && c.AccuVar() != "__result__" && c.AccuVar() != "@result"
}

// failures lists how body can fail; NoFailure stands for any way.
func failures(body []ir.Stmt) map[ir.FailKind]bool {
	out := map[ir.FailKind]bool{}
	ir.Walk(body, func(s ir.Stmt) { statementFailure(s, out) }, func(e ir.Expr) { exprFailure(e, out) })
	return out
}

func statementFailure(s ir.Stmt, out map[ir.FailKind]bool) {
	switch s := s.(type) {
	case *ir.Insert:
		out[ir.DuplicateKey] = true
	case *ir.Fail:
		out[ir.NoFailure] = true
	case *ir.YieldAll:
		if s.Value.Func.ItemsFail {
			out[ir.NoFailure] = true
		}
	}
}

func exprFailure(e ir.Expr, out map[ir.FailKind]bool) {
	switch kind := ir.Failure(e); kind {
	case ir.NoFailure:
	case ir.CallFailed, ir.HostFailed:
		out[ir.NoFailure] = true
	default:
		out[kind] = true
	}
}
