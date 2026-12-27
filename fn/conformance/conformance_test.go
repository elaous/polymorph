package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elaous/polymorph/fn/internal/testfiles"
)

const seed = 1

func TestConformance(t *testing.T) {
	files, err := testfiles.Glob("../../testdata/functions/*")
	if err != nil || len(files) == 0 {
		t.Fatal("no test files", err)
	}
	restricted, err := testfiles.Glob("../../testdata/[sr][te]*/*")
	if err != nil || len(restricted) == 0 {
		t.Fatal("no string test files", err)
	}
	for _, runner := range Runners() {
		t.Run(runner.Language(), func(t *testing.T) {
			files := files
			if slices.Contains([]string{"go", "python", "typescript"}, runner.Language()) {
				files = slices.Concat(files, restricted)
			}
			for _, tool := range runner.Tools() {
				if _, err := exec.LookPath(tool); err != nil {
					if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
						t.Fatalf("%s is required: %v", tool, err)
					}
					t.Skipf("%s is not on the path", tool)
				}
			}
			for _, file := range files {
				t.Run(filepath.Base(file), func(t *testing.T) {
					t.Parallel()
					result, err := Check(file, runner, seed, t.TempDir())
					if err != nil {
						t.Fatal(err)
					}
					for i, m := range result.Mismatches {
						if i == 15 {
							t.Errorf("and %d more", len(result.Mismatches)-i)
							break
						}
						t.Error(m)
					}
					for name, n := range result.Succeeded {
						t.Logf("%s: %d cases succeed", name, n)
						if n == 0 && slices.Contains(restricted, file) {
							t.Errorf("%s: every case fails", name)
						}
					}
				})
			}
		})
	}
}
