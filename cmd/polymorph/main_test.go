package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsUnknownExtension(t *testing.T) {
	err := run([]string{"eval", "setup.ts"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), ".polymorph") {
		t.Fatalf("got %v", err)
	}
}

func TestRunReportsFileAndPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.polymorph")
	if err := os.WriteFile(path, []byte("project \"p\"\nlet x = nope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"eval", path}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "bad.polymorph:2:9: nope is not defined") {
		t.Fatalf("got %v", err)
	}
}

func TestRunEvaluatesTheExample(t *testing.T) {
	if err := run([]string{"eval", "../../examples/shop.polymorph"}, io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAgainstTheCloudgearSchema(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.polymorph")
	bad := filepath.Join(dir, "bad.polymorph")
	if err := os.WriteFile(good, []byte("project \"p\"\ncache c {\n  provider = \"aws\"\n  size = \"small\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("project \"p\"\ncache c {\n  size = \"huge\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", good}, &out); err != nil {
		t.Fatalf("good file: %v\n%s", err, out.String())
	}
	out.Reset()
	err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", bad}, &out)
	if err == nil || !strings.Contains(err.Error(), "2 problem(s)") {
		t.Fatalf("got %v\n%s", err, out.String())
	}
	for _, want := range []string{"bad.polymorph:3:3: cache c: size must be one of micro, small, medium", "bad.polymorph:2:1: cache c: provider is required"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
}

func TestTheExampleMatchesTheSchema(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"check", "--schema", "../../testdata/cloudgear.binpb", "../../examples/shop.polymorph"}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}
