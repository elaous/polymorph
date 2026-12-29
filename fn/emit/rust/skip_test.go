package rust

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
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

func TestItemsAreLeftToTheEmitter(t *testing.T) {
	source := filepath.Join(t.TempDir(), "naming.poly")
	if err := os.WriteFile(source, []byte(awkward), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := load.Load(source)
	if err != nil {
		t.Fatal(err)
	}
	file, err := lower.File(loaded)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Emitter{}.Emit(file)
	if err != nil {
		t.Fatal(err)
	}
	got := files["naming.rs"]
	// The constant, the struct and four functions.
	if n := strings.Count(got, "#[rustfmt::skip]\n"); n != 6 {
		t.Errorf("%d items skipped\n%s", n, got)
	}
	if _, err := exec.LookPath("rustfmt"); err != nil {
		t.Skip("rustfmt is not on the path")
	}
	out := filepath.Join(t.TempDir(), "naming.rs")
	if err := os.WriteFile(out, []byte(got), 0o644); err != nil {
		t.Fatal(err)
	}
	if report, err := exec.Command("rustfmt", "--edition", "2021", "--check", out).CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, report)
	}
}
