package python

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

type helper struct {
	imports []string
	needs   []string
	// typeVars are declared once, before their first user.
	typeVars []string
	source   string
}

func raise(k ir.FailKind) string {
	return "raise " + exception(k) + "(" + strconv.Quote(k.Message()) + ")"
}

func definition(signature string, lines ...string) string {
	return "def " + signature + ":\n    " + strings.Join(lines, "\n    ") + "\n"
}

var helpers = map[string]helper{
	"_at": {imports: []string{"Sequence", "TypeVar"}, typeVars: []string{"_T"}, source: definition("_at(items: Sequence[_T], index: int) -> _T",
		"if not 0 <= index < len(items):",
		"    "+raise(ir.IndexOutOfRange),
		"return items[index]")},
	"_ascii_lower": {source: definition("_ascii_lower(text: str) -> str",
		`"""Lower A to Z alone."""`,
		`return "".join(c.lower() if "A" <= c <= "Z" else c for c in text)`)},
	"_bytes": {imports: []string{"operator"}, source: definition("_bytes(data: bytes) -> bytes",
		`"""Copy anything but bytes, so that its items are int."""`,
		"return data if type(data) is bytes else bytes(map(operator.index, data))")},
	"_insert": {imports: []string{"TypeVar"}, typeVars: []string{"_K", "_V"}, source: definition(
		"_insert(entries: dict[_K, _V], key: _K, value: _V) -> None",
		"if key in entries:",
		"    "+raise(ir.DuplicateKey),
		"entries[key] = value")},
	"_lookup": {imports: []string{"Mapping", "TypeVar"}, typeVars: []string{"_K", "_V"}, source: definition("_lookup(entries: Mapping[_K, _V], key: _K) -> _V",
		"if key not in entries:",
		"    "+raise(ir.KeyNotFound),
		"return entries[key]")},
	"_range_size": {source: definition("_range_size(size: int) -> int",
		fmt.Sprintf("if not 0 <= size <= %d:", ir.MaxRange),
		"    "+raise(ir.RangeOutOfBounds),
		"return size")},
	"_decode": {source: definition("_decode(data: bytes) -> str",
		"try:",
		"    return data.decode()",
		"except UnicodeDecodeError:",
		"    "+raise(ir.InvalidUTF8)+" from None")},
	"_float32": {imports: []string{"ctypes"}, source: definition("_float32(value: float) -> float",
		`"""Round to float32; overflow gives an infinity."""`,
		"return ctypes.c_float(value).value")},
	"_int_to_float32": {needs: []string{"_float32"}, source: definition("_int_to_float32(value: int) -> float",
		"# Round to odd, so float32 rounds only once.",
		"excess = max(value.bit_length() - 53, 0)",
		"sticky = value & ((1 << excess) - 1) != 0",
		"return _float32(float((value >> excess | sticky) << excess))")},
	"_divide": {imports: []string{"math"}, source: definition("_divide(x: float, y: float) -> float",
		"if y != 0.0:",
		"    return x / y",
		"if x == 0.0 or math.isnan(x):",
		"    return math.nan",
		"return math.copysign(math.inf, x) * math.copysign(1.0, y)")},
	"_sqrt": {imports: []string{"math"}, source: definition("_sqrt(value: float) -> float",
		"return math.nan if value < 0.0 else math.sqrt(value)")},
	"_least":    extreme("_least", "min"),
	"_greatest": extreme("_greatest", "max"),
	"_quotient": {source: definition("_quotient(x: int, y: int) -> int",
		`"""Divide, truncating toward zero."""`,
		"if y == 0:",
		"    "+raise(ir.DivisionByZero),
		"quotient = abs(x) // abs(y)",
		"return quotient if (x < 0) == (y < 0) else -quotient")},
	"_remainder": {source: definition("_remainder(x: int, y: int, minimum: int | None = None) -> int",
		`"""Remainder with the sign of the dividend."""`,
		"if y == 0:",
		"    "+raise(ir.ModulusByZero),
		"if y == -1 and x == minimum:",
		"    "+raise(ir.Overflow),
		"remainder = abs(x) % abs(y)",
		"return remainder if x >= 0 else -remainder")},
}

func extreme(name, builtin string) helper {
	return helper{imports: []string{"math"}, source: definition(name+"(x: float, y: float) -> float",
		"if math.isnan(x) or math.isnan(y):",
		"    "+raise(ir.NaNComparison),
		"return "+builtin+"(x, y)")}
}

func bounds(k ir.Kind, value string) string {
	if k.Signed() {
		return fmt.Sprintf("-(2**%d) <= %s < 2**%d", k.Bits()-1, value, k.Bits()-1)
	}
	return fmt.Sprintf("0 <= %s < 2**%d", value, k.Bits())
}

// helperNames lists every name a helper can take.
func helperNames() []string {
	names := []string{"_K", "_T", "_V"}
	for name := range helpers {
		names = append(names, name)
	}
	for k := ir.Int8; k <= ir.Uint64; k++ {
		names = append(names, "_"+k.String(), "_to_"+k.String(), "_float_to_"+k.String())
	}
	return names
}

// integerHelper builds _int8, _to_int8 or _float_to_int8 and the like.
func integerHelper(name string) (helper, bool) {
	for k := ir.Int8; k <= ir.Uint64; k++ {
		switch name {
		case "_" + k.String(), "_to_" + k.String():
			kind := ir.Overflow
			if strings.HasPrefix(name, "_to_") {
				kind = ir.ConversionOutOfRange
			}
			return helper{source: definition(name+"(value: int) -> int",
				"if not "+bounds(k, "value")+":",
				"    "+raise(kind),
				"return value")}, true
		case "_float_to_" + k.String():
			return helper{imports: []string{"math"}, source: definition(name+"(value: float) -> int",
				"if math.isfinite(value) and "+bounds(k, "int(value)")+":",
				"    return int(value)",
				raise(ir.ConversionOutOfRange))}, true
		}
	}
	return helper{}, false
}

func (g *generator) helper(name string) string {
	if _, ok := g.helpers[name]; ok {
		return name
	}
	h, ok := helpers[name]
	if !ok {
		if h, ok = integerHelper(name); !ok {
			panic("python: helper " + name)
		}
	}
	g.helpers[name] = h
	for _, p := range h.imports {
		g.imports[p] = true
	}
	for _, n := range h.needs {
		g.helper(n)
	}
	return name
}

// helperSource returns the helpers in use, by name.
func (g *generator) helperSource() []string {
	var names []string
	for name := range g.helpers {
		names = append(names, name)
	}
	slices.Sort(names)
	out := make([]string, len(names))
	declared := map[string]bool{}
	for i, name := range names {
		var vars string
		for _, v := range g.helpers[name].typeVars {
			if !declared[v] {
				declared[v] = true
				vars += v + ` = TypeVar("` + v + `")` + "\n"
			}
		}
		if vars != "" {
			vars += "\n\n"
		}
		out[i] = vars + g.helpers[name].source
	}
	return out
}
