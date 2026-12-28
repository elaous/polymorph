package ir

// Operands evaluate left to right. Lazy operands never fail.
type Expr interface {
	Type() Type
	expr()
}

// Value: int64, uint64, float64, bool, string or []byte.
type Const struct {
	T     Type
	Value any
	// Named is the declared constant this reads, or nil.
	Named *Constant
}

// Ref reads a parameter or local.
type Ref struct{ Var *Var }

// Select reads a field of a record.
type Select struct {
	X     Expr
	Field *Field
}

// Has tests whether an optional field is set.
type Has struct {
	X     Expr
	Field *Field
}

// NewRecord builds a message. Fields follows Message.Fields; nil is unset.
type NewRecord struct {
	Message *Message
	Fields  []Expr
}

// ListValue builds a list from items of one type.
type ListValue struct {
	T     Type
	Items []Expr
}

// MapValue builds a map whose keys differ; Keys pair with Values.
type MapValue struct {
	T            Type
	Keys, Values []Expr
}

// NewSet builds a set from a list; equal items merge.
type NewSet struct {
	T Type
	X Expr
}

// SortedKeys lists the keys of a map, or a set's items, in ascending order.
type SortedKeys struct{ X Expr }

// HasKey tests whether a map holds Key, evaluated before X.
type HasKey struct{ X, Key Expr }

// Lookup reads a map value; Checked fails with KeyNotFound.
type Lookup struct {
	X, Key  Expr
	Checked bool
}

// Len is the Index-typed size of a list or map, or byte count of bytes.
type Len struct{ X Expr }

// RuneCount is the Index-typed number of code points of a string.
type RuneCount struct{ X Expr }

// At reads a list element or byte at a proven index of type Index.
type At struct{ X, Index Expr }

// CheckedAt is At with an Int64 index; it fails with IndexOutOfRange.
type CheckedAt struct{ X, Index Expr }

// IndexToInt64 converts an Index to Int64.
type IndexToInt64 struct{ X Expr }

// Checked fails outside [0, MaxRange].
type Count struct {
	X       Expr
	Checked bool
}

// Float to integer truncates. Checked: range, NaN or UTF-8.
type Convert struct {
	X       Expr
	To      Kind
	Checked bool
}

type UnaryOp int

const (
	// Not negates a Bool.
	Not UnaryOp = iota
	// Neg negates a signed integer or float.
	Neg
)

// Unary is checked only for the negation of a signed integer: Overflow.
type Unary struct {
	Op      UnaryOp
	X       Expr
	Checked bool
}

type BinaryOp int

const (
	// Add also concatenates Bytes.
	Add BinaryOp = iota
	Sub
	Mul
	Div
	Rem
	// Eq and Ne follow IEEE 754 for floats and compare Bytes by content.
	Eq
	Ne
	// False with NaN; strings order by code point.
	Lt
	Le
	Gt
	Ge
	And
	Or
)

func (op BinaryOp) Comparison() bool { return op >= Eq && op <= Ge }

// Checked integer arithmetic can fail. Float Mul rounds before use.
type Binary struct {
	Op      BinaryOp
	X, Y    Expr
	Checked bool
}

// Cond is c ? a : b.
type Cond struct{ If, Then, Else Expr }

// Builtin identifiers of Call.
const (
	// Sqrt takes a float, or an Int64 or Uint64 and returns Float64.
	Sqrt = "math.sqrt"
	// Abs takes a float or signed integer; checked integers fail with Overflow.
	Abs = "math.abs"
	// Ties and -0.0 keep the first; checked floats reject NaN.
	Least    = "math.least"
	Greatest = "math.greatest"
	// The string tests compare code points and return Bool.
	StartsWith = "startsWith"
	EndsWith   = "endsWith"
	Contains   = "contains"
	// Matches takes a constant pattern, anchored at both ends.
	Matches = "matches"
	// Split takes a non-empty constant and returns at least one part.
	Split = "split"
	// Strip takes a non-empty constant set of code points.
	Strip = "strip"
	// Rstrip is Strip at the end only.
	Rstrip = "rstrip"
	// Replace takes a non-empty constant and its constant replacement.
	Replace = "replace"
	// LowerASCII lowers A to Z alone.
	LowerASCII = "lowerAscii"
)

// Call applies a library function named by Func.
type Call struct {
	Func    string
	Args    []Expr
	T       Type
	Checked bool
}

// FuncCall is a Return's value, or its lazy operand when infallible.
type FuncCall struct {
	Func *Function
	Args []Expr
}

// HostCall is only ever the value of a Return.
type HostCall struct {
	Method *HostMethod
	Args   []Expr
}

// Clone copies a list or bytes value that would otherwise alias an input.
type Clone struct{ X Expr }

func (e *Const) Type() Type     { return e.T }
func (e *Ref) Type() Type       { return e.Var.Type }
func (e *Select) Type() Type    { return e.Field.Type }
func (e *ListValue) Type() Type { return e.T }
func (e *MapValue) Type() Type  { return e.T }
func (e *NewSet) Type() Type    { return e.T }
func (e *SortedKeys) Type() Type {
	if t := e.X.Type(); t.Kind == Set {
		return ListOf(*t.Elem)
	}
	return ListOf(*e.X.Type().Key)
}
func (e *Len) Type() Type          { return Scalar(Index) }
func (e *HasKey) Type() Type       { return Scalar(Bool) }
func (e *Lookup) Type() Type       { return *e.X.Type().Elem }
func (e *Has) Type() Type          { return Scalar(Bool) }
func (e *NewRecord) Type() Type    { return RecordOf(e.Message) }
func (e *RuneCount) Type() Type    { return Scalar(Index) }
func (e *At) Type() Type           { return elem(e.X.Type()) }
func (e *CheckedAt) Type() Type    { return elem(e.X.Type()) }
func (e *IndexToInt64) Type() Type { return Scalar(Int64) }
func (e *Count) Type() Type        { return Scalar(Index) }
func (e *Convert) Type() Type      { return Scalar(e.To) }
func (e *Unary) Type() Type        { return e.X.Type() }
func (e *Cond) Type() Type         { return e.Then.Type() }
func (e *Call) Type() Type         { return e.T }
func (e *Clone) Type() Type        { return e.X.Type() }
func (e *FuncCall) Type() Type     { return e.Func.Result }
func (e *HostCall) Type() Type     { return e.Method.Result }

func (e *Binary) Type() Type {
	if e.Op.Comparison() || e.Op == And || e.Op == Or {
		return Scalar(Bool)
	}
	return e.X.Type()
}

func elem(t Type) Type {
	if t.Kind == Bytes {
		return Scalar(Uint8)
	}
	return *t.Elem
}

func (*Const) expr()        {}
func (*Ref) expr()          {}
func (*ListValue) expr()    {}
func (*MapValue) expr()     {}
func (*NewSet) expr()       {}
func (*SortedKeys) expr()   {}
func (*Select) expr()       {}
func (*Len) expr()          {}
func (*HasKey) expr()       {}
func (*Lookup) expr()       {}
func (*Has) expr()          {}
func (*NewRecord) expr()    {}
func (*RuneCount) expr()    {}
func (*At) expr()           {}
func (*CheckedAt) expr()    {}
func (*IndexToInt64) expr() {}
func (*Count) expr()        {}
func (*Convert) expr()      {}
func (*Unary) expr()        {}
func (*Binary) expr()       {}
func (*Cond) expr()         {}
func (*Call) expr()         {}
func (*Clone) expr()        {}
func (*FuncCall) expr()     {}
func (*HostCall) expr()     {}
