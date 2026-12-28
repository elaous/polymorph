package golang

import (
	"strings"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
)

// library renders calls that cannot fail.
var library map[string]func(*body, *ir.Call) (string, int)

func init() {
	library = map[string]func(*body, *ir.Call) (string, int){
		ir.Sqrt:       floatMath("math.Sqrt"),
		ir.Abs:        abs,
		ir.Least:      builtin("min"),
		ir.Greatest:   builtin("max"),
		ir.StartsWith: stringsCall("HasPrefix"),
		ir.EndsWith:   stringsCall("HasSuffix"),
		ir.Contains:   stringsCall("Contains"),
		ir.Split:      stringsCall("Split"),
		ir.Strip:      stringsCall("Trim"),
		ir.Matches:    matches,
		ir.Rstrip:     stringsCall("TrimRight"),
		ir.Replace:    replaceAll,
		ir.LowerASCII: helperCall("lowerASCII"),
	}
}

func stringsCall(name string) func(*body, *ir.Call) (string, int) {
	return func(b *body, c *ir.Call) (string, int) {
		b.imports["strings"] = true
		x := b.expr(c.Args[0])
		return "strings." + name + "(" + x + ", " + b.expr(c.Args[1]) + ")", precAtom
	}
}

func replaceAll(b *body, c *ir.Call) (string, int) {
	b.imports["strings"] = true
	return "strings.ReplaceAll(" + b.args(c) + ")", precAtom
}

func helperCall(name string) func(*body, *ir.Call) (string, int) {
	return func(b *body, c *ir.Call) (string, int) {
		return b.helper(name) + "(" + b.args(c) + ")", precAtom
	}
}

func matches(b *body, c *ir.Call) (string, int) {
	return b.patterns[emit.PatternOf(c)] + ".MatchString(" + b.expr(c.Args[0]) + ")", precAtom
}

func floatMath(name string) func(*body, *ir.Call) (string, int) {
	return func(b *body, c *ir.Call) (string, int) {
		b.imports["math"] = true
		x := b.expr(c.Args[0])
		if c.T.Kind == ir.Float32 {
			return "float32(" + name + "(float64(" + x + ")))", precAtom
		}
		return name + "(" + x + ")", precAtom
	}
}

func abs(b *body, c *ir.Call) (string, int) {
	if c.T.Kind.Float() {
		return floatMath("math.Abs")(b, c)
	}
	x := b.typed(c.Args[0])
	if _, ok := c.Args[0].(*ir.Ref); !ok {
		name := b.names.Unique("v")
		b.line("%s := %s", name, x)
		x = name
	}
	return "max(" + x + ", -" + x + ")", precAtom
}

func builtin(name string) func(*body, *ir.Call) (string, int) {
	return func(b *body, c *ir.Call) (string, int) {
		return name + "(" + b.args(c) + ")", precAtom
	}
}

// args types the first argument when every one is a constant.
func (b *body) args(c *ir.Call) string {
	constant := true
	for _, a := range c.Args {
		_, ok := a.(*ir.Const)
		constant = constant && ok
	}
	out := make([]string, len(c.Args))
	for i, a := range c.Args {
		if i == 0 && constant {
			out[i] = b.typed(a)
		} else {
			out[i] = b.expr(a)
		}
	}
	return strings.Join(out, ", ")
}

func failingCall(b *body, c *ir.Call) string {
	switch c.Func {
	case ir.Abs:
		return b.helper("absInt") + "(" + b.inferred(c.Args[0]) + ")"
	case ir.Least:
		return b.helper("least") + "(" + b.args(c) + ")"
	}
	return b.helper("greatest") + "(" + b.args(c) + ")"
}
