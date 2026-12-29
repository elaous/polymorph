package conformance

import (
	"fmt"
	"slices"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"github.com/elaous/polymorph/fn/ir"
)

// cel-go cannot look up the added key widths, and words failures itself.
const (
	lookupName = "@polymorph_lookup"
	hasName    = "@polymorph_has"
	putName    = "@polymorph_put"
	keysName   = "@polymorph_keys"
)

func mapFunctions() []cel.EnvOption {
	key, value := cel.TypeParamType("K"), cel.TypeParamType("V")
	return []cel.EnvOption{
		// cel-go walks a map in random order.
		cel.Function(keysName, cel.Overload(keysName, []*cel.Type{cel.MapType(key, value)}, cel.ListType(key),
			cel.UnaryBinding(func(m ref.Val) ref.Val {
				return types.NewRefValList(types.DefaultTypeAdapter, sortedKeys(m.(traits.Mapper)))
			}))),
		// put fails on a repeated key, where cel-go keeps the last.
		cel.Function(putName, cel.Overload(putName, []*cel.Type{cel.MapType(key, value), key, value},
			cel.MapType(key, value), cel.FunctionBinding(put))),
		cel.Function(lookupName, cel.Overload(lookupName, []*cel.Type{cel.MapType(key, value), key}, value,
			cel.BinaryBinding(func(m, k ref.Val) ref.Val {
				if v, ok := find(m.(traits.Mapper), k); ok {
					return v
				}
				return types.NewErr("%s", ir.KeyNotFound.Message())
			}))),
		cel.Function(hasName, cel.Overload(hasName, []*cel.Type{key, cel.MapType(key, value)}, cel.BoolType,
			cel.BinaryBinding(func(k, m ref.Val) ref.Val {
				_, ok := find(m.(traits.Mapper), k)
				return types.Bool(ok)
			}))),
	}
}

func put(args ...ref.Val) ref.Val {
	m, key := args[0].(traits.Mapper), args[1]
	if _, ok := find(m, key); ok {
		return types.NewErr("%s", ir.DuplicateKey.Message())
	}
	out := map[ref.Val]ref.Val{key: args[2]}
	for it := m.Iterator(); it.HasNext() == types.True; {
		k := it.Next()
		out[k] = m.Get(k)
	}
	return types.NewRefValMap(types.DefaultTypeAdapter, out)
}

func find(m traits.Mapper, key ref.Val) (ref.Val, bool) {
	for it := m.Iterator(); it.HasNext() == types.True; {
		if k := it.Next(); k.Equal(key) == types.True {
			return m.Get(k), true
		}
	}
	return nil, false
}

// replaced is a, with map operations calling the functions above.
func replaced(a *cel.Ast) (*cel.Ast, error) {
	native := ast.Copy(a.NativeRep())
	factory := ast.NewExprFactory()
	changed := false
	id := ast.MaxID(native)
	next := func() int64 {
		id++
		return id
	}
	ast.PostOrderVisit(native.Expr(), ast.NewExprVisitor(func(e ast.Expr) {
		if e.Kind() == ast.MapKind && len(e.AsMap().Entries()) > 0 {
			changed = true
			out := factory.NewMap(next(), nil)
			entries := e.AsMap().Entries()
			for i, entry := range entries {
				pair := entry.AsMapEntry()
				callID := e.ID()
				if i < len(entries)-1 {
					callID = next()
				}
				out = factory.NewCall(callID, putName, out, pair.Key(), pair.Value())
				native.SetReference(callID, ast.NewFunctionReference(putName))
			}
			e.SetKindCase(out)
			return
		}
		if e.Kind() == ast.ComprehensionKind {
			c := e.AsComprehension()
			if native.GetType(c.IterRange().ID()).Kind() != types.MapKind {
				return
			}
			changed = true
			id := next()
			keys := factory.NewCall(id, keysName, c.IterRange())
			native.SetReference(id, ast.NewFunctionReference(keysName))
			e.SetKindCase(factory.NewComprehension(e.ID(), keys, c.IterVar(), c.AccuVar(), c.AccuInit(),
				c.LoopCondition(), c.LoopStep(), c.Result()))
			return
		}
		if e.Kind() != ast.CallKind {
			return
		}
		call := e.AsCall()
		var name string
		switch {
		case call.FunctionName() == operators.Index && native.GetType(call.Args()[0].ID()).Kind() == types.MapKind:
			name = lookupName
		case call.FunctionName() == operators.In && native.GetType(call.Args()[1].ID()).Kind() == types.MapKind:
			name = hasName
		default:
			return
		}
		changed = true
		args := slices.Clone(call.Args())
		e.SetKindCase(factory.NewCall(e.ID(), name, args...))
		native.SetReference(e.ID(), ast.NewFunctionReference(name))
	}))
	if !changed {
		return a, nil
	}
	checked, err := ast.ToProto(native)
	if err != nil {
		return nil, fmt.Errorf("replacing map operations: %w", err)
	}
	return cel.CheckedExprToAst(checked), nil
}

// sortedKeys orders integers by value and strings by code point.
func sortedKeys(m traits.Mapper) []ref.Val {
	var keys []ref.Val
	for it := m.Iterator(); it.HasNext() == types.True; {
		keys = append(keys, it.Next())
	}
	slices.SortFunc(keys, func(a, b ref.Val) int {
		return int(a.(traits.Comparer).Compare(b).(types.Int))
	})
	return keys
}
