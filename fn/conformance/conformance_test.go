package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const seed = 1

func TestConformance(t *testing.T) {
	files, err := filepath.Glob("../../testdata/functions/*.proto")
	if err != nil || len(files) == 0 {
		t.Fatal("no test files", err)
	}
	for _, runner := range Runners() {
		t.Run(runner.Language(), func(t *testing.T) {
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
					}
				})
			}
		})
	}
}
