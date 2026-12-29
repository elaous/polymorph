package lower_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func TestContradictionsFoldInEitherOrder(t *testing.T) {
	for _, body := range []string{
		"size(s) > 0 && size(s) == 0",
		"size(s) == 0 && size(s) > 0",
	} {
		path := filepath.Join(t.TempDir(), "p.poly")
		source := "package p.v1\nfunction f(s: string) -> bool { " + body + " }\n"
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		file, err := lower.File(loaded)
		if err != nil {
			t.Fatal(err)
		}
		result := file.Functions[0].Body[0].(*ir.Return).Value
		if c, ok := result.(*ir.Const); !ok || c.Value != false {
			t.Errorf("%s: not folded to false", body)
		}
	}
}
