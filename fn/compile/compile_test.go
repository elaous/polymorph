package compile_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/compile"
)

const vector = "../../testdata/functions/vector.proto"

func TestFileReturnsEachLanguage(t *testing.T) {
	sources, err := compile.File(vector, "go", "typescript")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"go/vectorv1/vector.go", "typescript/vector.ts"}
	if got := slices.Sorted(maps.Keys(sources)); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFileRefusesBadLanguages(t *testing.T) {
	for language, want := range map[string]string{"cobol": `unknown language "cobol"`, "go,go": "two outputs would write"} {
		_, err := compile.File(vector, strings.Split(language, ",")...)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", language, err)
		}
	}
}
