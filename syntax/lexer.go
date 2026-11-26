package syntax

import (
	"strings"
	"unicode"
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
			} else {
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
		case c == '_' || unicode.IsLetter(rune(c)):
			start := i
			for i < len(src) && (src[i] == '_' || unicode.IsLetter(rune(src[i])) || unicode.IsDigit(rune(src[i]))) {
				advance(1)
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
			if !strings.Contains("()[]{},.=:;+-*/%<>!", text[:1]) {
				return nil, &Error{pos, "unexpected character " + `"` + text + `"`}
			}
			switch text {
			case "(":
				afterConst := len(tokens) > 0 && tokens[len(tokens)-1].Kind == Keyword && tokens[len(tokens)-1].Text == "const"
				brackets = append(brackets, !afterConst)
			case "[":
				brackets = append(brackets, true)
			case ")", "]":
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

// skipString returns the index after the closing quote; i is after the opening one.
func skipString(src string, i int, start Pos) (int, error) {
	for i < len(src) {
		switch {
		case src[i] == '\\':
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
