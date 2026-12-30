package format

import (
	"cmp"
	"errors"
	"slices"
	"strings"
)

// Style editions 2021 and 2024 must both accept every layout.

// edit replaces a span of the source.
type edit struct {
	from, to int
	text     string
}

func apply(src string, edits []edit) string {
	slices.SortFunc(edits, func(a, b edit) int { return cmp.Compare(b.from, a.from) })
	for _, e := range edits {
		src = src[:e.from] + e.text + src[e.to:]
	}
	return src
}

// tail spells a short if as a match; only edition 2024 keeps it on one line.
func (p *parser) tail(n *node) {
	if n.kind != branch || n.y == nil || n.y.kind != block {
		return
	}
	then, other := sole(n.list[0]), sole(n.y)
	text, ok := (&printer{seen: map[request]result{}}).expr(n, indented(0, 0))
	if then == nil || other == nil || !ok || !single(text) {
		return
	}
	// The condition starts after the two letters of if.
	subject, matched, rest := strings.TrimSpace(p.src[n.from+2:n.open]), "true", "false"
	a, b := n.list[0].stmts[0].text, n.y.stmts[0].text
	p.keeps(n, subject, a, b)
	// Clippy refuses a match that rebuilds its bool.
	identity := n.pattern == nil && a == "true" && b == "false"
	if n.pattern != nil {
		pattern, value, _ := strings.Cut(strings.TrimPrefix(subject, "let "), " = ")
		subject, matched, rest = value, pattern, "_"
	}
	if p.tails == nil {
		p.tails = map[*node]edit{}
	}
	text = "match " + subject + " { " + matched + " => " + a + ", " + rest + " => " + b + " }"
	if identity {
		text = subject
	}
	p.tails[n] = edit{n.from, n.to, text}
}

// keeps panics unless the pieces make up the source of an if.
func (p *parser) keeps(n *node, subject, then, other string) {
	rebuilt := "if " + subject + " {" + then + "} else {" + other + "}"
	if !slices.Equal(words(p.src[n.from:n.to]), words(rebuilt)) {
		panic(syntaxError{errors.New("the rewrite changes the code")})
	}
}

func words(src string) []string {
	toks, _ := lex(src)
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.text
	}
	return out
}

// splits says edition 2024 would not let the chain in a vec overflow it.
func splits(text string) bool {
	first, rest, broken := strings.Cut(text, "\n")
	if !broken || strings.HasSuffix(first, "[") || strings.HasSuffix(first, "{") || strings.HasSuffix(first, "(") {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(rest), ".")
}

// spelled writes each vec![..] as the Vec::from that may replace it.
func spelled(toks []token) []string {
	var out []string
	var closers []string
	for i := 0; i < len(toks); i++ {
		t := toks[i].text
		if t == "vec" && i+2 < len(toks) && toks[i+1].text == "!" && toks[i+2].text == "[" {
			out = append(out, "Vec", "::", "from", "(", "[")
			closers = append(closers, ")")
			i += 2
			continue
		}
		out = append(out, t)
		switch t {
		case "[":
			closers = append(closers, "")
		case "]":
			if n := len(closers); n > 0 {
				if closers[n-1] != "" {
					out = append(out, closers[n-1])
				}
				closers = closers[:n-1]
			}
		}
	}
	return out
}
