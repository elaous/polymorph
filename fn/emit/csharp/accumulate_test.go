package csharp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func TestAccumulatorShapesGrowInPlace(t *testing.T) {
	for name, body := range map[string]string{
		"nested":      `reduce(xs, x, acc, '', reduce(xs, y, inner, acc, inner + x + y))`,
		"seeded":      `reduce(xs, x, acc, '', reduce(xs, y, inner, acc + ',', inner + y) + ';')`,
		"bound":       `reduce(xs, x, acc, '', cel.bind(y, x + x, y == '' ? acc : acc + y))`,
		"suffixed":    `reduce(xs, x, acc, '', (x == '' ? acc : acc + x) + ';')`,
		"failingPart": `reduce(bs, x, acc, '', acc + string(x) + (x == b'' ? 'a' : string(x)))`,
		"failingThen": `reduce(bs, x, acc, '', (x == b'' ? acc : acc + string(x)) + ';')`,
		"nestedBound": `reduce(xs, x, acc, '', cel.bind(y, x, y == '' ? acc : reduce(xs, z, in2, acc, in2 + z)))`,
		"nestedBytes": `reduce(bs, x, acc, b'', reduce(bs, y, inner, acc, inner + x + y))`,
		"keptBranch":  `reduce(xs, x, acc, '', x == '' ? (bs[0] == b'' ? acc : acc) : acc + x)`,
		"boundCond":   `reduce(xs, x, acc, '', cel.bind(a, acc + x, x == '' ? a : a + ';'))`,
		"nestedCond":  `reduce(xs, x, acc, '', cel.bind(t, reduce(xs, y, inner, acc, inner + y), x == '' ? t : t + ';'))`,
		"failingBind": `reduce(bs, x, acc, '', cel.bind(a, acc + string(x), x == b'' ? a : a + string(x)))`,
	} {
		t.Run(name, func(t *testing.T) {
			result := "string"
			if name == "nestedBytes" {
				result = "bytes"
			}
			code := emitted(t, result, body)
			grows := strings.Contains(code, ".Append(") || strings.Contains(code, ".Write(")
			copies := strings.Contains(code, "acc + ") || strings.Contains(code, "acc : ") ||
				strings.Contains(code, "= acc;") || strings.Contains(code, "Concat(")
			if !grows || copies {
				t.Errorf("accumulator is copied:\n%s", code)
			}
		})
	}
}

// An inner loop needs a builder when the outer loop reads.
func TestInnerLoopGrowsWhenOuterReads(t *testing.T) {
	for name, body := range map[string]string{
		"startsWith": `reduce(xs, x, acc, '', acc.startsWith('#') ? acc : reduce(xs, y, inner, acc, inner + y))`,
		"sized":      `reduce(xs, x, acc, '', cel.bind(n, size(acc), reduce(xs, y, inner, acc, inner + y + (n > 9 ? '!' : ''))))`,
		"siblings":   `reduce(xs, x, acc, '', size(acc) > 9 ? reduce(xs, y, a, acc, a + y) : reduce(xs, z, b, acc, b + z))`,
	} {
		t.Run(name, func(t *testing.T) {
			code := emitted(t, "string", body)
			if strings.Contains(code, "acc += ") || !strings.Contains(code, ".Append(") {
				t.Errorf("accumulator is copied:\n%s", code)
			}
		})
	}
}

func emitted(t *testing.T, result, body string) string {
	t.Helper()
	source := "package a.v1\nfunction f(xs: list<string>, bs: list<bytes>) -> " +
		result + " {\n  " + body + "\n}\n"
	path := filepath.Join(t.TempDir(), "a.poly")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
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
	files, err := Emitter{}.Emit(file)
	if err != nil {
		t.Fatal(err)
	}
	return files["A.cs"]
}

