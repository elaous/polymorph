package lower

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// maxRepeat is the limit of Go's regexp.
const maxRepeat = 1000

type patternReader struct {
	rest []rune
	out  strings.Builder
}

// portablePattern drops the anchors and normalizes for every regexp engine.
func portablePattern(source string) (string, error) {
	p := &patternReader{rest: []rune(source)}
	if !p.take('^') {
		return "", errors.New("must start with ^")
	}
	for !p.take('$') {
		if len(p.rest) == 0 {
			return "", errors.New("must end with an unescaped $")
		}
		if err := p.atom(); err != nil {
			return "", err
		}
		if err := p.quantifier(); err != nil {
			return "", err
		}
	}
	if len(p.rest) > 0 {
		return "", errors.New("has an unescaped $ before its end")
	}
	if _, err := regexp.Compile(source); err != nil {
		return "", fmt.Errorf("is not valid: %w", err)
	}
	return p.out.String(), nil
}

func (p *patternReader) take(r rune) bool {
	if len(p.rest) == 0 || p.rest[0] != r {
		return false
	}
	p.rest = p.rest[1:]
	return true
}

func (p *patternReader) next() rune {
	r := p.rest[0]
	p.rest = p.rest[1:]
	return r
}

func (p *patternReader) peek(r rune) bool { return len(p.rest) > 0 && p.rest[0] == r }

func escaped(r rune, special string) string {
	if strings.ContainsRune(special, r) {
		return `\` + string(r)
	}
	return string(r)
}

const (
	patternSyntax = `^$\.*+?()[]{}|`
	classSyntax   = `\[]^-`
)

func (p *patternReader) escape() (rune, error) {
	if len(p.rest) == 0 {
		return 0, errors.New("ends with a backslash")
	}
	r := p.next()
	if r > unicode.MaxASCII || !unicode.IsPunct(r) && !unicode.IsSymbol(r) {
		return 0, fmt.Errorf(`cannot use \%c: only punctuation can be escaped`, r)
	}
	return r, nil
}

func (p *patternReader) atom() error {
	r := p.next()
	switch {
	case r == '[':
		return p.class()
	case r == '\\':
		var err error
		if r, err = p.escape(); err != nil {
			return err
		}
	case strings.ContainsRune("*+?", r):
		return fmt.Errorf("has %c with nothing to repeat", r)
	case r == '.':
		return errors.New("cannot use an unescaped .")
	case r == '(' || r == ')':
		return errors.New("cannot use groups")
	case r == '|':
		return errors.New("cannot use alternation")
	case strings.ContainsRune(patternSyntax, r):
		return fmt.Errorf("has an unescaped %c", r)
	}
	p.out.WriteString(escaped(r, patternSyntax))
	return nil
}

func (p *patternReader) quantifier() error {
	switch {
	case p.peek('*'), p.peek('+'), p.peek('?'):
		p.out.WriteRune(p.next())
	case p.take('{'):
		if err := p.counts(); err != nil {
			return err
		}
	default:
		return nil
	}
	if p.peek('*') || p.peek('+') || p.peek('?') || p.peek('{') {
		return errors.New("has a quantifier after a quantifier")
	}
	return nil
}

func (p *patternReader) counts() error {
	low, err := p.count()
	if err != nil {
		return err
	}
	text := strconv.Itoa(low)
	if p.take(',') {
		text += ","
		if !p.peek('}') {
			high, err := p.count()
			if err != nil {
				return err
			}
			if high < low {
				return fmt.Errorf("has a repeat count %d,%d in the wrong order", low, high)
			}
			text += strconv.Itoa(high)
		}
	}
	if !p.take('}') {
		return errors.New("has a malformed repeat count")
	}
	p.out.WriteString("{" + text + "}")
	return nil
}

func (p *patternReader) count() (int, error) {
	digits := ""
	for len(p.rest) > 0 && p.rest[0] >= '0' && p.rest[0] <= '9' {
		digits += string(p.next())
	}
	n, err := strconv.Atoi(digits)
	// Go reads a count with a leading zero as literal text.
	if err != nil && len(digits) < 5 || len(digits) > 1 && digits[0] == '0' {
		return 0, errors.New("has a malformed repeat count")
	}
	if err != nil || n > maxRepeat {
		return 0, fmt.Errorf("repeats more than %d times", maxRepeat)
	}
	return n, nil
}

type runeRange struct{ low, high rune }

func (r runeRange) String() string {
	low := escaped(r.low, classSyntax)
	if r.low == r.high {
		return low
	}
	return low + "-" + escaped(r.high, classSyntax)
}

func (p *patternReader) class() error {
	p.out.WriteByte('[')
	if p.take('^') {
		p.out.WriteByte('^')
	}
	var ranges []runeRange
	for !p.take(']') {
		// A hyphen is literal only at either end.
		if p.take('-') {
			if !p.peek(']') && (len(ranges) > 0 || p.peek('-')) {
				return errors.New("has an unescaped - inside a class")
			}
			ranges = append(ranges, runeRange{'-', '-'})
			continue
		}
		low, err := p.member()
		if err != nil {
			return err
		}
		high := low
		if len(p.rest) > 1 && p.rest[0] == '-' && p.rest[1] != ']' {
			p.next()
			if high, err = p.member(); err != nil {
				return err
			}
			if high < low {
				return fmt.Errorf("has the class range %c-%c in the wrong order", low, high)
			}
		}
		ranges = append(ranges, runeRange{low, high})
	}
	if len(ranges) == 0 {
		return errors.New("has an empty class")
	}
	var distinct []runeRange
	for i, r := range ranges {
		if !covered(r, i, ranges) {
			distinct = append(distinct, r)
		}
	}
	for i, r := range distinct {
		if r == (runeRange{'-', '-'}) && (i == 0 || i == len(distinct)-1) {
			p.out.WriteByte('-')
			continue
		}
		p.out.WriteString(r.String())
	}
	p.out.WriteByte(']')
	return nil
}

// covered finds repeats, which Python warns about in classes like [&&].
func covered(r runeRange, at int, ranges []runeRange) bool {
	for i, other := range ranges {
		if other.low <= r.low && r.high <= other.high && (other != r && i != at || i < at) {
			return true
		}
	}
	return false
}

func (p *patternReader) member() (rune, error) {
	if len(p.rest) == 0 {
		return 0, errors.New("has a class without ]")
	}
	r := p.next()
	switch r {
	case '\\':
		return p.escape()
	case '[', '-':
		return 0, fmt.Errorf("has an unescaped %c inside a class", r)
	}
	return r, nil
}
