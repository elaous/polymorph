package typescript

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/internal/testfiles"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func TestGoldenFiles(t *testing.T) {
	sources, err := testfiles.Glob("../../../testdata/*/*")
	if err != nil || len(sources) == 0 {
		t.Fatal("no test files", err)
	}
	for _, source := range sources {
		t.Run(filepath.Base(source), func(t *testing.T) {
			t.Parallel()
			loaded, err := load.Load(source)
			if err != nil {
				t.Fatal(err)
			}
			file, err := lower.File(loaded)
			if err != nil {
				t.Fatal(err)
			}
			if feature := emit.Missing("typescript", file); feature != "" {
				t.Skipf("%s is not supported yet", feature)
			}
			files, err := Emitter{}.Emit(file)
			if err != nil || len(files) != 1 {
				t.Fatal(len(files), err)
			}
			golden := testfiles.Base(source) + ".ts"
			for _, got := range files {
				if os.Getenv("UPDATE_GOLDEN") != "" {
					if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatal(err)
				}
				if got != string(want) {
					t.Errorf("generated code differs from %s; rerun with UPDATE_GOLDEN=1 if the change is intended", golden)
				}
			}
		})
	}
}

func TestGoldenFilesPassIndexedAccessCheck(t *testing.T) {
	if _, err := exec.LookPath("tsc"); err != nil {
		t.Skip("tsc is not on the path")
	}
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "*", "*.ts"))
	for i := range files {
		files[i], _ = filepath.Abs(files[i])
	}
	if err != nil || len(files) == 0 {
		t.Fatal("no golden files", err)
	}
	args := append([]string{"--noEmit", "--strict", "--noUncheckedIndexedAccess", "--target", "es2022", "--lib", "es2022,dom", "--module", "esnext", "--moduleResolution", "bundler"}, files...)
	cmd := exec.Command("tsc", args...)
	cmd.Dir = t.TempDir()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestRegexUsesNamedEscapes(t *testing.T) {
	if got, want := regex("[\t\n\v\f\r/\u00a0]"), "/^[\\t\\n\\v\\f\\r\\/\\u{a0}]$/u"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
