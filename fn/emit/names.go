package emit

import (
	"strconv"
	"strings"
	"unicode"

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