func TestAccumulatorsThatAreReadGrowInPlace(t *testing.T) {
	for name, c := range map[string]struct{ result, body string }{
		"separator": {"string", `reduce(xs, x, acc, '', acc == '' ? x : acc + ',' + x)`},
		"sizeZero":  {"string", `reduce(xs, x, acc, '', size(acc) == 0 ? x : acc + ',' + x)`},
		"ternary":   {"string", `reduce(xs, x, acc, '', acc + (size(acc) > 0 ? ',' : '') + x)`},
		"wrapped":   {"string", `reduce(xs, x, acc, '', acc + x + (size(acc) > 8 ? '!' : ''))`},
		"affixes":   {"string", `reduce(xs, x, acc, '', acc.endsWith(';') || acc.startsWith('#') ? acc + x : acc + ';')`},
		"oneBranch": {"string", `reduce(xs, x, acc, '', cel.bind(a, acc + x + '!', x == '' ? acc + 'q' : a + ';'))`},
		"boundSep":  {"string", `reduce(xs, x, acc, '', cel.bind(y, x + x, acc == '' ? y : acc + ',' + y))`},
		"bytesRead": {"bytes", `reduce(bs, x, acc, b'', size(acc) > 3 && acc != x ? acc + acc + x : acc + x)`},
	} {
		t.Run(name, func(t *testing.T) {
			code := emitted(t, c.result, c.body)
			grows := strings.Contains(code, ".Append(") || strings.Contains(code, ".Write(")
			copies := strings.Contains(code, "acc + ") || strings.Contains(code, "acc += ") ||
				strings.Contains(code, "acc = x;") || strings.Contains(code, "Concat(") ||
				strings.Contains(code, "CodePointCount(acc) >") && strings.Contains(code, "acc = acc")
			if !grows || copies {
				t.Errorf("accumulator is copied:\n%s", code)
			}
		})
	}
}

func TestListValueReadingARenamedAccumulator(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.poly")
	source := `package a.v1
function f(xs: list<string>) -> string {
  reduce(xs, x, acc, '', reduce(xs, y, inner, acc, inner + [inner, y][1]))
}
`
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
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
	if _, err := (Emitter{}).Emit(file); err != nil {
		t.Fatal(err)
	}
}

func TestAccumulatorsThatAreComparedOrMeasuredGrowInPlace(t *testing.T) {
	for name, c := range map[string]struct{ result, body string }{
		"equal":      {"string", `reduce(xs, x, acc, '', acc == 'stop' ? acc + x : acc + ';')`},
		"unequal":    {"string", `reduce(xs, x, acc, '', x + 'a' != acc ? acc + x : acc + ';')`},
		"grownSize":  {"string", `reduce(xs, x, acc, '', size(acc + ',' + x) > 80 ? acc : acc + ',' + x)`},
		"boundSize":  {"string", `reduce(xs, x, acc, '', cel.bind(a, acc + x, size(a) > 80 ? acc : a))`},
		"bytesSize":  {"bytes", `reduce(bs, x, acc, b'', size(acc + b',' + x) > 80 ? acc : acc + b',' + x)`},
		"bytesBound": {"bytes", `reduce(bs, x, acc, b'', cel.bind(a, acc + x, size(a) <= 80 ? a : acc))`},
	} {
		t.Run(name, func(t *testing.T) {
			code := emitted(t, c.result, c.body)
			grows := strings.Contains(code, ".Append(") || strings.Contains(code, ".Write(")
			copies := strings.Contains(code, "acc + ") || strings.Contains(code, "acc += ") ||
				strings.Contains(code, "Concat(")
			if !grows || copies {
				t.Errorf("accumulator is copied:\n%s", code)
			}
		})
	}
}

func TestPartlyUsedInnerReduceAppendsOnlyItsSuffix(t *testing.T) {
	for name, c := range map[string]struct{ result, body string }{
		"oneBranch": {"string", `reduce(xs, x, acc, '', cel.bind(t, reduce(xs, y, inner, acc, inner + y), x == '' ? acc : t))`},
		"suffixed":  {"string", `reduce(xs, x, acc, '', cel.bind(t, reduce(xs, y, inner, acc + ',', inner + y), x == '' ? acc + ';' : t + '.'))`},
		"sized":     {"string", `reduce(xs, x, acc, '', cel.bind(t, reduce(xs, y, inner, acc, inner + y), size(t) > 80 ? acc : t))`},
		"bytes":     {"bytes", `reduce(bs, x, acc, b'', cel.bind(t, reduce(bs, y, inner, acc, inner + y), x == b'' ? acc : t))`},
	} {
		t.Run(name, func(t *testing.T) {
			code := emitted(t, c.result, c.body)
			if strings.Contains(code, "= acc;") || strings.Contains(code, "(acc);\n            foreach") ||
				strings.Contains(code, "acc + ") || strings.Contains(code, "acc += ") || strings.Contains(code, "Concat(") {
				t.Errorf("accumulator is copied:\n%s", code)
			}
		})
	}
}

