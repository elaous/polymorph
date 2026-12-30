package rust

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// keptImports marks each item so that rustfmt neither edits nor moves it.
func keptImports(text string) string {
	var out strings.Builder
	start := 0
	for _, x := range rustItems(text) {
		switch {
		case x.inner || x.skipped:
			out.WriteString(looseLines(text[start:x.from]) + text[x.from:x.to])
		default:
			out.WriteString("#[rustfmt::skip]\n" + strings.TrimLeft(text[start:x.to], "\n"))
		}
		start = x.to
		// rustfmt still spaces a comment that trails an item.
		rest := strings.TrimLeft(text[start:], " \t")
		// A longer comment goes below, where the next skip covers it.
		if t := rustLexeme(rest); t.comment && !strings.Contains(t.text, "\n") {
			out.WriteString(" " + strings.TrimRight(t.text, " \t\r"))
			start = len(text) - len(rest) + len(t.text)
		}
		out.WriteString("\n")
	}
	// No item follows these comments, so rustfmt lays them out.
	out.WriteString(looseLines(text[start:]))
	return out.String()
}

// looseLines re-indents comments that no skip covers.
func looseLines(comments string) string {
	var out strings.Builder
	for line := range strings.SplitSeq(comments, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if strings.HasPrefix(line, "*") {
				line = " " + line
			}
			out.WriteString(line + "\n")
		}
	}
	return out.String()
}

type rustItem struct {
	// from and to are byte offsets, without the comments ahead.
	from, to int
	// inner marks an attribute or doc of the whole module.
	inner bool
	// skipped says the user already wrote the skip.
	skipped bool
}

type lexeme struct {
	text     string
	from, to int
	comment  bool
}

func rustItems(text string) []rustItem {
	var code []lexeme
	for i := 0; i < len(text); {
		t := rustLexeme(text[i:])
		t.from, t.to = i, i+len(t.text)
		i = t.to
		if strings.TrimSpace(t.text) != "" && (!t.comment || innerDoc(t.text)) {
			code = append(code, t)
		}
	}
	var out []rustItem
	for len(code) > 0 {
		x, n := firstItem(code)
		out = append(out, x)
		code = code[n:]
	}
	return out
}

func innerDoc(comment string) bool {
	return strings.HasPrefix(comment, "//!") || strings.HasPrefix(comment, "/*!")
}

// firstItem also counts the tokens of the item that code begins with.
func firstItem(code []lexeme) (rustItem, int) {
	i := 0
	// word is empty past the last token.
	word := func(n int) string {
		if n < len(code) {
			return code[n].text
		}
		return ""
	}
	ending := func(inner, skipped bool) (rustItem, int) {
		n := min(i, len(code))
		return rustItem{from: code[0].from, to: code[n-1].to, inner: inner, skipped: skipped}, n
	}
	group := func() {
		for depth := 0; i < len(code); {
			switch word(i) {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
			}
			i++
			if depth <= 0 {
				return
			}
		}
	}
	if code[0].comment {
		i = 1
		return ending(true, false)
	}
	skipped := false
	for word(i) == "#" {
		if i++; word(i) == "!" {
			i++
			group()
			return ending(true, false)
		}
		from := i
		group()
		skipped = skipped || strings.HasPrefix(spelledOut(code[from:min(i, len(code))]), "[rustfmt::skip")
	}
	if word(i) == "pub" {
		if i++; word(i) == "(" {
			group()
		}
	}
	// A brace does not end these.
	braced := true
	switch word(i) {
	case "use", "static", "type", "let":
		braced = false
	case "const":
		braced = slices.Contains([]string{"fn", "unsafe", "async", "extern"}, word(i+1))
	case "extern":
		braced = word(i+1) != "crate"
	}
	for depth := 0; i < len(code); {
		t := word(i)
		i++
		switch t {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		}
		// A const argument or a stray semicolon may follow a brace.
		if depth <= 0 && (t == ";" || braced && t == "}" && !slices.Contains([]string{";", ">", ","}, word(i))) {
			break
		}
	}
	return ending(false, skipped)
}

func spelledOut(code []lexeme) string {
	var out strings.Builder
	for _, t := range code {
		out.WriteString(t.text)
	}
	return out.String()
}

// rustLexeme reads a space, comment, literal, word or other character.
func rustLexeme(text string) lexeme {
	if text == "" {
		return lexeme{}
	}
	upTo := func(n int) lexeme { return lexeme{text: text[:min(n, len(text))]} }
	switch {
	case strings.HasPrefix(text, "//"):
		n := strings.IndexByte(text, '\n')
		if n < 0 {
			n = len(text)
		}
		return lexeme{text: text[:n], comment: true}
	case strings.HasPrefix(text, "/*"):
		t := upTo(nestedComment(text))
		t.comment = true
		return t
	case text[0] == '"':
		return upTo(quotedEnd(text, '"'))
	case text[0] == '\'':
		_, size := utf8.DecodeRuneInString(text[1:])
		// Without a closing quote this is a lifetime.
		if strings.HasPrefix(text, `'\`) || strings.HasPrefix(text[1+size:], "'") {
			return upTo(quotedEnd(text, '\''))
		}
		return upTo(1)
	}
	word := rustWord.FindString(text)
	if word == "r" || word == "br" || word == "cr" {
		hashes := len(text[len(word):]) - len(strings.TrimLeft(text[len(word):], "#"))
		if open := len(word) + hashes; strings.HasPrefix(text[open:], `"`) {
			closing := `"` + strings.Repeat("#", hashes)
			if n := strings.Index(text[open+1:], closing); n >= 0 {
				return upTo(open + 1 + n + len(closing))
			}
			return upTo(len(text))
		}
	}
	if word != "" {
		return upTo(len(word))
	}
	_, size := utf8.DecodeRuneInString(text)
	return upTo(size)
}

// quotedEnd is the offset after the quote that ends a literal.
func quotedEnd(text string, quote byte) int {
	for i := 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		}
	}
	return len(text)
}

// nestedComment is the length of a block comment, which may nest.
func nestedComment(text string) int {
	depth := 0
	for i := 0; i+1 < len(text); i++ {
		switch text[i : i+2] {
		case "/*":
			depth++
			i++
		case "*/":
			depth--
			i++
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(text)
}

var rustWord = regexp.MustCompile(`^[\pL\pM\pN_]+`)
