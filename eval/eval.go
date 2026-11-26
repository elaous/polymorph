package eval

import (
	"fmt"
	"math"
	"strings"

	"github.com/elaous/polymorph/syntax"
)

const (
	maxSteps     = 2_000_000
	maxStringLen = 1 << 20
	maxListLen   = 100_000
	maxResources = 10_000
)

type Options struct {
	// Env reads an environment variable; nil means none are set.
	Env func(name string) (string, bool)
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
	opts       Options
	project    string
	projectSet bool
	resources  []*Resource
	byName     map[string]*Resource
	steps      int
}

func (ev *evaluator) step(pos syntax.Pos) error {
	ev.steps++
	if ev.steps > maxSteps {
		return fail(pos, "evaluation needs more than %d steps; reduce the loops", maxSteps)
	}
	return nil
}

func Evaluate(file *syntax.File, opts Options) (*Result, error) {
	if opts.Env == nil {
		opts.Env = func(string) (string, bool) { return "", false }
	}
	ev := &evaluator{opts: opts, byName: map[string]*Resource{}, resources: []*Resource{}}
	if err := ev.stmts(file.Stmts, newScope(nil), nil); err != nil {
		return nil, err
	}
	if !ev.projectSet {
		return nil, fmt.Errorf("no project declared; start the file with: project \"name\"")
	}
	return &Result{Project: ev.project, Resources: ev.resources}, nil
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
		name, ok := v.(string)
		if !ok || name == "" {
			return fail(s.P, "project must be a non-empty string")
		}
		ev.project, ev.projectSet = name, true
	case *syntax.Let:
		v, err := ev.expr(s.Value, sc)
		if err != nil {
			return err
		}
		return declare(sc, s.P, s.Name, v)
	case *syntax.Const:
		return ev.constGroup(s, sc)
	case *syntax.For:
		return ev.forLoop(s, sc, target)
	case *syntax.If:
		cond, err := ev.expr(s.Cond, sc)
		if err != nil {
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

func posOfStmt(s syntax.Stmt) syntax.Pos {
	switch s := s.(type) {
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

func declare(sc *scope, pos syntax.Pos, name string, v any) error {
	if _, taken := sc.vars[name]; taken {
		return fail(pos, "%s is already declared in this scope", name)
	}
	if _, builtin := builtins[name]; builtin {
		return fail(pos, "%s is a built-in function", name)
	}
	sc.vars[name] = v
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
		if err := declare(sc, spec.P, spec.Name, v); err != nil {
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
	for _, name := range []string{f.Var, f.Index} {
		if _, builtin := builtins[name]; builtin {
			return fail(f.P, "%s is a built-in function", name)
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
	v, err := ev.expr(r.Name, sc)
	if err != nil {
		return err
	}
	name, ok := v.(string)
	if !ok || name == "" {
		return fail(r.P, "the name of the %s must be a non-empty string", r.Kind)
	}
	if other, taken := ev.byName[name]; taken {
		return fail(r.P, "%q is already used by the %s declared before it", name, other.Kind)
	}
	if len(ev.resources) >= maxResources {
		return fail(r.P, "more than %d resources", maxResources)
	}
	res := &Resource{Kind: r.Kind, Name: name, Fields: NewMap(), Pos: r.P}
	if err := ev.stmts(r.Body, newScope(sc), res.Fields); err != nil {
		return err
	}
	ev.byName[name] = res
	ev.resources = append(ev.resources, res)
	return nil
}

func (ev *evaluator) expr(e syntax.Expr, sc *scope) (any, error) {
	if err := ev.step(syntax.PosOf(e)); err != nil {
		return nil, err
	}
	switch e := e.(type) {
	case *syntax.IntLit:
		return e.V, nil
	case *syntax.BoolLit:
		return e.V, nil
	case *syntax.StringLit:
		var out strings.Builder
		for _, part := range e.Parts {
			switch p := part.(type) {
			case string:
				out.WriteString(p)
			case syntax.Expr:
				v, err := ev.expr(p, sc)
				if err != nil {
					return nil, err
				}
				switch s := v.(type) {
				case string:
					out.WriteString(s)
				case int64, bool:
					out.WriteString(fmt.Sprint(s))
				default:
					return nil, fail(syntax.PosOf(p), "${...} needs a string, int or bool, not %s", typeName(v))
				}
			}
		}
		if out.Len() > maxStringLen {
			return nil, fail(e.P, "string is longer than %d bytes", maxStringLen)
		}
		return out.String(), nil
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
			key, ok := k.(string)
			if !ok {
				return nil, fail(syntax.PosOf(entry.Key), "map keys must be strings, not %s", typeName(k))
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
		if id, ok := e.X.(*syntax.Ident); ok && id.Name == "env" {
			v, found := ev.opts.Env(e.Name)
			if !found {
				return nil, fail(id.P, "environment variable %s is not set; use env(%q, default) to give it a default", e.Name, e.Name)
			}
			return v, nil
		}
		x, err := ev.expr(e.X, sc)
		if err != nil {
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
