package compile_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

// Allocated bytes show work that doubles with each term.
func TestLongExpressionsEmitPolynomially(t *testing.T) {
	join := func(n int, op string, term func(i int) string) string {
		terms := make([]string, n)
		for i := range terms {
			terms[i] = term(i)
		}
		return strings.Join(terms, op)
	}
	plus := func(kind string) func(n int) string {
		return func(n int) string {
			params := join(n, ", ", func(i int) string { return fmt.Sprintf("a%d: %s", i, kind) })
			sum := join(n, " + ", func(i int) string { return fmt.Sprintf("a%d", i) })
			return fmt.Sprintf("function f(%s) -> %s { %s }", params, kind, sum)
		}
	}
	// A repeated operand leaves the rebuilt chain left-deep.
	logical := func(first, op, test string) func(n int) string {
		return func(n int) string {
			terms := join(n, op, func(i int) string { return fmt.Sprintf("x %s %d", test, i) })
			return "function f(x: int64) -> bool { " + first + op + terms + " }"
		}
	}
	// nested wraps a seed once per term; %s in kind is the parameter type.
	nested := func(kind, seed string, wrap func(string) string) func(n int) string {
		return func(n int) string {
			body := seed
			for range n {
				body = wrap(body)
			}
			param := kind
			switch {
			case strings.HasPrefix(seed, "a == a"), strings.HasPrefix(seed, "a == 0.0"):
				param = "float64"
			case strings.HasPrefix(seed, "a == b"):
				param = "int64"
			case strings.HasPrefix(seed, "a < b"):
				param = "string"
			}
			b := param
			if strings.Contains(wrap(""), ") == b") {
				b = "bool"
			}
			return fmt.Sprintf("function f(a: %s, b: %s) -> %s { %s }", param, b, kind, body)
		}
	}
	for name, source := range map[string]func(n int) string{
		"float sum":  plus("float64"),
		"int sum":    plus("int64"),
		"string sum": plus("string"),
		"or":         logical("x == 0", " || ", "=="),
		"and":        logical("x != 0", " && ", "!="),
		"mixed": func(n int) string {
			terms := join(n, " || ", func(i int) string { return fmt.Sprintf("x == %d && y != %d", i, i) })
			return "function f(x: int64, y: int64) -> bool { x == 0 && y != 0 || " + terms + " }"
		},
		"right sum":        nested("int64", "a", func(x string) string { return "a + (" + x + ")" }),
		"float equality":   nested("bool", "a == a", func(x string) string { return "(" + x + ") == b" }),
		"float self order": nested("float64", "a", func(x string) string { return "a < (" + x + ") ? a : b" }),
		"float order":      nested("float64", "a", func(x string) string { return "(" + x + ") < a ? a : b * 2.0" }),
		"conditional":      nested("int64", "a", func(x string) string { return "a > 0 ? (" + x + ") : b" }),
		"condition":        nested("bool", "a == 0.0", func(x string) string { return "(" + x + ") ? a < b : b < a" }),
		"negation":         nested("bool", "a == b", func(x string) string { return "!((" + x + ") && a != b)" }),
		"calls":            nested("int64", "a", func(x string) string { return "math.greatest(math.abs(" + x + "), b)" }),
		"index":            nested("int64", "a", func(x string) string { return "[a, b][" + x + "]" }),
		"concat":           nested("string", "a", func(x string) string { return "(" + x + ") + b" }),
		"string order":     nested("bool", "a < b", func(x string) string { return "(" + x + ") != (a < b)" }),
		"list concat":      nested("list<int64>", "a", func(x string) string { return "(" + x + ") + b" }),
	} {
		t.Run(name, func(t *testing.T) {
			lowered := func(n int) *ir.File {
				path := filepath.Join(t.TempDir(), "p.poly")
				if err := os.WriteFile(path, []byte("package p.v1\n"+source(n)+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				loaded, err := load.Load(path)
				if err != nil {
					t.Fatal(err)
				}
				file, err := lower.File(loaded)
				if err != nil {
					t.Fatal(err)
				}
				return file
			}
			small, large := lowered(9), lowered(18)
			for _, language := range emit.Languages() {
				allocated := func(file *ir.File) uint64 {
					var before, after runtime.MemStats
					runtime.ReadMemStats(&before)
					if _, err := emit.Translate(language, file); err != nil {
						t.Fatal(err)
					}
					runtime.ReadMemStats(&after)
					return after.TotalAlloc - before.TotalAlloc
				}
				allocated(small)
				// Cubic growth gives 8.
				if ratio := float64(allocated(large)) / float64(allocated(small)); ratio > 9 {
					t.Errorf("%s: twice the terms allocated %.0f times as much", language, ratio)
				}
			}
		})
	}
}
