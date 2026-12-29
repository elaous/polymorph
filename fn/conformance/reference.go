package conformance

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/functions"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
)

type reference struct {
	// ctx stops an evaluation that runs too long.
	ctx        context.Context
	params     []load.Param
	constants  []*load.Constant
	statements []statement
	body       cel.Program
	// items replaces body for a stream.
	items items
}

// statement is a let when name is set, else a requirement.
type statement struct {
	name     string
	bindings []load.Binding
	value    cel.Program
	// text gives the message instead, when set.
	text    cel.Program
	message string
}

// requireError is a false requirement, here or in a called function.
type requireError struct{ message string }

func (e requireError) Error() string { return e.message }

func references(ctx context.Context, f *load.File) ([]*reference, error) {
	out := make([]*reference, len(f.Functions))
	byFunction := map[*load.Function]*reference{}
	for i, fn := range f.Functions {
		out[i] = &reference{ctx: ctx, params: fn.Params, constants: fn.Constants}
		byFunction[fn] = out[i]
	}
	for i, fn := range f.Functions {
		var calls []cel.EnvOption
		var bound []*functions.Overload
		for _, peer := range fn.Peers {
			calls = append(calls, peer.Declare())
			bound = append(bound, &functions.Overload{Operator: peer.OverloadID(), Function: byFunction[peer].call})
		}
		// Unbound, a host method takes whatever its name finds.
		if fn.Host != nil {
			for _, m := range fn.Host.Methods {
				bound = append(bound, &functions.Overload{Operator: load.HostOverloadID(m.Name), Function: unbound})
			}
		}
		// A declared binding also takes the name, which may be a built-in overload's.
		peers := cel.Functions(bound...)
		env, err := fn.Env.Extend(append(calls, mapFunctions()...)...)
		if err != nil {
			return nil, err
		}
		for _, r := range fn.Statements {
			next := statement{name: r.Name, bindings: r.Bindings, message: r.Message}
			if next.value, err = program(env, r.AST, peers); err != nil {
				return nil, err
			}
			if r.MessageAST != nil {
				if next.text, err = program(env, r.MessageAST, peers); err != nil {
					return nil, err
				}
			}
			out[i].statements = append(out[i].statements, next)
		}
		if fn.Stream {
			streams := map[string]*reference{}
			for _, peer := range fn.Peers {
				if peer.Stream {
					streams[peer.Name] = byFunction[peer]
				}
			}
			var body *cel.Ast
			if body, err = replaced(fn.Body); err == nil {
				out[i].items, err = streamed(env, body, streams, peers)
			}
		} else {
			out[i].body, err = program(env, fn.Body, peers)
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// unbound stands for a host method, whose callers are not run.
func unbound(...ref.Val) ref.Val { return types.NewErr("a host is not run") }

func program(env *cel.Env, a *cel.Ast, peers cel.ProgramOption) (cel.Program, error) {
	a, err := replaced(a)
	if err != nil {
		return nil, err
	}
	return env.Program(a, peers, cel.InterruptCheckFrequency(1000))
}

func (r *reference) call(args ...ref.Val) ref.Val {
	activation := map[string]any{}
	for i, p := range r.params {
		activation[p.Name] = args[i]
	}
	v, err := r.run(activation)
	if err != nil {
		return types.WrapErr(err)
	}
	return v
}

func (r *reference) run(activation map[string]any) (ref.Val, error) {
	if err := r.prepare(activation); err != nil {
		return nil, err
	}
	v, _, err := r.body.ContextEval(r.ctx, activation)
	return v, err
}

// prepare runs what comes before the result.
func (r *reference) prepare(activation map[string]any) error {
	for _, c := range r.constants {
		activation[c.Name] = load.Value(c.Type.Kind, c.Value)
	}
	for _, s := range r.statements {
		v, _, err := s.value.ContextEval(r.ctx, activation)
		if err != nil {
			return err
		}
		if s.name != "" {
			activation[s.name] = v
			continue
		}
		if s.bindings != nil {
			record := v.(*load.Record)
			for _, b := range s.bindings {
				activation[b.Name] = record.Fields[b.Index]
			}
			continue
		}
		if v == types.True {
			continue
		}
		if s.text == nil {
			return requireError{s.message}
		}
		text, _, err := s.text.ContextEval(r.ctx, activation)
		if err != nil {
			return fmt.Errorf("the failure message failed: %w", err)
		}
		return requireError{string(text.(types.String))}
	}
	return nil
}

type outcome struct {
	failed bool
	// message is the failure every backend must report, if known.
	message string
	known   bool
	// cause is the cel-go error.
	cause string
	value []string
	// stream holds each item; broken is how an item failed.
	stream [][]string
	broken *outcome
}

var celFailures = []struct {
	text *regexp.Regexp
	kind ir.FailKind
}{
	{regexp.MustCompile(`^(unsigned )?integer overflow$`), ir.Overflow},
	{regexp.MustCompile(`^division by zero$`), ir.DivisionByZero},
	{regexp.MustCompile(`^modulus by zero$`), ir.ModulusByZero},
	{regexp.MustCompile(`^index out of (range|bounds: -?\d+)$|^index '-?\d+' out of range in list size '\d+'$`), ir.IndexOutOfRange},
	{regexp.MustCompile(`^lists\.range: size (must be non-negative|\d+ exceeds maximum)`), ir.RangeOutOfBounds},
	{regexp.MustCompile(`^value out of range for conversion$`), ir.ConversionOutOfRange},
	{regexp.MustCompile(`^NaN values cannot be ordered(: math\.@(min|max))?$|^no such overload: math\.@(min|max)$`), ir.NaNComparison},
	{regexp.MustCompile(`^empty list$|^math\.@(min|max)\(list\) argument must not be empty$`), ir.EmptyList},
	{regexp.MustCompile(`^invalid UTF-8( in bytes, cannot convert to string)?$`), ir.InvalidUTF8},
	{regexp.MustCompile(`^key not found$`), ir.KeyNotFound},
	{regexp.MustCompile(`^duplicate key$`), ir.DuplicateKey},
}

func failure(err error) outcome {
	var require requireError
	if errors.As(err, &require) {
		return outcome{failed: true, message: require.message, known: true, cause: "require is false"}
	}
	for _, f := range celFailures {
		if f.text.MatchString(err.Error()) {
			return outcome{failed: true, message: f.kind.Message(), known: true, cause: err.Error()}
		}
	}
	return outcome{failed: true, cause: err.Error()}
}

func (r *reference) eval(fn *ir.Function, args []any) outcome {
	activation := map[string]any{}
	for i, p := range fn.Params {
		activation[p.Name] = toCEL(p.Type, args[i])
	}
	if fn.Stream {
		if err := r.prepare(activation); err != nil {
			return failure(err)
		}
		var out outcome
		err := r.items.each(activation, func(v ref.Val) {
			out.stream = append(out.stream, fromCEL(nil, *fn.Result.Elem, v))
		})
		if err != nil {
			broken := failure(err)
			out.broken = &broken
		}
		return out
	}
	v, err := r.run(activation)
	if err != nil {
		return failure(err)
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
	case ir.Set:
		return load.NewSet(toCEL(ir.ListOf(*t.Elem), v).(traits.Lister))
	case ir.Map:
		entries := map[ref.Val]ref.Val{}
		for _, entry := range v.([]any) {
			pair := entry.([]any)
			entries[toCEL(*t.Key, pair[0])] = toCEL(*t.Elem, pair[1])
		}
		return types.NewRefValMap(types.DefaultTypeAdapter, entries)
	case ir.Record:
		record := &load.Record{Message: t.Message}
		for i, f := range t.Message.Fields {
			var field ref.Val
			if value := v.([]any)[i]; value != nil || !f.Optional {
				field = toCEL(f.Type, value)
			}
			record.Fields = append(record.Fields, field)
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
	case ir.Set:
		items := v.(*load.Set).Items
		return fromCEL(tokens, ir.ListOf(*t.Elem), types.NewRefValList(types.DefaultTypeAdapter, items))
	case ir.Map:
		m := v.(traits.Mapper)
		keys := sortedKeys(m)
		tokens = append(tokens, fmt.Sprint(len(keys)))
		for _, key := range keys {
			tokens = fromCEL(tokens, *t.Key, key)
			tokens = fromCEL(tokens, *t.Elem, m.Get(key))
		}
		return tokens
	case ir.Record:
		for i, f := range t.Message.Fields {
			value := v.(*load.Record).Fields[i]
			if f.Optional {
				if value == nil {
					tokens = append(tokens, "0")
					continue
				}
				tokens = append(tokens, "1")
			} else if value == nil {
				value = load.Zero(f.Type.Kind)
			}
			tokens = fromCEL(tokens, f.Type, value)
		}
		return tokens
	}
	return encode(tokens, t, load.GoValue(v))
}

// compare describes how an answer differs from the reference, if it does.
// compareStream checks an answer to a case that takes at most most items.
func (o outcome) compareStream(fn *ir.Function, most int, rest string) string {
	want, tail := o.stream, "end"
	switch {
	case most >= 0 && most <= len(o.stream):
		want, tail = o.stream[:most], "stop"
	case o.broken != nil:
		if !o.broken.known {
			return fmt.Sprintf("cel-go failure has no kind: %s", o.broken.cause)
		}
		tail = "fail s" + hex.EncodeToString([]byte(o.broken.message))
	}
	got := strings.Fields(rest)
	end := 1
	if len(got) > 1 && got[len(got)-2] == "fail" {
		end = 2
	}
	if len(got) <= end {
		return "malformed answer " + rest
	}
	flat := []string{fmt.Sprint(len(want))}
	for _, item := range want {
		flat = append(flat, item...)
	}
	items := normal(fn.Result, got[:len(got)-end]) + " " + strings.Join(got[len(got)-end:], " ")
	if expected := normal(fn.Result, flat) + " " + tail; items != expected {
		return fmt.Sprintf("takes %d and gives %.200s, cel-go gives %.200s", most, items, expected)
	}
	return ""
}

func (o outcome) compare(fn *ir.Function, most int, line string) string {
	status, rest, _ := strings.Cut(line, " ")
	switch {
	case fn.Stream && !o.failed:
		if status != "stream" {
			return "gives " + line + " where cel-go gives a stream"
		}
		return o.compareStream(fn, most, rest)
	case status == "fail":
		message, _ := hex.DecodeString(strings.TrimPrefix(rest, "s"))
		if !o.failed {
			return fmt.Sprintf("failed with %q, cel-go gives %.200s", message, strings.Join(o.value, " "))
		}
		if !o.known {
			return fmt.Sprintf("cel-go failure has no kind: %s", o.cause)
		}
		if o.message != string(message) {
			return fmt.Sprintf("failed with %q, cel-go fails: %s", message, o.cause)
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
