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
			"#[rustfmt::skip]\nfn f() {\n    " + long + "." + long + "(1,2);\n    g(1)\n}",
		},
		"short if at the end of a block": {
			"fn f(a: bool) -> i64 { if a { 1 } else { 2 } }",
			"fn f(a: bool) -> i64 {\n    match a {\n        true => 1,\n        false => 2,\n    }\n}",
		},
		"short if that returns its condition": {
			"fn f(a: i64) -> bool { if a > 0 { true } else { false } }",
			"fn f(a: i64) -> bool {\n    a > 0\n}",
		},
		"short if let at the end of a block": {
			"fn f(a: Option<i64>) -> i64 { if let Some(x) = a { x } else { 2 } }",
			"fn f(a: Option<i64>) -> i64 {\n    match a {\n        Some(x) => x,\n        _ => 2,\n    }\n}",
		},
		"vec of a broken chain": {
			"fn f() { g(S { a: vec![" + long[:30] + "." + long[:30] + ".clone()] }) }",
			"fn f() {\n    g(S {\n        a: Vec::from([" + long[:30] + "\n            ." + long[:30] +
				"\n            .clone()]),\n    })\n}",
		},
		"signature without parameters": {
			"fn " + long[:60] + "() -> " + long[:40] + " { g() }",
			"#[rustfmt::skip]\nfn " + long[:60] + "(\n) -> " + long[:40] + " {\n    g()\n}",
		},
		"short if on a condition with braces": {
			"fn f(a: bool) -> i64 { if if a { a } else { !a } { 1 } else { 2 } }",
			"fn f(a: bool) -> i64 {\n    match if a { a } else { !a } {\n        true => 1,\n        false => 2,\n    }\n}",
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

func TestRewriteKeepsTheCode(t *testing.T) {
	const src = "if if a { b } else { c } { 1 } else { 2 }"
	p := &parser{src: src}
	p.keeps(&node{to: len(src)}, "if a { b } else { c }", "1", "2")
	defer func() {
		if recover() == nil {
			t.Error("a condition cut at its first brace passes")
		}
	}()
	p.keeps(&node{to: len(src)}, "if a", "1", "2")
}

func TestSourceRefusesOtherRust(t *testing.T) {
	for _, in := range []string{"fn f() { unsafe { g() } }", "fn f( {", "fn f() { \"", "fn f() { [1; 2] }"} {
		if got, err := Source(in); err == nil {
			t.Errorf("%s became %s", in, got)
		}
	}
}

func TestSourceSkipsCostlyNesting(t *testing.T) {
	for levels, skips := range map[int]bool{maxStrain: false, maxStrain + 1: true} {
		src := "fn f(b: f64) -> f64 { " + strings.Repeat("b - b / (", levels/2) + strings.Repeat("-b * (", levels%2) +
			"b" + strings.Repeat(")", levels/2+levels%2) + " }"
		got, err := Source(src)
		if err != nil || strings.HasPrefix(got, "#[rustfmt::skip]") != skips {
			t.Errorf("%d levels: %v\n%s", levels, err, got)
		}
	}
}
