package examples

import (
	"hash/adler32"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/elaous/polymorph/examples/functions/checksum/go/checksumv1"
)

var languages = []string{"go", "python", "typescript", "rust", "cpp", "csharp"}

func TestGeneratedCodeIsCurrent(t *testing.T) {
	sources, err := filepath.Glob("*/*.proto")
	if err != nil || len(sources) == 0 {
		t.Fatal("no examples", err)
	}
	for _, source := range sources {
		t.Run(filepath.Base(source), func(t *testing.T) {
			dir, out := filepath.Dir(source), t.TempDir()
			cmd := exec.Command("go", "run", "../../cmd/polymorph", "compile",
				"--lang", "go,python,typescript,rust,cpp,csharp", "--out", out, source)
			cmd.Stdout, cmd.Stderr = io.Discard, os.Stderr
			if err := cmd.Run(); err != nil {
				t.Fatal(err)
			}
			for _, language := range languages {
				want := read(t, filepath.Join(out, language))
				got := read(t, filepath.Join(dir, language))
				for name, source := range want {
					if got[name] != source {
						t.Errorf("%s/%s/%s is stale; run regenerate.sh", dir, language, name)
					}
				}
				for name := range got {
					if _, ok := want[name]; !ok {
						t.Errorf("%s/%s/%s is not generated", dir, language, name)
					}
				}
			}
		})
	}
}

// read returns the files below dir, except Python caches.
func read(t *testing.T, dir string) map[string]string {
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "__pycache__" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		files[filepath.ToSlash(name)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestAdler32MatchesTheStandardLibrary(t *testing.T) {
	long := make([]byte, 100_000)
	for i := range long {
		long[i] = byte(255 - i%7)
	}
	for _, data := range [][]byte{nil, []byte("a"), []byte("Wikipedia"), long} {
		got, err := checksumv1.Adler32(data)
		if err != nil || got != adler32.Checksum(data) {
			t.Errorf("%d bytes: got %d, %v; want %d", len(data), got, err, adler32.Checksum(data))
		}
	}
}
