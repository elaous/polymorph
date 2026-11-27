package eval

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"cel.dev/cel-go/cel"
	"github.com/elaous/polymorph/syntax"
)

const (
	maxSteps     = 2_000_000
	maxStringLen = 1 << 20
	maxListLen   = 100_000
	maxResources = 10_000
)

type Options struct {
	// Params holds values for declared params, by name.
	Params map[string]string
}

type scope struct {
	parent *scope
	vars   map[string]any
}

func newScope(parent *scope) *scope {
	return &scope{parent: parent, vars: map[string]any{}}
}

func (s *scope) lookup(name string) (any, bool) {
	for c := s; c != nil; c = c.parent {
		if v, ok := c.vars[name]; ok {
			return v, true
		}
	}
	return nil, false
}

type evaluator struct {
	opts        Options
	project     string
	projectSet  bool
	resources   []*Resource
	byName      map[string]*Resource
	steps       int
	celPrograms map[string]cel.Program
	usedParams  map[string]bool
	envVars     []EnvVar
	envByName   map[string]EnvVar
}

// known fails when v is an env reference, which only exists in the generated code.
func known(v any, pos syntax.Pos, what string) error {
	if t, ok := v.(*Template); ok {
		return deferredError(t, pos, what)
	}
	return nil
}

// knownDeep also looks inside lists and maps, for operations that read every element.
func knownDeep(v any, pos syntax.Pos, what string) error {
	if t := findTemplate(v); t != nil {
		return deferredError(t, pos, what)
	}
	return nil
}

func deferredError(t *Template, pos syntax.Pos, what string) error {
	return fail(pos, "%s depends on %s, which is only known where the generated code runs; use a param for values polymorph needs", what, t.names())
}

func findTemplate(v any) *Template {
	switch x := v.(type) {
	case *Template:
		return x
	case []any:
		for _, item := range x {
			if t := findTemplate(item); t != nil {
				return t
			}
		}
	case *Map:
		for _, k := range x.Keys {
			if t := findTemplate(x.Values[k]); t != nil {
				return t
			}
		}
	}
	return nil
}

func templateSize(parts []any) int {
	size := 0
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			size += len(v)
		case EnvRef:
			size += 16 + len(v.Name)
		}
	}
	return size
}

func (ev *evaluator) step(pos syntax.Pos) error {
	ev.steps++
	if ev.steps > maxSteps {
		return fail(pos, "evaluation needs more than %d steps; reduce the loops", maxSteps)
	}
	return nil
}