func TestAccumulatorsThatAreSearchedGrowInPlace(t *testing.T) {
	for name, body := range map[string]string{
		"containsConstant": `reduce(xs, x, acc, '', acc.contains('#') ? acc + x : acc + ';')`,
		"containsItem":     `reduce(xs, x, acc, '', acc.contains(x) ? acc : acc + x)`,
		"matches":          `reduce(xs, x, acc, '', acc.matches('^[a-z]*$') ? acc + x : acc + ';')`,
		"split":            `reduce(xs, x, acc, '', size(acc.split(',')) > 3 ? acc : acc + ',' + x)`,
		"replace":          `reduce(xs, x, acc, '', size(acc.replace('aa', 'b')) > 3 ? acc + ';' : acc + x)`,
		"strip":            `reduce(xs, x, acc, '', size(acc.strip(' ')) > 3 ? acc + ';' : acc + x)`,
		"rstrip":           `reduce(xs, x, acc, '', size(acc.rstrip(' ')) > 3 ? acc + ';' : acc + x)`,
		"lowerSize":        `reduce(xs, x, acc, '', size(acc.lowerAscii()) > 3 ? acc + ';' : acc + x)`,
		"lowerEquals":      `reduce(xs, x, acc, '', acc.lowerAscii() == x ? acc + ';' : acc + x)`,
		"lowerContains":    `reduce(xs, x, acc, '', acc.lowerAscii().contains(x) ? acc : acc + x)`,
		"lowerEnds":        `reduce(xs, x, acc, '', acc.lowerAscii().endsWith(x) ? acc : acc + x)`,
	} {
		t.Run(name, func(t *testing.T) {
			code := emitted(t, "string", body)
			copies := strings.Contains(code, "acc + ") || strings.Contains(code, "acc += ")
			if !strings.Contains(code, ".Append(") || copies {
				t.Errorf("accumulator is copied:\n%s", code)
			}
		})
	}
}

func TestTwiceLoweredAccumulatorIsNotStale(t *testing.T) {
	code := emitted(t, "string", `reduce(xs, x, acc, '', size(acc.lowerAscii().lowerAscii()) > 3 ? acc + 'a' : acc + x)`)
	if strings.Contains(code, "acc += ") || strings.Contains(code, "LowerAscii(acc))) >") {
		t.Errorf("accumulator is copied:\n%s", code)
	}
}

func TestNeedleBoundInTheLoopIsSearched(t *testing.T) {
	code := emitted(t, "string", `reduce(xs, x, acc, '', cel.bind(n, x + 'a', acc.contains(n) ? acc + 'b' : acc + n))`)
	if strings.Contains(code, "acc.Contains") {
		t.Errorf("accumulator is copied:\n%s", code)
	}
}

func TestCandidateContentIsReadWithoutJoining(t *testing.T) {
	for name, c := range map[string]struct{ result, test string }{
		"equal":       {"string", `a == x`},
		"unequal":     {"string", `x != a`},
		"ordered":     {"string", `a < x`},
		"contains":    {"string", `a.contains('#')`},
		"containsAny": {"string", `a.contains(x)`},
		"starts":      {"string", `a.startsWith(x)`},
		"ends":        {"string", `a.endsWith(x)`},
		"matches":     {"string", `a.matches('^[a-z]*$')`},
		"split":       {"string", `size(a.split(',')) > 3`},
		"replace":     {"string", `size(a.replace('a', 'bb')) > 3`},
		"strip":       {"string", `size(a.strip(' ')) > 3`},
		"lowered":     {"string", `a.lowerAscii() == x || a.lowerAscii().contains(x) || size(a.lowerAscii()) > 80`},
		"both":        {"string", `acc.contains(x) || a.contains(x)`},
		"bytes":       {"bytes", `a == x || a < x || x != a`},
	} {
		t.Run(name, func(t *testing.T) {
			list, empty := "xs", "''"
			if c.result == "bytes" {
				list, empty = "bs", "b''"
			}
			body := "reduce(" + list + ", x, acc, " + empty + ", cel.bind(a, acc + x, " + c.test + " ? acc : a))"
			code := emitted(t, c.result, body)
			copies := strings.Contains(code, "acc + ") || strings.Contains(code, "acc += ") || strings.Contains(code, "Concat(acc")
			if !strings.Contains(code, "Builder.Append(") && !strings.Contains(code, "Buffer.Write(") || copies {
				t.Errorf("accumulator is copied:\n%s", code)
			}
		})
	}
}

func TestMeasuredCandidatePlusPartIsNotJoined(t *testing.T) {
	code := emitted(t, "string", `reduce(xs, x, acc, '', cel.bind(a, acc + x, size(a + x) > 3 ? acc : a))`)
	if strings.Contains(code, "acc + ") || strings.Contains(code, "acc += ") {
		t.Errorf("accumulator is copied:\n%s", code)
	}
}

func TestComparedAccumulatorsEmitTheSameEachTime(t *testing.T) {
	body := `reduce(bs, p, acc, b'', acc + reduce(bs, z, inner, b'', acc + p == inner + z ? inner : inner + z))`
	first := emitted(t, "bytes", body)
	for range 40 {
		if emitted(t, "bytes", body) != first {
			t.Fatal("output differs between runs")
		}
	}
}
