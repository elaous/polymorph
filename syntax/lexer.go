package syntax

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

var twoCharPunct = []string{"==", "!=", "<=", ">=", "&&", "||"}

// Tokens after which a newline continues the statement.
func continuesLine(t Token) bool {
	if t.Kind != Punct {
		return false
	}
	return !strings.Contains(")]}", t.Text)
}

func Lex(src string) ([]Token, error) {
	var tokens []Token
	line, col := 1, 1
	var brackets []bool // true when newlines inside are ignored
	i := 0
	advance := func(n int) {
		for k := 0; k < n; k++ {
			if src[i] == '\n' {
				line++
				col = 1
			} else if src[i]&0xC0 != 0x80 {
				col++
			}
			i++
		}
	}
	emit := func(kind Kind, text string, pos Pos) {
		tokens = append(tokens, Token{kind, text, pos})
	}
	for i < len(src) {
		pos := Pos{line, col}
		c := src[i]
		switch {
		case c == '\n':
			advance(1)
			if (len(brackets) == 0 || !brackets[len(brackets)-1]) && len(tokens) > 0 {
				last := tokens[len(tokens)-1]
				if last.Kind != Newline && !continuesLine(last) {
					emit(Newline, "\n", pos)
				}
			}
		case c == ' ' || c == '\t' || c == '\r':
			advance(1)
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				advance(1)
			}
		case c == '"':
			end, err := skipString(src, i+1, pos)
			if err != nil {
				return nil, err
			}
			emit(String, src[i+1:end-1], pos)
			advance(end - i)
		case c >= '0' && c <= '9':
			start := i
			for i < len(src) && src[i] >= '0' && src[i] <= '9' {
				advance(1)
			}
			emit(Int, src[start:i], pos)
		case isIdentStart(src[i:]):
			start := i
			for i < len(src) {
				r, size := utf8.DecodeRuneInString(src[i:])
				if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					break
				}
				advance(size)
			}
			text := src[start:i]
			if keywords[text] {
				emit(Keyword, text, pos)
			} else {
				emit(TokIdent, text, pos)
			}
		default:
			text := string(c)
			for _, two := range twoCharPunct {
				if strings.HasPrefix(src[i:], two) {
					text = two
				}
			}
			if !isPunct(text) {
				r, _ := utf8.DecodeRuneInString(src[i:])
				return nil, &Error{pos, "unexpected character " + `"` + string(r) + `"`}
			}
			switch text {
			case "(":
				afterConst := len(tokens) > 0 && tokens[len(tokens)-1].Kind == Keyword && tokens[len(tokens)-1].Text == "const"
				brackets = append(brackets, !afterConst)
			case "[":
				brackets = append(brackets, true)
			case "{":
				brackets = append(brackets, false)
			case ")", "]", "}":
				if len(brackets) > 0 {
					brackets = brackets[:len(brackets)-1]
				}
			}
			emit(Punct, text, pos)
			advance(len(text))
		}
	}
	emit(Newline, "\n", Pos{line, col})
	emit(EOF, "", Pos{line, col})
	return tokens, nil
}

func isIdentStart(rest string) bool {
	r, _ := utf8.DecodeRuneInString(rest)
	return r == '_' || unicode.IsLetter(r)
}

func isPunct(text string) bool {
	if len(text) == 2 {
		return text == "==" || text == "!=" || text == "<=" || text == ">=" || text == "&&" || text == "||"
	}
	return strings.Contains("()[]{},.=:;+-*/%<>!", text)
}

// skipString returns the index after the closing quote; i is after the opening one.
func skipString(src string, i int, start Pos) (int, error) {
	for i < len(src) {
		switch {
		case src[i] == '\\':
			if i+1 < len(src) && src[i+1] == '\n' {
				return 0, &Error{start, "unterminated string"}
			}
			i += 2
		case src[i] == '"':
			return i + 1, nil
		case src[i] == '\n':
			return 0, &Error{start, "unterminated string"}
		case strings.HasPrefix(src[i:], "${"):
			var err error
			if i, err = skipInterpolation(src, i+2, start); err != nil {
				return 0, err
			}
		default:
			i++
		}
	}
	return 0, &Error{start, "unterminated string"}
}

// skipInterpolation returns the index after the closing brace of ${...}.
func skipInterpolation(src string, i int, start Pos) (int, error) {
	depth := 1
	for i < len(src) {
		switch src[i] {
		case '"':
			end, err := skipString(src, i+1, start)
			if err != nil {
				return 0, err
			}
			i = end
			continue
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1, nil
			}
		}
		i++
	}
	return 0, &Error{start, "unterminated ${...} in string"}
}
