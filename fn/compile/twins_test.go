package compile_test

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/compile"
)

var extensions = map[string][]string{
	"go": {".go"}, "python": {".py"}, "typescript": {".ts"}, "rust": {".rs"}, "cpp": {".h", ".cc"}, "csharp": {".cs"},
}

// noTwin lists the .proto files with names a .poly file rejects.
var noTwin = map[string]bool{"records/shadowed": true}

// renamedClasses are C# classes a .proto service names unlike its file.
var renamedClasses = map[string][2]string{
	"edges":   {"class Edges", "class X"},
	"records": {"class Records", "class Shop"},
}

func TestPolyTwinsMatchTheGoldenFiles(t *testing.T) {
	protos, err := filepath.Glob("../../testdata/*/*.proto")
	if err != nil || len(protos) == 0 {
		t.Fatal("no .proto files", err)
	}
	for _, proto := range protos {
		base := strings.TrimSuffix(proto, ".proto")
		dir, name := filepath.Base(filepath.Dir(base)), filepath.Base(base)
		if noTwin[dir+"/"+name] {
			continue
		}
		t.Run(dir+"/"+name, func(t *testing.T) {
			languages := []string{"go", "python", "typescript"}
			if dir == "functions" {
				languages = []string{"go", "python", "typescript", "rust", "cpp", "csharp"}
			}
			for _, language := range languages {
				files, err := compile.File(base+".poly", language)
				if err != nil && strings.HasSuffix(err.Error(), "streams is not supported yet") {
					continue
				}
				if err != nil {
					t.Errorf("%s: %v", language, err)
					continue
				}
				for _, ext := range extensions[language] {
					golden := base + ext
					if ext == ".cs" {
						golden = filepath.Join(filepath.Dir(base), strings.ToUpper(name[:1])+name[1:]+ext)
					}
					want, err := os.ReadFile(golden)
					if err != nil {
						t.Fatal(err)
					}
					var got string
					for output, source := range files {
						if path.Ext(output) == ext {
							got = source
						}
					}
					got = replaceExpected(t, got, name+".poly", name+".proto")
					if class, ok := renamedClasses[name]; ok && ext == ".cs" {
						got = replaceExpected(t, got, class[0], class[1])
					}
					if got != string(want) {
						t.Errorf("%s differs from %s", language, golden)
					}
				}
			}
		})
	}
}

// replaceExpected fails when a known difference is absent.
func replaceExpected(t *testing.T, source, old, new string) string {
	t.Helper()
	if !strings.Contains(source, old) {
		t.Errorf("output lacks %q", old)
	}
	return strings.ReplaceAll(source, old, new)
}
