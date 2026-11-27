package eval

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/types"
	"cel.dev/cel-go/common/types/ref"
	"cel.dev/cel-go/common/types/traits"
	"cel.dev/cel-go/ext"
	"github.com/elaous/polymorph/syntax"
)

const (
	maxCelSize      = 4096
	maxCelRecursion = 32
	maxCelCost      = 1_000_000
)

var celWord = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
var celUndeclared = regexp.MustCompile(`undeclared reference to '([^']+)'`)

// celReserved are words CEL does not accept as variable names.
var celReserved = map[string]bool{
	"as": true, "break": true, "const": true, "continue": true, "else": true, "for": true, "function": true, "if": true,
	"import": true, "let": true, "loop": true, "package": true, "namespace": true, "return": true, "var": true,
	"void": true, "while": true, "in": true, "true": true, "false": true, "null": true,
}

// celCall evaluates cel("expression") with every visible value bound by its name.
func (ev *evaluator) celCall(c *syntax.Call, sc *scope) (any, error) {
	pos := c.P
	if id, ok := c.Fn.(*syntax.Ident); ok {
		pos = id.P
	}
	if len(c.Args) != 1 {
		return nil, fail(pos, "cel takes 1 argument(s), got %d", len(c.Args))
	}
	arg, err := ev.expr(c.Args[0], sc)
	if err != nil {
		return nil, err
	}
	if err := known(arg, pos, "the expression of cel"); err != nil {
		return nil, err
	}
	text, ok := arg.(string)
	if !ok {
		return nil, fail(pos, "cel argument 1 must be a string, not %s", typeName(arg))
	}
	if len(text) > maxCelSize {
		return nil, fail(pos, "a cel expression is limited to %d characters", maxCelSize)
	}
	if err := ev.step(pos); err != nil {
		return nil, err
	}
	vars, deferred := ev.celScope(sc, text)
	opts := []cel.EnvOption{ext.Strings(), cel.ParserExpressionSizeLimit(maxCelSize), cel.ParserRecursionLimit(maxCelRecursion)}
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		opts = append(opts, cel.Variable(name, cel.DynType))
	}
	env, err := cel.NewEnv(opts...)
	if err != nil {
		return nil, fail(pos, "cel: %v", err)
	}
	checked, issues := env.Compile(text)
	if issues != nil && issues.Err() != nil {
		return nil, fail(pos, "%s", ev.celProblem(issues.Err().Error(), deferred))
	}
	program, err := env.Program(checked, cel.CostLimit(maxCelCost))
	if err != nil {
		return nil, fail(pos, "cel: %v", err)
	}
	out, _, err := program.Eval(vars)
	if err != nil {
		return nil, fail(pos, "cel: %v", err)
	}
	value, err := fromCEL(out, 0)
	if err != nil {
		return nil, fail(pos, "cel: %v", err)
	}
	if err := ev.checkSize(value, pos); err != nil {
		return nil, err
	}
	return value, nil
}

// checkSize applies the evaluator's limits to a value that came from CEL.
func (ev *evaluator) checkSize(v any, pos syntax.Pos) error {
	switch x := v.(type) {
	case string:
		if len(x) > maxStringLen {
			return fail(pos, "a cel result string is longer than %d bytes", maxStringLen)
		}
	case []any:
		if len(x) > maxListLen {
			return fail(pos, "a cel result list is longer than %d items", maxListLen)
		}
		for _, item := range x {
			if err := ev.checkSize(item, pos); err != nil {
				return err
			}
		}
	case *Map:
		if len(x.Keys) > maxListLen {
			return fail(pos, "a cel result map has more than %d keys", maxListLen)
		}
		for _, k := range x.Keys {
			if err := ev.checkSize(x.Values[k], pos); err != nil {
				return err
			}
		}
	}
	return nil
}

// celProblem words a compile error, saying so when the name is an env variable or holds one.
func (ev *evaluator) celProblem(message string, deferred map[string]*Template) string {
	if m := celUndeclared.FindStringSubmatch(message); m != nil {
		name := m[1]
		if _, isEnv := ev.envByName[name]; isEnv {
			return fmt.Sprintf("cel cannot use %s: it is an env variable, only known where the generated code runs; use a param for values polymorph needs", name)
		}
		if t, isDeferred := deferred[name]; isDeferred {
			return fmt.Sprintf("cel cannot use %s: it depends on %s, which is only known where the generated code runs", name, t.names())
		}
	}
	first, _, _ := strings.Cut(message, "\n")
	return "cel: " + strings.TrimPrefix(first, "ERROR: ")
}

