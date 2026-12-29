package golang

import (
	"go/build"
	"os"
	"path/filepath"
	"testing"

	"github.com/elaous/polymorph/fn/ir"
)

func TestFileNamesThatGoSkipsAreRejected(t *testing.T) {
	dir := t.TempDir()
	platforms := [][2]string{{"linux", "amd64"}, {"windows", "arm64"}, {"darwin", "arm64"}}
	for _, base := range []string{
		"x_test", "x_linux", "x_windows", "x_amd64", "x_js_wasm", "x_linux_test", "x_linux.v2", "x_test.v2", "x_linux_test.v2",
		"_x", ".x", "x", "linux", "test", "amd64", "x_unix", "x_tests", "linux_x", "x.test",
	} {
		file := base + ".go"
		if err := os.WriteFile(filepath.Join(dir, file), []byte("package x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		built := true
		for _, p := range platforms {
			context := build.Default
			context.GOOS, context.GOARCH = p[0], p[1]
			match, err := context.MatchFile(dir, file)
			if err != nil {
				t.Fatal(err)
			}
			built = built && match && !isTest(base)
		}
		_, err := Emitter{}.Emit(&ir.File{Source: base + ".poly", Name: base})
		if built != (err == nil) {
			t.Errorf("%s: built everywhere is %v, got error %v", file, built, err)
		}
	}
}

// isTest matches the files that only go test compiles.
func isTest(base string) bool {
	ok, _ := filepath.Match("*_test", base)
	return ok
}
