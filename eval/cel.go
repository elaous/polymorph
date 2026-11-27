package eval

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/common/ast"
	"cel.dev/cel-go/common/env"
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
	// maxCelNodes bounds the values handed to one expression.
	maxCelNodes = 1_000_000
	// Steps charged to the evaluator: a call, a compile, and ten nodes of bound values.
	celCallSteps    = 10
	celCompileSteps = 200
	celNodesPerStep = 10
	maxCelDepth     = 1000
)

var celUndeclared = regexp.MustCompile(`undeclared reference to '([^']+)'`)
var celPosition = regexp.MustCompile(`<input>:(\d+):(\d+)`)

// celBase is the environment every expression starts from; it has no clock.
var celBase = sync.OnceValues(func() (*cel.Env, error) {
	subset := env.NewLibrarySubset().AddExcludedFunctions(env.NewFunction("timestamp"))
	return cel.NewCustomEnv(cel.StdLib(cel.StdLibSubset(subset)), ext.Strings(), cel.ParserExpressionSizeLimit(maxCelSize), cel.ParserRecursionLimit(maxCelRecursion))
})

// celCall evaluates cel("expression") with the values it names bound by their names.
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
	if err := ev.charge(pos, celCallSteps); err != nil {
		return nil, err
	}
	base, err := celBase()
	if err != nil {
		return nil, fail(pos, "cel: %v", err)
	}
	parsed, issues := base.Parse(text)
	if issues != nil && issues.Err() != nil {
		return nil, fail(pos, "%s", celProblem(issues.Err().Error()))
	}
	names := celIdents(parsed)
	vars, deferred, nodes := ev.celScope(sc, names)
	if err := ev.charge(pos, nodes/celNodesPerStep); err != nil {
		return nil, err
	}
	if nodes > maxCelNodes {
		return nil, fail(pos, "cel: the values the expression names are too large (more than %d items)", maxCelNodes)
	}
	for _, name := range names {
		if _, isEnv := ev.envByName[name]; isEnv {
			if _, bound := vars[name]; !bound {
				return nil, fail(pos, "cel cannot use %s: it is an env variable, only known where the generated code runs; use a param for values polymorph needs", name)
			}
		}
		if t, isDeferred := deferred[name]; isDeferred {
			return nil, fail(pos, "cel cannot use %s: it depends on %s, which is only known where the generated code runs", name, t.names())
		}
	}
	program, err := ev.celProgram(pos, base, text, vars)
	if err != nil {
		return nil, err
	}
	out, _, err := program.Eval(vars)
	if err != nil {
		return nil, fail(pos, "%s", celProblem("cel: "+err.Error()))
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

// celProgram compiles the expression for the names it uses, once per expression and set of names.
func (ev *evaluator) celProgram(pos syntax.Pos, base *cel.Env, text string, vars map[string]any) (cel.Program, error) {
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)
	key := text + "\x00" + strings.Join(names, "\x00")
	if program, ok := ev.celPrograms[key]; ok {
		return program, nil
	}
	if err := ev.charge(pos, celCompileSteps); err != nil {
		return nil, err
	}
	options := make([]cel.EnvOption, len(names))
	for i, name := range names {
		options[i] = cel.Variable(name, cel.DynType)
	}
	extended, err := base.Extend(options...)
	if err != nil {
		return nil, fail(pos, "cel: %v", err)
	}
	checked, issues := extended.Compile(text)
	if issues != nil && issues.Err() != nil {
		return nil, fail(pos, "%s", celProblem(issues.Err().Error()))
	}
	program, err := extended.Program(checked, cel.CostLimit(maxCelCost))
	if err != nil {
		return nil, fail(pos, "cel: %v", err)
	}
	if ev.celPrograms == nil {
		ev.celPrograms = map[string]cel.Program{}
	}
	ev.celPrograms[key] = program
	return program, nil
}

// charge counts evaluation work against the evaluator's step limit.
func (ev *evaluator) charge(pos syntax.Pos, steps int) error {
	ev.steps += steps
	if ev.steps > maxSteps {
		return fail(pos, "evaluation needs more than %d steps; reduce the loops", maxSteps)
	}
	return nil
}

// celIdents lists the names an expression refers to.
func celIdents(parsed *cel.Ast) []string {
	seen := map[string]bool{}
	ast.PreOrderVisit(parsed.NativeRep().Expr(), ast.NewExprVisitor(func(e ast.Expr) {
		if e.Kind() == ast.IdentKind {
			seen[e.AsIdent()] = true
		}
	}))
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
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

// celProblem words a CEL error: the position is inside the expression, and the cost limit is named.
func celProblem(message string) string {
	first, _, _ := strings.Cut(message, "\n")
	first = strings.TrimPrefix(first, "ERROR: ")
	first = celPosition.ReplaceAllString(first, "expression $1:$2")
	if strings.Contains(first, "cost limit exceeded") {
		return fmt.Sprintf("cel: the expression costs more than %d", maxCelCost)
	}
	if strings.HasPrefix(first, "cel: ") {
		return first
	}
	return "cel: " + first
}

// celScope binds the names the expression uses: the scope chain, innermost first, then the resources.
// A name that holds an env value is returned as deferred, and nodes counts what was handed over.
func (ev *evaluator) celScope(sc *scope, names []string) (map[string]any, map[string]*Template, int) {
	vars := map[string]any{}
	deferred := map[string]*Template{}
	nodes := 0
	bind := func(name string, v any) {
		if _, done := vars[name]; done {
			return
		}
		if _, done := deferred[name]; done {
			return
		}
		converted, n, template := toCEL(v, maxCelNodes-nodes)
		nodes += n
		if template != nil {
			deferred[name] = template
			return
		}
		vars[name] = converted
	}
	for _, name := range names {
		if v, ok := sc.lookup(name); ok {
			bind(name, v)
		} else if r, isResource := ev.byName[name]; isResource {
			bind(name, r)
		}
	}
	return vars, deferred, nodes
}

// toCEL converts a polymorph value and counts its nodes, stopping once budget is spent. A resource becomes its name,
// kind and fields: a reference inside it is the referenced name, and an env value an error that names it.
// The template is the first env value found outside a resource's fields.
func toCEL(v any, budget int) (any, int, *Template) {
	count := 0
	var found *Template
	var convert func(v any, shallow bool) any
	convert = func(v any, shallow bool) any {
		count++
		if count > budget {
			return nil
		}
		switch x := v.(type) {
		case *Template:
			if found == nil {
				found = x
			}
			return nil
		case []any:
			out := make([]any, len(x))
			for i, item := range x {
				out[i] = convert(item, shallow)
			}
			return out
		case *Map:
			out := make(map[string]any, len(x.Keys))
			for _, k := range x.Keys {
				out[k] = convert(x.Values[k], shallow)
			}
			return out
		case *Resource:
			if shallow {
				return x.Name
			}
			out := map[string]any{"name": x.Name, "kind": x.Kind}
			for _, k := range x.Fields.Keys {
				outer := found
				found = nil
				value := convert(x.Fields.Values[k], true)
				if found != nil {
					out[k] = types.NewErr("%s of %s depends on %s, which is only known where the generated code runs", k, x.Name, found.names())
				} else {
					out[k] = value
				}
				found = outer
			}
			return out
		}
		return v
	}
	out := convert(v, false)
	return out, count, found
}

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
				return nil, fmt.Errorf("a result map key has the type %s; keys must be strings", key.Type().TypeName())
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
