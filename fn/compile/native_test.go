package compile_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/compile"
)

func TestNativeProblems(t *testing.T) {
	host := func(body string) string {
		return "package t.v1\nhost H {\n" + body + "\n}\n"
	}
	function := func(params, result, body string) string {
		return "package t.v1\nfunction f(" + params + ") -> " + result + " {\n  native go {\n    return 0\n  }\n  " + body + "\n}\n"
	}
	method := host("  function f() -> int64 {\n    native go {\n      return 1, nil\n    }\n  }")
	for _, c := range []struct {
		source, language, want string
	}{
		{host("  function f() -> int64 {\n    native go {\n      return 1, nil\n    }\n  }\n  function g() -> int64"), "go",
			"go: host H: g has no go block"},
		{host("  function f() -> int64 {\n    native go {\n      return 1, +, nil\n    }\n  }"), "go",
			"go: t.poly:5:18: "},
		{host("  function f() -> int64 {\n    native go {\n      }\n      func x() {\n    }\n  }"), "go", "go: t.poly:"},
		{host("  native go imports {\n    var x = 1\n  }\n  function f() -> int64 {\n    native go {\n      return 1, nil\n    }\n  }"), "go",
			"an imports block holds only imports"},
		{host("  native go client a b\n  function f() -> int64 {\n    native go {\n      return 1, nil\n    }\n  }"), "go",
			`"a b" is not a Go type`},
		{method + "struct HNative { a: int8 }\n", "go", "the same name as"},
		{method + "function new_h_native() -> bool { true }\n", "go", "the same name as"},
		{"package t.v1\nnative go imports {\n  import \"os\"\n}\nfunction f() -> bool { true }\n", "go",
			"t.poly:2:1: no function has a go block"},
		{function("a: int64", "int64", "a + 1"), "go", "a function with native blocks cannot fail outside require"},
		{function("s: list<int64>", "int64", "s[0]"), "go", "a function with native blocks cannot fail outside require"},
		{function("a: int64", "int64", "let b = a / 2\n  b"), "go", "let comes before the native blocks"},
		{function("a: int64", "stream<int64>", "[a]"), "go", "a function with native blocks cannot return a stream"},
		{function("a: int64", "(x: int64, y: int64)", "(a, a)"), "go", "a function with native blocks cannot name its results"},
		{"package t.v1\nhost H { function g() -> bool }\n" + strings.TrimPrefix(function("", "bool", "g()"), "package t.v1\n"), "go",
			"a function with native blocks cannot"},
		{function("a: int64", "int64", "a") + "function f_native() -> bool { true }\n", "go", "the same name as"},
		{"package t.v1\nfunction f() -> bool {\n  native go {\n    return +\n  }\n  true\n}\n", "go", "go: t.poly:4:"},
	} {
		path := filepath.Join(t.TempDir(), "t.poly")
		if err := os.WriteFile(path, []byte(c.source), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := compile.File(path, c.language)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.source, err, c.want)
		}
	}
}

func TestNativeBlocksLeaveOtherLanguagesAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.poly")
	source := `package t.v1

host H {
  native go imports {
    import "strings"
  }
  native python imports {
    from os import (
        sep,
    )
  }
  function f(a: string) -> string {
    native go {
      return strings.ToUpper(a), nil
    }
    native python {
      return a.upper() + sep
    }
  }
}

host I {
  native go imports {
    import "strings"
  }
  function g(a: string) -> string {
    native go {
      return strings.ToLower(a), nil
    }
  }
}
`
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"typescript", "rust", "cpp", "csharp"} {
		sources, err := compile.File(path, language)
		if err != nil {
			t.Fatal(err)
		}
		for name := range sources {
			if strings.Contains(name, "_native") {
				t.Errorf("%s writes %s", language, name)
			}
		}
	}
	sources, err := compile.File(path, "go")
	if err != nil {
		t.Fatal(err)
	}
	if got := sources["go/tv1/t_native.go"]; strings.Count(got, `"strings"`) != 1 {
		t.Errorf("imports:\n%s", got)
	}
}

