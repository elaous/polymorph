package format

import (
	"strings"
	"unicode"
)

// The defaults of rustfmt.
const (
	maxWidth    = 100
	tab         = 4
	listWidth   = 60
	chainWidth  = 60
	recordWidth = 18
	chosenWidth = 50
	shortWidth  = 10
)

// shape is the room left for a construct. A negative width is a failure.
type shape struct {
	width int
	// block and align make up the indentation of further lines.
	block, align int
	// offset is where the construct starts after block.
	offset int
}

func indented(block, align int) shape {
	return shape{max(0, maxWidth-block-align), block, align, align}
}

func (s shape) ok() bool { return s.width >= 0 }

func (s shape) sub(n int) shape {
	if s.ok() {
		s.width -= n
	}
	return s
}

func (s shape) left(n int) shape {
	s.offset += n
	return s.sub(n)
}

func (s shape) shrink(n int) shape {
	s.align += n
	return s.left(n)
}

// legacy starts at the indentation moved by n.
func (s shape) legacy(width, n int) shape {
	return shape{width, s.block, s.align + n, s.align + n}
}

func (s shape) indent(n int) shape {
	if s.align == 0 {
		s.block += n
		s.offset = 0
		return s
	}
	s.align += n
	s.offset = s.align
	return s
}

func (s shape) visual() shape {
	s.align = s.offset
	return s
}

func (s shape) blocked() shape {
	s.align = 0
	return s
}

func (s shape) full() shape {
	if s.ok() {
		s.width = max(0, maxWidth-s.block-s.align)
	}
	return s
}

// nested is one level further in, on a line of its own.
func (s shape) nested() shape { return indented(s.block+tab, s.align) }

func (s shape) used() int { return s.block + s.offset }

// overhead is the width kept for what follows on the last line.
func (s shape) overhead() int { return max(0, maxWidth-s.used()-s.width) }

// fresh has the whole rest of the line.
func (s shape) fresh() shape {
	s.width = max(0, maxWidth-s.used())
	return s
}

func (s shape) newline() string { return "\n" + strings.Repeat(" ", s.block+s.align) }

// fits says text keeps to the lines and to the room on its first and last.
func (s shape) fits(text string) bool {
	if firstWidth(text) > s.width {
		return false
	}
	if single(text) {
		return true
	}
	for i, line := range strings.Split(text, "\n") {
		if i > 0 && width(line) > maxWidth {
			return false
		}
	}
	return lastWidth(text) <= s.used()+s.width
}

func single(text string) bool { return !strings.Contains(text, "\n") }

func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

func lastLine(text string) string { return text[strings.LastIndexByte(text, '\n')+1:] }

func firstWidth(text string) int { return width(firstLine(text)) }

func lastWidth(text string) int { return width(lastLine(text)) }

func lines(text string) int { return strings.Count(text, "\n") + 1 }

// extra is the length of text beyond the room already used.
func extra(text string, s shape) int {
	if single(text) {
		return len(text)
	}
	return max(0, len(lastLine(text))-s.used())
}

// extendable says the last line only closes brackets.
func extendable(text string) bool { return strings.Trim(lastLine(text), "()]}?> \t") == "" }

func width(s string) int {
	n := 0
	for _, r := range s {
		switch {
		case r < unicode.MaxASCII:
			n++
		case unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf):
		case unicode.In(r, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana),
			r >= 0x3000 && r <= 0x303f, r >= 0xff00 && r <= 0xff60, r >= 0x1f300 && r <= 0x1f9ff:
			n += 2
		default:
			n++
		}
	}
	return n
}
