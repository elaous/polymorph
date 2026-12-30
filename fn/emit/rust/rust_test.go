package rust

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
			if feature := emit.Missing("rust", file); feature != "" {
				t.Skipf("%s is not supported yet", feature)
			}
			files, err := Emitter{}.Emit(file)
			if err != nil || len(files) != 1 {
				t.Fatal(len(files), err)
			}
			golden := testfiles.Base(source) + ".rs"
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

// Golden files are checked where the Rust tools are installed.
func TestToolsAccept(t *testing.T) {
	sources, err := filepath.Glob("../../../testdata/*/*.rs")
	if err != nil || len(sources) == 0 {
		t.Fatal("no golden files", err)
	}
	checks := map[string][]string{
		"rustfmt":       {"--check"},
		"clippy-driver": {"--crate-type", "lib", "--emit", "metadata", "-D", "warnings"},
	}
	for tool, args := range checks {
		for _, edition := range editions {
			t.Run(tool+"_"+edition, func(t *testing.T) {
				t.Parallel()
				if _, err := exec.LookPath(tool); err != nil {
					t.Skipf("%s is not on the path", tool)
				}
				for _, source := range sources {
					command := append(slices.Clone(args), "--edition", edition, source)
					if tool == "clippy-driver" {
						command = append(command, "--out-dir", t.TempDir())
					}
					if out, err := exec.Command(tool, command...).CombinedOutput(); err != nil {
						t.Errorf("%s: %v\n%s", source, err, out)
					}
				}
			})
		}
	}
}
