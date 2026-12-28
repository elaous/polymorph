package load

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"reflect"
	"unicode/utf8"

	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"github.com/elaous/polymorph/fn/ir"
)

const numTraits = traits.AdderType | traits.SubtractorType | traits.MultiplierType | traits.DividerType |
	traits.ModderType | traits.NegatorType | traits.ComparerType

// added holds the CEL types of the widths CEL lacks.
var added = func() map[ir.Kind]*types.Type {
	m := map[ir.Kind]*types.Type{}
	for _, k := range []ir.Kind{ir.Int8, ir.Int16, ir.Int32, ir.Uint8, ir.Uint16, ir.Uint32, ir.Float32} {
		m[k] = types.NewObjectType("polymorph."+k.String(), numTraits)
	}
	return m
}()

var numberKinds = []ir.Kind{
	ir.Int8, ir.Int16, ir.Int32, ir.Int64, ir.Uint8, ir.Uint16, ir.Uint32, ir.Uint64, ir.Float32, ir.Float64,
}

// num is a value of an added width.
type num struct {
	kind ir.Kind
	i    int64
	u    uint64
	f    float32
}

func (n num) Value() any {
	switch {
	case n.kind.Signed():
		return n.i
	case n.kind.Unsigned():
		return n.u
	}
	return n.f
}

func (n num) Type() ref.Type { return added[n.kind] }

func (n num) ConvertToNative(reflect.Type) (any, error) { return n.Value(), nil }

func (n num) ConvertToType(t ref.Type) ref.Val {
	return types.NewErr("cannot convert %s to %s", n.kind, t.TypeName())
}

func (n num) Equal(other ref.Val) ref.Val {
	o, ok := other.(num)
	return types.Bool(ok && o.kind == n.kind && n.i == o.i && n.u == o.u && n.f == o.f)
}

// NaN returns False, which orderings read as false.
func (n num) Compare(other ref.Val) ref.Val {
	o, ok := other.(num)
	if !ok {
		return types.MaybeNoSuchOverloadErr(other)
	}
	switch {
	case n.i < o.i || n.u < o.u || n.f < o.f:
		return types.IntNegOne
	case n.i > o.i || n.u > o.u || n.f > o.f:
		return types.IntOne
	case n.kind == ir.Float32 && (n.f != n.f || o.f != o.f):
		return types.False
	}
	return types.IntZero
}

var (
	errOverflow = errors.New(ir.Overflow.Message())
	errDivide   = errors.New(ir.DivisionByZero.Message())
	errModulus  = errors.New(ir.ModulusByZero.Message())
)

func celErr(err error) ref.Val { return types.WrapErr(err) }

func signed(k ir.Kind, v int64) ref.Val {
	limit := int64(1) << (k.Bits() - 1)
	if v < -limit || v >= limit {
		return celErr(errOverflow)
	}
	return num{kind: k, i: v}
}

func unsigned(k ir.Kind, v uint64) ref.Val {
	if v >= 1<<k.Bits() {
		return celErr(errOverflow)
	}
	return num{kind: k, u: v}
}

func float32Val(v float32) ref.Val { return num{kind: ir.Float32, f: v} }

type arithmetic int

const (
	add arithmetic = iota
	sub
	mul
	div
	rem
)

func (n num) apply(op arithmetic, other ref.Val) ref.Val {
	o, ok := other.(num)
	if !ok || o.kind != n.kind {
		return types.MaybeNoSuchOverloadErr(other)
	}
	switch {
	case n.kind == ir.Float32:
		switch op {
		case add:
			return float32Val(n.f + o.f)
		case sub:
			return float32Val(n.f - o.f)
		case mul:
			return float32Val(n.f * o.f)
		case div:
			return float32Val(n.f / o.f)
		}
		return types.NoSuchOverloadErr()
	case op == div && o.i == 0 && o.u == 0:
		return celErr(errDivide)
	case op == rem && o.i == 0 && o.u == 0:
		return celErr(errModulus)
	case n.kind.Signed():
		switch op {
		case add:
			return signed(n.kind, n.i+o.i)
		case sub:
			return signed(n.kind, n.i-o.i)
		case mul:
			return signed(n.kind, n.i*o.i)
		case div:
			return signed(n.kind, n.i/o.i)
		}
		if o.i == -1 && n.i == -(int64(1)<<(n.kind.Bits()-1)) {
			return celErr(errOverflow)
		}
		return signed(n.kind, n.i%o.i)
	}
	switch op {
	case add:
		return unsigned(n.kind, n.u+o.u)
	case sub:
		if o.u > n.u {
			return celErr(errOverflow)
		}
		return unsigned(n.kind, n.u-o.u)
	case mul:
		return unsigned(n.kind, n.u*o.u)
	case div:
		return unsigned(n.kind, n.u/o.u)
	}
	return unsigned(n.kind, n.u%o.u)
}

