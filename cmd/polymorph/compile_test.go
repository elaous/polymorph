package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileWritesEachLanguage(t *testing.T) {
	out := t.TempDir()
	if err := run([]string{"compile", "--lang", "go", "--out", out, "../../testdata/functions/vector.proto"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "go", "vectorv1", "vector.go")); err != nil {
		t.Fatal(err)
	}
}

func TestCompileWritesNothingOnAProblem(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "bad.proto")
	source := `syntax = "proto3";
import "polymorph/v1/function.proto";
service S {
  rpc F(M) returns (M) { option (polymorph.v1.function) = { body: "value + 1" }; }
  rpc G(M) returns (M) { option (polymorph.v1.function) = { body: "value + 1.0" }; }
}
message M { int64 value = 1; }
`
	if err := os.WriteFile(bad, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ lang, file, want string }{
		{"go", bad, "bad.proto:5:3: G: body:1:"},
		{"go,rust", "../../testdata/functions/vector.proto", "the rust backend is not implemented"},
		{"go,cobol", "../../testdata/functions/vector.proto", `unknown language "cobol"`},
	} {
		out := filepath.Join(t.TempDir(), "gen")
		err := run([]string{"compile", "--lang", c.lang, "--out", out, c.file}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", c.lang, err)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s: something was written", c.lang)
		}
	}
}

func TestCompileNeedsItsFlags(t *testing.T) {
	for _, args := range [][]string{{"compile"}, {"compile", "x.proto"}, {"compile", "--lang", "go", "x.proto"}} {
		if err := run(args, io.Discard); err == nil || !strings.HasPrefix(err.Error(), "usage:") {
			t.Errorf("%v: got %v", args, err)
		}
	}
}
