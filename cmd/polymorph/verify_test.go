package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const verified = `package sums.v1

host Rates {
  function rate(name: string) -> float64
}

function add(a: int64, b: int64) -> int64 { a + b }

function priced(name: string) -> float64 { rate(name) * 2.0 }
`

func write(t *testing.T, source string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sums.poly")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestVerifyRunsFunctionsAgainstCEL(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal(err)
		}
		t.Skip("python3 is not on the path")
	}
	var out strings.Builder
	if err := run([]string{"verify", "--lang", "go,python", write(t, verified)}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	for _, want := range []string{"skipped priced: it needs a host\n", "go: ", "python: ", " cases match\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
}

func TestVerifyProblems(t *testing.T) {
	hostOnly := "package sums.v1\n\nhost Rates {\n  function rate() -> float64\n}\n\nfunction priced() -> float64 { rate() }\n"
	for _, c := range []struct{ lang, source, want string }{
		{"cobol", verified, `unknown language "cobol"`},
		{"go", hostOnly, "no function to verify"},
		{"go", "function f() -> int64 { 1 + }", "sums.poly:1"},
	} {
		err := run([]string{"verify", "--lang", c.lang, write(t, c.source)}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.source, err, c.want)
		}
	}
	for _, args := range [][]string{{"verify"}, {"verify", "x.poly"}, {"verify", "--lang", "go"}} {
		if err := run(args, io.Discard); err == nil || !strings.HasPrefix(err.Error(), "usage:") {
			t.Errorf("%v: got %v", args, err)
		}
	}
}