func TestNativeOutputDetails(t *testing.T) {
	const source = `package t.v1

struct Inner { n: int64 }
struct Outer { inner: Inner, all: list<Inner> }

private function sort(a: int64) -> int64 { a }
function use(a: int64) -> int64 { sort(a) }

host H {
  native python client Any  # note
  native go imports {
    import "sort"
    import s3 "example.com/s3"
    import "example.com/s3"
  }
  native python imports {
    if True:
        from decimal import Decimal
  }
  native typescript imports {
    import {
      join,
    } from "node:path";
  }
  function f(error: string) -> Outer {
    native go {
      return Outer{}, nil
    }
    native python {
      return Outer(Inner(1), [])
    }
    native typescript {
      return { inner: { n: 1n }, all: [] };
    }
  }
}

host I {
  native python imports {
    if True:
        from fractions import Fraction
  }
  native typescript imports {
    import { join } from "node:url"
  }
  native typescript imports {
    import {
      join,
    } from "node:path" // again
  }
  function g() -> int64 {
    native go {
      return 1, nil
    }
    native python {
      return 1
    }
    native typescript {
      return 1n;
    }
  }
}
`
	path := filepath.Join(t.TempDir(), "t.poly")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	sources, err := compile.File(path, "go", "python", "typescript")
	if err != nil {
		t.Fatal(err)
	}
	python := sources["python/t_v1/t_native.py"]
	for _, want := range []string{"from .t import Inner, Outer", "if True:\n    from decimal import Decimal",
		"if True:\n    from fractions import Fraction", "client: Any) -> None"} {
		if !strings.Contains(python, want) {
			t.Errorf("python has no %q:\n%s", want, python)
		}
	}
	golang := sources["go/tv1/t_native.go"]
	if strings.Count(golang, `"example.com/s3"`) != 1 || !strings.Contains(golang, "error string") {
		t.Errorf("go:\n%s", golang)
	}
	if main := sources["go/tv1/t.go"]; !strings.Contains(main, "func sort1(") {
		t.Errorf("go:\n%s", main)
	}
	if ts := sources["typescript/t_native.ts"]; strings.Count(ts, "node:path") != 1 || !strings.Contains(ts, "node:url") {
		t.Errorf("typescript:\n%s", ts)
	}

	clash := "package t.v1\nhost H {\n  native go client int\n  function client() -> int64 {\n    native go {\n      return 1, nil\n    }\n  }\n}\n"
	if err := os.WriteFile(path, []byte(clash), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compile.File(path, "go"); err == nil || !strings.Contains(err.Error(), "cannot have a method with its name") {
		t.Errorf("got %v", err)
	}
}

func TestNativePythonImportsCollections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.poly")
	source := `package t.v1

host H {
  function f(a: map<string, int64>, b: set<string>, c: list<string>) -> int64 {
    native python {
      return 1
    }
  }
}
`
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := compile.File(path, "python")
	if err != nil {
		t.Fatal(err)
	}
	var out string
	for name, text := range files {
		if strings.HasSuffix(name, "_native.py") {
			out = text
		}
	}
	for _, name := range []string{"Mapping", "Sequence", "Set as AbstractSet"} {
		if !strings.Contains(out, "from collections.abc import "+name+"\n") {
			t.Errorf("missing import of %s in:\n%s", name, out)
		}
	}
}

func TestNativeFunctionOutput(t *testing.T) {
	const source = `package t.v1

native go imports {
  import "strings"
}

private function inner(s: string) -> string {
  native go {
    return strings.ToLower(s)
  }
  s.lowerAscii()
}

function outer(s: string, n: uint8) -> string {
  require size(s) < 10, "too long"
  native go {
    return strings.Repeat(inner(s), int(n)/int(n))
  }
  inner(s)
}
`
	path := filepath.Join(t.TempDir(), "t.poly")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	sources, err := compile.Files([]string{path}, "go", "python")
	if err != nil {
		t.Fatal(err)
	}
	for language, wants := range map[string][]string{
		// Go has blocks; Python keeps the CEL bodies.
		"go/tv1/t.go":      {`"strings"`, "func innerNative(s string) string {\n\treturn strings.ToLower(s)", "return outerNative(s, n)"},
		"python/t_v1/t.py": {"def outer("},
	} {
		for _, want := range wants {
			if !strings.Contains(sources[language], want) {
				t.Errorf("no %q in %s:\n%s", want, language, sources[language])
			}
		}
	}
	if strings.Contains(sources["python/t_v1/t.py"], "_native") {
		t.Errorf("Python has a helper:\n%s", sources["python/t_v1/t.py"])
	}
}

func TestNativeKeepsNamesAndReferences(t *testing.T) {
	const source = `package t.v1

host H {
  native cpp client std::string&
  native csharp client string

  function f(client: string) -> string {
    native cpp {
      return std::string(client) + client_;
    }
    native csharp {
      return client + this.client;
    }
  }
}
`
	path := filepath.Join(t.TempDir(), "t.poly")
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	sources, err := compile.Files([]string{path}, "cpp", "csharp")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"cpp/t/v1/t_native.h": "client_(client) {}",
		"csharp/TNative.cs":   "FAsync(string client, CancellationToken cancellationToken)",
	} {
		if !strings.Contains(sources[name], want) {
			t.Errorf("no %q in %s:\n%s", want, name, sources[name])
		}
	}
}