func Evaluate(file *syntax.File, opts Options) (*Result, error) {
	ev := &evaluator{opts: opts, byName: map[string]*Resource{}, resources: []*Resource{}, usedParams: map[string]bool{}, envByName: map[string]EnvVar{}}
	if err := ev.stmts(file.Stmts, newScope(nil), nil); err != nil {
		return nil, err
	}
	if !ev.projectSet {
		return nil, fmt.Errorf("no project declared; start the file with: project \"name\"")
	}
	var unknown []string
	for name := range opts.Params {
		if !ev.usedParams[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("no param named %s is declared in the file", strings.Join(unknown, ", "))
	}
	return &Result{Project: ev.project, Env: append([]EnvVar{}, ev.envVars...), Resources: ev.resources}, nil
}

func fail(pos syntax.Pos, format string, args ...any) error {
	return &syntax.Error{Pos: pos, Msg: fmt.Sprintf(format, args...)}
}

// target is the map a resource body writes into; nil at the top level.
func (ev *evaluator) stmts(list []syntax.Stmt, sc *scope, target *Map) error {
	for _, s := range list {
		if err := ev.stmt(s, sc, target); err != nil {
			return err
		}
	}
	return nil
}

func (ev *evaluator) stmt(s syntax.Stmt, sc *scope, target *Map) error {
	if err := ev.step(posOfStmt(s)); err != nil {
		return err
	}
	switch s := s.(type) {
	case *syntax.Project:
		if sc.parent != nil || target != nil {
			return fail(s.P, "project must be declared at the top level, not inside a loop, condition or resource")
		}
		if len(ev.resources) > 0 {
			return fail(s.P, "project must be declared before the first resource")
		}
		if ev.projectSet {
			return fail(s.P, "project is already declared as %q", ev.project)
		}
		v, err := ev.expr(s.Name, sc)
		if err != nil {
			return err
		}
		if err := known(v, s.P, "the project name"); err != nil {
			return err
		}
		name, ok := v.(string)
		if !ok || name == "" {
			return fail(s.P, "project must be a non-empty string")
		}
		ev.project, ev.projectSet = name, true
	case *syntax.Param:
		return ev.param(s, sc, target)
	case *syntax.EnvDecl:
		return ev.envDecl(s, sc, target)
	case *syntax.Let:
		if _, isResource := s.Value.(*syntax.ResourceExpr); isResource && target != nil {
			return fail(s.P, "a resource cannot be declared inside another resource")
		}
		v, err := ev.expr(s.Value, sc)
		if err != nil {
			return err
		}
		return ev.declare(sc, s.P, s.Name, v)
	case *syntax.Const:
		return ev.constGroup(s, sc)
	case *syntax.For:
		return ev.forLoop(s, sc, target)
	case *syntax.If:
		cond, err := ev.expr(s.Cond, sc)
		if err != nil {
			return err
		}
		if err := known(cond, s.P, "this condition"); err != nil {
			return err
		}
		b, ok := cond.(bool)
		if !ok {
			return fail(s.P, "if needs a bool, not %s", typeName(cond))
		}
		branch := s.Else
		if b {
			branch = s.Then
		}
		return ev.stmts(branch, newScope(sc), target)
	case *syntax.Resource:
		return ev.resource(s, sc)
	case *syntax.Field:
		v, err := ev.expr(s.Value, sc)
		if err != nil {
			return err
		}
		if _, dup := target.Get(s.Name); dup {
			return fail(s.P, "%s is set twice", s.Name)
		}
		target.SetAt(s.Name, v, s.P)
	case *syntax.Block:
		if _, dup := target.Get(s.Name); dup {
			return fail(s.P, "%s is set twice", s.Name)
		}
		inner := NewMap()
		if err := ev.stmts(s.Body, newScope(sc), inner); err != nil {
			return err
		}
		target.SetAt(s.Name, inner, s.P)
	}
	return nil
}

func (ev *evaluator) param(s *syntax.Param, sc *scope, target *Map) error {
	if sc.parent != nil || target != nil {
		return fail(s.P, "param must be declared at the top level, not inside a loop, condition or resource")
	}
	var def any
	if s.Default != nil {
		v, err := ev.expr(s.Default, sc)
		if err != nil {
			return err
		}
		if err := known(v, s.P, "the default of param "+s.Name); err != nil {
			return err
		}
		def = v
	}
	typ := s.Type
	if typ == "" {
		typ = typeName(def)
	}
	if def != nil && typeName(def) != typ {
		return fail(s.P, "param %s is %s but its default is %s", s.Name, typ, typeName(def))
	}
	if typ != "string" && typ != "int" && typ != "bool" {
		return fail(s.P, "param %s must be a string, int or bool, not %s", s.Name, typ)
	}
	value := def
	if raw, given := ev.opts.Params[s.Name]; given {
		ev.usedParams[s.Name] = true
		switch typ {
		case "string":
			value = raw
		case "int":
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				return fail(s.P, "param %s is an int; %q is not one", s.Name, raw)
			}
			value = n
		case "bool":
			b, err := strconv.ParseBool(raw)
			if err != nil {
				return fail(s.P, "param %s is a bool; %q is not one", s.Name, raw)
			}
			value = b
		}
	} else if def == nil {
		return fail(s.P, "param %s has no default; pass -p %s=<value>", s.Name, s.Name)
	}
	return ev.declare(sc, s.P, s.Name, value)
}

