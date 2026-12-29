package lower

import (
	"maps"

	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/types"

	"github.com/elaous/polymorph/fn/ir"
)

// precedes reports a body failure that cel-go puts before the bound value's.
func (l *lowerer) precedes(value map[ir.FailKind]bool, body ast.Expr, name string) bool {
	o := &order{ast: l.ast, safe: l.safe, name: name, failures: map[ir.FailKind]bool{}}
	o.reads(body, nil, map[*lazy]bool{})
	if len(o.failures) == 0 {
		return false
	}
	maps.Copy(o.failures, value)
	return len(o.failures) > 1 || o.failures[ir.NoFailure]
}

// orders lists how a step can fail, and how before it reads the accumulator.
func (l *lowerer) orders(c ast.ComprehensionExpr) (before, all map[ir.FailKind]bool) {
	item := &lazy{name: c.IterVar()}
	early := &order{ast: l.ast, safe: l.safe, name: c.AccuVar(), failures: map[ir.FailKind]bool{}}
	early.reads(c.LoopStep(), item, map[*lazy]bool{})
	// No identifier is empty, so this reads the whole step.
	whole := &order{ast: l.ast, safe: l.safe, failures: map[ir.FailKind]bool{}}
	whole.reads(c.LoopStep(), item, map[*lazy]bool{})
	return early.failures, whole.failures
}

// note records whether the operation that e lowered to can fail.
func (l *lowerer) note(e ast.Expr, x ir.Expr) {
	switch x.(type) {
	case *ir.Binary, *ir.Unary, *ir.Convert, *ir.At, *ir.CheckedAt, *ir.Lookup, *ir.Const:
		key := node{l.ast, e.ID()}
		safe, seen := l.safe[key]
		l.safe[key] = (safe || !seen) && ir.Failure(x) == ir.NoFailure
	}
}

// replaces reports a later failure that can differ from an earlier one.
func replaces(before, all map[ir.FailKind]bool) bool {
	for kind := range before {
		// Lowering may have proven some operations safe.
		if (all[kind] || kind == ir.NoFailure) && len(all) > 1 {
			return true
		}
	}
	return all[ir.NoFailure] && len(before) > 0
}

// replaced rejects a map or filter where a later item can replace a failure.
func (l *lowerer) replaced(e ast.Expr) {
	if e.Kind() == ast.ComprehensionKind {
		c := e.AsComprehension()
		if !isBind(c) && !isReduce(c) && quantifier(c) == "" {
			before, all := l.orders(c)
			if len(before) > 0 && (len(all) > 1 || all[ir.NoFailure]) {
				l.at = c.LoopStep().ID()
				l.fail("the condition and the value of map() or filter() can fail in different ways, and CEL lets a later item replace the failure: use filter() and map() separately, each failing in one way")
			}
		}
	}
	kids, _ := children(e)
	for _, k := range kids {
		l.replaced(k)
	}
}

// lazy is an inner name; a nil value cannot fail when read.
type lazy struct {
	name   string
	value  ast.Expr
	parent *lazy
}

// order walks as cel-go evaluates, up to the first read of name.
type order struct {
	ast      *ast.AST
	safe     map[node]bool
	name     string
	failures map[ir.FailKind]bool
}

// reads reports whether e always reads the name.
func (o *order) reads(e ast.Expr, inner *lazy, done map[*lazy]bool) bool {
	switch e.Kind() {
	case ast.IdentKind:
		for v := inner; v != nil; v = v.parent {
			if v.name != e.AsIdent() {
				continue
			}
			if v.value == nil || done[v] {
				return false
			}
			done[v] = true
			return o.reads(v.value, v.parent, done)
		}
		return e.AsIdent() == o.name
	case ast.SelectKind:
		return o.reads(e.AsSelect().Operand(), inner, done)
	case ast.ListKind:
		return o.all(e.AsList().Elements(), inner, done)
	case ast.StructKind:
		for _, f := range e.AsStruct().Fields() {
			if o.reads(f.AsStructField().Value(), inner, done) {
				return true
			}
		}
	case ast.MapKind:
		for _, entry := range e.AsMap().Entries() {
			m := entry.AsMapEntry()
			if o.all([]ast.Expr{m.Key(), m.Value()}, inner, done) {
				return true
			}
		}
		o.failures[ir.DuplicateKey] = true
	case ast.CallKind:
		return o.call(e, inner, done)
	case ast.ComprehensionKind:
		return o.comprehension(e.AsComprehension(), inner, done)
	}
	return false
}

