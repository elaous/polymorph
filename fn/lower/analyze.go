package lower

import (
	"maps"
	"slices"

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
	switch e.Kind() {
	case ast.IdentKind:
		return e.AsIdent() == name
	case ast.CallKind:
		args := e.AsCall().Args()
		switch e.AsCall().FunctionName() {
		case operators.LogicalAnd, operators.LogicalOr:
			return false
		case operators.Conditional:
			return strict(args[0], name) || strict(args[1], name) && strict(args[2], name)
		}
	case ast.ComprehensionKind:
		c := e.AsComprehension()
		acc := c.AccuVar()
		switch {
		case isBind(c):
			return acc != name && strict(c.Result(), name) ||
				strict(c.Result(), acc) && strict(c.AccuInit(), name)
		case strict(c.IterRange(), name):
			return true
		case isReduce(c):
			return strict(c.AccuInit(), name) && strict(c.LoopStep(), acc)
		}
		return false
	}
	kids, _ := children(e)
	for _, c := range kids {
		if strict(c, name) {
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

// preempts reports a step failure that cel-go puts before the initial one.
// cel-go evaluates the initial value only when acc is first read.
func preempts(initial map[ir.FailKind]bool, body []ir.Stmt, acc *ir.Var, step ast.Expr, name string) bool {
	if len(initial) == 0 {
		return false
	}
	before := newPrefix(acc, nil)
	before.block(body)
	found := before.failures
	// Lowering reads acc early or absorbably here.
	if deferred(step, name) {
		found = failures(body)
	}
	if len(found) == 0 {
		return false
	}
	maps.Copy(found, initial)
	return len(found) > 1 || found[ir.NoFailure]
}

// precedes reports a body failure that cel-go puts before the bound value's.
func (l *lowerer) precedes(value map[ir.FailKind]bool, body []ir.Stmt, v *ir.Var) bool {
	before := newPrefix(v, l.lazy)
	before.block(body)
	found := before.failures
	if len(found) == 0 {
		return false
	}
	maps.Copy(found, value)
	return len(found) > 1 || found[ir.NoFailure]
}

// deferred reports name under && or ||, or in a cel.bind value.
func deferred(e ast.Expr, name string) bool {
	switch {
	case e.Kind() == ast.CallKind:
		f := e.AsCall().FunctionName()
		if (f == operators.LogicalAnd || f == operators.LogicalOr) && refs(e, name) {
			return true
		}
	case e.Kind() == ast.ComprehensionKind && isBind(e.AsComprehension()):
		init := e.AsComprehension().AccuInit()
		if init.Kind() != ast.IdentKind && refs(init, name) {
			return true
		}
	}
	kids, _ := children(e)
	return slices.ContainsFunc(kids, func(c ast.Expr) bool { return deferred(c, name) })
}

// prefix collects the failures that can precede reading acc.
type prefix struct {
	acc      *ir.Var
	failures map[ir.FailKind]bool
	// lazy holds the statements that cel-go runs at a first read.
	lazy    map[*ir.Var][]ir.Stmt
	owner   map[ir.Stmt]*ir.Var
	pending map[*ir.Var]bool
}

func newPrefix(acc *ir.Var, lazy map[*ir.Var][]ir.Stmt) *prefix {
	p := &prefix{acc: acc, failures: map[ir.FailKind]bool{}, lazy: lazy, owner: map[ir.Stmt]*ir.Var{}, pending: map[*ir.Var]bool{}}
	for v, stmts := range lazy {
		for _, s := range stmts {
			p.owner[s] = v
		}
	}
	return p
}

// block reports whether body always reads acc.
func (p *prefix) block(body []ir.Stmt) bool {
	for _, s := range body {
		if v := p.owner[s]; v != nil && v != p.acc {
			p.pending[v] = true
			continue
		}
		for _, e := range ir.Exprs(s) {
			if p.expr(e) {
				return true
			}
		}
		statementFailure(s, p.failures)
		if branch, ok := s.(*ir.If); ok {
			then, other := p.block(branch.Then), p.block(branch.Else)
			if then && other {
				return true
			}
			continue
		}
		for _, inner := range ir.Blocks(s) {
			p.block(inner)
		}
	}
	return false
}

// expr reports whether e always reads acc; lazy operands never fail.
func (p *prefix) expr(e ir.Expr) bool {
	if r, ok := e.(*ir.Ref); ok {
		if p.pending[r.Var] {
			return p.force(r.Var)
		}
		return r.Var == p.acc
	}
	if b, ok := e.(*ir.Binary); ok && (b.Op == ir.And || b.Op == ir.Or) {
		return p.expr(b.X)
	}
	if c, ok := e.(*ir.Cond); ok {
		return p.expr(c.If) || p.expr(c.Then) && p.expr(c.Else)
	}
	for _, o := range ir.Operands(e) {
		if p.expr(o) {
			return true
		}
	}
	exprFailure(e, p.failures)
	return false
}

// force runs a lazy value and reports whether it read acc.
func (p *prefix) force(v *ir.Var) bool {
	delete(p.pending, v)
	stmts := p.lazy[v]
	for _, s := range stmts {
		delete(p.owner, s)
	}
	return p.block(stmts)
}

// boundVar is the variable that name reads, if it has one.
func boundVar(env *scope, name string) *ir.Var {
	var x ir.Expr
	for s := env; s != nil && x == nil; s = s.parent {
		if s.name == name {
			x = s.value
		}
	}
	if size, ok := x.(*ir.IndexToInt64); ok {
		x = size.X
	}
	if r, ok := x.(*ir.Ref); ok {
		return r.Var
	}
	return nil
}
