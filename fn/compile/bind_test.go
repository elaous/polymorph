package compile_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

// Allocated bytes show work that doubles with each binding.
func TestChainedBindsLowerPolynomially(t *testing.T) {
	allocated := func(n int) uint64 {
		var body strings.Builder
		body.WriteString("cel.bind(v1, x + 1, ")
		for i := 2; i <= n; i++ {
			fmt.Fprintf(&body, "cel.bind(v%d, v%d + 1, ", i, i-1)
		}
		fmt.Fprintf(&body, "v%d%s", n, strings.Repeat(")", n))
		path := filepath.Join(t.TempDir(), "p.poly")
		source := "package p.v1\nfunction f(x: int64) -> int64 { " + body.String() + " }\n"
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := lower.File(loaded); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	allocated(8)
	// Cubic growth gives 8.
	if ratio := float64(allocated(16)) / float64(allocated(8)); ratio > 9 {
		t.Errorf("twice the bindings allocated %.0f times as much", ratio)
	}
}
