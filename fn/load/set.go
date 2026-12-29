package load

import (
	"errors"
	"reflect"
	"slices"

	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
)

const setName = "set"

// The standard size and `in` test these traits.
var setType = types.NewOpaqueType(setName).WithTraits(traits.ContainerType | traits.SizerType)

// Set is the value of set(items): distinct, in ascending order.
type Set struct{ Items []ref.Val }

// NewSet merges equal items.
func NewSet(list traits.Lister) *Set {
	var items []ref.Val
	for it := list.Iterator(); it.HasNext() == types.True; {
		items = append(items, it.Next())
	}
	order := func(a, b ref.Val) int { return int(a.(traits.Comparer).Compare(b).(types.Int)) }
	slices.SortFunc(items, order)
	return &Set{slices.CompactFunc(items, func(a, b ref.Val) bool { return order(a, b) == 0 })}
}

func (s *Set) Size() ref.Val { return types.Int(len(s.Items)) }

func (s *Set) Contains(v ref.Val) ref.Val {
	return types.Bool(slices.ContainsFunc(s.Items, func(i ref.Val) bool { return i.Equal(v) == types.True }))
}

func (s *Set) ConvertToNative(reflect.Type) (any, error) {
	return nil, errors.New("a set has no native form")
}

func (s *Set) ConvertToType(ref.Type) ref.Val { return types.NewErr("a set cannot be converted") }

func (s *Set) Equal(ref.Val) ref.Val { return types.NewErr("sets cannot be compared") }

func (s *Set) Type() ref.Type { return setType }

func (s *Set) Value() any { return s }
