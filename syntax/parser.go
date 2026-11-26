package syntax

import (
	"strconv"
	"strings"
)

const (
	maxNesting = 100
	maxChain   = 1000
)

type parser struct {
	toks  []Token
	i     int
	depth int
}

func (p *parser) enter(t Token) {
	p.depth++
	if p.depth > maxNesting {
		p.fail(t, "nested more than 100 levels deep")
	}
}

func (p *parser) leave() { p.depth-- }

func Parse(src string) (*File, error) {
	toks, err := Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	var file *File
	err = p.guard(func() {
		file = &File{Stmts: p.stmts(false, func() bool { return p.peek().Kind == EOF })}
	})
	return file, err
}

// ParseExpr parses one expression, used for ${...} inside strings.
func parseExprAt(src string, at Pos) (Expr, error) {
	toks, err := Lex(src)
	if err != nil {
		return nil, err
	}
	for k := range toks {
		if toks[k].Pos.Line == 1 {
			toks[k].Pos = Pos{at.Line, at.Col + toks[k].Pos.Col - 1}
		} else {
			toks[k].Pos = Pos{at.Line + toks[k].Pos.Line - 1, toks[k].Pos.Col}
		}
	}
	p := &parser{toks: toks}
	var e Expr
	err = p.guard(func() {
		e = p.expr(0)
		p.skipNewlines()
		if p.peek().Kind != EOF {
			p.fail(p.peek(), "unexpected "+p.describe(p.peek())+" in ${...}")
		}
	})
	return e, err
}

func (p *parser) guard(run func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(*Error)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	run()
	return nil
}

func (p *parser) fail(t Token, msg string) { panic(&Error{t.Pos, msg}) }

func (p *parser) describe(t Token) string {
	switch t.Kind {
	case EOF:
		return "end of file"
	case Newline:
		return "end of line"
	case String:
		return "string"
	}
	return `"` + t.Text + `"`
}

func (p *parser) peek() Token { return p.toks[p.i] }

func (p *parser) next() Token {
	t := p.toks[p.i]
	if t.Kind != EOF {
		p.i++
	}
	return t
}

func (p *parser) is(kind Kind, text string) bool {
	t := p.peek()
	return t.Kind == kind && t.Text == text
}

func (p *parser) accept(kind Kind, text string) bool {
	if p.is(kind, text) {
		p.next()
		return true
	}
	return false
}

func (p *parser) expect(kind Kind, text string) Token {
	if !p.is(kind, text) {
		p.fail(p.peek(), `expected "`+text+`", found `+p.describe(p.peek()))
	}
	return p.next()
}

func (p *parser) ident(what string) Token {
	if p.peek().Kind != TokIdent {
		p.fail(p.peek(), "expected "+what+", found "+p.describe(p.peek()))
	}
	return p.next()
}

func (p *parser) skipNewlines() {
	for p.peek().Kind == Newline || p.is(Punct, ";") {
		p.next()
	}
}

func (p *parser) endStatement() {
	t := p.peek()
	if t.Kind == Newline || t.Kind == EOF || (t.Kind == Punct && (t.Text == ";" || t.Text == "}")) {
		return
	}
	p.fail(t, "unexpected "+p.describe(t)+" after statement")
}

func (p *parser) block(inBody bool) []Stmt {
	p.enter(p.peek())
	defer p.leave()
	p.expect(Punct, "{")
	body := p.stmts(inBody, func() bool { return p.is(Punct, "}") })
	p.expect(Punct, "}")
	return body
}

func (p *parser) stmts(inBody bool, done func() bool) []Stmt {
	var out []Stmt
	for {
		p.skipNewlines()
		if done() {
			return out
		}
		if p.peek().Kind == EOF {
			p.fail(p.peek(), `expected "}", found end of file`)
		}
		out = append(out, p.stmt(inBody))
		p.endStatement()
	}
}

