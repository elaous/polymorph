package conformance

import (
	"maps"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
)

const sourceName = "__source"

// items evaluates a stream one item at a time.
type items interface {
	// each gives the items up to the first failure.
	each(activation map[string]any, give func(ref.Val)) error
}

// elements are those of a list value.
type elements []cel.Program

// chain maps and filters a one-item list in place of source.
type chain struct{ source, chain cel.Program }

// whole is a list that is computed before its first item.
type whole struct{ list cel.Program }

type joined []items

type branch struct {
	cond        cel.Program
	then, other items
}

// called runs another stream where it is reached.
type called struct {
	peer *reference
	args []cel.Program
}

func streamed(env *cel.Env, body *cel.Ast, peers map[string]*reference, bound cel.ProgramOption) (items, error) {
	native := body.NativeRep()
	refs := maps.Clone(native.ReferenceMap())
	plan := func(e ast.Expr) (cel.Program, error) {
		return env.PlanProgram(ast.NewCheckedAST(ast.NewAST(e, native.SourceInfo()), native.TypeMap(), refs), bound)
	}
	plans := func(exprs []ast.Expr) ([]cel.Program, error) {
		out := make([]cel.Program, len(exprs))
		for i, e := range exprs {
			var err error
			if out[i], err = plan(e); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	var build func(ast.Expr) (items, error)
	build = func(e ast.Expr) (items, error) {
		switch e.Kind() {
		case ast.ListKind:
			programs, err := plans(e.AsList().Elements())
			return elements(programs), err
		case ast.CallKind:
			call := e.AsCall()
			args := call.Args()
			if peer := peers[call.FunctionName()]; peer != nil && !call.IsMemberFunction() {
				programs, err := plans(args)
				return called{peer, programs}, err
			}
			switch call.FunctionName() {
			case operators.Conditional:
				cond, err := plan(args[0])
				if err != nil {
					return nil, err
				}
				then, err := build(args[1])
				if err != nil {
					return nil, err
				}
				other, err := build(args[2])
				return branch{cond, then, other}, err
			case operators.Add:
				first, err := build(args[0])
				if err != nil {
					return nil, err
				}
				second, err := build(args[1])
				return joined{first, second}, err
			}
		case ast.ComprehensionKind:
			if mapped(e.AsComprehension().AccuVar()) && e.AsComprehension().AccuInit().Kind() == ast.ListKind {
				return mappedChain(native, refs, e, plan)
			}
		}
		program, err := plan(e)
		return whole{program}, err
	}
	return build(native.Expr())
}

func mappedChain(native *ast.AST, refs map[int64]*ast.ReferenceInfo, e ast.Expr, plan func(ast.Expr) (cel.Program, error)) (items, error) {
	innermost := func(e ast.Expr) ast.Expr {
		for e.Kind() == ast.ComprehensionKind && mapped(e.AsComprehension().AccuVar()) &&
			e.AsComprehension().AccuInit().Kind() == ast.ListKind {
			e = e.AsComprehension().IterRange()
		}
		return e
	}
	var out chain
	var err error
	if out.source, err = plan(innermost(e)); err != nil {
		return nil, err
	}
	copied := ast.NewExprFactory().CopyExpr(e)
	at := innermost(copied)
	id := at.ID()
	at.SetKindCase(ast.NewExprFactory().NewIdent(id, sourceName))
	// Other plans share the reference map.
	previous, had := refs[id]
	refs[id] = ast.NewIdentReference(sourceName, nil)
	out.chain, err = plan(copied)
	if had {
		refs[id] = previous
	} else {
		delete(refs, id)
	}
	return out, err
}

// mapped reports the accumulator of map and filter.
func mapped(name string) bool { return name == "__result__" || name == "@result" }

func (s elements) each(activation map[string]any, give func(ref.Val)) error {
	for _, element := range s {
		v, _, err := element.Eval(activation)
		if err != nil {
			return err
		}
		give(v)
	}
	return nil
}

func (s whole) each(activation map[string]any, give func(ref.Val)) error {
	v, _, err := s.list.Eval(activation)
	if err != nil {
		return err
	}
	for it := v.(traits.Lister).Iterator(); it.HasNext() == types.True; {
		give(it.Next())
	}
	return nil
}

func (s chain) each(activation map[string]any, give func(ref.Val)) error {
	source, _, err := s.source.Eval(activation)
	if err != nil {
		return err
	}
	for it := source.(traits.Lister).Iterator(); it.HasNext() == types.True; {
		activation[sourceName] = types.NewRefValList(types.DefaultTypeAdapter, []ref.Val{it.Next()})
		v, _, err := s.chain.Eval(activation)
		if err != nil {
			return err
		}
		for out := v.(traits.Lister).Iterator(); out.HasNext() == types.True; {
			give(out.Next())
		}
	}
	return nil
}

func (s joined) each(activation map[string]any, give func(ref.Val)) error {
	for _, part := range s {
		if err := part.each(activation, give); err != nil {
			return err
		}
	}
	return nil
}

func (s branch) each(activation map[string]any, give func(ref.Val)) error {
	v, _, err := s.cond.Eval(activation)
	if err != nil {
		return err
	}
	if v == types.True {
		return s.then.each(activation, give)
	}
	return s.other.each(activation, give)
}

func (s called) each(activation map[string]any, give func(ref.Val)) error {
	inner := map[string]any{}
	for i, p := range s.peer.params {
		v, _, err := s.args[i].Eval(activation)
		if err != nil {
			return err
		}
		inner[p.Name] = v
	}
	if err := s.peer.prepare(inner); err != nil {
		return err
	}
	return s.peer.items.each(inner, give)
}