func (ev *evaluator) envDecl(s *syntax.EnvDecl, sc *scope, target *Map) error {
	if sc.parent != nil || target != nil {
		return fail(s.P, "env must be declared at the top level, not inside a loop, condition or resource")
	}
	if _, taken := ev.envByName[s.Name]; taken {
		return fail(s.P, "env %s is already declared", s.Name)
	}
	if other, used := ev.byName[s.Name]; used {
		return fail(s.P, "%q is already used by the %s declared before it", s.Name, other.Kind)
	}
	decl := EnvVar{Name: s.Name}
	if s.Default != nil {
		v, err := ev.expr(s.Default, sc)
		if err != nil {
			return err
		}
		if err := known(v, s.P, "the default of env "+s.Name); err != nil {
			return err
		}
		text, ok := v.(string)
		if !ok {
			return fail(s.P, "the default of env %s must be a string, not %s", s.Name, typeName(v))
		}
		decl.Default = &text
	}
	ref := &Template{Parts: []any{EnvRef{Name: s.Name, Default: decl.Default}}}
	if err := ev.declare(sc, s.P, s.Name, ref); err != nil {
		return err
	}
	ev.envVars = append(ev.envVars, decl)
	ev.envByName[s.Name] = decl
	return nil
}

func posOfStmt(s syntax.Stmt) syntax.Pos {
	switch s := s.(type) {
	case *syntax.EnvDecl:
		return s.P
	case *syntax.Param:
		return s.P
	case *syntax.Project:
		return s.P
	case *syntax.Let:
		return s.P
	case *syntax.Const:
		return s.P
	case *syntax.For:
		return s.P
	case *syntax.If:
		return s.P
	case *syntax.Resource:
		return s.P
	case *syntax.Field:
		return s.P
	case *syntax.Block:
		return s.P
	}
	return syntax.Pos{}
}

func (ev *evaluator) declare(sc *scope, pos syntax.Pos, name string, v any) error {
	if _, taken := sc.vars[name]; taken {
		return fail(pos, "%s is already declared in this scope", name)
	}
	if err := ev.checkName(pos, name); err != nil {
		return err
	}
	sc.vars[name] = v
	return nil
}

// checkName rejects names that would hide a built-in or an env variable.
func (ev *evaluator) checkName(pos syntax.Pos, name string) error {
	if _, builtin := builtins[name]; builtin {
		return fail(pos, "%s is a built-in function; pick another name", name)
	}
	if name == "iota" {
		return fail(pos, "iota is reserved for const groups")
	}
	if r, isResource := ev.byName[name]; isResource {
		return fail(pos, "%s is already the name of the %s declared before; pick another name", name, r.Kind)
	}
	if _, isEnv := ev.envByName[name]; isEnv {
		return fail(pos, "%s is an env variable; pick another name", name)
	}
	return nil
}

func (ev *evaluator) constGroup(c *syntax.Const, sc *scope) error {
	var last syntax.Expr
	for i, spec := range c.Specs {
		expr := spec.Value
		if expr == nil {
			expr = last
		}
		last = expr
		inner := newScope(sc)
		inner.vars["iota"] = int64(i)
		v, err := ev.expr(expr, inner)
		if err != nil {
			return err
		}
		if err := ev.declare(sc, spec.P, spec.Name, v); err != nil {
			return err
		}
	}
	return nil
}

func (ev *evaluator) forLoop(f *syntax.For, sc *scope, target *Map) error {
	iter, err := ev.expr(f.Iter, sc)
	if err != nil {
		return err
	}
	if err := known(iter, f.P, "this loop"); err != nil {
		return err
	}
	for _, name := range []string{f.Var, f.Index} {
		if err := ev.checkName(f.P, name); err != nil {
			return err
		}
	}
	run := func(index, value any) error {
		inner := newScope(sc)
		inner.vars[f.Var] = value
		if f.Index != "" {
			inner.vars[f.Index] = index
		}
		return ev.stmts(f.Body, newScope(inner), target)
	}
	switch it := iter.(type) {
	case []any:
		for i, item := range it {
			if err := run(int64(i), item); err != nil {
				return err
			}
		}
	case *Map:
		for _, k := range it.Keys {
			if f.Index == "" {
				if err := run(nil, k); err != nil {
					return err
				}
			} else if err := run(k, it.Values[k]); err != nil {
				return err
			}
		}
	default:
		return fail(f.P, "for needs a list or map, not %s", typeName(iter))
	}
	return nil
}

func (ev *evaluator) resource(r *syntax.Resource, sc *scope) error {
	_, err := ev.declareResource(r.P, r.Kind, r.Name, r.Body, sc)
	return err
}

