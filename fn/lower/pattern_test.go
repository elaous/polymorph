package lower

import (
	"math/rand/v2"
	"regexp/syntax"
	"strings"
	"testing"
)

func TestPortablePatterns(t *testing.T) {
	for source, want := range map[string]string{
		`^$`:                ``,
		`^a+b*c?$`:          `a+b*c?`,
		`^a{2}b{2,}c{0,3}$`: `a{2}b{2,}c{0,3}`,
		`^\-\.\/\_\$$`:      `-\./_\$`,
		`^[a-z0-9-]+$`:      `[a-z0-9-]+`,
		`^[-a]$`:            `[-a]`,
		`^[^-]$`:            `[^-]`,
		`^[^\]\[\-a]$`:      `[^\]\[\-a]`,
		`^[a^.*(|]$`:        `[a\^.*(|]`,
		`^[&&~~&a]$`:        `[&~a]`,
		`^[aa-cb]$`:         `[a-c]`,
		`^é[à-ÿ]😀$`:         `é[à-ÿ]😀`,
		`^a{1000}$`:         `a{1000}`,
		"^\n$":              "\n",
		`^[%-&&-*]$`:        `[%-&&-*]`,
	} {
		got, err := portablePattern(source)
		if err != nil || got != want {
			t.Errorf("%s: got %s, %v", source, got, err)
		}
	}
}

func TestRejectedPatterns(t *testing.T) {
	for source, want := range map[string]string{
		`a$`: "start with ^", `^a`: "end with an unescaped $", `^a\$`: "end with an unescaped $", ``: "start with ^",
		`^a$b$`: "before its end", `^a$$`: "before its end", `^^a$`: "unescaped ^",
		`^(a)$`: "groups", `^(?i)a$`: "groups", `^a|b$`: "alternation", `^.$`: "unescaped .",
		`^\d$`: "only punctuation", `^\w+$`: "only punctuation", `^\n$`: "only punctuation", `^\é$`: "only punctuation",
		`^[\d]$`: "only punctuation", `^\x41$`: "only punctuation", `^\b$`: "only punctuation", `^\ $`: "only punctuation",
		`^*$`: "nothing to repeat", `^a**$`: "quantifier after", `^a+?$`: "quantifier after", `^a{2}{3}$`: "quantifier after",
		`^a{$`: "malformed", `^a{,3}$`: "malformed", `^a{1,2$`: "malformed", `^a{01}$`: "malformed", `^a{x}$`: "malformed",
		`^a{3,2}$`: "wrong order", `^a{1001}$`: "more than 1000", `^a{99999999999999999999}$`: "more than 1000",
		`^{2}$`: "unescaped {", `^a}$`: "unescaped }", `^a]$`: "unescaped ]",
		`^[]$`: "empty class", `^[^]$`: "empty class", `^[]a]$`: "empty class", `^[a$`: "without ]", `^[a-$`: "wrong order",
		`^[[:alpha:]]$`: "unescaped [", `^[b-a]$`: "wrong order", `^[a-c-e]$`: "unescaped -", `^[+--]$`: "unescaped -", `^[--a]$`: "unescaped -",
		`^a\`: "backslash", `^[a\`: "backslash",
	} {
		if got, err := portablePattern(source); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %s, %v, want %q", source, got, err, want)
		}
	}
}

// Whatever is accepted parses in Go like its source.
func TestPortablePatternsKeepTheirMeaning(t *testing.T) {
	alphabet := []string{"a", "b", "z", "0", "-", "^", "&", "~", "/", "é", "😀", " ", "[", "]", "[^", "\\", "\\]", "\\-", "\\\\",
		"\\.", "*", "+", "?", "{", "}", "{2}", "{1,}", "{0,3}", ",", "$", "."}
	r := rand.New(rand.NewPCG(1, 2))
	accepted := 0
	for range 300000 {
		source := "^"
		for range r.IntN(8) {
			source += alphabet[r.IntN(len(alphabet))]
		}
		source += "$"
		portable, err := portablePattern(source)
		if err != nil {
			continue
		}
		accepted++
		want, err := syntax.Parse(source, syntax.Perl)
		if err != nil {
			t.Fatalf("%s: %v", source, err)
		}
		got, err := syntax.Parse("^"+portable+"$", syntax.Perl)
		if err != nil || got.String() != want.String() {
			t.Fatalf("%s became %s: %v", source, portable, err)
		}
	}
	if accepted < 1000 {
		t.Errorf("only %d patterns were accepted", accepted)
	}
}
