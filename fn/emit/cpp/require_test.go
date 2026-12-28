package cpp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func TestEveryRequireThrowsRequirementError(t *testing.T) {
	source := `package s.v1

function positive(n: int64) -> int64 {
  require n > 0, "not positive"
  n
}

function named(n: int64, s: string) -> int64 {
  require s != "", "empty " + s
  require n != 1, "one"
  positive(n)
}
`
	path := filepath.Join(t.TempDir(), "s.poly")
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
	files, err := Emitter{}.Emit(file)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if strings.Contains(content, "throw std::invalid_argument(") {
			t.Errorf("%s throws std::invalid_argument for a require", name)
		}
	}
}
