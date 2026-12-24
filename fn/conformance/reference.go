package conformance

import (
	"encoding/hex"
	"fmt"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
)

type reference struct {
	requires []cel.Program
	messages []string
	body     cel.Program
}

func references(f *load.File) ([]reference, error) {
	out := make([]reference, len(f.Functions))
	for i, fn := range f.Functions {
		for _, r := range fn.Requires {
			program, err := fn.Env.Program(r.AST)
			if err != nil {
				return nil, err
			}
			out[i].requires = append(out[i].requires, program)
			out[i].messages = append(out[i].messages, r.Message)
		}
		program, err := fn.Env.Program(fn.Body)
		if err != nil {
			return nil, err
		}
		out[i].body = program
	}
	return out, nil
}

type outcome struct {
	failed bool
	// requirement is the message of a false require.
	requirement string
	// cause is the cel-go error.
	cause string
	value []string
}

func (r reference) eval(fn *ir.Function, args []any) outcome {
	activation := map[string]any{}
	for i, p := range fn.Params {
		activation[p.Name] = toCEL(p.Type, args[i])
	}
	for i, require := range r.requires {
		v, _, err := require.Eval(activation)
		if err != nil {
			return outcome{failed: true, cause: err.Error()}
		}
		if v != types.True {
			return outcome{failed: true, requirement: r.messages[i], cause: "require is false"}
		}
	}
	v, _, err := r.body.Eval(activation)
	if err != nil {
		return outcome{failed: true, cause: err.Error()}
	}
	return outcome{value: fromCEL(nil, fn.Result, v)}
}

func toCEL(t ir.Type, v any) ref.Val {
	switch t.Kind {
	case ir.Bytes:
		var data []byte
		for _, b := range v.([]any) {
			data = append(data, byte(b.(uint64)))
		}
		return types.Bytes(data)
	case ir.List:
		items := []ref.Val{}
		for _, item := range v.([]any) {
			items = append(items, toCEL(*t.Elem, item))
		}
		return types.NewRefValList(types.DefaultTypeAdapter, items)
	case ir.Record:
		record := &load.Record{Message: t.Message}
		for i, f := range t.Message.Fields {
			record.Fields = append(record.Fields, toCEL(f.Type, v.([]any)[i]))
		}
		return record
	}
	return load.Value(t.Kind, v)
}

func fromCEL(tokens []string, t ir.Type, v ref.Val) []string {
	switch t.Kind {
	case ir.Bytes:
		data := v.(types.Bytes)
		tokens = append(tokens, fmt.Sprint(len(data)))
		for _, b := range data {
			tokens = append(tokens, fmt.Sprint(b))
		}
		return tokens
	case ir.List:
		list := v.(traits.Lister)
		n := int(list.Size().(types.Int))
		tokens = append(tokens, fmt.Sprint(n))
		for i := range n {
			tokens = fromCEL(tokens, *t.Elem, list.Get(types.Int(i)))
		}
		return tokens
	case ir.Record:
		for i, f := range t.Message.Fields {
			tokens = fromCEL(tokens, f.Type, v.(*load.Record).Fields[i])
		}
		return tokens
	}
	return encode(tokens, t, load.GoValue(v))
}

// compare describes how an answer differs from the reference, if it does.
func (o outcome) compare(fn *ir.Function, line string) string {
	status, rest, _ := strings.Cut(line, " ")
	switch {
	case status == "fail":
		message, _ := hex.DecodeString(strings.TrimPrefix(rest, "s"))
		if !o.failed {
			return fmt.Sprintf("failed with %q, cel-go gives %.200s", message, strings.Join(o.value, " "))
		}
		if o.requirement != "" && o.requirement != string(message) {
			return fmt.Sprintf("failed with %q, the require says %q", message, o.requirement)
		}
	case status != "ok":
		return "malformed answer " + line
	case o.failed:
		return fmt.Sprintf("gives %.200s, cel-go fails: %s", rest, o.cause)
	default:
		got, want := normal(fn.Result, strings.Fields(rest)), normal(fn.Result, o.value)
		if got != want {
			return fmt.Sprintf("gives %.200s, cel-go gives %.200s", got, want)
		}
	}
	return ""
}
