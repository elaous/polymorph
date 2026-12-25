package load

import (
	"math"

	"cel.dev/cel-go/common/types/ref"
	"github.com/elaous/polymorph/fn/ir"
)

func isNaN(v any) bool {
	f, ok := v.(float64)
	return ok && math.IsNaN(f)
}

func sqrt32(f float32) float32 { return float32(math.Sqrt(float64(f))) }

func abs(v ref.Val) ref.Val {
	n := v.(num)
	switch {
	case n.kind == ir.Float32:
		return float32Val(float32(math.Abs(float64(n.f))))
	case n.i < 0:
		return signed(n.kind, -n.i)
	}
	return n
}
