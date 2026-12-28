// Package syntax parses .poly files; expressions stay CEL text.
package syntax

import (
	"fmt"
	"strings"
)

// MaxSize is the largest source file, in bytes.
const MaxSize = 1 << 20

// Pos is a place in a source file; Column counts code points from 1.
type Pos struct {
	Line, Column, Offset int
}

type File struct {
	// Source is the text that offsets refer to.
	Source    string
	Package   string
	Imports   []*Import
	Structs   []*Struct
	Hosts     []*Host
	Functions []*Function
	Constants []*Constant
}

type Import struct {
	Pos  Pos
	Path string
}

type Struct struct {
	Pos    Pos
	Doc    string
	Name   string
	Fields []*Field
}

type Field struct {
	Pos      Pos
	Doc      string
	Name     string
	Optional bool
	Type     *Type
}

// Type is a scalar or struct name, or "list" with an element.
type Type struct {
	Pos  Pos
	Name string
	// Key is set for a map, Elem for a map or list.
	Key  *Type
	Elem *Type
}

type Host struct {
	Pos     Pos
	Doc     string
	Name    string
	Methods []*Signature
}

type Signature struct {
	Pos    Pos
	Doc    string
	Name   string
	Params []*Param
	// Result is nil when Results names two or more.
	Result  *Type
	Results []*Param
	// Stream marks stream<T>; Result is then list<T>.
	Stream bool
}

type Param struct {
	Pos  Pos
	Name string
	Type *Type
}

type Function struct {
	Signature
	Private bool
	// Statements are in the order written.
	Statements []*Statement
	Body       Expr
}

type Constant struct {
	Pos       Pos
	Doc, Name string
	Private   bool
	// Type is nil when not written.
	Type  *Type
	Value Expr
}

// Statement is a let when Name or Bindings is set, else a require.
type Statement struct {
	Pos  Pos
	Name string
	// Bindings are those of "let (...)".
	Bindings []*Binding
	// Value is the let value or the require condition.
	Value Expr
	// Message is the require message, or nil.
	Message *Expr
}

// Binding names the local that holds one result.
type Binding struct {
	Pos          Pos
	Result, Name string
}

// Expr is the span of one CEL expression.
type Expr struct {
	Start Pos
	End   int
}

// Text returns the expression as written.
func (f *File) Text(x Expr) string { return f.Source[x.Start.Offset:x.End] }

// Padded blanks what precedes x, so CEL positions match the file.
func (f *File) Padded(x Expr) string {
	var b strings.Builder
	b.Grow(x.End)
	for _, r := range f.Source[:x.Start.Offset] {
		if r != '\n' && r != '\t' {
			r = ' '
		}
		b.WriteRune(r)
	}
	b.WriteString(f.Text(x))
	return b.String()
}

type Error struct {
	Line, Column int
	Message      string
}

func (e Error) Error() string { return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Message) }

// Errors holds at most one error for each declaration.
type Errors []Error

func (es Errors) Error() string {
	lines := make([]string, len(es))
	for i, e := range es {
		lines[i] = e.Error()
	}
	return strings.Join(lines, "\n")
}
