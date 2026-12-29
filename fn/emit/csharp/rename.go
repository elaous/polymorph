package csharp

import (
	"fmt"

	"github.com/elaous/polymorph/fn/ir"
)

// renamed copies stmts with u replaced by v; the IR is shared.
func renamed(stmts []ir.Stmt, u, v *ir.Var) []ir.Stmt {
	return replaced(stmts, u, v, &ir.Ref{Var: v})
}

// replaced writes to v instead of u and reads with instead.
func replaced(stmts []ir.Stmt, u, v *ir.Var, with ir.Expr) []ir.Stmt {
	swap := func(x *ir.Var) *ir.Var {
		if x == u {
			return v
		}
		return x
	}
	expr := func(e ir.Expr) ir.Expr { return renamedExpr(e, u, with) }
	var out []ir.Stmt
	for _, s := range stmts {
		switch s := s.(type) {
		case *ir.Let:
			switch {
			case s.Var != u:
				out = append(out, &ir.Let{Var: s.Var, Value: expr(s.Value)})
			case s.Value != nil && !isRef(expr(s.Value), v):
				out = append(out, &ir.Assign{Var: v, Value: expr(s.Value)})
			}
		case *ir.LetResults:
			c := *s
			c.Value = expr(s.Value).(*ir.FuncCall)
			out = append(out, &c)
		case *ir.Assign:
			if value := expr(s.Value); !isRef(value, swap(s.Var)) {
				out = append(out, &ir.Assign{Var: swap(s.Var), Value: value})
			}
		case *ir.If:
			then, other := replaced(s.Then, u, v, with), replaced(s.Else, u, v, with)
			out = append(out, branch(v, expr(s.Cond), then, other))
		case *ir.ForEach:
			c := *s
			c.List, c.Body = expr(s.List), replaced(s.Body, u, v, with)
			out = append(out, &c)
		case *ir.ForRange:
			c := *s
			c.Count, c.Body = expr(s.Count), replaced(s.Body, u, v, with)
			out = append(out, &c)
		case *ir.NewList:
			out = append(out, &ir.NewList{Var: s.Var, Cap: expr(s.Cap)})
		case *ir.Append:
			out = append(out, &ir.Append{Var: s.Var, Value: expr(s.Value), At: s.At})
		case *ir.Yield:
			out = append(out, &ir.Yield{Value: expr(s.Value)})
		case *ir.YieldAll:
			c := *s
			c.Value = expr(s.Value).(*ir.FuncCall)
			out = append(out, &c)
		case *ir.Insert:
			out = append(out, &ir.Insert{Var: swap(s.Var), Key: expr(s.Key), Value: expr(s.Value)})
		case *ir.Return:
			out = append(out, &ir.Return{Value: expr(s.Value)})
		case *ir.Fail:
			c := *s
			c.Text = expr(s.Text)
			out = append(out, &c)
		case *ir.Discard:
			out = append(out, &ir.Discard{Var: swap(s.Var)})
		case *ir.Break:
			out = append(out, s)
		default:
			panic(fmt.Sprintf("csharp: statement %T", s))
		}
	}
	return out
}

func renamedExpr(e ir.Expr, u *ir.Var, with ir.Expr) ir.Expr {
	if e == nil || !reads(e, u) {
		return e
	}
	x := func(e ir.Expr) ir.Expr { return renamedExpr(e, u, with) }
	all := func(list []ir.Expr) []ir.Expr {
		out := make([]ir.Expr, len(list))
		for i, e := range list {
			out[i] = x(e)
		}
		return out
	}
	switch e := e.(type) {
	case *ir.Const:
		return e
	case *ir.Ref:
		return with
	case *ir.Select:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.Has:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.ListValue:
		c := *e
		c.Items = all(e.Items)
		return &c
	case *ir.HasKey:
		c := *e
		c.X, c.Key = x(e.X), x(e.Key)
		return &c
	case *ir.Lookup:
		c := *e
		c.X, c.Key = x(e.X), x(e.Key)
		return &c
	case *ir.MapValue:
		c := *e
		c.Keys, c.Values = all(e.Keys), all(e.Values)
		return &c
	case *ir.SortedKeys:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.NewSet:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.NewRecord:
		c := *e
		c.Fields = all(e.Fields)
		return &c
	case *ir.Len:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.RuneCount:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.At:
		c := *e
		c.X, c.Index = x(e.X), x(e.Index)
		return &c
	case *ir.CheckedAt:
		c := *e
		c.X, c.Index = x(e.X), x(e.Index)
		return &c
	case *ir.IndexToInt64:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.Count:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.Convert:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.Unary:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.Binary:
		c := *e
		c.X, c.Y = x(e.X), x(e.Y)
		return &c
	case *ir.Cond:
		c := *e
		c.If, c.Then, c.Else = x(e.If), x(e.Then), x(e.Else)
		return &c
	case *ir.Call:
		c := *e
		c.Args = all(e.Args)
		return &c
	case *ir.Clone:
		c := *e
		c.X = x(e.X)
		return &c
	case *ir.FuncCall:
		c := *e
		c.Args = all(e.Args)
		return &c
	case *ir.HostCall:
		c := *e
		c.Args = all(e.Args)
		return &c
	}
	panic(fmt.Sprintf("csharp: expression %T", e))
}
