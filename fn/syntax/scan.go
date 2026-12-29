package syntax

import (
	"slices"
	"strings"
	"unicode/utf8"
)

type kind int

const (
	eof kind = iota
	newline
	comment
	identifier
	number
	text
	punct
	unterminated
	// nativeBlock and nativeClient hold text that is not CEL.
	nativeBlock
	nativeClient
)

type token struct {
	kind kind
	pos  Pos
	end  int
}

// Braced turns each "(name:" group into "{name:", keeping widths.
// It also returns the code point offset of each new "{".
func Braced(src string) (string, []int) {
	tokens := slices.DeleteFunc(scan(src), func(t token) bool { return t.kind == newline || t.kind == comment })
	lit := func(i int) string { return src[tokens[i].pos.Offset:tokens[i].end] }
	out := []byte(src)
	var opens []int
	var stack []bool
	for i, t := range tokens {
		if t.kind != punct {
			continue
		}
		switch lit(i) {
		case "(":
			named := tokens[i+1].kind == identifier && tokens[i+2].kind != eof && lit(i+2) == ":"
			if named {
				out[t.pos.Offset] = '{'
				opens = append(opens, utf8.RuneCountInString(src[:t.pos.Offset]))
			}
			stack = append(stack, named)
		case "[", "{":
			stack = append(stack, false)
		case ")", "]", "}":
			if n := len(stack); n > 0 {
				if stack[n-1] && lit(i) == ")" {
					out[t.pos.Offset] = '}'
				}
				stack = stack[:n-1]
			}
		}
	}
	return string(out), opens
}

var pairs = []string{"->", "||", "&&", "==", "!=", "<=", ">="}

// scan splits src by the lexical rules of CEL.
func scan(src string) []token {
	var out []token
	line, column := 1, 1
	for i := 0; i < len(src); {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' || c == '\f' {
			i++
			column++
			continue
		}
		k, end := lexeme(src, i)
		if k == identifier && src[i:end] == "native" && firstOnLine(src, i) {
			line := src[i:lineEnd(src, i)]
			// "native in ..." is CEL.
			switch m := nativeLine.FindStringSubmatch(line); {
			case m == nil || m[1] == "in":
			case m[2] == "client":
				k, end = nativeClient, lineEnd(src, i)
			default:
				k, end = nativeBlock, readBlock(src, i).end
			}
		}
		out = append(out, token{k, Pos{line, column, i}, end})
		for _, r := range src[i:end] {
			if r == '\n' {
				line, column = line+1, 1
			} else {
				column++
			}
		}
		i = end
	}
	return append(out, token{eof, Pos{line, column, len(src)}, len(src)})
}

func lexeme(src string, i int) (kind, int) {
	c := src[i]
	switch {
	case c == '\n':
		return newline, i + 1
	case strings.HasPrefix(src[i:], "//"):
		if n := strings.IndexByte(src[i:], '\n'); n >= 0 {
			return comment, i + n
		}
		return comment, len(src)
	case c == '"' || c == '\'':
		return quoted(src, i, false)
	case c == '`':
		if n := strings.IndexAny(src[i+1:], "`\n"); n >= 0 && src[i+1+n] == '`' {
			return text, i + n + 2
		}
		return unterminated, lineEnd(src, i)
	case letter(c) || c == '_':
		end := i + 1
		for end < len(src) && (letter(src[end]) || digit(src[end]) || src[end] == '_') {
			end++
		}
		if end < len(src) && (src[end] == '"' || src[end] == '\'') {
			switch strings.ToLower(src[i:end]) {
			case "r", "br":
				return quoted(src, end, true)
			case "b":
				return quoted(src, end, false)
			}
		}
		return identifier, end
	case digit(c):
		return number, numberEnd(src, i)
	}
	for _, p := range pairs {
		if strings.HasPrefix(src[i:], p) {
			return punct, i + len(p)
		}
	}
	_, n := utf8.DecodeRuneInString(src[i:])
	return punct, i + n
}

func quoted(src string, i int, raw bool) (kind, int) {
	q := src[i : i+1]
	if triple := q + q + q; strings.HasPrefix(src[i:], triple) {
		q = triple
	}
	for j := i + len(q); j < len(src); j++ {
		switch {
		case strings.HasPrefix(src[j:], q):
			return text, j + len(q)
		case src[j] == '\\' && !raw && j+1 < len(src):
			j++
		}
		if src[j] == '\n' && len(q) == 1 {
			break
		}
	}
	if len(q) == 1 {
		return unterminated, lineEnd(src, i)
	}
	return unterminated, len(src)
}

func numberEnd(src string, i int) int {
	digits := func(j int) int {
		for j < len(src) && digit(src[j]) {
			j++
		}
		return j
	}
	if strings.HasPrefix(src[i:], "0x") {
		j := i + 2
		for j < len(src) && (digit(src[j]) || strings.IndexByte("abcdefABCDEF", src[j]) >= 0) {
			j++
		}
		if j < len(src) && (src[j] == 'u' || src[j] == 'U') {
			j++
		}
		return j
	}
	j := digits(i)
	if j+1 < len(src) && src[j] == '.' && digit(src[j+1]) {
		j = digits(j + 1)
	}
	if j+1 < len(src) && (src[j] == 'e' || src[j] == 'E') {
		k := j + 1
		if src[k] == '+' || src[k] == '-' {
			k++
		}
		if k < len(src) && digit(src[k]) {
			return digits(k)
		}
	}
	if j < len(src) && (src[j] == 'u' || src[j] == 'U') {
		j++
	}
	return j
}

func lineEnd(src string, i int) int {
	if n := strings.IndexByte(src[i:], '\n'); n >= 0 {
		return i + n
	}
	return len(src)
}

func letter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

func digit(c byte) bool { return '0' <= c && c <= '9' }
