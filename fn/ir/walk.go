package ir

// Operands returns the direct subexpressions of e.
func Operands(e Expr) []Expr {
	switch e := e.(type) {
	case *Select:
		return []Expr{e.X}
	case *Has:
		return []Expr{e.X}
	case *NewRecord:
		var out []Expr
		for _, f := range e.Fields {
			if f != nil {
				out = append(out, f)
			}
		}
		return out
	case *ListValue:
		return e.Items
	case *MapValue:
		out := make([]Expr, 0, 2*len(e.Keys))
		for i, k := range e.Keys {
			out = append(out, k, e.Values[i])
		}
		return out
	case *Len:
		return []Expr{e.X}
	case *NewSet:
		return []Expr{e.X}
	case *SortedKeys:
		return []Expr{e.X}
	case *HasKey:
		return []Expr{e.Key, e.X}
	case *Lookup:
		return []Expr{e.X, e.Key}
	case *RuneCount:
		return []Expr{e.X}
	case *At:
		return []Expr{e.X, e.Index}
	case *CheckedAt:
		return []Expr{e.X, e.Index}
	case *IndexToInt64:
		return []Expr{e.X}
	case *Count:
		return []Expr{e.X}
	case *Convert:
		return []Expr{e.X}
	case *Unary:
		return []Expr{e.X}
	case *Binary:
		return []Expr{e.X, e.Y}
	case *Cond:
		return []Expr{e.If, e.Then, e.Else}
	case *Call:
		return e.Args
	case *Clone:
		return []Expr{e.X}
	case *FuncCall:
		return e.Args
	case *HostCall:
		return e.Args
	}
	return nil
}

// Exprs returns the expressions a statement evaluates, without its blocks.
func Exprs(s Stmt) []Expr {
	var out []Expr
	add := func(e Expr) {
		if e != nil {
			out = append(out, e)
		}
	}
	switch s := s.(type) {
	case *Let:
		add(s.Value)
	case *LetResults:
		add(s.Value)
	case *Assign:
		add(s.Value)
	case *If:
		add(s.Cond)
	case *ForEach:
		add(s.List)
	case *ForRange:
		add(s.Count)
	case *Insert:
		add(s.Key)
		add(s.Value)
	case *NewList:
		add(s.Cap)
	case *Append:
		add(s.Value)
	case *Return:
		add(s.Value)
	case *Yield:
		add(s.Value)
	case *YieldAll:
		add(s.Value)
	case *Fail:
		add(s.Text)
	}
	return out
}

// Blocks returns the nested blocks of a statement.
func Blocks(s Stmt) [][]Stmt {
	switch s := s.(type) {
	case *If:
		return [][]Stmt{s.Then, s.Else}
	case *ForEach:
		return [][]Stmt{s.Body}
	case *ForRange:
		return [][]Stmt{s.Body}
	}
	return nil
}

// Walk calls stmt for every statement and expr for every expression, parents first.
func Walk(body []Stmt, stmt func(Stmt), expr func(Expr)) {
	var visit func(Expr)
	visit = func(e Expr) {
		expr(e)
		for _, o := range Operands(e) {
			visit(o)
		}
	}
	for _, s := range body {
		stmt(s)
		for _, e := range Exprs(s) {
			visit(e)
		}
		for _, block := range Blocks(s) {
			Walk(block, stmt, expr)
		}
	}
}

// Failure returns how e itself can fail, ignoring its operands.
func Failure(e Expr) FailKind {
	switch e := e.(type) {
	case *CheckedAt:
		return IndexOutOfRange
	case *Lookup:
		if e.Checked {
			return KeyNotFound
		}
	case *Count:
		if e.Checked {
			return RangeOutOfBounds
		}
	case *Convert:
		if !e.Checked {
			return NoFailure
		}
		if e.To == String {
			return InvalidUTF8
		}
		return ConversionOutOfRange
	case *Unary:
		if e.Checked {
			return Overflow
		}
	case *Binary:
		if !e.Checked {
			return NoFailure
		}
		switch e.Op {
		case Div:
			return DivisionByZero
		case Rem:
			return ModulusByZero
		}
		return Overflow
	case *Call:
		if !e.Checked {
			return NoFailure
		}
		if e.Func == Abs {
			return Overflow
		}
		return NaNComparison
	case *FuncCall:
		if e.Func.Fails {
			return CallFailed
		}
	case *HostCall:
		return HostFailed
	}
	return NoFailure
}

// Yields reports whether the statements can give an item.
func Yields(body []Stmt) bool {
	found := false
	Walk(body, func(s Stmt) {
		switch s.(type) {
		case *Yield, *YieldAll:
			found = true
		}
	}, func(Expr) {})
	return found
}

// CanFail reports whether evaluating the statements may fail.
func CanFail(body []Stmt) bool {
	found := false
	Walk(body, func(s Stmt) {
		switch s := s.(type) {
		case *Fail, *Insert:
			found = true
		case *YieldAll:
			found = found || s.Value.Func.ItemsFail
		}
	}, func(e Expr) {
		if Failure(e) != NoFailure {
			found = true
		}
	})
	return found
}
