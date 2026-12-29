package rust

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/internal/testfiles"
	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

const longest = 100

// identifier is a name of a lowered file and what it stands for.
type identifier struct {
	at         *string
	base, role string
}

// identifiers finds every name that the source of a file chooses.
func identifiers(file *ir.File) []identifier {
	var out []identifier
	seen := map[any]bool{}
	params := map[*ir.Var]bool{}
	add := func(at *string, role string) { out = append(out, identifier{at, *at, role}) }
	var visit func(reflect.Value)
	visit = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface:
			visit(v.Elem())
		case reflect.Slice:
			for i := range v.Len() {
				visit(v.Index(i))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				visit(v.Field(i))
			}
		case reflect.Pointer:
			if v.IsNil() || seen[v.Interface()] {
				return
			}
			seen[v.Interface()] = true
			switch x := v.Interface().(type) {
			case *ir.Function:
				add(&x.Name, "function")
				for _, p := range x.Params {
					params[p] = true
				}
			case *ir.HostMethod:
				add(&x.Name, "function")
				for _, p := range x.Params {
					params[p] = true
				}
			case *ir.Constant:
				add(&x.Name, "function")
			case *ir.HostService:
				add(&x.Service, "type")
			case *ir.Message:
				add(&x.Name, "type")
			case *ir.Field:
				add(&x.Name, "type")
			case *ir.Var:
				role := "local"
				if params[x] {
					role = "param"
				}
				add(&x.Name, role)
			}
			visit(v.Elem())
		}
	}
	visit(reflect.ValueOf(file))
	return out
}

// lengthen pads the names of one role, or of all.
func lengthen(names []identifier, role string, by int) {
	for _, n := range names {
		*n.at = n.base
		if role == "all" || role == n.role {
			pad := "q"
			if strings.ToUpper(n.base) == n.base {
				pad = "Q"
			}
			*n.at += strings.Repeat(pad, by)
		}
	}
}

func lowered(t *testing.T, source string) *ir.File {
	t.Helper()
	loaded, err := load.Load(source)
	if err != nil {
		t.Fatal(err)
	}
	file, err := lower.File(loaded)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// TestLayoutAtEveryLength compares the layout with rustfmt as names grow.
func TestLayoutAtEveryLength(t *testing.T) {
	if _, err := exec.LookPath("rustfmt"); err != nil {
		if os.Getenv("POLYMORPH_REQUIRE_TOOLCHAINS") == "1" {
			t.Fatal("rustfmt is required", err)
		}
		t.Skip("rustfmt is not on the path")
	}
	goldens, err := testfiles.Glob("../../../testdata/*/*")
	if err != nil || len(goldens) == 0 {
		t.Fatal("no test files", err)
	}
	dir := t.TempDir()
	var written []string
	// matrix writes the sources at each length into one file.
	matrix := func(name, role string, sources []string) {
		var files []*ir.File
		var names [][]identifier
		for _, source := range sources {
			file := lowered(t, source)
			if emit.Missing("rust", file) == "" {
				files, names = append(files, file), append(names, identifiers(file))
			}
		}
		for by := range longest {
			var out strings.Builder
			for i, file := range files {
				lengthen(names[i], role, by)
				generated, err := Emitter{}.Emit(file)
				if err != nil {
					t.Fatal(err)
				}
				for _, text := range generated {
					out.WriteString(unskip(text) + "\n")
				}
			}
			path := filepath.Join(dir, fmt.Sprintf("%s_%s_%d.rs", name, role, by))
			if err := os.WriteFile(path, []byte(strings.TrimSuffix(out.String(), "\n")), 0o644); err != nil {
				t.Fatal(err)
			}
			written = append(written, path)
		}
	}
	for _, role := range []string{"all", "function", "param", "local", "type"} {
		matrix("shapes", role, []string{"testdata/shapes.poly"})
	}
	matrix("goldens", "all", goldens)
	differ(t, written)
}

var hunk = regexp.MustCompile(`(?m)^Diff in `)

// differ reports the files that rustfmt would change.
func differ(t *testing.T, files []string) {
	t.Helper()
	var wait sync.WaitGroup
	var lock sync.Mutex
	var failed []string
	hunks, total := 0, len(files)
	for batch := range slices.Chunk(files, (total+runtime.NumCPU()-1)/runtime.NumCPU()) {
		wait.Go(func() {
			for _, file := range batch {
				out, err := exec.Command("rustfmt", "--edition", "2021", "--check", file).CombinedOutput()
				if err == nil {
					continue
				}
				lock.Lock()
				failed, hunks = append(failed, string(out)), hunks+len(hunk.FindAll(out, -1))
				lock.Unlock()
			}
		})
	}
	wait.Wait()
	for _, out := range failed[:min(len(failed), 5)] {
		t.Errorf("%.3000s", out)
	}
	if len(failed) > 0 {
		t.Errorf("rustfmt changes %d of %d files in %d places", len(failed), total, hunks)
	}
}