func (ev *evaluator) declareResource(pos syntax.Pos, kind string, nameExpr syntax.Expr, body []syntax.Stmt, sc *scope) (*Resource, error) {
	v, err := ev.expr(nameExpr, sc)
	if err != nil {
		return nil, err
	}
	if err := known(v, pos, "the name of the "+kind); err != nil {
		return nil, err
	}
	name, ok := v.(string)
	if !ok || name == "" {
		return nil, fail(pos, "the name of the %s must be a non-empty string", kind)
	}
	if other, taken := ev.byName[name]; taken {
		return nil, fail(pos, "%q is already used by the %s declared before it", name, other.Kind)
	}
	if _, isEnv := ev.envByName[name]; isEnv {
		return nil, fail(pos, "%q is an env variable; give the %s another name", name, kind)
	}
	if _, isVar := sc.lookup(name); isVar {
		return nil, fail(pos, "%q is already a variable in scope; give the %s another name", name, kind)
	}
	if len(ev.resources) >= maxResources {
		return nil, fail(pos, "more than %d resources", maxResources)
	}
	res := &Resource{Kind: kind, Name: name, Fields: NewMap(), Pos: pos}
	if err := ev.stmts(body, newScope(sc), res.Fields); err != nil {
		return nil, err
	}
	ev.byName[name] = res
	ev.resources = append(ev.resources, res)
	return res, nil
}

