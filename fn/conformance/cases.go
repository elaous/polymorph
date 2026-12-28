package conformance

import (
	"math"
	"math/rand/v2"

	"github.com/elaous/polymorph/fn/ir"
)

// Case is one call: the index of the function and its arguments.
type Case struct {
	Function int
	Args     []any
}

const randomCases = 300

// Larger ranges would exhaust the reference evaluator's memory.
const mostRanged = 4096

// bounded shrinks integers that could size a large range.
func bounded(t ir.Type, v any) any {
	switch x := v.(type) {
	case int64:
		if x > mostRanged && x <= ir.MaxRange {
			return x % mostRanged
		}
	case uint64:
		if t.Kind != ir.Uint8 && x > mostRanged && x <= ir.MaxRange {
			return x % mostRanged
		}
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			switch t.Kind {
			case ir.List, ir.Set:
				out[i] = bounded(*t.Elem, item)
			case ir.Record:
				out[i] = bounded(t.Message.Fields[i].Type, item)
			case ir.Map:
				pair := item.([]any)
				out[i] = []any{pair[0], bounded(*t.Elem, pair[1])}
			default:
				out[i] = item
			}
		}
		return out
	}
	return v
}

// reached calls visit for each expression of fn and the functions it calls.
func reached(fn *ir.Function, visit func(ir.Expr)) {
	ir.Walk(fn.All(), func(ir.Stmt) {}, func(e ir.Expr) {
		visit(e)
		if c, ok := e.(*ir.FuncCall); ok {
			reached(c.Func, visit)
		}
	})
}

func ranges(fn *ir.Function) bool {
	found := false
	reached(fn, func(e ir.Expr) {
		if _, ok := e.(*ir.Count); ok {
			found = true
		}
	})
	return found
}

// Cases returns the edge cases and seeded random inputs of every function.
func Cases(file *ir.File, seed uint64) []Case {
	var cases []Case
	for index, fn := range file.Functions {
		g := &generator{r: rand.New(rand.NewPCG(seed, uint64(index)))}
		add := func(value func(i int, t ir.Type) any) {
			c := Case{Function: index}
			for i, p := range fn.Params {
				v := value(i, p.Type)
				if ranges(fn) {
					v = bounded(p.Type, v)
				}
				c.Args = append(c.Args, v)
			}
			cases = append(cases, c)
		}
		// Each edge value of each parameter beside small values.
		for i, p := range fn.Params {
			for _, edge := range g.edges(p.Type) {
				g.length = 3
				add(func(j int, t ir.Type) any {
					if i == j {
						return edge
					}
					return g.small(t)
				})
			}
		}
		// All parameters at edges together, with equal and unequal lengths.
		for k := range 40 {
			g.length = k % 5
			add(func(i int, t ir.Type) any {
				if t.Kind == ir.List {
					return g.list(t, g.length+i*(k/20))
				}
				edges := g.edges(t)
				return edges[(k+i*(k/10))%len(edges)]
			})
		}
		for range randomCases {
			g.length = g.r.IntN(7)
			equal := g.r.IntN(10) < 7
			add(func(_ int, t ir.Type) any {
				if !equal {
					g.length = g.r.IntN(7)
				}
				return g.random(t)
			})
		}
		if g.texts = textsOf(fn); g.texts != nil {
			for range randomCases {
				g.length = g.r.IntN(5)
				add(func(_ int, t ir.Type) any { return g.random(t) })
			}
		}
		if len(fn.Params) == 0 {
			add(nil)
		}
	}
	return cases
}

type generator struct {
	r *rand.Rand
	// length is the common length of the lists of a case.
	length int
	// texts, when set, makes the random strings.
	texts *texts
}

func floats(values ...float64) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

func utf(s string) []any {
	out := []any{}
	for _, b := range []byte(s) {
		out = append(out, uint64(b))
	}
	return out
}

