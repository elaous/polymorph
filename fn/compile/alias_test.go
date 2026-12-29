package compile_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func TestChainedConditionsEmitLinearly(t *testing.T) {
	allocated := func(n int) uint64 {
		params := []string{"p0: bool"}
		var body strings.Builder
		body.WriteString("let v0 = p0\n")
		for i := 1; i < n; i++ {
			params = append(params, fmt.Sprintf("p%d: bool", i))
			fmt.Fprintf(&body, "let v%d = v%d || p%d\n", i, i-1, i)
		}
		fmt.Fprintf(&body, "v%d ? 1 : 2", n-1)
		path := filepath.Join(t.TempDir(), "p.poly")
		source := "package p.v1\nfunction f(" + strings.Join(params, ", ") + ") -> int64 {\n" + body.String() + "\n}\n"
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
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
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := emit.Translate("typescript", file); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	allocated(50)
	// Linear growth gives 4.
	if ratio := float64(allocated(400)) / float64(allocated(100)); ratio > 7 {
		t.Errorf("four times the conditions allocated %.0f times as much", ratio)
	}
}