func (p *parser) stmt(inBody bool) Stmt {
	t := p.peek()
	if t.Kind == Keyword {
		switch t.Text {
		case "project":
			if inBody {
				p.fail(t, "project cannot be declared inside a resource")
			}
			p.next()
			s := &Project{P: t.Pos, Name: p.expr(0)}
			p.endStatement()
			return s
		case "let":
			p.next()
			name := p.ident("a name")
			p.expect(Punct, "=")
			var value Expr
			if inBody && p.startsResource() {
				p.fail(p.peek(), "a resource cannot be declared inside another resource")
			}
			if p.startsResource() {
				value = p.resourceExpr()
			} else {
				value = p.expr(0)
			}
			s := &Let{P: t.Pos, Name: name.Text, Value: value}
			p.endStatement()
			return s
		case "const":
			return p.constStmt()
		case "for":
			return p.forStmt(inBody)
		case "if":
			return p.ifStmt(inBody)
		}
		p.fail(t, "unexpected "+p.describe(t))
	}
	if t.Kind != TokIdent {
		p.fail(t, "expected a statement, found "+p.describe(t))
	}
	if inBody && (t.Text == "param" || t.Text == "env") && p.toks[p.i+1].Kind == TokIdent {
		p.fail(t, t.Text+" cannot be declared inside a resource")
	}
	if inBody {
		p.next()
		if p.accept(Punct, "=") {
			s := &Field{P: t.Pos, Name: t.Text, Value: p.expr(0)}
			p.endStatement()
			return s
		}
		if p.is(Punct, "{") {
			return &Block{P: t.Pos, Name: t.Text, Body: p.block(true)}
		}
		p.fail(p.peek(), `expected "=" or "{" after `+t.Text+`, found `+p.describe(p.peek()))
	}
	if t.Text == "param" && p.toks[p.i+1].Kind == TokIdent {
		return p.paramStmt()
	}
	if t.Text == "env" && p.toks[p.i+1].Kind == TokIdent {
		p.next()
		name := p.ident("an environment variable name")
		s := &EnvDecl{P: t.Pos, Name: name.Text}
		if p.accept(Punct, "=") {
			s.Default = p.expr(0)
		}
		p.endStatement()
		return s
	}
	p.next()
	var name Expr
	switch n := p.peek(); n.Kind {
	case TokIdent:
		p.next()
		name = &StringLit{P: n.Pos, Parts: []any{n.Text}}
	case String:
		name = p.expr(0)
	default:
		p.fail(n, "expected the name of the "+t.Text+", found "+p.describe(n))
	}
	return &Resource{P: t.Pos, Kind: t.Text, Name: name, Body: p.block(true)}
}

// startsResource reports whether the tokens ahead read `kind name`, which no expression does.
func (p *parser) startsResource() bool {
	next := p.toks[p.i+1]
	return p.peek().Kind == TokIdent && (next.Kind == TokIdent || next.Kind == String)
}

func (p *parser) resourceExpr() Expr {
	kind := p.next()
	var name Expr
	switch n := p.peek(); n.Kind {
	case TokIdent:
		p.next()
		name = &StringLit{P: n.Pos, Parts: []any{n.Text}}
	default:
		name = p.expr(0)
	}
	return &ResourceExpr{P: kind.Pos, Kind: kind.Text, Name: name, Body: p.block(true)}
}

func (p *parser) paramStmt() Stmt {
	start := p.next()
	name := p.ident("a param name")
	s := &Param{P: start.Pos, Name: name.Text}
	if t := p.peek(); t.Kind == TokIdent && (t.Text == "string" || t.Text == "int" || t.Text == "bool") {
		s.Type = t.Text
		p.next()
	}
	if p.accept(Punct, "=") {
		s.Default = p.expr(0)
	}
	if s.Type == "" && s.Default == nil {
		p.fail(p.peek(), "param "+name.Text+" needs a type (string, int or bool) or a default value")
	}
	p.endStatement()
	return s
}

func (p *parser) constStmt() Stmt {
	start := p.next()
	c := &Const{P: start.Pos}
	spec := func(first bool) {
		name := p.ident("a constant name")
		s := ConstSpec{P: name.Pos, Name: name.Text}
		if p.accept(Punct, "=") {
			s.Value = p.expr(0)
		} else if first {
			p.fail(p.peek(), `expected "=" after `+name.Text)
		}
		c.Specs = append(c.Specs, s)
	}
	if p.accept(Punct, "(") {
		for {
			p.skipNewlines()
			if p.accept(Punct, ")") {
				break
			}
			spec(len(c.Specs) == 0)
			p.endGroupItem()
		}
		return c
	}
	spec(true)
	p.endStatement()
	return c
}

func (p *parser) endGroupItem() {
	if p.peek().Kind != Newline && !p.is(Punct, ";") && !p.is(Punct, ")") {
		p.fail(p.peek(), "unexpected "+p.describe(p.peek()))
	}
}

func (p *parser) forStmt(inBody bool) Stmt {
	start := p.next()
	f := &For{P: start.Pos}
	first := p.ident("a loop variable")
	f.Var = first.Text
	if p.accept(Punct, ",") {
		f.Index = f.Var
		f.Var = p.ident("a loop variable").Text
	}
	p.expect(Keyword, "in")
	f.Iter = p.expr(0)
	f.Body = p.block(inBody)
	return f
}

func (p *parser) ifStmt(inBody bool) Stmt {
	start := p.next()
	s := &If{P: start.Pos, Cond: p.expr(0)}
	s.Then = p.block(inBody)
	save := p.i
	p.skipNewlines()
	if p.accept(Keyword, "else") {
		if p.is(Keyword, "if") {
			s.Else = []Stmt{p.ifStmt(inBody)}
		} else {
			s.Else = p.block(inBody)
		}
	} else {
		p.i = save
	}
	return s
}

var binaryPrec = map[string]int{
	"||": 1, "&&": 2,
	"==": 3, "!=": 3, "<": 4, ">": 4, "<=": 4, ">=": 4,
	"+": 5, "-": 5, "*": 6, "/": 6, "%": 6,
}