func (n num) Add(o ref.Val) ref.Val      { return n.apply(add, o) }
func (n num) Subtract(o ref.Val) ref.Val { return n.apply(sub, o) }
func (n num) Multiply(o ref.Val) ref.Val { return n.apply(mul, o) }
func (n num) Divide(o ref.Val) ref.Val   { return n.apply(div, o) }
func (n num) Modulo(o ref.Val) ref.Val   { return n.apply(rem, o) }

func (n num) Negate() ref.Val {
	if n.kind == ir.Float32 {
		return float32Val(-n.f)
	}
	return signed(n.kind, -n.i)
}

// Zero is what an unset optional field reads as.
func Zero(k ir.Kind) ref.Val {
	switch {
	case k == ir.Bool:
		return types.False
	case k == ir.String:
		return types.String("")
	case k == ir.Float32 || k == ir.Float64:
		return Value(k, float64(0))
	case k.Unsigned():
		return Value(k, uint64(0))
	}
	return Value(k, int64(0))
}

// Value makes a CEL value from the Go form that ir.Const documents.
func Value(k ir.Kind, v any) ref.Val {
	switch v := v.(type) {
	case int64:
		switch k {
		case ir.Int64, ir.Index:
			return types.Int(v)
		}
		return num{kind: k, i: v}
	case uint64:
		if k == ir.Uint64 {
			return types.Uint(v)
		}
		return num{kind: k, u: v}
	case float32:
		return float32Val(v)
	case float64:
		if k == ir.Float32 {
			return float32Val(float32(v))
		}
		return types.Double(v)
	case bool:
		return types.Bool(v)
	case string:
		return types.String(v)
	case []byte:
		return types.Bytes(v)
	}
	panic(fmt.Sprintf("load: no value of kind %s for %T", k, v))
}

// GoValue returns the Go form that ir.Const documents for a scalar value.
func GoValue(v ref.Val) any {
	switch v := v.(type) {
	case num:
		if v.kind == ir.Float32 {
			return float64(v.f)
		}
		return v.Value()
	case types.Int:
		return int64(v)
	case types.Uint:
		return uint64(v)
	case types.Double:
		return float64(v)
	case types.Bool:
		return bool(v)
	case types.String:
		return string(v)
	case types.Bytes:
		return []byte(v)
	}
	panic(fmt.Sprintf("load: not a scalar: %T", v))
}

// Convert applies the conversion named by the target kind.
func Convert(to ir.Kind, v ref.Val) ref.Val {
	outOfRange := func() ref.Val { return types.NewErr("%s", ir.ConversionOutOfRange.Message()) }
	var (
		i       int64
		u       uint64
		f       float64
		f32     float32
		isFloat bool
		isUint  bool
	)
	switch x := GoValue(v).(type) {
	case int64:
		i, f, f32 = x, float64(x), float32(x)
	case uint64:
		u, f, f32, isUint = x, float64(x), float32(x), true
	case float64:
		f, f32, isFloat = x, float32(x), true
	case []byte:
		if to != ir.String || !utf8.Valid(x) {
			return types.NewErr("%s", ir.InvalidUTF8.Message())
		}
		return types.String(x)
	case string:
		return types.Bytes(bytes.Clone([]byte(x)))
	default:
		return types.NoSuchOverloadErr()
	}
	switch {
	case to == ir.Float64:
		return types.Double(f)
	case to == ir.Float32:
		return float32Val(f32)
	}
	if isFloat {
		t := math.Trunc(f)
		if to.Signed() {
			limit := math.Ldexp(1, to.Bits()-1)
			if !(t >= -limit && t < limit) {
				return outOfRange()
			}
			i = int64(t)
		} else {
			if !(t >= 0 && t < math.Ldexp(1, to.Bits())) {
				return outOfRange()
			}
			u, isUint = uint64(t), true
		}
	}
	if to.Signed() {
		if isUint {
			if u > math.MaxInt64 {
				return outOfRange()
			}
			i = int64(u)
		}
		limit := int64(math.MaxInt64 >> (64 - to.Bits()))
		if i > limit || i < -limit-1 {
			return outOfRange()
		}
		return Value(to, i)
	}
	if !isUint {
		if i < 0 {
			return outOfRange()
		}
		u = uint64(i)
	}
	if u > math.MaxUint64>>(64-to.Bits()) {
		return outOfRange()
	}
	return Value(to, u)
}

// Record is the CEL value of a message.
type Record struct {
	Message *ir.Message
	// Fields follows Message.Fields.
	Fields []ref.Val
}

func (r *Record) ConvertToNative(reflect.Type) (any, error) { return r, nil }

func (r *Record) ConvertToType(t ref.Type) ref.Val {
	return types.NewErr("cannot convert %s to %s", r.Message.FullName, t.TypeName())
}

func (r *Record) Equal(ref.Val) ref.Val { return types.NoSuchOverloadErr() }

func (r *Record) Type() ref.Type { return types.NewObjectType(r.Message.FullName) }

func (r *Record) Value() any { return r }
