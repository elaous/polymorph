package python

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
			if feature := emit.Missing("python", file); feature != "" {
				t.Skipf("%s is not supported yet", feature)
			}
			files, err := Emitter{}.Emit(file)
			if err != nil || len(files) != 1 {
				t.Fatal(len(files), err)
			}
			golden := testfiles.Base(source) + ".py"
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

// Golden files and examples are checked where the tools are installed.
func TestToolsAccept(t *testing.T) {
	required := os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1"
	run := func(t *testing.T, tool string, args ...string) {
		if _, err := exec.LookPath(tool); err != nil {
			if required {
				t.Fatal(err)
			}
			t.Skipf("%s is not on the path", tool)
		}
		if out, err := exec.Command(tool, args...).CombinedOutput(); err != nil {
			t.Errorf("%v\n%s", err, out)
		}
	}
	t.Run("ruff", func(t *testing.T) {
		run(t, "ruff", "check", "--isolated", "--no-cache", "--output-format", "concise", "../../../testdata", "../../../examples")
	})
	var dirs []string
	for _, pattern := range []string{"../../../testdata/*", "../../../examples/functions/*/python/*"} {
		found, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, found...)
	}
	for _, dir := range dirs {
		sources, err := filepath.Glob(dir + "/*.py")
		if err != nil {
			t.Fatal(err)
		}
		if len(sources) == 0 {
			continue
		}
		// Module names repeat between directories.
		t.Run("mypy "+dir[len("../../../"):], func(t *testing.T) {
			t.Parallel()
			run(t, "mypy", append([]string{"--strict", "--cache-dir", t.TempDir()}, sources...)...)
		})
	}
}
