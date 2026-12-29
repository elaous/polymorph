package ir

// Each local is declared once and is block scoped.
type Stmt interface{ stmt() }

// A nil Value means every path assigns later.
type Let struct {
	Var   *Var
	Value Expr
}

// LetResults binds the results of a call, in order; nil is unused.
type LetResults struct {
	Vars  []*Var
	Value *FuncCall
}

type Assign struct {
	Var   *Var
	Value Expr
}

// If has a non-empty Then; Else may be empty.
type If struct {
	Cond       Expr
	Then, Else []Stmt
}

// List is a path; Item is nil when unread.
type ForEach struct {
	Item *Var
	// Index is the position, set only for Append.At.
	Index *Var
	List  Expr
	Body  []Stmt
}

// Count is infallible and constant during the loop.
type ForRange struct {
	Var   *Var
	Start int
	Count Expr
	Body  []Stmt
}

// Cap means one Append with At per loop iteration.
type NewList struct {
	Var *Var
	Cap Expr
}

type Append struct {
	Var   *Var
	Value Expr
	// At is the enclosing loop's position in a sized list.
	At *Var
}

// Insert adds to a map; a present key fails with DuplicateKey.
type Insert struct {
	Var        *Var
	Key, Value Expr
}

// Yield gives the next item of a stream.
type Yield struct{ Value Expr }

// YieldAll gives every item of a called stream.
type YieldAll struct{ Value *FuncCall }

// Discard uses a local that nothing else reads.
type Discard struct{ Var *Var }

// Break leaves the innermost loop.
type Break struct{}

type Return struct{ Value Expr }

// Text, when set, replaces Message and cannot fail.
type Fail struct {
	Kind    FailKind
	Message string
	Text    Expr
}

func (*LetResults) stmt() {}
func (*Let) stmt()        {}
func (*Assign) stmt()     {}
func (*If) stmt()         {}
func (*ForEach) stmt()    {}
func (*ForRange) stmt()   {}
func (*NewList) stmt()    {}
func (*Append) stmt()     {}
func (*Insert) stmt()     {}
func (*Break) stmt()      {}
func (*Discard) stmt()    {}
func (*Yield) stmt()      {}
func (*YieldAll) stmt()   {}
func (*Return) stmt()     {}
func (*Fail) stmt()       {}
