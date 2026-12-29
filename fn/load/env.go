package load

import (
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/operators"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"cel.dev/cel-go/ext"
	"github.com/elaous/polymorph/fn/ir"
)

// CELType returns the CEL type that stands for t.
func CELType(t ir.Type) *types.Type {
	switch t.Kind {
	case ir.Int64:
		return types.IntType
	case ir.Uint64:
		return types.UintType
	case ir.Float64:
		return types.DoubleType
	case ir.Bool:
		return types.BoolType
	case ir.String:
		return types.StringType
	case ir.Bytes:
		return types.BytesType
	case ir.List:
		return types.NewListType(CELType(*t.Elem))
	case ir.Map:
		return types.NewMapType(CELType(*t.Key), CELType(*t.Elem))
	case ir.Set:
		return types.NewOpaqueType(setName, CELType(*t.Elem))
	case ir.Record:
		return types.NewObjectType(t.Message.FullName)
	}
	return added[t.Kind]
}

// provider declares the messages, so that fields keep their declared widths.
type provider struct {
	*types.Registry
	pkg      string
	messages map[string]*ir.Message
}

// message accepts a name with or without the file's package.
func (p *provider) message(name string) (*ir.Message, bool) {
	if m, ok := p.messages[name]; ok {
		return m, true
	}
	m, ok := p.messages[p.pkg+"."+name]
	return m, ok
}

func (p *provider) FindStructType(name string) (*types.Type, bool) {
	if m, ok := p.message(name); ok {
		return types.NewTypeTypeWithParam(types.NewObjectType(m.FullName)), true
	}
	return p.Registry.FindStructType(name)
}

func (p *provider) FindStructFieldNames(name string) ([]string, bool) {
	m, ok := p.messages[name]
	if !ok {
		return p.Registry.FindStructFieldNames(name)
	}
	var names []string
	for _, f := range m.Fields {
		names = append(names, f.Name)
	}
	return names, true
}

func (p *provider) FindStructFieldType(name, field string) (*types.FieldType, bool) {
	m, ok := p.messages[name]
	if !ok {
		return p.Registry.FindStructFieldType(name, field)
	}
	for i, f := range m.Fields {
		if f.Name == field {
			return &types.FieldType{
				Type:  CELType(f.Type),
				IsSet: func(obj any) bool { return !f.Optional || obj.(*Record).Fields[i] != nil },
				GetFrom: func(obj any) (any, error) {
					if v := obj.(*Record).Fields[i]; v != nil {
						return v, nil
					}
					return Zero(f.Type.Kind), nil
				},
			}, true
		}
	}
	return nil, false
}

// NewValue builds the record of a message that a body constructs.
func (p *provider) NewValue(name string, fields map[string]ref.Val) ref.Val {
	m, ok := p.message(name)
	if !ok {
		return p.Registry.NewValue(name, fields)
	}
	record := &Record{Message: m, Fields: make([]ref.Val, len(m.Fields))}
	for i, f := range m.Fields {
		record.Fields[i] = fields[f.Name]
	}
	return record
}

func reduceMacro(f cel.MacroExprFactory, _ ast.Expr, args []ast.Expr) (ast.Expr, *common.Error) {
	for _, i := range []int{1, 2} {
		if args[i].Kind() != ast.IdentKind || args[i].AsIdent() == "__result__" {
			return nil, f.NewError(args[i].ID(), "reduce needs a simple name here")
		}
	}
	item, acc := args[1].AsIdent(), args[2].AsIdent()
	if item == acc {
		return nil, f.NewError(args[2].ID(), "reduce needs two different names")
	}
	return f.NewComprehension(args[0], item, acc, args[3], f.NewLiteral(types.True), args[4], f.NewIdent(acc)), nil
}

// ReduceMacro is reduce(list, item, acc, initial, step).
func ReduceMacro() cel.Macro { return cel.GlobalMacro("reduce", 5, reduceMacro) }

