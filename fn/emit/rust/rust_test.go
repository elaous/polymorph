package rust

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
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
		"rustfmt":       {"--edition", "2021", "--check"},
		"clippy-driver": {"--edition", "2021", "--crate-type", "lib", "--emit", "metadata", "-D", "warnings"},
	}
	for tool, args := range checks {
		t.Run(tool, func(t *testing.T) {
			t.Parallel()
			if _, err := exec.LookPath(tool); err != nil {
				t.Skipf("%s is not on the path", tool)
			}
			checked := sources
			if tool == "rustfmt" {
				checked = append(slices.Clone(sources), unskipped(t, sources)...)
			}
			for _, source := range checked {
				command := append(slices.Clone(args), source)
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

// unskipped copies the golden files without item skips, to test the layout.
func unskipped(t *testing.T, sources []string) []string {
	dir := t.TempDir()
	var copies []string
	for i, source := range sources {
		text, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, fmt.Sprintf("%d_%s", i, filepath.Base(source)))
		if err := os.WriteFile(path, []byte(unskip(string(text))), 0o644); err != nil {
			t.Fatal(err)
		}
		copies = append(copies, path)
	}
	return copies
}

// unskip removes the skips of items, except those of pattern tables.
func unskip(text string) string {
	lines := strings.Split(text, "\n")
	var out []string
	for n, line := range lines {
		table := strings.Contains(strings.Join(lines[n:min(n+3, len(lines))], " "), ": &[Atom]")
		if line != "#[rustfmt::skip]" || table {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