func (g *generator) edges(t ir.Type) []any {
	k := t.Kind
	switch {
	case k.Signed():
		max := int64(math.MaxInt64 >> (64 - k.Bits()))
		return []any{-max - 1, -max, int64(-1), int64(0), int64(1), int64(2), int64(3), max - 1, max}
	case k.Unsigned():
		max := uint64(math.MaxUint64) >> (64 - k.Bits())
		return []any{uint64(0), uint64(1), uint64(2), uint64(3), max / 2, max/2 + 1, max - 1, max}
	}
	negZero := math.Copysign(0, -1)
	switch k {
	case ir.Float32:
		return floats(0, negZero, 1, -1, float64(float32(0.1)), 1.5, -2.5, 16777216, math.MaxFloat32, -math.MaxFloat32,
			math.SmallestNonzeroFloat32, -math.SmallestNonzeroFloat32, float64(float32(1e-40)), float64(float32(1.1754942e-38)),
			127, 128, -129, 256, 32768, 65536, 1<<31, 1<<32, 1<<63, -(1 << 63), 1<<64,
			math.Inf(1), math.Inf(-1), math.NaN())
	case ir.Float64:
		return floats(0, negZero, 1, -1, 0.1, 1.5, -2.5, 127.9, -128.9, -129, 255.5, 256, 32767.5, 65536,
			2147483647.5, 2147483648, -2147483649, 4294967295.5, 4294967296, 1<<53, 1<<63, -(1 << 63), 1<<64,
			math.MaxFloat32, 3.4028235677973366e38, 1e-45, 1e-40, 1e308, -1e308, math.MaxFloat64,
			math.SmallestNonzeroFloat64, math.Inf(1), math.Inf(-1), math.NaN(), -0.5)
	case ir.Bool:
		return []any{false, true}
	case ir.String:
		return []any{"", "a", "b", "ab", "héllo", "日本語", "𝔘𝔫𝔦𝔠", "é", "\x00", "￿", "\U00010000", "zz"}
	case ir.Bytes:
		every := make([]any, 256)
		for i := range every {
			every[i] = uint64(i)
		}
		return []any{[]any{}, utf("\x00"), every, utf("\xff"), utf("\xc0\x80"), utf("\xed\xa0\x80"), utf("\xe2\x82"),
			utf("a\x80b"), utf("\xf4\x90\x80\x80"), utf("é日𝔘"), utf("abc")}
	case ir.List:
		out := []any{[]any{}}
		edges := g.edges(*t.Elem)
		for _, e := range edges {
			out = append(out, []any{e}, []any{g.small(*t.Elem), e, g.small(*t.Elem)})
		}
		last := edges[len(edges)-1]
		return append(out, []any{last, last, last}, edges)
	case ir.Set:
		out := []any{[]any{}}
		edges := g.edges(*t.Elem)
		for _, e := range edges {
			out = append(out, []any{e})
		}
		return append(out, distinct(edges))
	case ir.Map:
		out := []any{[]any{}}
		keys, values := g.edges(*t.Key), g.edges(*t.Elem)
		for _, k := range keys {
			out = append(out, []any{[]any{k, g.small(*t.Elem)}})
		}
		for _, v := range values {
			out = append(out, []any{[]any{g.small(*t.Key), v}})
		}
		var all []any
		for _, k := range keys {
			all = append(all, []any{k, g.small(*t.Elem)})
		}
		return append(out, unique(all))
	}
	var out []any
	for i, f := range t.Message.Fields {
		for _, e := range g.edges(f.Type) {
			fields := g.small(t).([]any)
			fields[i] = e
			out = append(out, fields)
		}
		if f.Optional {
			fields := g.small(t).([]any)
			fields[i] = nil
			out = append(out, fields)
		}
	}
	if len(out) == 0 {
		out = []any{[]any{}}
	}
	return out
}

func (g *generator) list(t ir.Type, n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = g.random(*t.Elem)
	}
	return out
}

// small is an ordinary value, for which arithmetic usually succeeds.
func (g *generator) small(t ir.Type) any {
	k := t.Kind
	switch {
	case k.Signed():
		return int64(g.r.IntN(12) - 3)
	case k.Unsigned():
		return uint64(g.r.IntN(10))
	case k == ir.Float32:
		return float64(float32(g.r.NormFloat64() * 10))
	case k == ir.Float64:
		return g.r.NormFloat64() * 10
	case k == ir.Bool:
		return g.r.IntN(2) == 1
	case k == ir.String:
		return []string{"a", "b", "c", "hé", "日"}[g.r.IntN(5)]
	case k == ir.Bytes:
		return utf([]string{"a", "bc", "é", "", "\xff"}[g.r.IntN(5)])
	case k == ir.List:
		out := make([]any, g.length)
		for i := range out {
			out[i] = g.small(*t.Elem)
		}
		return out
	case k == ir.Set:
		var out []any
		for range g.length {
			out = append(out, g.small(*t.Elem))
		}
		return distinct(out)
	case k == ir.Map:
		var out []any
		for range g.length {
			out = append(out, []any{g.small(*t.Key), g.small(*t.Elem)})
		}
		return unique(out)
	}
	out := make([]any, len(t.Message.Fields))
	for i, f := range t.Message.Fields {
		if !f.Optional || g.r.IntN(3) > 0 {
			out[i] = g.small(f.Type)
		}
	}
	return out
}

func (g *generator) random(t ir.Type) any {
	k := t.Kind
	switch t.Kind {
	case ir.List:
		return g.list(t, g.length)
	case ir.Set:
		return distinct(g.list(t, g.length))
	case ir.Map:
		var out []any
		for range g.length {
			out = append(out, []any{g.random(*t.Key), g.random(*t.Elem)})
		}
		return unique(out)
	case ir.Record:
		out := make([]any, len(t.Message.Fields))
		for i, f := range t.Message.Fields {
			if !f.Optional || g.r.IntN(3) > 0 {
				out[i] = g.random(f.Type)
			}
		}
		return out
	}
	if k == ir.String && g.texts != nil {
		return g.texts.random(g.r)
	}
	switch p := g.r.IntN(20); {
	case p < 12:
		return g.small(t)
	case p < 17:
		edges := g.edges(t)
		return edges[g.r.IntN(len(edges))]
	}
	bits := g.r.Uint64()
	switch {
	case k.Signed():
		return int64(bits) >> (64 - k.Bits())
	case k.Unsigned():
		return bits >> (64 - k.Bits())
	case k == ir.Float32:
		return float64(math.Float32frombits(uint32(bits)))
	case k == ir.Float64:
		return math.Float64frombits(bits)
	case k == ir.String:
		runes := make([]rune, g.r.IntN(8))
		for i := range runes {
			runes[i] = []rune{'a', 'é', '€', '😀', 'A', ' ', 0x7f, 0x800}[g.r.IntN(8)]
		}
		return string(runes)
	case k == ir.Bytes:
		data := make([]byte, g.r.IntN(8))
		for i := range data {
			data[i] = byte(g.r.IntN(256))
		}
		return utf(string(data))
	}
	return g.small(t)
}

// unique keeps the first entry of each key.
// distinct drops repeated scalar items.
func distinct(items []any) []any {
	out, seen := []any{}, map[any]bool{}
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

func unique(entries []any) []any {
	out, seen := []any{}, map[any]bool{}
	for _, entry := range entries {
		if key := entry.([]any)[0]; !seen[key] {
			seen[key] = true
			out = append(out, entry)
		}
	}
	return out
}
