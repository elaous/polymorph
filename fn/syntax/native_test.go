package syntax_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/syntax"
)

const natives = `package blob.v1

native go imports {
  import "strings"
}

host BlobStore {
  native go client *s3.Client
  native rust client Client<'static> // held by value

  native go imports {
    import "bytes"
  }

  // put stores body.
  function put(bucket: string, body: bytes) -> string {
    native go {
      if bucket == "}" {
        return ` + "`{`" + `, nil
      }

      return "", nil
    }
    native rust {
      let tick: &'static str = "}";
      Ok(tick.into())
    } // done
  }
  function ping() -> bool
}

function has_prefix(s: string, prefix: string) -> bool {
  require s != "",
    """
native go {
"""
  native typescript {
    return /}/.test(s) && s.startsWith(prefix);
  }
  s.startsWith(prefix)
}
`

func TestNativeBlocks(t *testing.T) {
	for _, source := range []string{natives, strings.ReplaceAll(natives, "\n", "\r\n")} {
		f, err := syntax.Parse(source)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.NativeImports) != 1 || f.NativeImports[0].Code != `import "strings"` {
			t.Errorf("imports %+v", f.NativeImports)
		}
		h := f.Hosts[0]
		var clients []string
		for _, c := range h.Clients {
			clients = append(clients, c.Lang+" "+c.Type)
		}
		if got := strings.Join(clients, ", "); got != "go *s3.Client, rust Client<'static>" {
			t.Errorf("clients %q", got)
		}
		put := h.Methods[0]
		if put.Doc != "put stores body." || len(put.Blocks) != 2 || len(h.Methods[1].Blocks) != 0 {
			t.Fatalf("methods %+v", put)
		}
		want := "if bucket == \"}\" {\n  return `{`, nil\n}\n\nreturn \"\", nil"
		if got := put.Blocks[0].Code; got != want {
			t.Errorf("go block %q", got)
		}
		if at := put.Blocks[0].Start; at.Line != 18 || at.Column != 7 {
			t.Errorf("go block starts at %d:%d", at.Line, at.Column)
		}
		fn := f.Functions[0]
		if len(fn.Blocks) != 1 || len(fn.Statements) != 1 || f.Text(fn.Body) != "s.startsWith(prefix)" {
			t.Errorf("function %+v", fn)
		}
	}
}

func TestNativeErrors(t *testing.T) {
	host := func(s string) string { return "package t\nhost H {\n" + s + "\n}\n" }
	method := func(s string) string { return host("  function f() -> bool {\n" + s + "\n  }") }
	for source, want := range map[string]string{
		method("    native java {\n      x\n    }"):                                `4:5: there is no language "java"`,
		method("    native go {\n    x\n    }"):                                    `5:1: a native block ends with "}" at the indentation`,
		method("    native go {\n        x\n      y\n    }"):                       "6:1: this line is indented less than the first line",
		method("    native go {\n\n    }"):                                         "4:5: the native block is empty",
		"package t\nhost H {\n  function f() -> bool {\n    native go {":           "4:5: the native block is not closed",
		method("    native go {\n      x\n    }\n    native go {\n      y\n    }"): "7:5: f already has a go block",
		method("    true"): "4:5: a host method holds only native blocks",
		method(""):         "5:3: a host method holds only native blocks",
		method("    native go imports {\n      x\n    }"):                                           "4:5: imports go at the top level or directly in a host",
		host("  function f() -> bool\n  native go client T"):                                        "4:3: H has go client but no go block",
		host("  function f() -> bool\n  native go imports {\n    x\n  }"):                           "4:3: H has go imports but no go block",
		host("  native go client T\n  native go client U\n  function f() -> bool"):                  "4:3: the host already has a go client",
		host("  native go {\n    x\n  }\n  function f() -> bool"):                                   "3:3: a native block goes inside a method",
		"package t\nnative go {\n  x\n}\n":                                                          "2:1: a native block goes inside a function or a host method",
		"package t\nnative go client T\n":                                                           "2:1: a native client goes inside a host",
		"package t\nfunction f() -> bool {\n  true\n  native go {\n    x\n  }\n}\n":                 "4:3: native blocks come before the result",
		"package t\nfunction f() -> bool {\n  native go {\n    x\n  }\n  require true\n  true\n}\n": "6:3: require comes before the native blocks",
	} {
		_, err := syntax.Parse(source)
		var errs syntax.Errors
		if !errors.As(err, &errs) || !strings.HasPrefix(errs[0].Error(), want) {
			t.Errorf("%q: got %v, want %q", source, err, want)
		}
	}
}

func TestBrokenBlockIsOneError(t *testing.T) {
	_, err := syntax.Parse("package t\nhost H {\n  function f() -> bool {\n    native rust {\n    let c = '}';\n    }\n  }\n}\n\nfunction g() -> int64 { 1 }\n")
	var errs syntax.Errors
	if !errors.As(err, &errs) || len(errs) != 1 || errs[0].Line != 5 {
		t.Errorf("got %v", err)
	}
}

func TestNativeWordsStayCEL(t *testing.T) {
	head := "package t\nfunction f(native: string, client: list<string>) -> bool {\n"
	for _, body := range []string{
		"  native in client || native == \"x\"\n}\n",
		"  native in client // ok\n}\n",
		"  native in {\n    \"a\": true\n  }\n}\n",
		"  true ||\n  native in client\n}\n",
	} {
		if _, err := syntax.Parse(head + body); err != nil {
			t.Errorf("%q: %v", body, err)
		}
	}
}

func TestNearlyNativeLines(t *testing.T) {
	host := func(s string) string { return "package t\nhost H {\n" + s + "\n}\n\nfunction g() -> int64 { 1 }\n" }
	method := func(s string) string { return host("  function f() -> bool {\n" + s + "\n  }") }
	for source, want := range map[string]string{
		method("    native go { // note\n      x\n    }"):                                    `4:5: "{" ends the opening line of a native block`,
		method("    native go { return x }"):                                                 `4:5: "{" ends the opening line of a native block`,
		method("    native rust { // x\n      let c = |x: &'static str| {\n      };\n    }"): `4:5: "{" ends the opening line`,
		method("    native Go {\n      x\n    }"):                                            `4:5: there is no language "Go"`,
		method("    native c++ {\n      x\n    }"):                                           `4:5: there is no language "c++"`,
		method("    native typescript {\n  x\nconst a = 1;\nfunction y() {}\n    }"):         "5:1: a native block ends with",
		host("  native go client\n  function f() -> bool"):                                   `3:3: write the client type after "client"`,
		"package t\nfunction f() -> bool {\n  native go client T\n  true\n}\n":               "3:3: a native client goes inside a host",
		"package t\nstruct S {\n  native go {\n    x\n  }\n}\n":                              "3:3: a field name is snake_case, found a native block",
		"package t\nnative go imports {\n  x\n}\nimport \"a.poly\"\n":                        "5:1: imports come before declarations",
	} {
		_, err := syntax.Parse(source)
		var errs syntax.Errors
		if !errors.As(err, &errs) || len(errs) != 1 || !strings.HasPrefix(errs[0].Error(), want) {
			t.Errorf("%q: got %v, want one error %q", source, err, want)
		}
	}
}
