package compile_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	fncompile "github.com/elaous/polymorph/fn/compile"
)

func TestLoweringErrorKeepsItsPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.poly")
	for source, want := range map[string]string{
		"package p\nfunction f(a: int64) -> bool {\n  100 / a > 0 || a == 0 }":            "p.poly:3:",
		"package p\nfunction f(a: int64) -> bool {\n  true &&\n  (100 / a > 0 || true) }": "p.poly:4:",
	} {
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := fncompile.Files([]string{path}, "go")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want %q", source, err, want)
		}
	}
}