func baseOptions() []cel.EnvOption {
	opts := []cel.EnvOption{
		ext.Math(),
		ext.Strings(),
		ext.Lists(ext.ListsMaxRangeSize(ir.MaxRange)),
		ext.Bindings(),
		cel.Macros(ReduceMacro()),
		cel.Function("at", cel.MemberOverload("bytes_at", []*cel.Type{cel.BytesType, cel.IntType}, added[ir.Uint8],
			cel.BinaryBinding(func(b, i ref.Val) ref.Val {
				data, at := b.(types.Bytes), i.(types.Int)
				if at < 0 || at >= types.Int(len(data)) {
					return types.NewErr("%s", ir.IndexOutOfRange.Message())
				}
				return num{kind: ir.Uint8, u: uint64(data[at])}
			}))),
		cel.Function("rstrip", cel.MemberOverload("string_rstrip", []*cel.Type{cel.StringType, cel.StringType}, cel.StringType,
			cel.BinaryBinding(func(s, cutset ref.Val) ref.Val {
				return types.String(strings.TrimRight(string(s.(types.String)), string(cutset.(types.String))))
			}))),
		cel.Function("strip", cel.MemberOverload("string_strip", []*cel.Type{cel.StringType, cel.StringType}, cel.StringType,
			cel.BinaryBinding(func(s, cutset ref.Val) ref.Val {
				return types.String(strings.Trim(string(s.(types.String)), string(cutset.(types.String))))
			}))),
	}

	item := cel.TypeParamType("T")
	set := cel.OpaqueType(setName, item)
	// The standard size and `in` read the traits of Set.
	opts = append(opts,
		cel.Function("set", cel.Overload("pm_set", []*cel.Type{cel.ListType(item)}, set,
			cel.UnaryBinding(func(v ref.Val) ref.Val { return NewSet(v.(traits.Lister)) }))),
		cel.Function("list", cel.Overload("pm_list", []*cel.Type{set}, cel.ListType(item),
			cel.UnaryBinding(func(v ref.Val) ref.Val {
				return types.NewRefValList(types.DefaultTypeAdapter, v.(*Set).Items)
			}))),
		cel.Function("size", cel.Overload("pm_size_set", []*cel.Type{set}, cel.IntType)),
		cel.Function(operators.In, cel.Overload("pm_in_set", []*cel.Type{item, set}, cel.BoolType)),
	)

	binary := func(op, prefix string, k ir.Kind, result *types.Type) cel.EnvOption {
		t := added[k]
		return cel.Function(op, cel.Overload(prefix+"_"+k.String(), []*cel.Type{t, t}, result))
	}
	minmax := func(name string, k ir.Kind, keepFirst types.Int) cel.EnvOption {
		t := CELType(ir.Scalar(k))
		pick := func(a, b ref.Val) ref.Val {
			x, y := GoValue(a), GoValue(b)
			if isNaN(x) || isNaN(y) {
				return types.NewErr("%s", ir.NaNComparison.Message())
			}
			if a.(traits.Comparer).Compare(b) == keepFirst {
				return b
			}
			return a
		}
		id := "pm_" + name + "_" + k.String()
		return cel.Function(name,
			cel.Overload(id, []*cel.Type{t}, t, cel.UnaryBinding(func(v ref.Val) ref.Val { return v })),
			cel.Overload(id+"_pair", []*cel.Type{t, t}, t, cel.BinaryBinding(pick)),
			cel.Overload(id+"_list", []*cel.Type{cel.ListType(t)}, t, cel.UnaryBinding(func(v ref.Val) ref.Val {
				list := v.(traits.Lister)
				n := list.Size().(types.Int)
				if n == 0 {
					return types.NewErr("%s", ir.EmptyList.Message())
				}
				best := list.Get(types.Int(0))
				for i := types.Int(1); i < n && !types.IsError(best); i++ {
					best = pick(best, list.Get(i))
				}
				return best
			})),
		)
	}

	for _, k := range numberKinds {
		t := added[k]
		if t == nil {
			continue
		}
		opts = append(opts,
			binary(operators.Add, "add", k, t),
			binary(operators.Subtract, "sub", k, t),
			binary(operators.Multiply, "mul", k, t),
			binary(operators.Divide, "div", k, t),
			binary(operators.Less, "lt", k, types.BoolType),
			binary(operators.LessEquals, "le", k, types.BoolType),
			binary(operators.Greater, "gt", k, types.BoolType),
			binary(operators.GreaterEquals, "ge", k, types.BoolType),
			minmax("math.@min", k, types.IntOne),
			minmax("math.@max", k, types.IntNegOne),
			cel.Function("math.abs", cel.Overload("pm_abs_"+k.String(), []*cel.Type{t}, t, cel.UnaryBinding(abs))),
		)
		if k.Integer() {
			opts = append(opts, binary(operators.Modulo, "rem", k, t))
		}
		if !k.Unsigned() {
			opts = append(opts, cel.Function(operators.Negate, cel.Overload("neg_"+k.String(), []*cel.Type{t}, t)))
		}
	}
	f32 := added[ir.Float32]
	opts = append(opts, cel.Function("math.sqrt", cel.Overload("pm_sqrt_float32", []*cel.Type{f32}, f32,
		cel.UnaryBinding(func(v ref.Val) ref.Val { return float32Val(sqrt32(v.(num).f)) }))))

	for _, to := range numberKinds {
		var overloads []cel.FunctionOpt
		for _, from := range numberKinds {
			overloads = append(overloads, cel.Overload("convert_"+from.String()+"_"+to.String(),
				[]*cel.Type{CELType(ir.Scalar(from))}, CELType(ir.Scalar(to)),
				cel.UnaryBinding(func(v ref.Val) ref.Val { return Convert(to, v) })))
		}
		opts = append(opts, cel.Function(to.String(), overloads...))
	}
	return opts
}
