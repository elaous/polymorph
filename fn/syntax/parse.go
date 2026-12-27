package syntax

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	snake  = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	pascal = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
)

var scalars = map[string]bool{
	"int8": true, "int16": true, "int32": true, "int64": true, "uint8": true, "uint16": true,
	"uint32": true, "uint64": true, "float32": true, "float64": true, "bool": true,
	"string": true, "bytes": true,
}

var renamed = map[string]string{"int": "int64", "uint": "uint64", "float": "float32", "double": "float64"}

var reserved = map[string]bool{"map": true, "array": true, "enum": true, "float16": true}

type parser struct {
	src    string
	tokens []token
	i      int
}

// failure unwinds to the enclosing declaration.
type failure Error

// Parse reads one file; a failure is of type Errors.
func Parse(src string) (file *File, err error) {
	if len(src) > MaxSize {
		return nil, Errors{{1, 1, "the file is larger than 1 MiB"}}
	}
	src = strings.TrimPrefix(src, "\ufeff")
	if at, ok := invalid(src); ok {
		return nil, Errors{{at.Line, at.Column, "the file is not valid UTF-8"}}
	}
	p := &parser{src: src, tokens: scan(src)}
	file = &File{Source: src}
	var errs Errors
	attempt := func(parse func()) bool {
		start := p.i
		e := catch(parse)
		if e == nil {
			return true
		}
		errs = append(errs, Error(*e))
		p.recover(start)
		return false
	}
	p.blank()
	if t := p.peek(); p.lit(t) != "package" {
		errs = append(errs, Error{t.pos.Line, t.pos.Column, "a file starts with its package, such as \"package vector.v1\""})
	} else {
		attempt(func() { p.packageLine(file) })
	}
	for {
		p.blank()
		t := p.peek()
		if t.kind == eof {
			break
		}
		attempt(func() { p.declaration(file) })
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return file, nil
}

func invalid(src string) (Pos, bool) {
	line, column := 1, 1
	for i := 0; i < len(src); {
		r, n := utf8.DecodeRuneInString(src[i:])
		if r == utf8.RuneError && n == 1 {
			return Pos{line, column, i}, true
		}
		if r == '\n' {
			line, column = line+1, 1
		} else {
			column++
		}
		i += n
	}
	return Pos{}, false
}

func catch(parse func()) (out *failure) {
	defer func() {
		if r := recover(); r != nil {
			f, ok := r.(failure)
			if !ok {
				panic(r)
			}
			out = &f
		}
	}()
	parse()
	return nil
}

// recover skips to what follows the declaration that starts at start.
func (p *parser) recover(start int) {
	failed, depth := p.i, 0
	for i := start; i < len(p.tokens)-1; i++ {
		t := p.tokens[i]
		if i > start && t.pos.Column == 1 && p.starts(t) {
			p.i = i
			return
		}
		switch p.lit(t) {
		case "{":
			depth++
		case "}":
			depth--
			if depth <= 0 && i >= failed-1 {
				p.i = i + 1
				return
			}
		}
	}
	p.i = len(p.tokens) - 1
}

func (p *parser) starts(t token) bool {
	switch p.lit(t) {
	case "struct", "host", "function", "private", "import":
		return true
	}
	return false
}

func (p *parser) lit(t token) string { return p.src[t.pos.Offset:t.end] }

// peek returns the next token that is not a comment.
func (p *parser) peek() token {
	for p.tokens[p.i].kind == comment {
		p.i++
	}
	return p.tokens[p.i]
}

func (p *parser) next() token {
	t := p.peek()
	if t.kind != eof {
		p.i++
	}
	return t
}

// blank skips newlines and comments.
func (p *parser) blank() {
	for p.peek().kind == newline {
		p.i++
	}
}

// word returns the next token after any newlines.
func (p *parser) word() token {
	p.blank()
	return p.next()
}

// accept takes s if it comes next, after any newlines.
func (p *parser) accept(s string) bool {
	start := p.i
	if p.lit(p.word()) == s {
		return true
	}
	p.i = start
	return false
}

func (p *parser) fail(t token, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	if t.kind == unterminated {
		message = "unterminated string"
	}
	panic(failure{t.pos.Line, t.pos.Column, message})
}

func (p *parser) found(t token) string {
	switch t.kind {
	case eof:
		return "the end of the file"
	case newline:
		return "the end of the line"
	}
	return fmt.Sprintf("%q", p.lit(t))
}

func (p *parser) expect(s string) token {
	t := p.word()
	if p.lit(t) != s {
		p.fail(t, "expected %q, found %s", s, p.found(t))
	}
	return t
}

func (p *parser) packageLine(file *File) {
	p.next()
	var parts []string
	for {
		t := p.next()
		if t.kind != identifier || !snake.MatchString(p.lit(t)) {
			p.fail(t, "expected a lower-case package name, found %s", p.found(t))
		}
		parts = append(parts, p.lit(t))
		if p.lit(p.peek()) != "." {
			break
		}
		p.next()
	}
	file.Package = strings.Join(parts, ".")
	p.endLine()
}

func (p *parser) endLine() {
	if t := p.peek(); t.kind != newline && t.kind != eof {
		p.fail(t, "expected a new line, found %s", p.found(t))
	}
}

func (p *parser) declaration(file *File) {
	doc := p.doc()
	t := p.next()
	switch p.lit(t) {
	case "import":
		if len(file.Structs)+len(file.Hosts)+len(file.Functions) > 0 {
			p.fail(t, "imports come before declarations")
		}
		s := p.next()
		path := p.lit(s)
		if s.kind != text || len(path) < 3 || path[0] != '"' || path[1] == '"' || strings.ContainsAny(path, "\\\n") {
			p.fail(s, "expected a file name in double quotes, found %s", p.found(s))
		}
		p.endLine()
		file.Imports = append(file.Imports, &Import{t.pos, path[1 : len(path)-1]})
	case "struct":
		file.Structs = append(file.Structs, p.structure(t.pos, doc))
	case "host":
		file.Hosts = append(file.Hosts, p.host(t.pos, doc))
	case "private":
		p.expect("function")
		f := p.function(t.pos, doc)
		f.Private = true
		file.Functions = append(file.Functions, f)
	case "function":
		file.Functions = append(file.Functions, p.function(t.pos, doc))
	default:
		p.fail(t, "expected struct, host or function, found %s", p.found(t))
	}
}

// doc joins the comment lines directly above the next token.
func (p *parser) doc() string {
	line := p.peek().pos.Line
	var lines []string
	for i := p.i - 1; i >= 0; i-- {
		t := p.tokens[i]
		if t.kind == newline {
			continue
		}
		alone := i == 0 || p.tokens[i-1].kind == newline
		if t.kind != comment || !alone || t.pos.Line != line-1 {
			break
		}
		s := strings.TrimPrefix(strings.TrimPrefix(p.lit(t), "//"), " ")
		lines = append([]string{strings.TrimRight(s, " \t\r")}, lines...)
		line--
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (p *parser) typeName(what string) (token, string) {
	t := p.word()
	name := p.lit(t)
	if t.kind != identifier || !pascal.MatchString(name) {
		p.fail(t, "a %s name is PascalCase, found %s", what, p.found(t))
	}
	return t, name
}

func (p *parser) valueName(what string) (token, string) {
	t := p.word()
	name := p.lit(t)
	if t.kind != identifier || !snake.MatchString(name) {
		p.fail(t, "a %s name is snake_case, found %s", what, p.found(t))
	}
	if name == "require" {
		p.fail(t, "%q cannot name a %s", name, what)
	}
	return t, name
}

func (p *parser) structure(pos Pos, doc string) *Struct {
	_, name := p.typeName("struct")
	out := &Struct{Pos: pos, Doc: doc, Name: name}
	p.expect("{")
	for {
		p.blank()
		if p.accept("}") {
			return out
		}
		doc := p.doc()
		t, name := p.valueName("field")
		optional := p.accept("?")
		p.expect(":")
		out.Fields = append(out.Fields, &Field{t.pos, doc, name, optional, p.fieldType()})
		switch next := p.peek(); {
		case p.lit(next) == ",":
			p.next()
		case next.kind != newline && p.lit(next) != "}":
			p.fail(next, "expected a comma or a new line, found %s", p.found(next))
		}
	}
}

func (p *parser) fieldType() *Type {
	t := p.word()
	name := p.lit(t)
	switch {
	case name == "list":
		p.expect("<")
		elem := p.fieldType()
		if elem.Name == "list" {
			p.fail(t, "a list of lists is not supported yet")
		}
		p.expect(">")
		return &Type{t.pos, name, elem}
	case renamed[name] != "":
		p.fail(t, "there is no %s, use %s", name, renamed[name])
	case name == "optional":
		p.fail(t, "there is no optional<T>, mark the field: name?: type")
	case reserved[name]:
		p.fail(t, "%s is not supported yet", name)
	case t.kind != identifier || !scalars[name] && !pascal.MatchString(name):
		p.fail(t, "expected a type, found %s", p.found(t))
	}
	return &Type{Pos: t.pos, Name: name}
}

func (p *parser) host(pos Pos, doc string) *Host {
	_, name := p.typeName("host")
	out := &Host{Pos: pos, Doc: doc, Name: name}
	p.expect("{")
	for {
		p.blank()
		if len(out.Methods) > 0 && p.accept("}") {
			return out
		}
		doc := p.doc()
		t := p.expect("function")
		s := p.signature(t.pos, doc)
		out.Methods = append(out.Methods, &s)
		if next := p.peek(); next.kind != newline && p.lit(next) != "}" {
			p.fail(next, "expected a new line, found %s", p.found(next))
		}
	}
}

func (p *parser) signature(pos Pos, doc string) Signature {
	_, name := p.valueName("function")
	out := Signature{Pos: pos, Doc: doc, Name: name}
	p.blank()
	if t := p.peek(); p.lit(t) == "<" {
		p.fail(t, "type parameters are not supported yet")
	}
	p.expect("(")
	for !p.accept(")") {
		t, name := p.valueName("parameter")
		p.expect(":")
		out.Params = append(out.Params, &Param{t.pos, name, p.fieldType()})
		if !p.accept(",") {
			p.expect(")")
			break
		}
	}
	p.expect("->")
	out.Result = p.fieldType()
	return out
}

func (p *parser) function(pos Pos, doc string) *Function {
	out := &Function{Signature: p.signature(pos, doc)}
	p.expect("{")
	for {
		p.blank()
		t := p.peek()
		switch p.lit(t) {
		case "require":
			p.next()
			s := &Statement{Pos: t.pos, Value: p.expression(true, true)}
			if p.lit(p.peek()) == "," {
				p.next()
				message := p.expression(true, false)
				s.Message = &message
			}
			out.Statements = append(out.Statements, s)
		case "let":
			p.next()
			_, name := p.valueName("let")
			p.expect("=")
			out.Statements = append(out.Statements, &Statement{Pos: t.pos, Name: name, Value: p.expression(true, false)})
		case "}":
			p.fail(t, "the function has no result: its last expression is the result")
		default:
			out.Body = p.expression(false, false)
			p.expect("}")
			return out
		}
	}
}

var closers = map[string]string{"(": ")", "[": "]", "{": "}"}

var continues = map[string]bool{
	"||": true, "&&": true, "<": true, "<=": true, ">": true, ">=": true, "==": true, "!=": true,
	"in": true, "+": true, "-": true, "*": true, "/": true, "%": true, "?": true, ":": true,
	",": true, ".": true,
}

// expression takes one CEL expression; a statement ends with its line.
func (p *parser) expression(statement, comma bool) Expr {
	p.blank()
	start := p.peek()
	var open []token
	last := ""
	end := start.pos.Offset
	for {
		t := p.peek()
		s := p.lit(t)
		switch {
		case t.kind == unterminated:
			p.fail(t, "")
		case t.kind == eof:
			if len(open) > 0 {
				o := open[len(open)-1]
				p.fail(o, "%q is not closed", p.lit(o))
			}
			p.fail(t, "expected \"}\", found the end of the file")
		case t.kind == newline:
			if statement && len(open) == 0 && !continues[last] {
				return p.span(start, end)
			}
			p.i++
			continue
		case closers[s] != "":
			open = append(open, t)
		case s == ")" || s == "]" || s == "}":
			if len(open) == 0 {
				if s == "}" {
					return p.span(start, end)
				}
				p.fail(t, "unexpected %q", s)
			}
			if o := open[len(open)-1]; closers[p.lit(o)] != s {
				p.fail(t, "expected %q, found %q", closers[p.lit(o)], s)
			}
			open = open[:len(open)-1]
		case s == "," && comma && len(open) == 0:
			return p.span(start, end)
		}
		p.i++
		last, end = s, t.end
	}
}

func (p *parser) span(start token, end int) Expr {
	if end == start.pos.Offset {
		p.fail(start, "expected an expression, found %s", p.found(start))
	}
	return Expr{start.pos, end}
}