func (p *parser) expr(minPrec int) Expr {
	p.enter(p.peek())
	defer p.leave()
	left := p.unary()
	for chain := 0; ; chain++ {
		if chain > maxChain {
			p.fail(p.peek(), "expression has more than 1000 operators")
		}
		t := p.peek()
		prec, ok := binaryPrec[t.Text]
		if t.Kind != Punct || !ok || prec <= minPrec {
			return left
		}
		p.next()
		left = &Binary{P: t.Pos, Op: t.Text, L: left, R: p.expr(prec)}
	}
}

func (p *parser) unary() Expr {
	t := p.peek()
	if t.Kind == Punct && (t.Text == "!" || t.Text == "-") {
		p.next()
		p.enter(t)
		defer p.leave()
		return &Unary{P: t.Pos, Op: t.Text, X: p.unary()}
	}
	return p.postfix(p.primary())
}

func (p *parser) postfix(x Expr) Expr {
	for chain := 0; ; chain++ {
		if chain > maxChain {
			p.fail(p.peek(), "expression has more than 1000 calls or selections in a row")
		}
		t := p.peek()
		switch {
		case t.Kind == Punct && t.Text == "(":
			p.next()
			call := &Call{P: t.Pos, Fn: x}
			for !p.is(Punct, ")") {
				call.Args = append(call.Args, p.expr(0))
				if !p.accept(Punct, ",") {
					break
				}
			}
			p.expect(Punct, ")")
			x = call
		case t.Kind == Punct && t.Text == ".":
			p.next()
			x = &Select{P: t.Pos, X: x, Name: p.ident("a field name").Text}
		case t.Kind == Punct && t.Text == "[":
			p.next()
			idx := p.expr(0)
			p.expect(Punct, "]")
			x = &Index{P: t.Pos, X: x, Idx: idx}
		default:
			return x
		}
	}
}

func (p *parser) primary() Expr {
	t := p.next()
	switch t.Kind {
	case Int:
		v, err := strconv.ParseInt(t.Text, 10, 64)
		if err != nil {
			p.fail(t, "integer "+t.Text+" is too large")
		}
		return &IntLit{P: t.Pos, V: v}
	case String:
		return p.stringLit(t)
	case TokIdent:
		return &Ident{P: t.Pos, Name: t.Text}
	case Keyword:
		if t.Text == "true" || t.Text == "false" {
			return &BoolLit{P: t.Pos, V: t.Text == "true"}
		}
	case Punct:
		switch t.Text {
		case "(":
			e := p.expr(0)
			p.expect(Punct, ")")
			return e
		case "[":
			l := &ListLit{P: t.Pos}
			for !p.is(Punct, "]") {
				l.Items = append(l.Items, p.expr(0))
				if !p.accept(Punct, ",") {
					break
				}
			}
			p.expect(Punct, "]")
			return l
		case "{":
			return p.mapLit(t)
		}
	}
	p.i--
	p.fail(t, "expected an expression, found "+p.describe(t))
	return nil
}

func (p *parser) mapLit(open Token) Expr {
	m := &MapLit{P: open.Pos}
	for {
		p.skipNewlines()
		if p.accept(Punct, "}") {
			return m
		}
		var key Expr
		if k := p.peek(); k.Kind == TokIdent && p.toks[p.i+1].Text == ":" {
			p.next()
			key = &StringLit{P: k.Pos, Parts: []any{k.Text}}
		} else {
			key = p.expr(0)
		}
		p.expect(Punct, ":")
		m.Entries = append(m.Entries, MapEntry{Key: key, Value: p.expr(0)})
		if !p.accept(Punct, ",") && p.peek().Kind != Newline && !p.is(Punct, "}") {
			p.fail(p.peek(), "expected \",\" or \"}\", found "+p.describe(p.peek()))
		}
	}
}

// posAfter is where text that follows an opening quote at start ends.
func posAfter(start Pos, text string) Pos {
	pos := Pos{start.Line, start.Col + 1}
	for _, r := range text {
		if r == '\n' {
			pos = Pos{pos.Line + 1, 1}
		} else {
			pos.Col++
		}
	}
	return pos
}

func (p *parser) stringLit(t Token) Expr {
	s := &StringLit{P: t.Pos}
	raw := t.Text
	var lit strings.Builder
	flush := func() {
		s.Parts = append(s.Parts, lit.String())
		lit.Reset()
	}
	for i := 0; i < len(raw); i++ {
		switch {
		case raw[i] == '\\' && i+1 < len(raw):
			i++
			switch raw[i] {
			case 'n':
				lit.WriteByte('\n')
			case 't':
				lit.WriteByte('\t')
			case '"', '\\', '$':
				lit.WriteByte(raw[i])
			default:
				p.fail(t, `unknown escape "\`+string(raw[i])+`" in string`)
			}
		case strings.HasPrefix(raw[i:], "${"):
			end, err := skipInterpolation(raw, i+2, t.Pos)
			if err != nil {
				panic(err)
			}
			flush()
			e, err := parseExprAt(raw[i+2:end-1], posAfter(t.Pos, raw[:i+2]))
			if err != nil {
				panic(err)
			}
			s.Parts = append(s.Parts, e)
			i = end - 1
		default:
			lit.WriteByte(raw[i])
		}
	}
	flush()
	return s
}
