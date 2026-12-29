package csharp

import (
	"os"
	"path/filepath"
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
			if feature := emit.Missing("csharp", file); feature != "" {
				t.Skipf("%s is not supported yet", feature)
			}
			files, err := Emitter{}.Emit(file)
			if err != nil || len(files) != 1 {
				t.Fatal(len(files), err)
			}
			for name, got := range files {
				golden := filepath.Join(filepath.Dir(source), name)
				if os.Getenv("UPDATE_GOLDEN") != "" {
					if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(golden)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.EqualFold(name, testfiles.Base(filepath.Base(source))+".cs") || got != string(want) {
					t.Errorf("generated code differs from %s; rerun with UPDATE_GOLDEN=1 if the change is intended", golden)
				}
			}
		})
	}
}
