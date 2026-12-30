package rust

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each of these is one item.
var trickyItems = []string{
	`const QUOTE: char = '"';`,
	`const SEMI: char = ';';`,
	`const OPEN: char = '{';`,
	`const TICK: char = '\'';`,
	`const BYTE: u8 = b'}';`,
	`const WIDE: char = '\u{7d}';`,
	`const HASHED: &str = r##"5" ; x"##;`,
	`const BYTES: &[u8] = br##"}"# ;"##;`,
	`const CSTR: &std::ffi::CStr = cr#"" ;"#;`,
	`const PLAIN: &std::ffi::CStr = c"\" ;";`,
	`const BLOCK: i64 = { 1 } + 1;`,
	`const METHOD: u8 = { 1u8 }
    .pow(2);`,
	`static CHOSEN: i64 = if true { 1 } else { 2 };`,
	`const fn made() -> i64 {
    1
}`,
	`pub(crate) struct Held<'a> {
    pub held: &'a str,
}`,
	`pub struct Sized<const N: usize>;`,
	`impl Sized<{ 1 + 1 }> {}`,
	`fn first<'a>(all: &'a [char; 2]) -> &'a char {
    'all: loop {
        break 'all &all[0];
    }
}`,
	`use std::{cmp} // for max
    ;`,
	`use std::{fmt} /* c */;`,
	`use std::{
    io, // };
};`,
	`#[doc = "];{"]
pub mod documented {}`,
	`#[cfg(any())]
mod absent {
    /* } /* { */ ; */
}`,
	`#[cfg(feature = "};")]
use std::fs;`,
	`thread_local! { static LOCAL: u8 = 0; }`,
	`thread_local!(static OTHER: u8 = 0;);`,
	`macro_rules! empty {
    () => {};
}`,
	`extern crate core as base;`,
	`unsafe extern "C" {}`,
	`type Pair = (i64, i64);`,
	`#[rustfmt::skip]
use std::hash;`,
	`/// doc
# [ rustfmt :: skip ] use std::net;`,
}

func kept(item string) string {
	if strings.Contains(item, "skip") {
		return item + "\n"
	}
	return "#[rustfmt::skip]\n" + item + "\n"
}

func TestKeptImportsMarksEachItemOnce(t *testing.T) {
	for _, item := range trickyItems {
		want := kept(item) + kept("use a::B;")
		if got := keptImports(item + "\nuse a::B;"); got != want {
			t.Errorf("%s became\n%s", item, got)
		}
	}
}

func TestKeptImportsLeavesInnerAttributes(t *testing.T) {
	in := "//! inner\n#![doc = \"a\n  b\"]\nuse a::B;"
	want := "//! inner\n#![doc = \"a\n  b\"]\n" + kept("use a::B;")
	if got := keptImports(in); got != want {
		t.Errorf("%s", got)
	}
}

func TestKeptImportsStayValidRust(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kept.rs")
	module := "#![allow(unused, clippy::never_loop)]\n" + keptImports(strings.Join(trickyItems, "\n"))
	if err := os.WriteFile(path, []byte(module), 0o644); err != nil {
		t.Fatal(err)
	}
	passRustfmt(t, module)
	if _, err := exec.LookPath("clippy-driver"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal("clippy is required", err)
		}
		t.Skip("clippy-driver is not on the path")
	}
	for _, edition := range []string{"2021", "2024"} {
		out, err := exec.Command("clippy-driver", "--edition", edition, "--crate-type", "lib", "--emit", "metadata",
			"-D", "clippy::duplicated_attributes", "--out-dir", t.TempDir(), path).CombinedOutput()
		if err != nil {
			t.Errorf("edition %s: %s", edition, out)
		}
	}
}
