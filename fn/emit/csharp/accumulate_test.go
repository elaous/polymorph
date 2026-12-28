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
	} {
		t.Run(name, func(t *testing.T) {
			result := "string"
			if name == "nestedBytes" {
				result = "bytes"
			}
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
			for _, code := range files {
				grows := strings.Contains(code, ".Append(") || strings.Contains(code, ".Write(")
				copies := strings.Contains(code, "acc + ") || strings.Contains(code, "acc : ") ||
					strings.Contains(code, "= acc;") || strings.Contains(code, "Concat(")
				if !grows || copies {
					t.Errorf("accumulator is copied:\n%s", code)
				}
			}
		})
	}
}