func (ev *evaluator) expr(e syntax.Expr, sc *scope) (any, error) {
	if err := ev.step(syntax.PosOf(e)); err != nil {
		return nil, err
	}
	switch e := e.(type) {
	case *syntax.ResourceExpr:
		return ev.declareResource(e.P, e.Kind, e.Name, e.Body, sc)
	case *syntax.IntLit:
		return e.V, nil
	case *syntax.BoolLit:
		return e.V, nil
	case *syntax.StringLit:
		var parts []any
		size := 0
		for _, part := range e.Parts {
			switch p := part.(type) {
			case string:
				parts = append(parts, p)
				size += len(p)
			case syntax.Expr:
				v, err := ev.expr(p, sc)
				if err != nil {
					return nil, err
				}
				switch s := v.(type) {
				case string:
					parts = append(parts, s)
					size += len(s)
				case int64, bool:
					text := fmt.Sprint(s)
					parts = append(parts, text)
					size += len(text)
				case *Template:
					parts = append(parts, s.Parts...)
					size += templateSize(s.Parts)
				default:
					return nil, fail(syntax.PosOf(p), "${...} needs a string, int or bool, not %s", typeName(v))
				}
			}
			if size > maxStringLen {
				return nil, fail(e.P, "string is longer than %d bytes", maxStringLen)
			}
		}
		return newTemplate(parts), nil
	case *syntax.Ident:
		if v, ok := sc.lookup(e.Name); ok {
			return v, nil
		}
		if r, ok := ev.byName[e.Name]; ok {
			return r, nil
		}
		if e.Name == "iota" {
			return nil, fail(e.P, "iota can only be used inside a const group")
		}
		if e.Name == "env" {
			return nil, fail(e.P, "env is not defined; declare a variable with `env NAME` and then use NAME")
		}
		return nil, fail(e.P, "%s is not defined", e.Name)
	case *syntax.ListLit:
		out := make([]any, 0, len(e.Items))
		for _, item := range e.Items {
			v, err := ev.expr(item, sc)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case *syntax.MapLit:
		out := NewMap()
		for _, entry := range e.Entries {
			k, err := ev.expr(entry.Key, sc)
			if err != nil {
				return nil, err
			}
			if err := known(k, syntax.PosOf(entry.Key), "a map key"); err != nil {
				return nil, err
			}
			key, ok := k.(string)
			if !ok {
				return nil, fail(syntax.PosOf(entry.Key), "map keys must be strings, not %s", typeName(k))
			}
			if strings.HasPrefix(key, "$") {
				return nil, fail(syntax.PosOf(entry.Key), "map keys cannot start with $, which marks env values in the output")
			}
			v, err := ev.expr(entry.Value, sc)
			if err != nil {
				return nil, err
			}
			if _, dup := out.Get(key); dup {
				return nil, fail(syntax.PosOf(entry.Key), "map key %q appears twice", key)
			}
			out.Set(key, v)
		}
		return out, nil
	case *syntax.Unary:
		return ev.unary(e, sc)
	case *syntax.Binary:
		return ev.binary(e, sc)
	case *syntax.Call:
		return ev.call(e, sc)
	case *syntax.Select:
		x, err := ev.expr(e.X, sc)
		if err != nil {
			return nil, err
		}
		if err := known(x, e.P, "this selection"); err != nil {
			return nil, err
		}
		fields := (*Map)(nil)
		switch v := x.(type) {
		case *Map:
			fields = v
		case *Resource:
			fields = v.Fields
		default:
			return nil, fail(e.P, "%s has no field %s", typeName(x), e.Name)
		}
		v, ok := fields.Get(e.Name)
		if !ok {
			if res, isResource := x.(*Resource); isResource {
				switch e.Name {
				case "name":
					return res.Name, nil
				case "kind":
					return res.Kind, nil
				}
			}
			return nil, fail(e.P, "no field %s", e.Name)
		}
		return v, nil
	case *syntax.Index:
		return ev.index(e, sc)
	}
	return nil, fail(syntax.PosOf(e), "unsupported expression")
}

func (ev *evaluator) index(e *syntax.Index, sc *scope) (any, error) {
	x, err := ev.expr(e.X, sc)
	if err != nil {
		return nil, err
	}
	idx, err := ev.expr(e.Idx, sc)
	if err != nil {
		return nil, err
	}
	if err := known(x, e.P, "this index"); err != nil {
		return nil, err
	}
	if err := known(idx, e.P, "this index"); err != nil {
		return nil, err
	}
	switch c := x.(type) {
	case []any:
		i, ok := idx.(int64)
		if !ok {
			return nil, fail(e.P, "list index must be an int, not %s", typeName(idx))
		}
		if i < 0 || i >= int64(len(c)) {
			return nil, fail(e.P, "index %d is outside a list of %d", i, len(c))
		}
		return c[i], nil
	case *Map:
		k, ok := idx.(string)
		if !ok {
			return nil, fail(e.P, "map index must be a string, not %s", typeName(idx))
		}
		v, found := c.Get(k)
		if !found {
			return nil, fail(e.P, "no key %q", k)
		}
		return v, nil
	}
	return nil, fail(e.P, "%s cannot be indexed", typeName(x))
}

func (ev *evaluator) call(c *syntax.Call, sc *scope) (any, error) {
	id, ok := c.Fn.(*syntax.Ident)
	if !ok {
		return nil, fail(c.P, "only built-in functions can be called")
	}
	if id.Name == "cel" {
		return ev.celCall(c, sc)
	}
	fn, ok := builtins[id.Name]
	if !ok {
		return nil, fail(id.P, "unknown function %s", id.Name)
	}
	args := make([]any, len(c.Args))
	for i, a := range c.Args {
		v, err := ev.expr(a, sc)
		if err != nil {
			return nil, err
		}
		if err := knownDeep(v, c.P, "the arguments of "+id.Name); err != nil {
			return nil, err
		}
		args[i] = v
	}
	v, err := fn(ev, args)
	if err != nil {
		return nil, fail(id.P, "%s", err.Error())
	}
	return v, nil
}

func (ev *evaluator) unary(u *syntax.Unary, sc *scope) (any, error) {
	x, err := ev.expr(u.X, sc)
	if err != nil {
		return nil, err
	}
	if err := known(x, u.P, "this expression"); err != nil {
		return nil, err
	}
	switch v := x.(type) {
	case bool:
		if u.Op == "!" {
			return !v, nil
		}
	case int64:
		if u.Op == "-" {
			if v == math.MinInt64 {
				return nil, fail(u.P, "integer overflow")
			}
			return -v, nil
		}
	}
	return nil, fail(u.P, "%s cannot be applied to %s", u.Op, typeName(x))
}

func (ev *evaluator) binary(b *syntax.Binary, sc *scope) (any, error) {
	l, err := ev.expr(b.L, sc)
	if err != nil {
		return nil, err
	}
	if b.Op == "&&" || b.Op == "||" {
		if err := known(l, b.P, "this condition"); err != nil {
			return nil, err
		}
		lb, ok := l.(bool)
		if !ok {
			return nil, fail(b.P, "%s needs bools, not %s", b.Op, typeName(l))
		}
		if (b.Op == "&&") != lb {
			return lb, nil
		}
		r, err := ev.expr(b.R, sc)
		if err != nil {
			return nil, err
		}
		if err := known(r, b.P, "this condition"); err != nil {
			return nil, err
		}
		rb, ok := r.(bool)
		if !ok {
			return nil, fail(b.P, "%s needs bools, not %s", b.Op, typeName(r))
		}
		return rb, nil
	}
	r, err := ev.expr(b.R, sc)
	if err != nil {
		return nil, err
	}
	if b.Op == "+" {
		if lt, rt := isTemplate(l), isTemplate(r); lt || rt {
			lp, lok := templateParts(l)
			rp, rok := templateParts(r)
			if !lok || !rok {
				return nil, fail(b.P, "+ cannot be applied to %s and %s", typeName(l), typeName(r))
			}
			if templateSize(lp)+templateSize(rp) > maxStringLen {
				return nil, fail(b.P, "string is longer than %d bytes", maxStringLen)
			}
			return newTemplate(append(append([]any{}, lp...), rp...)), nil
		}
	} else {
		if err := known(l, b.P, "this expression"); err != nil {
			return nil, err
		}
		if err := known(r, b.P, "this expression"); err != nil {
			return nil, err
		}
	}
	if b.Op == "==" || b.Op == "!=" {
		if err := knownDeep(l, b.P, "this comparison"); err != nil {
			return nil, err
		}
		if err := knownDeep(r, b.P, "this comparison"); err != nil {
			return nil, err
		}
	}
	switch b.Op {
	case "==":
		return equal(l, r), nil
	case "!=":
		return !equal(l, r), nil
	}
	switch x := l.(type) {
	case int64:
		if y, ok := r.(int64); ok {
			return intOp(b, x, y)
		}
	case string:
		if y, ok := r.(string); ok {
			switch b.Op {
			case "+":
				if len(x)+len(y) > maxStringLen {
					return nil, fail(b.P, "string is longer than %d bytes", maxStringLen)
				}
				return x + y, nil
			case "<":
				return x < y, nil
			case ">":
				return x > y, nil
			case "<=":
				return x <= y, nil
			case ">=":
				return x >= y, nil
			}
		}
	case []any:
		if y, ok := r.([]any); ok && b.Op == "+" {
			if len(x)+len(y) > maxListLen {
				return nil, fail(b.P, "list is longer than %d items", maxListLen)
			}
			return append(append([]any{}, x...), y...), nil
		}
	}
	return nil, fail(b.P, "%s cannot be applied to %s and %s", b.Op, typeName(l), typeName(r))
}

func isTemplate(v any) bool {
	_, ok := v.(*Template)
	return ok
}

func templateParts(v any) ([]any, bool) {
	switch x := v.(type) {
	case string:
		return []any{x}, true
	case *Template:
		return x.Parts, true
	}
	return nil, false
}

func intOp(b *syntax.Binary, x, y int64) (any, error) {
	overflow := fail(b.P, "integer overflow")
	switch b.Op {
	case "+":
		if (y > 0 && x > math.MaxInt64-y) || (y < 0 && x < math.MinInt64-y) {
			return nil, overflow
		}
		return x + y, nil
	case "-":
		if (y < 0 && x > math.MaxInt64+y) || (y > 0 && x < math.MinInt64+y) {
			return nil, overflow
		}
		return x - y, nil
	case "*":
		if x != 0 && y != 0 && (x*y/y != x || (x == -1 && y == math.MinInt64) || (y == -1 && x == math.MinInt64)) {
			return nil, overflow
		}
		return x * y, nil
	case "/", "%":
		if x == math.MinInt64 && y == -1 {
			return nil, overflow
		}
		if y == 0 {
			return nil, fail(b.P, "division by zero")
		}
		if b.Op == "/" {
			return x / y, nil
		}
		return x % y, nil
	case "<":
		return x < y, nil
	case ">":
		return x > y, nil
	case "<=":
		return x <= y, nil
	case ">=":
		return x >= y, nil
	}
	return nil, fail(b.P, "%s cannot be applied to ints", b.Op)
}
