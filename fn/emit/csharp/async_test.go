package csharp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func TestAsyncSuffixClashIsRejected(t *testing.T) {
	source := "package s.v1\n\nhost Sink {\n  function put(data: string) -> bool\n}\n\n" +
		"function send(a: string) -> bool {\n  put(a)\n}\n\nfunction send_async(a: string) -> bool {\n  a == \"\"\n}\n"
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
	_, err = Emitter{}.Emit(file)
	if err == nil || !strings.Contains(err.Error(), "send_async") {
		t.Errorf("got %v", err)
	}
}
