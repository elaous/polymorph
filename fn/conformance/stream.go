package conformance

import (
	"maps"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
)

const sourceName = "__source"

// items evaluates a stream one item at a time.
type items struct {
	// elements are those of a list value.
	elements []cel.Program
	// chain maps and filters a one-item list in place of source.
	source, chain cel.Program
}

func streamed(env *cel.Env, body *cel.Ast) (*items, error) {
	native := body.NativeRep()
	refs := maps.Clone(native.ReferenceMap())
	plan := func(e ast.Expr) (cel.Program, error) {
		return env.PlanProgram(ast.NewCheckedAST(ast.NewAST(e, native.SourceInfo()), native.TypeMap(), refs))
	}
	out := &items{}
	if e := native.Expr(); e.Kind() == ast.ListKind {
		for _, element := range e.AsList().Elements() {
			program, err := plan(element)
			if err != nil {
				return nil, err
			}
			out.elements = append(out.elements, program)
		}
		return out, nil
	}
	innermost := func(e ast.Expr) ast.Expr {
		for e.Kind() == ast.ComprehensionKind && mapped(e.AsComprehension().AccuVar()) &&
			e.AsComprehension().AccuInit().Kind() == ast.ListKind {
			e = e.AsComprehension().IterRange()
		}
		return e
	}
	var err error
	if out.source, err = plan(innermost(native.Expr())); err != nil {
		return nil, err
	}
	chain := ast.Copy(native).Expr()
	at := innermost(chain)
	at.SetKindCase(ast.NewExprFactory().NewIdent(at.ID(), sourceName))
	refs[at.ID()] = ast.NewIdentReference(sourceName, nil)
	out.chain, err = plan(chain)
	return out, err
}

// mapped reports the accumulator of map and filter.
func mapped(name string) bool { return name == "__result__" || name == "@result" }

// each gives the items up to the first failure.
func (s *items) each(activation map[string]any, give func(ref.Val)) error {
	for _, element := range s.elements {
		v, _, err := element.Eval(activation)
		if err != nil {
			return err
		}
		give(v)
	}
	if s.chain == nil {
		return nil
	}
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
