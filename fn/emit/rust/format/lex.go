package format

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type class int

const (
	end class = iota
	word
	lifetime
	number
	quoted
	punctuation
)

type token struct {
	class class
	text  string
	// from and to are byte offsets into the source.
	from, to int
}

// A closing angle bracket stands alone, as in nested generics.
var symbols = strings.Fields("..= ... .. :: -> => == != <= >= && || += -= *= /= %= &= |= ^= << ")

func lex(src string) ([]token, error) {
	var out []token
	for i := 0; i < len(src); {
		r, size := utf8.DecodeRuneInString(src[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		if strings.HasPrefix(src[i:], "//") {
			n := strings.IndexByte(src[i:], '\n')
			if n < 0 {
				n = len(src) - i
			}
			i += n
			continue
		}
		t, err := next(src[i:])
		if err != nil {
			return nil, fmt.Errorf("at byte %d: %w", i, err)
		}
		t.from, t.to = i, i+len(t.text)
		out = append(out, t)
		i = t.to
	}
	return append(out, token{from: len(src), to: len(src)}), nil
}

func next(src string) (token, error) {
	r, size := utf8.DecodeRuneInString(src)
	switch {
	case r == '"', strings.HasPrefix(src, `b"`):
		n, err := closing(src, strings.IndexByte(src, '"')+1, '"')
		return token{class: quoted, text: src[:n]}, err
	case strings.HasPrefix(src, "b'"):
		n, err := closing(src, 2, '\'')
		return token{class: quoted, text: src[:n]}, err
	case r == '\'':
		if c, n := utf8.DecodeRuneInString(src[1:]); wordStart(c) && !strings.HasPrefix(src[1+n:], "'") {
			return token{class: lifetime, text: src[:1+wordLen(src[1:])]}, nil
		}
		n, err := closing(src, 1, '\'')
		return token{class: quoted, text: src[:n]}, err
	case strings.HasPrefix(src, "r#"):
		return token{class: word, text: src[:2+wordLen(src[2:])]}, nil
	case wordStart(r):
		return token{class: word, text: src[:wordLen(src)]}, nil
	case r >= '0' && r <= '9':
		return token{class: number, text: src[:numberLen(src)]}, nil
	}
	for _, s := range symbols {
		if strings.HasPrefix(src, s) {
			return token{class: punctuation, text: s}, nil
		}
	}
	return token{class: punctuation, text: src[:size]}, nil
}

// closing returns the offset after the quote that ends a literal.
func closing(src string, from int, quote byte) (int, error) {
	for i := from; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case quote:
			return i + 1, nil
		}
	}
	return 0, fmt.Errorf("a literal without an end")
}

func wordStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }

func wordLen(src string) int {
	for i, r := range src {
		if !wordStart(r) && !unicode.IsDigit(r) {
			return i
		}
	}
	return len(src)
}

func numberLen(src string) int {
	n := wordLen(src)
	// A range or a method may follow the dot.
	if n+1 < len(src) && src[n] == '.' && src[n+1] >= '0' && src[n+1] <= '9' {
		n += 1 + wordLen(src[n+1:])
	}
	if n < len(src) && (src[n] == '-' || src[n] == '+') && strings.ContainsAny(src[n-1:n], "eE") && !strings.HasPrefix(src, "0x") {
		n += 1 + wordLen(src[n+1:])
	}
	return n
}
