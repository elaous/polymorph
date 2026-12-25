package cpp

import "strings"

const columns = 80

// wrap breaks a statement after its outermost commas and operators.
func wrap(indent, text string) string {
	var out strings.Builder
	prefix := indent
	open := 0
	for len(prefix)+len(text) > columns {
		cut, depth := breakPoint(text, columns-len(prefix))
		if cut == 0 {
			break
		}
		out.WriteString(prefix + strings.TrimRight(text[:cut], " ") + "\n")
		text = text[cut:]
		// Each unclosed bracket indents the continuation further.
		open += depth
		prefix = indent + strings.Repeat(" ", 4+4*open)
	}
	out.WriteString(prefix + text + "\n")
	return out.String()
}

var breaks = []string{", ", "= ", "&& ", "|| ", "+ ", "- ", "? ", ": "}

// breakPoint is the last least nested position that fits, or zero.
func breakPoint(text string, limit int) (int, int) {
	best, bestDepth, depth := 0, 0, 0
	quoted := false
	for i := 0; i < len(text) && i < limit; i++ {
		switch c := text[i]; {
		case quoted:
			if c == '\\' {
				i++
			} else if c == '"' {
				quoted = false
			}
		case c == '"':
			quoted = true
		case c == '(' || c == '{' || c == '[':
			depth++
			// A call may also break after its parenthesis.
			if c == '(' && i > 0 && text[i-1] != ' ' && text[i-1] != '(' && !strings.HasPrefix(text[i+1:], ")") &&
				(best == 0 || depth <= bestDepth) {
				best, bestDepth = i+1, depth
			}
		case c == ')' || c == '}' || c == ']':
			depth--
		default:
			for _, at := range breaks {
				if strings.HasPrefix(text[i:], at) && i > 0 && (best == 0 || depth <= bestDepth) {
					best, bestDepth = i+len(at), depth
				}
			}
		}
	}
	return best, bestDepth
}

// parameters lays out a signature that does not fit on one line.
func parameters(head string, params []string, tail string) string {
	line := head + strings.Join(params, ", ") + tail
	// The brace or semicolon that follows counts too.
	if len(line) < columns || len(params) == 0 {
		return line
	}
	if out, ok := pack(head, len(head), params, tail); ok {
		return out
	}
	out, _ := pack(head+"\n    ", 4, params, tail)
	return out
}

// pack fills lines indented to column; it fails if a parameter overflows.
func pack(head string, column int, params []string, tail string) (string, bool) {
	var out strings.Builder
	out.WriteString(head)
	width, fits := column, true
	for i, p := range params {
		end := ","
		if i == len(params)-1 {
			end = tail + ";"
		}
		if i > 0 && width+1+len(p)+len(end) > columns {
			out.WriteString("\n" + strings.Repeat(" ", column))
			width = column
		} else if i > 0 {
			out.WriteString(" ")
			width++
		}
		out.WriteString(p + strings.TrimSuffix(end, ";"))
		width += len(p) + len(end)
		fits = fits && width <= columns
	}
	return out.String(), fits
}
