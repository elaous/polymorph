package conformance

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/internal/testfiles"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

const seed = 1

// These fail by design, or no generated input reaches success.
var alwaysFail = map[string][]string{
	"edges.proto": {"H"},
	"folded.poly": {"item_in_two_loops", "zero_divisor"},
}

func TestConformance(t *testing.T) {
	files, err := testfiles.Glob("../../testdata/functions/*")
	if err != nil || len(files) == 0 {
		t.Fatal("no test files", err)
	}
	strings, err := testfiles.Glob("../../testdata/strings/*")
	if err != nil || len(strings) == 0 {
		t.Fatal("no string test files", err)
	}
	records, err := testfiles.Glob("../../testdata/records/*")
	if err != nil || len(records) == 0 {
		t.Fatal("no record test files", err)
	}
	for _, runner := range Runners() {
		t.Run(runner.Language(), func(t *testing.T) {
			files := slices.Concat(files, strings, records)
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
					if feature := missing(t, file, runner.Language()); feature != "" {
						t.Skipf("%s is not supported yet", feature)
					}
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
						if n == 0 && !slices.Contains(alwaysFail[filepath.Base(file)], name) {
							t.Errorf("%s: every case fails", name)
						}
					}
				})
			}
		})
	}
}

func missing(t *testing.T, path, language string) ir.Feature {
	t.Helper()
	loaded, err := load.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := lower.File(loaded)
	if err != nil {
		t.Fatal(err)
	}
	return emit.Missing(language, file)
}
