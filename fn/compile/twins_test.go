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

// renamedClasses are C# classes a .proto service names unlike its file.
var renamedClasses = map[string][2]string{
	"edges":   {"class Edges", "class X"},
	"records": {"class Records", "class Shop"},
}

func TestPolyTwinsMatchTheGoldenFiles(t *testing.T) {
	twins, err := filepath.Glob("../../testdata/*/*.poly")
	if err != nil || len(twins) == 0 {
		t.Fatal("no .poly files", err)
	}
	for _, twin := range twins {
		base := strings.TrimSuffix(twin, ".poly")
		name := filepath.Base(base)
		t.Run(filepath.Base(filepath.Dir(twin))+"/"+name, func(t *testing.T) {
			compared := 0
			for language, exts := range extensions {
				golden := base + exts[0]
				if language == "csharp" {
					golden = filepath.Join(filepath.Dir(twin), strings.ToUpper(name[:1])+name[1:]+".cs")
				}
				if _, err := os.Stat(golden); err != nil {
					continue
				}
				files, err := compile.File(twin, language)
				if err != nil {
					t.Errorf("%s: %v", language, err)
					continue
				}
				for _, ext := range exts {
					want, err := os.ReadFile(strings.TrimSuffix(golden, exts[0]) + ext)
					if err != nil {
						t.Fatal(err)
					}
					var got string
					for output, source := range files {
						if path.Ext(output) == ext {
							got = strings.ReplaceAll(source, name+".poly", name+".proto")
						}
					}
					if class, ok := renamedClasses[name]; ok && ext == ".cs" {
						got = strings.ReplaceAll(got, class[0], class[1])
					}
					if got != string(want) {
						t.Errorf("%s differs from %s", language, golden)
					}
					compared++
				}
			}
			if compared < 3 {
				t.Errorf("compared only %d files", compared)
			}
		})
	}
}
