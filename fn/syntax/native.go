package syntax

import (
	"regexp"
	"strings"
)

// Block is code in a target language, or its import lines.
type Block struct {
	Pos  Pos
	Lang string
	// Code has LF line ends and no margin.
	Code string
	// Start is where the code begins in the source.
	Start Pos
}

// Client is the type of the client a host implementation holds.
type Client struct {
	Pos        Pos
	Lang, Type string
}

var languages = map[string]bool{
	"go": true, "python": true, "typescript": true, "rust": true, "cpp": true, "csharp": true,
}

var (
	// nativeLine starts anything meant as a block or client.
	nativeLine   = regexp.MustCompile(`^native[ \t]+([A-Za-z0-9_+#]+)(?:[ \t]*\{|[ \t]+(imports|client)\b)`)
	blockOpening = regexp.MustCompile(`^native[ \t]+([a-z0-9]+)([ \t]+imports)?[ \t]*\{[ \t\r]*$`)
	clientLine   = regexp.MustCompile(`^native[ \t]+[A-Za-z0-9_+#]+[ \t]+client\b(.*)$`)
	resumes      = regexp.MustCompile(`\n(struct|host|function|private|const)[ \t]`)
)

type foreign struct {
	end     int
	code    string
	codeAt  int
	problem string
	at      int
}

// firstOnLine reports only blanks before src[i] on its line.
func firstOnLine(src string, i int) bool {
	for j := i - 1; j >= 0 && src[j] != '\n'; j-- {
		if src[j] != ' ' && src[j] != '\t' {
			return false
		}
	}
	return true
}

// readBlock reads the block whose opening line starts at src[start].
func readBlock(src string, start int) foreign {
	indent := src[strings.LastIndexByte(src[:start], '\n')+1 : start]
	broken := func(at int, problem string) foreign {
		return foreign{end: resume(src, start, indent), problem: problem, at: at}
	}
	if !blockOpening.MatchString(src[start:lineEnd(src, start)]) {
		return broken(start, `"{" ends the opening line of a native block`)
	}
	var lines []string
	var offsets []int
	for pos := lineEnd(src, start) + 1; pos < len(src); {
		end := lineEnd(src, pos)
		line := src[pos:end]
		rest, ok := strings.CutPrefix(line, indent)
		switch {
		case strings.TrimLeft(line, " \t\r") == "":
			line = ""
		case ok && (rest[0] == ' ' || rest[0] == '\t'):
		case ok && rest[0] == '}':
			out := margin(lines, offsets)
			out.end = pos + len(indent) + 1
			if out.problem != "" {
				return broken(out.at, out.problem)
			}
			if out.code == "" {
				return broken(start, "the native block is empty")
			}
			return out
		default:
			return broken(pos, `a native block ends with "}" at the indentation of its opening line`)
		}
		lines, offsets = append(lines, line), append(offsets, pos)
		pos = end + 1
	}
	return broken(start, "the native block is not closed")
}

// resume finds where lexing restarts after a broken block.
func resume(src string, start int, indent string) int {
	for pos := lineEnd(src, start) + 1; pos < len(src); pos = lineEnd(src, pos) + 1 {
		line := src[pos:lineEnd(src, pos)]
		if strings.TrimRight(line, " \t\r") == indent+"}" {
			return pos + len(indent) + 1
		}
		if nativeLine.MatchString(strings.TrimLeft(line, " \t")) {
			break
		}
	}
	if found := resumes.FindStringIndex(src[start:]); found != nil {
		return start + found[0]
	}
	return len(src)
}

// margin removes the indentation of the first line from every line.
func margin(lines []string, offsets []int) foreign {
	var out foreign
	prefix, found := "", false
	var code []string
	for i, line := range lines {
		if line == "" {
			if found {
				code = append(code, "")
			}
			continue
		}
		if !found {
			prefix, found = line[:len(line)-len(strings.TrimLeft(line, " \t"))], true
			out.codeAt = offsets[i] + len(prefix)
		}
		rest, ok := strings.CutPrefix(line, prefix)
		if !ok {
			return foreign{problem: "this line is indented less than the first line of the block", at: offsets[i]}
		}
		code = append(code, strings.TrimRight(rest, "\r"))
	}
	out.code = strings.TrimRight(strings.Join(code, "\n"), "\n")
	return out
}

// position gives the line and column of src[offset].
func position(src string, offset int) Pos {
	start := strings.LastIndexByte(src[:offset], '\n') + 1
	return Pos{
		Line:   strings.Count(src[:offset], "\n") + 1,
		Column: len([]rune(src[start:offset])) + 1,
		Offset: offset,
	}
}
