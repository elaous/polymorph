// Package format lays out generated Rust as rustfmt does by default.
//
// It covers the constructs that the emitter writes and refuses others.
package format

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// gaveUp marks text that rustfmt may lay out otherwise.
const gaveUp = "\x00"

// rounds bounds the passes; rustfmt itself is not always idempotent.
const rounds = 4

// Source lays out a module.
func Source(src string) (string, error) {
	out, before := src, src
	for i := 0; i < rounds; i++ {
		next, edits, err := once(out)
		if err != nil {
			return "", err
		}
		if len(edits) > 0 {
			if !slices.Equal(essence(before), essence(out)) {
				break
			}
			// A rewrite takes an if away, so this ends.
			out = apply(out, edits)
			before, i = out, -1
			continue
		}
		if next == out {
			break
		}
		out = next
	}
	if !slices.Equal(essence(before), essence(out)) {
		return "", errors.New("the layout changes the code")
	}
	return out, nil
}

// essence is the tokens of a source without those that a layout may add.
func essence(src string) []string {
	toks, _ := lex(src)
	var out []string
	for _, t := range spelled(toks) {
		if t != "," && t != "{" && t != "}" {
			out = append(out, t)
		}
	}
	skip := []string{"#", "[", "rustfmt", "::", "skip", "]"}
	for i := 0; i+len(skip) <= len(out); i++ {
		if slices.Equal(out[i:i+len(skip)], skip) {
			out = slices.Delete(out, i, i+len(skip))
		}
	}
	return out
}

func once(src string) (out string, edits []edit, err error) {
	toks, err := lex(src)
	if err != nil {
		return "", nil, err
	}
	defer func() {
		if r := recover(); r != nil {
			failed, ok := r.(syntaxError)
			if !ok {
				panic(r)
			}
			err = failed.error
		}
	}()
	f := &module{parser: parser{src: src, toks: toks}, printer: printer{seen: map[request]result{}}}
	for f.peek().class != end {
		f.item()
	}
	f.keep(len(src))
	return f.out.String(), slices.Collect(maps.Values(f.tails)), nil
}

// module copies what lies between the items that it lays out.
type module struct {
	parser
	printer
	out    strings.Builder
	copied int
	// lost says the current item needs a skip; marked, that it has one.
	lost, marked bool
}

// keep copies the source up to an offset.
func (m *module) keep(to int) {
	m.out.WriteString(m.src[m.copied:to])
	m.copied = to
}

// replace writes text for the tokens just parsed, or keeps them.
func (m *module) replace(from int, text string, ok bool) {
	m.keep(from)
	m.lost = m.lost || !ok || strings.Contains(text, gaveUp)
	if ok {
		text = strings.ReplaceAll(text, gaveUp, "")
		m.out.WriteString(text)
		m.copied = m.toks[m.at-1].to
	}
	m.keep(m.toks[m.at-1].to)
}

func (m *module) item() {
	skipped := false
	for m.accept("#") {
		from := m.at
		m.group("[", "]")
		skipped = skipped || m.toks[from+1].text == "rustfmt" && m.toks[from+3].text == "skip"
	}
	from := m.peek().from
	at := m.at
	prefix := ""
	if m.accept("pub") {
		prefix = "pub "
	}
	if m.is("async") {
		m.at++
		prefix += "async "
	}
	m.keep(from)
	written := m.out.Len()
	m.lost, m.marked = false, false
	defer func() {
		if !skipped && !m.marked && (m.lost || strings.ContainsFunc(m.src[from:m.toks[m.at-1].to], combines)) {
			m.skip(written)
		}
	}()
	switch {
	case skipped:
		m.rest()
	case m.accept("fn"):
		m.function(from, prefix, 0)
	case m.accept("struct"):
		m.structure(from, prefix)
	case m.accept("const"):
		m.constant(from, prefix)
	case m.accept("trait"):
		m.trait(from, prefix)
	default:
		m.at = at
		m.rest()
	}
}

