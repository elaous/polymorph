package syntax

type File struct{ Stmts []Stmt }

type Stmt interface{ stmtPos() Pos }

type Expr interface{ exprPos() Pos }

type (
	Project struct {
		P    Pos
		Name Expr
	}
	// Param is a value supplied when polymorph runs, with an optional default.
	Param struct {
		P       Pos
		Name    string
		Type    string // "string", "int" or "bool"; empty when inferred from Default
		Default Expr
	}
	// EnvDecl declares an environment variable the generated code reads.
	EnvDecl struct {
		P       Pos
		Name    string
		Default Expr // nil when the variable is required
	}
	Let struct {
		P     Pos
		Name  string
		Value Expr
	}
	ConstSpec struct {
		P     Pos
		Name  string
		Value Expr // nil repeats the previous spec's expression
	}
	Const struct {
		P     Pos
		Specs []ConstSpec
	}
	For struct {
		P     Pos
		Index string // empty with one variable
		Var   string
		Iter  Expr
		Body  []Stmt
	}
	If struct {
		P    Pos
		Cond Expr
		Then []Stmt
		Else []Stmt
	}
	Resource struct {
		P    Pos
		Kind string
		Name Expr
		Body []Stmt
	}
	Field struct {
		P     Pos
		Name  string
		Value Expr
	}
	Block struct {
		P    Pos
		Name string
		Body []Stmt
	}
)

func (s *Project) stmtPos() Pos  { return s.P }
func (s *Param) stmtPos() Pos    { return s.P }
func (s *EnvDecl) stmtPos() Pos  { return s.P }
func (s *Let) stmtPos() Pos      { return s.P }
func (s *Const) stmtPos() Pos    { return s.P }
func (s *For) stmtPos() Pos      { return s.P }
func (s *If) stmtPos() Pos       { return s.P }
func (s *Resource) stmtPos() Pos { return s.P }
func (s *Field) stmtPos() Pos    { return s.P }
func (s *Block) stmtPos() Pos    { return s.P }

type (
	// ResourceExpr declares a resource where a value is expected: `let d = dns "x" { ... }`.
	ResourceExpr struct {
		P    Pos
		Kind string
		Name Expr
		Body []Stmt
	}
	IntLit struct {
		P Pos
		V int64
	}
	BoolLit struct {
		P Pos
		V bool
	}
	// StringLit alternates literal strings (even) and expressions (odd).
	StringLit struct {
		P     Pos
		Parts []any
	}
	Ident struct {
		P    Pos
		Name string
	}
	ListLit struct {
		P     Pos
		Items []Expr
	}
	MapEntry struct {
		Key   Expr
		Value Expr
	}
	MapLit struct {
		P       Pos
		Entries []MapEntry
	}
	Unary struct {
		P  Pos
		Op string
		X  Expr
	}
	Binary struct {
		P    Pos
		Op   string
		L, R Expr
	}
	Call struct {
		P    Pos
		Fn   Expr
		Args []Expr
	}
	Select struct {
		P    Pos
		X    Expr
		Name string
	}
	Index struct {
		P   Pos
		X   Expr
		Idx Expr
	}
)

func (e *ResourceExpr) exprPos() Pos { return e.P }
func (e *IntLit) exprPos() Pos       { return e.P }
func (e *BoolLit) exprPos() Pos      { return e.P }
func (e *StringLit) exprPos() Pos    { return e.P }
func (e *Ident) exprPos() Pos        { return e.P }
func (e *ListLit) exprPos() Pos      { return e.P }
func (e *MapLit) exprPos() Pos       { return e.P }
func (e *Unary) exprPos() Pos        { return e.P }
func (e *Binary) exprPos() Pos       { return e.P }
func (e *Call) exprPos() Pos         { return e.P }
func (e *Select) exprPos() Pos       { return e.P }
func (e *Index) exprPos() Pos        { return e.P }

func PosOf(e Expr) Pos { return e.exprPos() }
