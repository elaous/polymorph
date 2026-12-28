package cpp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func TestDeepCallsEmitQuickly(t *testing.T) {
	var source strings.Builder
	source.WriteString("package deep.v1\n\nfunction f0(x: int64) -> bool {\n  x > 0\n}\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&source, "\nfunction f%d(x: int64) -> bool {\n  x > 0 ? f%d(x) : f%d(1)\n}\n", i, i-1, i-1)
	}
	path := filepath.Join(t.TempDir(), "deep.poly")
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
	done := make(chan error, 1)
	go func() {
		_, err := Emitter{}.Emit(file)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("takes exponential time")
	}
}