// skip tells rustfmt to leave the item written from an offset.
func (m *module) skip(at int) {
	text := m.out.String()
	const attribute = "#[rustfmt::skip]\n"
	m.out.Reset()
	m.out.WriteString(text[:at] + attribute + text[at:])
}

// group skips a balanced pair of brackets.
func (m *module) group(open, close string) {
	m.expect(open)
	for depth := 1; depth > 0; m.at++ {
		switch {
		case m.is(open):
			depth++
		case m.is(close):
			depth--
		case m.peek().class == end:
			m.fail(close)
		}
	}
}

// rest skips an item that is written in its final form.
func (m *module) rest() {
	for !m.is("{") {
		if m.peek().class == end {
			m.fail("an item")
		}
		if m.accept(";") {
			return
		}
		m.at++
	}
	m.group("{", "}")
}

func (m *module) constant(from int, prefix string) {
	name := m.name()
	m.expect(":")
	typed := m.parser.typed()
	m.expect("=")
	value := m.whole()
	m.expect(";")
	head := prefix + "const " + name + ": "
	s := indented(0, 0)
	text, ok := m.printer.typed(typed, s.left(len(head)+2))
	if !ok {
		text, ok = m.printer.typed(typed, s.nested())
		head, text = strings.TrimSuffix(head, " "), s.nested().newline()+text
	}
	if ok {
		text, ok = m.assigned(head+text+" =", value, m.printer.expr, s.sub(1))
	}
	m.replace(from, text+";", ok)
}

func (m *module) structure(from int, prefix string) {
	head := prefix + "struct " + m.name()
	m.replace(from, head, true)
	if room := maxWidth - len(head); room < 2 || room == 2 && m.ahead(1).text == "}" {
		m.out.WriteString("\n")
		m.copied = m.peek().from
	}
	m.expect("{")
	for !m.accept("}") {
		from := m.peek().from
		name := ""
		if m.accept("pub") {
			name = "pub "
		}
		name += m.name() + ":"
		m.expect(":")
		typed := m.parser.typed()
		s := indented(tab, 0).sub(1)
		text, ok := m.printer.typed(typed, s.left(len(name)+1))
		if ok && single(text) {
			text = name + " " + text
		} else {
			text, ok = m.assigned(name, typed, m.printer.typed, s)
		}
		m.replace(from, text, ok)
		m.expect(",")
	}
}

func (m *module) trait(from int, prefix string) {
	head := prefix + "trait " + m.name()
	m.replace(from, head, true)
	if len(head)+2 > maxWidth {
		m.out.WriteString("\n")
		m.copied = m.peek().from
	}
	m.expect("{")
	for !m.accept("}") {
		from := m.peek().from
		if m.accept("fn") {
			m.function(from, "", tab)
			continue
		}
		m.rest()
	}
}

// function lays out a function, or only its signature within a trait.
func (m *module) function(from int, prefix string, indent int) {
	head := prefix + "fn "
	name := m.name()
	var generics, params []*node
	if m.accept("<") {
		generics, _ = m.listed(">", func() *node {
			if m.peek().class == lifetime {
				return m.parser.typed()
			}
			name := m.name()
			if !m.accept(":") {
				return &node{kind: mutable, text: name}
			}
			return m.parser.bounds(name + ": ")
		})
	}
	m.expect("(")
	params, _ = m.listed(")", m.param)
	var returned *node
	if m.accept("->") {
		returned = m.parser.typed()
	}
	text, ok, differs := m.signature(head, name, generics, params, returned, indent, m.is(";"))
	if differs {
		m.marked = true
		m.keep(from)
		m.out.WriteString("#[rustfmt::skip]\n" + strings.Repeat(" ", indent))
	}
	if m.accept(";") {
		m.replace(from, text+";", ok)
		return
	}
	start, open := m.at, m.peek().from
	body := m.parser.block()
	m.lost = m.lost || strain(body) > maxStrain
	block, laid := m.printer.block(body, indented(indent, 0))
	if !laid {
		m.lost = true
	}
	if !ok {
		m.lost = true
		// rustfmt keeps the signature but not the space after it.
		m.keep(m.toks[start-1].to)
		m.copied = open
		m.replace(open, block, true)
		return
	}
	brace := " "
	if lastWidth(text)+2 > maxWidth-indent {
		brace = "\n" + strings.Repeat(" ", indent)
	}
	m.replace(from, text+brace+block, true)
}

