package rust

import (
	"regexp"
	"strings"
)

// keptImports marks each item so that rustfmt neither edits nor moves it.
func keptImports(text string) string {
	var out strings.Builder
	start, depth, inside := 0, 0, false
	// open marks the item that begins at from, ahead of its comments.
	open := func(from int) {
		if !inside {
			out.WriteString("#[rustfmt::skip]\n" + strings.TrimLeft(text[start:from], "\n"))
			start, inside = from, true
		}
	}
	for i := 0; i < len(text); {
		if n := len(rustComment.FindString(text[i:])); n > 0 {
			i += n
			continue
		}
		if strings.IndexByte(" \t\r\n", text[i]) >= 0 {
			i++
			continue
		}
		open(i)
		c := text[i]
		n := max(1, len(rustToken.FindString(text[i:])))
		i += n
		switch {
		case c == '(' || c == '[' || c == '{':
			depth++
			continue
		case c == ')' || c == ']' || c == '}':
			depth--
		}
		if depth > 0 || c != ';' && (c != '}' || strings.HasPrefix(strings.TrimSpace(text[i:]), ";")) {
			continue
		}
		out.WriteString(text[start:i])
		// rustfmt still spaces a comment that trails an item.
		rest := strings.TrimLeft(text[i:], " \t")
		// A longer comment goes below, where the next skip covers it.
		if comment := rustComment.FindString(rest); comment != "" && !strings.Contains(comment, "\n") {
			out.WriteString(" " + strings.TrimRight(comment, " \t\r"))
			i = len(text) - len(rest) + len(comment)
		}
		out.WriteString("\n")
		start, inside = i, false
	}
	if inside {
		out.WriteString(text[start:])
		return strings.TrimRight(out.String(), " \t\r\n") + "\n"
	}
	// No item follows these comments, so rustfmt lays them out.
	for line := range strings.SplitSeq(text[start:], "\n") {
		if line = strings.TrimSpace(line); line != "" {
			if strings.HasPrefix(line, "*") {
				line = " " + line
			}
			out.WriteString(line + "\n")
		}
	}
	return out.String()
}

var (
	rustComment = regexp.MustCompile(`^(//[^\n]*|/\*(?s:.*?)\*/)`)
	// rustToken covers the literals that may hold brackets or semicolons.
	rustToken = regexp.MustCompile(`^(r"[^"]*"|r#"(?s:.*?)"#|"(\\(?s:.)|[^"\\])*"|'(\\.[^']*|[^\\'])'|\w+)`)
)
