package syntax

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	snake  = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	pascal = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)
	upper  = regexp.MustCompile(`^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$`)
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
	match  map[int]int
	// unpackaged is set once a missing package is reported.
	unpackaged bool
}

// failure unwinds to the enclosing declaration.
type failure Error

// Parse reads one file; a failure is of type Errors.
func Parse(src string) (file *File, err error) {
	if len(src) > MaxSize {
		return nil, Errors{{1, 1, "the file is larger than 1 MiB"}}
	}
	src = strings.ReplaceAll(strings.TrimPrefix(src, "\ufeff"), "\r\n", "\n")
	if at, ok := invalid(src); ok {
		return nil, Errors{{at.Line, at.Column, "the file is not valid UTF-8"}}
	}
	p := &parser{src: src, tokens: scan(src)}
	p.match = p.braces()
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
		p.unpackaged = true
		if p.lit(t) != "import" && !p.opening() && !p.declares() {
			p.skipLine()
		}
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

// opening reports a "{" on the line of t.
func (p *parser) opening() bool {
	for i := p.i; p.tokens[i].kind != newline && p.tokens[i].kind != eof; i++ {
		if p.lit(p.tokens[i]) == "{" {
			return true
		}
	}
	return false
}

func (p *parser) skipLine() {
	for k := p.peek().kind; k != newline && k != eof; k = p.peek().kind {
		p.i++
	}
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

// recover skips the declaration that starts at start.
func (p *parser) recover(start int) {
	head := p.lit(p.tokens[start])
	if head == "}" {
		p.i = start + 1
		return
	}
	line := strings.EqualFold(head, "package") || strings.EqualFold(head, "import")
	for i := start; i < len(p.tokens)-1; i++ {
		switch {
		case line && p.tokens[i].kind == newline:
			p.i = i + 1
			return
		case i > start && p.declaresAt(i):
			p.i = i
			return
		}
		if end, ok := p.match[i]; ok {
			p.i = end + 1
			return
		}
	}
	p.i = len(p.tokens) - 1
}

// braces maps each "{" to its "}".
func (p *parser) braces() map[int]int {
	out, open := map[int]int{}, []int{}
	for i, t := range p.tokens {
		switch p.lit(t) {
		case "{":
			open = append(open, i)
		case "}":
			if n := len(open); n > 0 {
				out[open[n-1]], open = i, open[:n-1]
			}
		}
	}
	return out
}

func (p *parser) declares() bool { return p.declaresAt(p.i) }

// declaresAt reports an unindented keyword followed by a name.
func (p *parser) declaresAt(i int) bool {
	t := p.tokens[i]
	if t.pos.Column != 1 {
		return false
	}
	switch p.lit(t) {
	case "struct", "host", "function", "private", "const":
		next := p.tokens[i+1]
		return next.kind == identifier && p.lit(next) != "in"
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
	case nativeBlock:
		return "a native block"
	case nativeClient:
		return "a native client"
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
		t := p.word()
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
	switch t.kind {
	case nativeBlock:
		b, imports := p.block(t)
		if !imports {
			p.fail(t, "a native block goes inside a function or a host method")
		}
		file.NativeImports = append(file.NativeImports, b)
		return
	case nativeClient:
		p.fail(t, "a native client goes inside a host")
	}
	switch p.lit(t) {
	case "import":
		if len(file.Structs)+len(file.Hosts)+len(file.Functions)+len(file.Constants)+len(file.NativeImports) > 0 {
			p.fail(t, "imports come before declarations")
		}
		s := p.word()
		path := p.lit(s)
		if s.kind != text || len(path) < 3 || path[0] != '"' || path[1] == '"' || strings.ContainsAny(path, "\\\n") {
			p.fail(s, "expected a file name in double quotes, found %s", p.found(s))
		}
		p.endLine()
		file.Imports = append(file.Imports, &Import{t.pos, path[1 : len(path)-1]})
	case "package":
		if !p.unpackaged {
			p.fail(t, "the package comes first, and only once")
		}
		p.i--
		p.packageLine(file)
	case "struct":
		file.Structs = append(file.Structs, p.structure(t.pos, doc))
	case "host":
		file.Hosts = append(file.Hosts, p.host(t.pos, doc))
	case "private":
		if p.accept("const") {
			c := p.constant(t.pos, doc)
			c.Private = true
			file.Constants = append(file.Constants, c)
			return
		}
		p.expect("function")
		f := p.function(t.pos, doc)
		f.Private = true
		file.Functions = append(file.Functions, f)
	case "const":
		file.Constants = append(file.Constants, p.constant(t.pos, doc))
	case "function":
		file.Functions = append(file.Functions, p.function(t.pos, doc))
	default:
		p.fail(t, "expected struct, host, function or const, found %s", p.found(t))
	}
}

func (p *parser) constant(pos Pos, doc string) *Constant {
	t := p.word()
	name := p.lit(t)
	if t.kind != identifier || !upper.MatchString(name) {
		p.fail(t, "a constant name is UPPER_SNAKE_CASE, found %s", p.found(t))
	}
	out := &Constant{Pos: pos, Doc: doc, Name: name}
	if p.accept(":") {
		out.Type = p.fieldType()
	}
	p.expect("=")
	out.Value = p.expression(true, false)
	return out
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
		lines = append(lines, strings.TrimRight(s, " \t\r"))
		line--
	}
	slices.Reverse(lines)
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
	if name == "require" && what != "field" {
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
		return p.listOf(t)
	case name == "map":
		return p.mapOf(t)
	case name == "set":
		return p.setOf(t)
	case name == "stream":
		p.fail(t, "only a function's result can be a stream")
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

// listOf reads "<T>" after list or stream.
func (p *parser) listOf(t token) *Type {
	p.expect("<")
	elem := p.fieldType()
	switch elem.Name {
	case "list":
		p.fail(t, "a list of lists is not supported yet")
	case "map":
		p.fail(t, "a list of maps is not supported yet")
	case "set":
		p.fail(t, "a list of sets is not supported yet")
	}
	p.expect(">")
	return &Type{Pos: t.pos, Name: "list", Elem: elem}
}

var keys = map[string]bool{
	"string": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint8": true, "uint16": true, "uint32": true, "uint64": true,
}

// setOf reads "<T>" after set.
func (p *parser) setOf(t token) *Type {
	p.expect("<")
	at := p.peek()
	elem := p.fieldType()
	if !keys[elem.Name] {
		p.fail(at, "a set item is a string or an integer, not %s", elem.Name)
	}
	p.expect(">")
	return &Type{Pos: t.pos, Name: "set", Elem: elem}
}

// mapOf reads "<K, V>" after map.
func (p *parser) mapOf(t token) *Type {
	p.expect("<")
	at := p.peek()
	key := p.fieldType()
	if !keys[key.Name] {
		p.fail(at, "a map key is a string or an integer, not %s", key.Name)
	}
	p.expect(",")
	value := p.fieldType()
	switch value.Name {
	case "list":
		p.fail(t, "a map of lists is not supported yet")
	case "map":
		p.fail(t, "a map of maps is not supported yet")
	case "set":
		p.fail(t, "a map of sets is not supported yet")
	}
	p.expect(">")
	return &Type{t.pos, "map", key, value}
}

func (p *parser) host(pos Pos, doc string) *Host {
	_, name := p.typeName("host")
	out := &Host{Pos: pos, Doc: doc, Name: name}
	p.expect("{")
	for {
		p.blank()
		if len(out.Methods) > 0 && p.accept("}") {
			p.paired(out)
			return out
		}
		switch t := p.peek(); t.kind {
		case nativeClient:
			p.next()
			p.client(out, t)
			p.endLine()
			continue
		case nativeBlock:
			p.next()
			b, imports := p.block(t)
			if !imports {
				p.fail(t, "a native block goes inside a method: function name() -> T { ... }")
			}
			out.Imports = append(out.Imports, b)
			p.endLine()
			continue
		}
		doc := p.doc()
		t := p.expect("function")
		s := p.signature(t.pos, doc)
		if s.Results != nil {
			p.fail(t, "%s: a host method returns one value", s.Name)
		}
		if s.Stream {
			p.fail(t, "%s: a host method cannot return a stream", s.Name)
		}
		if p.lit(p.peek()) == "{" {
			p.method(&s)
		}
		out.Methods = append(out.Methods, &s)
		if next := p.peek(); next.kind != newline && p.lit(next) != "}" {
			p.fail(next, "expected a new line, found %s", p.found(next))
		}
	}
}

// block reads a native block and reports whether it holds imports.
func (p *parser) block(t token) (*Block, bool) {
	line := p.src[t.pos.Offset:lineEnd(p.src, t.pos.Offset)]
	p.language(t, nativeLine.FindStringSubmatch(line)[1])
	read := readBlock(p.src, t.pos.Offset)
	head := blockOpening.FindStringSubmatch(line)
	if read.problem != "" {
		at := position(p.src, read.at)
		panic(failure{at.Line, at.Column, read.problem})
	}
	return &Block{t.pos, head[1], read.code, position(p.src, read.codeAt)}, head[2] != ""
}

func (p *parser) language(t token, name string) {
	if !languages[name] {
		p.fail(t, "there is no language %q: use go, python, typescript, rust, cpp or csharp", name)
	}
}

func (p *parser) client(h *Host, t token) {
	lang := nativeLine.FindStringSubmatch(p.lit(t))[1]
	p.language(t, lang)
	comment := "//"
	if lang == "python" {
		comment = "#"
	}
	name, _, _ := strings.Cut(clientLine.FindStringSubmatch(p.lit(t))[1], comment)
	if name = strings.TrimSpace(name); name == "" {
		p.fail(t, "write the client type after \"client\"")
	}
	for _, c := range h.Clients {
		if c.Lang == lang {
			p.fail(t, "the host already has a %s client", lang)
		}
	}
	h.Clients = append(h.Clients, &Client{t.pos, lang, name})
}

// paired rejects a client or imports for a language without blocks.
func (p *parser) paired(h *Host) {
	written := map[string]bool{}
	for _, m := range h.Methods {
		for _, b := range m.Blocks {
			written[b.Lang] = true
		}
	}
	check := func(at Pos, lang, what string) {
		if !written[lang] {
			panic(failure{at.Line, at.Column, fmt.Sprintf("%s has %s %s but no %s block", h.Name, lang, what, lang)})
		}
	}
	for _, c := range h.Clients {
		check(c.Pos, c.Lang, "client")
	}
	for _, b := range h.Imports {
		check(b.Pos, b.Lang, "imports")
	}
}

// method reads the native blocks of a host method.
func (p *parser) method(s *Signature) {
	open := p.expect("{")
	for {
		p.blank()
		t := p.next()
		switch {
		case t.kind == nativeBlock:
			p.body(s, t)
		case p.lit(t) == "}" && len(s.Blocks) > 0:
			return
		case t.kind == eof:
			p.fail(open, "%q is not closed", "{")
		default:
			p.fail(t, "a host method holds only native blocks, found %s", p.found(t))
		}
		p.endLine()
	}
}

// body adds one language's block to a function or host method.
func (p *parser) body(s *Signature, t token) {
	b, imports := p.block(t)
	if imports {
		p.fail(t, "imports go at the top level or directly in a host")
	}
	for _, other := range s.Blocks {
		if other.Lang == b.Lang {
			p.fail(t, "%s already has a %s block", s.Name, b.Lang)
		}
	}
	s.Blocks = append(s.Blocks, b)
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
	if p.accept("(") {
		out.Results = p.results()
		return out
	}
	if t := p.peek(); p.lit(t) == "stream" {
		p.next()
		out.Result, out.Stream = p.listOf(t), true
		return out
	}
	out.Result = p.fieldType()
	return out
}

func (p *parser) results() []*Param {
	var out []*Param
	for !p.accept(")") {
		t, name := p.valueName("result")
		p.expect(":")
		out = append(out, &Param{t.pos, name, p.fieldType()})
		if !p.accept(",") {
			p.expect(")")
			break
		}
	}
	if len(out) < 2 {
		t := p.tokens[p.i-1]
		p.fail(t, "name two or more results, or write one type without a name")
	}
	return out
}

func (p *parser) function(pos Pos, doc string) *Function {
	out := &Function{Signature: p.signature(pos, doc)}
	open := p.expect("{")
	for {
		p.blank()
		t := p.peek()
		if t.kind == eof || p.declares() {
			p.fail(open, "%q is not closed", "{")
		}
		if t.kind == nativeBlock {
			p.next()
			p.body(&out.Signature, t)
			p.endLine()
			continue
		}
		if len(out.Blocks) > 0 && (p.lit(t) == "require" || p.lit(t) == "let") {
			p.fail(t, "%s comes before the native blocks", p.lit(t))
		}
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
			s := &Statement{Pos: t.pos}
			if p.accept("(") {
				s.Bindings = p.bindings()
			} else {
				_, s.Name = p.valueName("let")
			}
			p.expect("=")
			s.Value = p.expression(true, false)
			out.Statements = append(out.Statements, s)
		case "}":
			p.fail(t, "the function has no result: its last expression is the result")
		default:
			out.Body = p.expression(false, false)
			if t := p.word(); p.lit(t) != "}" {
				p.fail(open, "%q is not closed", "{")
			}
			return out
		}
	}
}

func (p *parser) bindings() []*Binding {
	var out []*Binding
	for {
		t, result := p.valueName("result")
		b := &Binding{Pos: t.pos, Result: result, Name: result}
		if p.accept(":") {
			t, name := p.valueName("let")
			b.Pos, b.Name = t.pos, name
		}
		out = append(out, b)
		if !p.accept(",") {
			p.expect(")")
			return out
		}
		if p.accept(")") {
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
		case t.kind == nativeClient:
			p.fail(t, "a native client goes inside a host")
		case t.kind == nativeBlock:
			p.fail(t, "native blocks come before the result")
		case t.kind == eof || p.declares():
			if len(open) > 0 {
				o := open[len(open)-1]
				p.fail(o, "%q is not closed", p.lit(o))
			}
			return p.span(start, end)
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
