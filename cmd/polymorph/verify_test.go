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

function priced(name: string) -> float64 { rate(name) }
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
		{"go,go", verified, `language "go" is named twice`},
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

func TestVerifyNamesWhatItSkips(t *testing.T) {
	source := `package sums.v1

host Rates {
  function rate(a: int64) -> int64
}

private function twice(a: int64) -> int64 { a * 2 }

function via() -> int64 {
  let a = twice(1)
  rate(a)
}

function one() -> int64 { 1 }
`
	var out strings.Builder
	err := run([]string{"verify", "--lang", "go", write(t, source)}, &out)
	if err != nil {
		t.Fatal(err, out.String())
	}
	if want := "go: skipped twice: no checked function calls it\n"; !strings.Contains(out.String(), want) {
		t.Errorf("no %q in:\n%s", want, out.String())
	}
}

func TestVerifyAllowsAnyFileName(t *testing.T) {
	source := "function add(a: int64) -> int64 { a }\n"
	languages := map[string]string{"go": "go", "python": "python3", "typescript": "tsc", "rust": "rustc"}
	for language, tool := range languages {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
				t.Fatal(err)
			}
			continue
		}
		for _, name := range []string{"driver", "functions", "main", "driver.v1:x", "functions.v1:x"} {
			// "package:file" sets the package; else the file name is tried.
			file, pkg := name, "sums.v1"
			if before, after, found := strings.Cut(name, ":"); found {
				pkg, file = before, after
			}
			file += ".poly"
			path := filepath.Join(t.TempDir(), file)
			if err := os.WriteFile(path, []byte("package "+pkg+"\n\n"+source), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := run([]string{"verify", "--lang", language, path}, io.Discard); err != nil {
				t.Errorf("%s in %s: %v", file, language, err)
			}
		}
	}
}

func TestVerifyChecksBlocks(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal(err)
		}
		t.Skip("python3 is not on the path")
	}
	// Floor division differs from CEL for negative numbers.
	source := `package sums.v1

function halve(n: int64) -> int64 {
  native python {
    return n // 2
  }
  n / 2
}
`
	var out strings.Builder
	err := run([]string{"verify", "--lang", "python", write(t, source)}, &out)
	if err == nil || !strings.Contains(err.Error(), "differs from cel-go in python") {
		t.Fatal(err, out.String())
	}
	for _, want := range []string{"python: halve: ", "input: n=-", " cases differ\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
}

// Host implementations are not built, so their imports cannot matter.
func TestVerifyLeavesHostBlocksOut(t *testing.T) {
	for _, tool := range []string{"tsc", "node"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
				t.Fatal(err)
			}
			t.Skip(err)
		}
	}
	source := `package sums.v1

host Shout {
  native go imports {
    import "example.com/missing/sdk"
  }
  native typescript imports {
    import { missing } from "missing-sdk";
  }

  function shout(s: string) -> string {
    native go {
      return sdk.Shout(s), nil
    }
    native typescript {
      return missing(s);
    }
  }
}

function one() -> int64 { 1 }
`
	var out strings.Builder
	if err := run([]string{"verify", "--lang", "go,typescript", write(t, source)}, &out); err != nil {
		t.Fatal(err, out.String())
	}
}

func TestVerifyNamesPrivateBlocksItCannotRun(t *testing.T) {
	source := `package sums.v1

private function half(n: int64) -> int64 {
  native go {
    return 999
  }
  n / 2
}

function halves(n: int64) -> int64 {
  native go {
    return n / 2
  }
  half(n)
}
`
	var out strings.Builder
	if err := run([]string{"verify", "--lang", "go", write(t, source)}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	if want := "go: skipped half: no checked function calls it\n"; !strings.Contains(out.String(), want) {
		t.Errorf("no %q in:\n%s", want, out.String())
	}
}

func TestVerifyGivesPythonBlocksNumPyInputs(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal(err)
		}
		t.Skip("python3 is not on the path")
	}
	installed := exec.Command("python3", "-c", `import sys, numpy; sys.exit(int(numpy.__version__.split(".")[0]) < 2)`).Run() == nil
	// Each block is right for Python integers and wrong for NumPy ones.
	for _, c := range []struct{ source, want string }{
		{`
function doubled(a: list<int32>) -> list<int64> {
  native python {
    return [int(x * 2) for x in a]
  }
  a.map(x, int64(x) * 2)
}
`, "doubled: with NumPy inputs: gives"},
		{`
struct Raw {
  data: bytes
}

function hex_length(r: Raw) -> int64 {
  native python {
    return len(r.data.hex()) // 2
  }
  int64(size(r.data))
}
`, `hex_length: with NumPy inputs: failed with "AttributeError`},
		{`
function last_of(a: list<int32>) -> int32 {
  native python {
    return a[-1] if len(a) else 0
  }
  reduce(a, x, acc, int32(0), x)
}
`, `last_of: with NumPy inputs: failed with "TypeError`},
	} {
		var out strings.Builder
		err := run([]string{"verify", "--lang", "python", write(t, "package sums.v1\n"+c.source)}, &out)
		if !installed {
			if err != nil || !strings.Contains(out.String(), "NumPy 2 is not installed") {
				t.Error(err, out.String())
			}
		} else if err == nil || !strings.Contains(out.String(), c.want) {
			t.Errorf("no %q in:\n%s\n%v", c.want, out.String(), err)
		}
	}
}

func TestVerifyAllowsNamesOfCELOverloads(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal(err)
		}
		t.Skip("python3 is not on the path")
	}
	// cel-go has overloads of these names for + and uint().
	source := `package sums.v1

function add_int64(a: int64, b: int64) -> int64 { a + b }

function int64_to_uint64(a: int64) -> uint64 { uint64(a) }

function twice(a: int64) -> uint64 {
  let sum = add_int64(a, a)
  int64_to_uint64(sum + a)
}

function counted(a: int64) -> stream<int64> { [a + 1, a + 2] }
`
	var out strings.Builder
	if err := run([]string{"verify", "--lang", "python", write(t, source)}, &out); err != nil {
		t.Fatal(err, out.String())
	}
}

func TestVerifyPlansWhatItDoesNotRun(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal(err)
		}
		t.Skip("python3 is not on the path")
	}
	// Each name is also one cel-go or verify uses.
	source := `package sums.v1

host Clock {
  function now() -> int64
  function int64_to_uint64(a: int64, b: int64) -> uint64
}

function stamp() -> int64 { now() }

function converted(a: int64) -> uint64 { int64_to_uint64(a, a) }

function polymorph_keys(a: map<string, int64>) -> list<string> { ["x"] }

function names(a: map<string, int64>) -> list<string> { a.map(k, k) }
`
	var out strings.Builder
	if err := run([]string{"verify", "--lang", "python", write(t, source)}, &out); err != nil {
		t.Fatal(err, out.String())
	}
}