// celScope binds the values the expression may name: the scope chain, innermost first, then the resources.
func (ev *evaluator) celScope(sc *scope, text string) (map[string]any, map[string]*Template) {
	wanted := map[string]bool{}
	for _, word := range celWord.FindAllString(text, -1) {
		if !celReserved[word] {
			wanted[word] = true
		}
	}
	vars := map[string]any{}
	deferred := map[string]*Template{}
	bind := func(name string, v any) {
		if !wanted[name] {
			return
		}
		if _, done := vars[name]; done {
			return
		}
		if _, done := deferred[name]; done {
			return
		}
		if t := findTemplate(v); t != nil {
			deferred[name] = t
			return
		}
		vars[name] = toCEL(v)
	}
	for c := sc; c != nil; c = c.parent {
		for name, v := range c.vars {
			bind(name, v)
		}
	}
	for name, r := range ev.byName {
		bind(name, r)
	}
	return vars, deferred
}

// toCEL converts a polymorph value; a resource becomes its name, kind and fields, and a reference inside it its name.
func toCEL(v any) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = toCEL(item)
		}
		return out
	case *Map:
		out := make(map[string]any, len(x.Keys))
		for _, k := range x.Keys {
			out[k] = toCEL(x.Values[k])
		}
		return out
	case *Resource:
		out := map[string]any{"name": x.Name, "kind": x.Kind}
		for _, k := range x.Fields.Keys {
			field := x.Fields.Values[k]
			if findTemplate(field) != nil {
				continue
			}
			if inner, isRef := field.(*Resource); isRef {
				out[k] = inner.Name
				continue
			}
			out[k] = toCELShallow(field)
		}
		return out
	}
	return v
}

// toCELShallow converts a field of a resource, turning references into names.
func toCELShallow(v any) any {
	switch x := v.(type) {
	case *Resource:
		return x.Name
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = toCELShallow(item)
		}
		return out
	case *Map:
		out := make(map[string]any, len(x.Keys))
		for _, k := range x.Keys {
			out[k] = toCELShallow(x.Values[k])
		}
		return out
	}
	return v
}

const maxCelDepth = 64

// fromCEL converts a CEL result into a polymorph value.
func fromCEL(val ref.Val, depth int) (any, error) {
	if depth > maxCelDepth {
		return nil, fmt.Errorf("the result is nested more than %d levels deep", maxCelDepth)
	}
	switch val.Type() {
	case types.BoolType:
		return bool(val.(types.Bool)), nil
	case types.IntType:
		return int64(val.(types.Int)), nil
	case types.UintType:
		n := uint64(val.(types.Uint))
		if n > math.MaxInt64 {
			return nil, fmt.Errorf("the result %d does not fit an int", n)
		}
		return int64(n), nil
	case types.StringType:
		return string(val.(types.String)), nil
	case types.ListType:
		list, ok := val.(traits.Lister)
		if !ok {
			return nil, fmt.Errorf("the result is a list that cannot be read")
		}
		var out []any
		for it := list.Iterator(); it.HasNext() == types.True; {
			item, err := fromCEL(it.Next(), depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, item)
			if len(out) > maxListLen {
				return nil, fmt.Errorf("the result list is longer than %d items", maxListLen)
			}
		}
		if out == nil {
			out = []any{}
		}
		return out, nil
	case types.MapType:
		mapper, ok := val.(traits.Mapper)
		if !ok {
			return nil, fmt.Errorf("the result is a map that cannot be read")
		}
		type entry struct {
			key   string
			value any
		}
		var entries []entry
		for it := mapper.Iterator(); it.HasNext() == types.True; {
			key := it.Next()
			name, isString := key.(types.String)
			if !isString {
				return nil, fmt.Errorf("a result map key is a %s; keys must be strings", key.Type().TypeName())
			}
			value, err := fromCEL(mapper.Get(key), depth+1)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", string(name), err)
			}
			entries = append(entries, entry{string(name), value})
			if len(entries) > maxListLen {
				return nil, fmt.Errorf("the result map has more than %d keys", maxListLen)
			}
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
		out := NewMap()
		for _, e := range entries {
			out.Set(e.key, e.value)
		}
		return out, nil
	}
	return nil, fmt.Errorf("the result is a %s, which polymorph has no value for", val.Type().TypeName())
}
