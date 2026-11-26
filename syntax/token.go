package syntax

import "fmt"

type Kind int

const (
	EOF Kind = iota
	Newline
	TokIdent
	Keyword
	Int
	String
	Punct
)

type Pos struct{ Line, Col int }

func (p Pos) String() string { return fmt.Sprintf("%d:%d", p.Line, p.Col) }

type Token struct {
	Kind Kind
	Text string
	Pos  Pos
}

type Error struct {
	Pos Pos
	Msg string
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Pos, e.Msg) }

var keywords = map[string]bool{
	"project": true, "param": true, "let": true, "const": true, "for": true, "in": true,
	"if": true, "else": true, "true": true, "false": true,
}
