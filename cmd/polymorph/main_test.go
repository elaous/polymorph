package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsUnknownExtension(t *testing.T) {
	err := run([]string{"eval", "setup.ts"})
	if err == nil || !strings.Contains(err.Error(), ".polymorph") {
		t.Fatalf("got %v", err)
	}
}

func TestRunReportsFileAndPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.polymorph")
	if err := os.WriteFile(path, []byte("project \"p\"\nlet x = nope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"eval", path})
	if err == nil || !strings.Contains(err.Error(), "bad.polymorph:2:9: nope is not defined") {
		t.Fatalf("got %v", err)
	}
}

func TestRunEvaluatesTheExample(t *testing.T) {
	if err := run([]string{"eval", "../../examples/shop.polymorph"}); err != nil {
		t.Fatal(err)
	}
}