// param is a parameter with its source, which may stand as it is.
func (m *module) param() *node {
	from := m.peek().from
	n := &node{kind: binding}
	switch {
	case m.is("&") && m.ahead(1).text == "self":
		m.at += 2
		n = &node{kind: literal, text: "&self"}
	default:
		n.x = m.single()
		m.expect(":")
		n.y = m.parser.typed()
	}
	n.source = m.src[from:m.toks[m.at-1].to]
	return n
}

// signature also says whether editions 2021 and 2024 lay it out differently.
func (m *module) signature(head, name string, generics, params []*node, returned *node, indent int,
	required bool) (string, bool, bool) {
	s := indented(indent, 0)
	used := indent + len(head)
	text := head + name
	if len(generics) > 0 {
		reserved := 4
		if required {
			reserved = 2
		}
		at := shape{max(0, maxWidth-used-reserved), indent, 0, used}
		list, ok := m.generics(name, generics, at)
		if !ok {
			return "", false, false
		}
		text = head + list
	}
	arrow := func(s shape) (string, bool) {
		if returned == nil {
			return "", true
		}
		out, ok := m.printer.typed(returned, s.legacy(s.width-3, 3))
		return "-> " + out, ok
	}
	result, ok := arrow(s)
	if !ok {
		return "", false, false
	}
	differs := false
	size, room := 0, 0
	if single(result) {
		size = len(result)
		if single(text) {
			room = maxWidth - indent - len(text) - size - 2
			if size > 0 {
				room--
			}
			if required {
				room--
			} else {
				room -= 2
			}
		}
	}
	room = max(0, room)
	list, wrapped := m.params(params, room, s)
	text += "("
	apart := len(params) > 0 && (wrapped || len(list) > room)
	switch {
	case apart:
		text += s.nested().newline() + list + s.newline() + ")"
	default:
		text += list
		used := lastWidth(text) + firstWidth(result)
		if single(text) {
			used += indent
		}
		if len(params) == 0 && used+1 > maxWidth {
			text += s.newline()
			differs = returned != nil
		}
		text += ")"
	}
	if returned == nil {
		return text, true, false
	}
	move := false
	if !apart && len(params) > 0 {
		move = !single(text) || !single(result) || len(text)+indent+size+3 > maxWidth
	}
	at := s
	if move {
		at = s.nested()
		text += at.newline()
		differs = differs || required && !apart
	} else {
		text += " "
		if next := s.left(lastWidth(text)); next.ok() {
			at = next
		}
	}
	if move || !single(result) {
		if result, ok = arrow(at); !ok {
			return "", false, false
		}
	}
	// Broken bounds are indented differently.
	differs = differs || returned.kind == bounds && len(returned.list) > 1 && !single(result)
	return text + result, true, differs
}

func (m *module) params(params []*node, room int, s shape) (string, bool) {
	at := s.nested().sub(1)
	var items []result
	var texts []string
	for _, x := range params {
		text, ok := x.text, true
		if x.kind == binding {
			text, ok = m.parameter(x, at)
		}
		if !ok {
			text = gaveUp + x.source
		}
		items, texts = append(items, result{text, true}), append(texts, text)
	}
	if arrange(items, room) == vertical {
		return strings.Join(texts, ","+at.newline()) + ",", true
	}
	return strings.Join(texts, ", "), false
}
