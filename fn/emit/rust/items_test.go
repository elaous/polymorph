package rust

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const awkward = `package naming.v1

struct MeasurementOfTheWholeDocument {
  the_text_of_the_measured_document: string,
  number_of_characters_in_the_document: int64
}

const THE_LARGEST_ACCEPTED_NUMBER_OF_CHARACTERS: int64 = 100

function measured_documents(documents: list<string>) -> stream<MeasurementOfTheWholeDocument> {
  documents.map(document_being_measured, MeasurementOfTheWholeDocument{
    the_text_of_the_measured_document: document_being_measured,
    number_of_characters_in_the_document: size(document_being_measured)
  })
}

function chosen_value(values_to_choose_from: list<int64>, position_of_the_value: int64) -> int64 {
  position_of_the_value > THE_LARGEST_ACCEPTED_NUMBER_OF_CHARACTERS ? values_to_choose_from[position_of_the_value] : 0
}

function marked(items: list<string>) -> string {
  reduce(items, x, joined, "", joined + x + (size(joined) > 2 ? "é" : "b"))
}

function short(parts: list<bytes>) -> string {
  reduce(parts, part, joined, "", size(joined + string(part)) <= 6 ? joined + string(part) : joined)
}
`

func TestShortIfOnAConditionWithBraces(t *testing.T) {
	passRustfmt(t, emitted(t, `package naming.v1

function p(b: bool, d: bool, q: bool, x: int64, xs: list<int64>) -> int64 {
  q ? (xs[0] > 0 ? ((b ? d : q) ? 1 : x) : 2) + 1 : 3
}
`)["naming.rs"])
}

func TestLongItemsPassRustfmt(t *testing.T) {
	passRustfmt(t, emitted(t, awkward)["naming.rs"])
}

// Hosts without a client have items that hold no user text.
func TestNativeModulePassesRustfmt(t *testing.T) {
	for _, length := range []int{1, 40, 80, 86, 87, 88, 89, 90, 91, 100} {
		long := strings.Repeat("q", length)
		for _, names := range [][]string{{"S3"}, {"Ab" + long, "A", "S3", "Zed", "V10", "V9"}} {
			var source, hosts strings.Builder
			source.WriteString("package p.v1\n")
			for _, name := range names {
				fmt.Fprintf(&source, "struct %s {\n  size: int64\n}\n", name)
				fmt.Fprintf(&hosts, "  function f%s(x: %s) -> %s {\n    native rust {\n      Ok(x.clone())\n    }\n  }\n",
					strings.ToLower(name), name, name)
			}
			for _, host := range []string{"Store", "H" + long} {
				module := emitted(t, source.String()+"host "+host+" {\n"+hosts.String()+"}\n")["naming_native.rs"]
				if strings.Contains(module, "rustfmt::skip]\nuse") {
					t.Error("the import is skipped")
				}
				passRustfmt(t, module)
			}
		}
	}
}

func TestNativeImportOfOneName(t *testing.T) {
	passRustfmt(t, emitted(t, `package p.v1
host Store {
  function measure(key: string) -> int64 {
    native rust {
      Ok(key.len() as i64)
    }
  }
}
`)["naming_native.rs"])
}

var userImports = []string{
	"use aws::A;",
	"use zed::Z;\nuse aws::A;",
	"use std::collections::HashMap as Map;\nuse aws::{b, a as c};",
	"use  zed::{ Z };",
	"#[cfg(unix)] use zed::Z;\n#[cfg(not(unix))]\nuse aws::Z;",
	"// why\n   /* a\n   b */\nuse zed::Z;    // trailing\n/// doc\nuse aws::A; use bbb::B;",
	"use zed::{\n    b,\n  // c\n    a,\n};\n#[cfg(feature = \"};\")]\nuse aws::A;\n   // end",
	"extern crate zed;\nmacro_rules! m {\n    () => {};\n}\nuse aws::A;",
	"use aws::A; /* t\n     u */\nuse zed::Z;\nuse bbb::B; /* v\n * w */",
}

// indented places imports within a native block.
func indented(imports string) string {
	return "    " + strings.ReplaceAll(imports, "\n", "\n    ")
}

func TestNativeModuleKeepsUserImports(t *testing.T) {
	for _, imports := range userImports {
		passRustfmt(t, emitted(t, `package p.v1
host Store {
  native rust imports {
`+indented(imports)+`
  }

  function keys(m: map<string, int64>, s: set<int64>) -> int64 {
    native rust {
      Ok((m.len() + s.len()) as i64)
    }
  }
}
`)["naming_native.rs"])
	}
}

func TestModuleKeepsUserImports(t *testing.T) {
	for _, imports := range userImports {
		passRustfmt(t, emitted(t, `package p.v1
native rust imports {
`+indented(imports)+`
}

function keys(m: map<string, int64>, s: set<int64>) -> int64 {
  native rust {
    (m.len() + s.len()) as i64
  }
  size(m) + size(s)
}
`)["naming.rs"])
	}
}

func TestUseNamesAtEveryLength(t *testing.T) {
	for length := range maxWidth {
		long := "A" + strings.Repeat("b", length)
		passRustfmt(t, useNames("super::m", []string{long, "Cd"}))
		passRustfmt(t, useNames("super::m", []string{long, "Cd", "Ef" + strings.Repeat("g", 60), "S3"}))
	}
}

func TestUseNamesInBothSortOrders(t *testing.T) {
	passRustfmt(t, useNames("super::m", []string{"V10", "V9", "Z009s", "Z9", "Z09", "S3", "StoreHost", "A_b", "Ab"}))
}

func emitted(t *testing.T, text string) map[string]string {
	t.Helper()
	source := filepath.Join(t.TempDir(), "naming.poly")
	if err := os.WriteFile(source, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := Emitter{}.Emit(lowered(t, source))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func passRustfmt(t *testing.T, module string) {
	t.Helper()
	if _, err := exec.LookPath("rustfmt"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal("rustfmt is required", err)
		}
		t.Skip("rustfmt is not on the path")
	}
	path := filepath.Join(t.TempDir(), "naming.rs")
	if err := os.WriteFile(path, []byte(module), 0o644); err != nil {
		t.Fatal(err)
	}
	differ(t, path)
}
