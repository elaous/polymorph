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
)

// Allocated bytes grow with the work and do not depend on the machine.
func TestCompileScalesLinearly(t *testing.T) {
	for name, function := range map[string]func(i int) string{
		"separate": func(i int) string {
			return fmt.Sprintf("function f%d(a: int64) -> int64 {\n  a + %d\n}\n", i, i)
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
