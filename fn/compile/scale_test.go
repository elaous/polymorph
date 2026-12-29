package compile_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	fncompile "github.com/elaous/polymorph/fn/compile"
	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

// Allocated bytes grow with the work and do not depend on the machine.
func TestCompileScalesLinearly(t *testing.T) {
	for name, function := range map[string]func(i int) string{
		"separate": func(i int) string {
			return fmt.Sprintf("function f%d(a: int64) -> int64 {\n  a + %d\n}\n", i, i)
		},
		"constants": func(i int) string {
			return fmt.Sprintf("const C%d = %d\nfunction f%d(a: int64) -> int64 {\n  a + C%d\n}\n", i, i, i, i)
		},
		"chain": func(i int) string {
			return fmt.Sprintf("function f%d(a: int64) -> int64 {\n  f%d(a)\n}\n", i, i+1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			allocated := func(n int) uint64 {
				var source strings.Builder
				source.WriteString("package p.v1\n")
				for i := range n {
					source.WriteString(function(i))
				}
				fmt.Fprintf(&source, "function f%d(a: int64) -> int64 {\n  a\n}\n", n)
				path := filepath.Join(t.TempDir(), "p.poly")
				if err := os.WriteFile(path, []byte(source.String()), 0o600); err != nil {
					t.Fatal(err)
				}
				var before, after runtime.MemStats
				runtime.ReadMemStats(&before)
				if _, err := fncompile.Files([]string{path}, emit.Languages()...); err != nil {
					t.Fatal(err)
				}
				runtime.ReadMemStats(&after)
				return after.TotalAlloc - before.TotalAlloc
			}
			allocated(1)
			small, large := allocated(100), allocated(800)
			if ratio := float64(large) / float64(small); ratio > 12 {
				t.Errorf("8 times the functions allocated %.0f times as much", ratio)
			}
		})
	}
}

func TestEmitScalesLinearly(t *testing.T) {
	lowered := func(n int) *ir.File {
		var source strings.Builder
		source.WriteString("package p.v1\n")
		for i := range n {
			fmt.Fprintf(&source, "function f%d(a: int64) -> (x: int64, y: int64) {\n  (x: a, y: a + %d)\n}\n", i, i)
		}
		path := filepath.Join(t.TempDir(), "p.poly")
		if err := os.WriteFile(path, []byte(source.String()), 0o600); err != nil {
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
	small, large := lowered(100), lowered(800)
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
		if ratio := float64(allocated(large)) / float64(allocated(small)); ratio > 12 {
			t.Errorf("%s: 8 times the functions allocated %.0f times as much", language, ratio)
		}
	}
}

// Each level doubles the time if a subtree is lowered twice.
func TestCompileNestingIsNotExponential(t *testing.T) {
	const depth = 40
	for name, nest := range map[string]func(e string, i int) string{
		"least": func(e string, _ int) string { return "math.least(x, x, " + e + ")" },
		"range": func(e string, _ int) string { return "[size(" + e + ".map(y, y + 1).map(z, 1 / z))]" },
		"step": func(e string, i int) string {
			return fmt.Sprintf("a.map(v%d, size(%s.map(w, 1 / w)))", i, e)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e, result := "a", "list<int64>"
			if name == "least" {
				e, result = "x", "float64"
			}
			for i := range depth {
				e = nest(e, i)
			}
			source := fmt.Sprintf("package p.v1\nfunction f(a: list<int64>, x: float64) -> %s {\n  %s\n}\n", result, e)
			path := filepath.Join(t.TempDir(), "p.poly")
			if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := fncompile.Files([]string{path}, "go"); err != nil {
				t.Fatal(err)
			}
		})
	}
}
