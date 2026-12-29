package conformance

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/elaous/polymorph/fn/ir"
)

// Values: scalars as in ir.Const; []any for the rest, a map as pairs.

func encode(tokens []string, t ir.Type, v any) []string {
	switch t.Kind {
	case ir.Bool:
		if v.(bool) {
			return append(tokens, "1")
		}
		return append(tokens, "0")
	case ir.Float32:
		return append(tokens, fmt.Sprintf("%08x", math.Float32bits(float32(v.(float64)))))
	case ir.Float64:
		return append(tokens, fmt.Sprintf("%016x", math.Float64bits(v.(float64))))
	case ir.String:
		return append(tokens, "s"+hex.EncodeToString([]byte(v.(string))))
	case ir.Bytes, ir.List, ir.Set:
		elem := ir.Scalar(ir.Uint8)
		if t.Kind != ir.Bytes {
			elem = *t.Elem
		}
		items := v.([]any)
		tokens = append(tokens, strconv.Itoa(len(items)))
		for _, item := range items {
			tokens = encode(tokens, elem, item)
		}
		return tokens
	case ir.Map:
		entries := v.([]any)
		tokens = append(tokens, strconv.Itoa(len(entries)))
		for _, entry := range entries {
			pair := entry.([]any)
			tokens = encode(encode(tokens, *t.Key, pair[0]), *t.Elem, pair[1])
		}
		return tokens
	case ir.Record:
		for i, f := range t.Message.Fields {
			value := v.([]any)[i]
			if f.Optional {
				if value == nil {
					tokens = append(tokens, "0")
					continue
				}
				tokens = append(tokens, "1")
			}
			tokens = encode(tokens, f.Type, value)
		}
		return tokens
	}
	return append(tokens, fmt.Sprint(v))
}

// canonical rewrites the tokens of a value so that any NaN equals any NaN.
func canonical(t ir.Type, tokens []string) (out, rest []string, ok bool) {
	if t.Kind == ir.Record {
		for _, f := range t.Message.Fields {
			if f.Optional {
				if len(tokens) == 0 {
					return nil, nil, false
				}
				out = append(out, tokens[0])
				if tokens, ok = tokens[1:], true; out[len(out)-1] == "0" {
					continue
				}
			}
			var one []string
			if one, tokens, ok = canonical(f.Type, tokens); !ok {
				return nil, nil, false
			}
			out = append(out, one...)
		}
		return out, tokens, true
	}
	if len(tokens) == 0 {
		return nil, nil, false
	}
	token, tokens := tokens[0], tokens[1:]
	switch t.Kind {
	case ir.Float32:
		if bits, err := strconv.ParseUint(token, 16, 32); err == nil && math.IsNaN(float64(math.Float32frombits(uint32(bits)))) {
			token = "nan"
		}
	case ir.Float64:
		if bits, err := strconv.ParseUint(token, 16, 64); err == nil && math.IsNaN(math.Float64frombits(bits)) {
			token = "nan"
		}
	case ir.Bytes, ir.List, ir.Set:
		elem := ir.Scalar(ir.Uint8)
		if t.Kind != ir.Bytes {
			elem = *t.Elem
		}
		count, err := strconv.Atoi(token)
		if err != nil {
			return nil, nil, false
		}
		out = []string{token}
		for range count {
			var one []string
			if one, tokens, ok = canonical(elem, tokens); !ok {
				return nil, nil, false
			}
			out = append(out, one...)
		}
		return out, tokens, true
	case ir.Map:
		count, err := strconv.Atoi(token)
		if err != nil {
			return nil, nil, false
		}
		out = []string{token}
		for range count {
			for _, part := range []ir.Type{*t.Key, *t.Elem} {
				var one []string
				if one, tokens, ok = canonical(part, tokens); !ok {
					return nil, nil, false
				}
				out = append(out, one...)
			}
		}
		return out, tokens, true
	}
	return []string{token}, tokens, true
}

func normal(t ir.Type, tokens []string) string {
	out, rest, ok := canonical(t, tokens)
	if !ok || len(rest) > 0 {
		return "malformed " + strings.Join(tokens, " ")
	}
	return strings.Join(out, " ")
}
