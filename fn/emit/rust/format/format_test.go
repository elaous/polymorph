package format

import (
	"strings"
	"testing"
)

func TestSource(t *testing.T) {
	long := strings.Repeat("q", 100)
	for name, test := range map[string]struct{ in, want string }{
		"flat": {
			"fn f(a: i64) -> i64 { let b = a+1; b }",
			"fn f(a: i64) -> i64 {\n    let b = a + 1;\n    b\n}",
		},
		"lone if keeps its braces": {
			"fn f() { g(|x| if x { 1 } else { h(|y| { let z = y; z }) }) }",
			"fn f() {\n    g(|x| {\n        if x {\n            1\n        } else {\n            h(|y| {\n" +
				"                let z = y;\n                z\n            })\n        }\n    })\n}",
		},
		"overlong statement stays": {
			"fn f() { " + long + "." + long + "(1,2); g( 1 ) }",
			"fn f() {\n    " + long + "." + long + "(1,2);\n    g(1)\n}",
		},
		"skipped": {
			"#[rustfmt::skip]\nfn f( ) { }",
			"#[rustfmt::skip]\nfn f( ) { }",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Source(test.in)
			if err != nil || got != test.want {
				t.Errorf("%v\n%s", err, got)
			}
		})
	}
}

func TestSourceRefusesOtherRust(t *testing.T) {
	for _, in := range []string{"fn f() { unsafe { g() } }", "fn f( {", "fn f() { \"", "fn f() { [1; 2] }"} {
		if got, err := Source(in); err == nil {
			t.Errorf("%s became %s", in, got)
		}
	}
}