func (o *order) all(list []ast.Expr, inner *lazy, done map[*lazy]bool) bool {
	for _, e := range list {
		if o.reads(e, inner, done) {
			return true
		}
	}
	return false
}

// maybe walks code that may not run.
func (o *order) maybe(e ast.Expr, inner *lazy, done map[*lazy]bool) bool {
	return o.reads(e, inner, maps.Clone(done))
}

func (o *order) call(e ast.Expr, inner *lazy, done map[*lazy]bool) bool {
	call := e.AsCall()
	args := call.Args()
	if call.IsMemberFunction() {
		args = append([]ast.Expr{call.Target()}, args...)
	}
	switch call.FunctionName() {
	case operators.LogicalAnd, operators.LogicalOr:
		// The other side can absorb a failed read.
		o.maybe(args[0], inner, done)
		o.maybe(args[1], inner, done)
		return false
	case operators.Conditional:
		if o.reads(args[0], inner, done) {
			return true
		}
		then, other := o.maybe(args[1], inner, done), o.maybe(args[2], inner, done)
		return then && other
	}
	if o.all(args, inner, done) {
		return true
	}
	o.own(e, args)
	return false
}

func (o *order) comprehension(c ast.ComprehensionExpr, inner *lazy, done map[*lazy]bool) bool {
	if isBind(c) {
		return o.reads(c.Result(), &lazy{c.AccuVar(), c.AccuInit(), inner}, done)
	}
	if o.reads(c.IterRange(), inner, done) {
		return true
	}
	acc := &lazy{name: c.AccuVar(), parent: inner}
	if isReduce(c) {
		acc.value = c.AccuInit()
	}
	loop := &lazy{name: c.IterVar(), parent: acc}
	ran := maps.Clone(done)
	if !o.reads(c.LoopCondition(), loop, ran) {
		o.reads(c.LoopStep(), loop, ran)
	}
	return o.reads(c.Result(), acc, done)
}

// own adds the ways the operation itself can fail.
func (o *order) own(e ast.Expr, args []ast.Expr) {
	if o.safe[node{o.ast, e.ID()}] {
		return
	}
	name := e.AsCall().FunctionName()
	kind := o.ast.GetType(e.ID()).Kind()
	whole := kind == types.IntKind || kind == types.UintKind
	add := func(k ir.FailKind) { o.failures[k] = true }
	switch name {
	case operators.Add, operators.Subtract, operators.Multiply, operators.Negate, ir.Abs:
		if whole {
			add(ir.Overflow)
		}
	case operators.Divide:
		if whole {
			add(ir.DivisionByZero)
		}
	case operators.Modulo:
		add(ir.ModulusByZero)
	case operators.Index, "at":
		if o.ast.GetType(args[0].ID()).Kind() == types.MapKind {
			add(ir.KeyNotFound)
		} else {
			add(ir.IndexOutOfRange)
		}
	case "lists.range":
		add(ir.RangeOutOfBounds)
	case "math.@min", "math.@max":
		add(ir.NaNComparison)
		add(ir.EmptyList)
	case operators.Equals, operators.NotEquals, operators.Less, operators.LessEquals, operators.Greater,
		operators.GreaterEquals, operators.LogicalNot, operators.In, operators.NotStrictlyFalse, "size", "set", "list", ir.Sqrt,
		ir.StartsWith, ir.EndsWith, ir.Contains, ir.Matches, ir.Split, ir.Strip, ir.Rstrip, ir.LowerASCII,
		ir.Replace:
	default:
		switch to, ok := conversions[name]; {
		case !ok:
			add(ir.NoFailure)
		case args[0].Kind() == ast.LiteralKind:
		case to == ir.String:
			if o.ast.GetType(args[0].ID()).Kind() == types.BytesKind {
				add(ir.InvalidUTF8)
			}
		case !lossless(to, o.ast.GetType(args[0].ID()).Kind()):
			add(ir.ConversionOutOfRange)
		}
	}
}

// lossless reports a conversion that every value survives.
func lossless(to ir.Kind, from types.Kind) bool {
	switch to {
	case ir.Int64:
		return from == types.IntKind
	case ir.Uint64:
		return from == types.UintKind
	case ir.Float64, ir.Bytes:
		return true
	}
	return false
}
