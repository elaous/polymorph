package emit

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/elaous/polymorph/fn/ir"
)

// Words splits a snake_case or CamelCase name into lower-case words.
func Words(name string) []string {
	var words []string
	var word []rune
	runes := []rune(name)
	flush := func() {
		if len(word) > 0 {
			words = append(words, strings.ToLower(string(word)))
			word = nil
		}
	}
	for i, r := range runes {
		if r == '_' || r == '.' {
			flush()
			continue
		}
		if unicode.IsUpper(r) && i > 0 && (!unicode.IsUpper(runes[i-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
			flush()
		}
		word = append(word, r)
	}
	flush()
	return words
}

// Snake spells name as snake_case.
func Snake(name string) string { return strings.Join(Words(name), "_") }

// Pascal spells name as PascalCase.
func Pascal(name string) string {
	var out strings.Builder
	for _, w := range Words(name) {
		r, n := utf8.DecodeRuneInString(w)
		out.WriteRune(unicode.ToUpper(r))
		out.WriteString(w[n:])
	}
	return out.String()
}

// Identifier prefixes a name that is empty or starts with a digit.
func Identifier(name, prefix string) string {
	if r, _ := utf8.DecodeRuneInString(name); name == "" || unicode.IsDigit(r) {
		return prefix + name
	}
	return name
}

// Namer hands out names that are unique among the enclosing scopes.
type Namer struct {
	scopes []map[string]bool
}

// NewNamer never hands out a reserved name.
func NewNamer(reserved ...string) *Namer {
	n := &Namer{scopes: []map[string]bool{{}}}
	for _, r := range reserved {
		n.scopes[0][r] = true
	}
	return n
}

func (n *Namer) Push() { n.scopes = append(n.scopes, map[string]bool{}) }

func (n *Namer) Pop() { n.scopes = n.scopes[:len(n.scopes)-1] }

func (n *Namer) taken(name string) bool {
	for _, s := range n.scopes {
		if s[name] {
			return true
		}
	}
	return false
}

// Unique returns hint, or hint with a number, and takes it in this scope.
func (n *Namer) Unique(hint string) string {
	name := hint
	for i := 1; n.taken(name); i++ {
		name = hint + strconv.Itoa(i)
	}
	n.scopes[len(n.scopes)-1][name] = true
	return name
}

// Position takes the first free loop index name.
func (n *Namer) Position() string {
	for _, name := range []string{"i", "j", "k"} {
		if !n.taken(name) {
			return n.Unique(name)
		}
	}
	return n.Unique("i")
}

// Literal reports arithmetic on literals alone, which fixes no type.
func Literal(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.Const:
		return e.Named == nil
	case *ir.Cond:
		return Literal(e.Then) && Literal(e.Else)
	case *ir.Unary:
		return !e.Checked && Literal(e.X)
	case *ir.Binary:
		return !e.Checked && !e.Op.Comparison() && Literal(e.X) && Literal(e.Y)
	}
	return false
}

// Reads returns the variables that the statements read.
func Reads(body []ir.Stmt) map[*ir.Var]bool {
	reads := map[*ir.Var]bool{}
	ir.Walk(body, func(ir.Stmt) {}, func(e ir.Expr) {
		if r, ok := e.(*ir.Ref); ok {
			reads[r.Var] = true
		}
	})
	return reads
}

// Calls lists the functions that the statements call.
func Calls(body []ir.Stmt) []*ir.Function {
	var out []*ir.Function
	ir.Walk(body, func(ir.Stmt) {}, func(e ir.Expr) {
		if c, ok := e.(*ir.FuncCall); ok && !slices.Contains(out, c.Func) {
			out = append(out, c.Func)
		}
	})
	return out
}

// Pattern is a regular expression and the name of a value it tests.
type Pattern struct{ Source, Subject string }

// Patterns lists the distinct patterns of a file in order of use.
func Patterns(file *ir.File) []Pattern {
	var out []Pattern
	seen := map[string]bool{}
	for _, f := range file.Functions {
		ir.Walk(f.All(), func(ir.Stmt) {}, func(e ir.Expr) {
			c, ok := e.(*ir.Call)
			if !ok || c.Func != ir.Matches || seen[PatternOf(c)] {
				return
			}
			subject := "text"
			switch x := c.Args[0].(type) {
			case *ir.Ref:
				subject = x.Var.Name
			case *ir.Select:
				subject = x.Field.Name
			}
			seen[PatternOf(c)] = true
			out = append(out, Pattern{PatternOf(c), subject})
		})
	}
	return out
}

// Declared lists the constants to write out: a private one only when used.
func Declared(f *ir.File, used map[*ir.Constant]bool) []*ir.Constant {
	var out []*ir.Constant
	for _, c := range f.Constants {
		if !c.Private || used[c] {
			out = append(out, c)
		}
	}
	return out
}

// Literally is the unnamed value of a constant.
func Literally(c *ir.Constant) *ir.Const { return &ir.Const{T: c.Type, Value: c.Value} }

// PatternOf returns the constant pattern of a Matches call.
func PatternOf(c *ir.Call) string { return c.Args[1].(*ir.Const).Value.(string) }

// Doc writes name for source where doc opens with it.
func Doc(doc, source, name string) string {
	rest, ok := strings.CutPrefix(doc, source)
	if !ok || source == "" {
		return doc
	}
	if r, _ := utf8.DecodeRuneInString(rest); r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r) {
		return doc
	}
	return name + rest
}
