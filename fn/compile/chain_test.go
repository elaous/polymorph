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

// Allocated bytes grow with the work and do not depend on the machine.
func TestLongChainsLowerLinearly(t *testing.T) {
	allocated := func(n int) uint64 {
		terms := make([]string, n)
		for i := range terms {
			terms[i] = fmt.Sprintf("x != %d", i)
		}
		source := "package p.v1\nfunction f(x: int64) -> bool {\n  " + strings.Join(terms, " && ") + "\n}\n"
		path := filepath.Join(t.TempDir(), "p.poly")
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
	allocated(1)
	small, large := allocated(100), allocated(800)
	if ratio := float64(large) / float64(small); ratio > 16 {
		t.Errorf("8 times the terms allocated %.0f times as much", ratio)
	}
}
