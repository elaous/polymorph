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
	method := host("  function f() -> int64 {\n    native go {\n      return 1, nil\n    }\n  }")
	for _, c := range []struct {
		source, language, want string
	}{
		{strings.ReplaceAll(method, "native go", "native rust"), "rust", "rust: native blocks is not supported yet"},
		{strings.ReplaceAll(method, "native go", "native csharp"), "csharp", "csharp: native blocks is not supported yet"},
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
		{"package t.v1\nfunction f() -> bool {\n  native go {\n    return true\n  }\n  true\n}\n", "go",
			"t.poly:3:3: native blocks in a function are not supported yet"},
		{"package t.v1\nnative go imports {\n  import \"os\"\n}\nfunction f() -> bool { true }\n", "go",
			"t.poly:2:1: native blocks in a function are not supported yet"},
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
