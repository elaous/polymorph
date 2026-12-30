package rust

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/elaous/polymorph/fn/emit"
	"github.com/elaous/polymorph/fn/emit/rust/format"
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

// lengthen pads the names of one role, of all, or each by its own length.
func lengthen(names []identifier, role string, by int) {
	for i, n := range names {
		*n.at = n.base
		length := by
		switch role {
		case n.role, "all":
		case "mixed":
			length = (by + 37*i) % longest
		default:
			continue
		}
		pad := "q"
		if strings.ToUpper(n.base) == n.base {
			pad = "Q"
		}
		*n.at += strings.Repeat(pad, length)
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
	t.Parallel()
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
	shapes := []string{"testdata/shapes.poly"}
	matrix := map[string]struct{ sources, roles []string }{
		"shapes":  {shapes, []string{"all", "mixed", "function", "param", "local", "type"}},
		"goldens": {goldens, []string{"all", "mixed"}},
	}
	dir := t.TempDir()
	workers := runtime.NumCPU()
	for name, m := range matrix {
		for worker := range workers {
			t.Run(fmt.Sprintf("%s_%d", name, worker), func(t *testing.T) {
				t.Parallel()
				// Each worker renames its own copy.
				var files []*ir.File
				var names [][]identifier
				for _, source := range m.sources {
					file := lowered(t, source)
					if emit.Missing("rust", file) == "" && len(emit.Natives(file, "rust")) == 0 {
						files, names = append(files, file), append(names, identifiers(file))
					}
				}
				for by := worker; by < longest; by += workers {
					var out strings.Builder
					for i, file := range files {
						for _, role := range m.roles {
							lengthen(names[i], role, by)
							generated, err := Emitter{}.Emit(file)
							if err != nil {
								t.Fatal(err)
							}
							for _, text := range generated {
								out.WriteString(text + "\n")
							}
						}
					}
					path := filepath.Join(dir, fmt.Sprintf("%s_%d.rs", name, by))
					if err := os.WriteFile(path, []byte(strings.TrimSuffix(out.String(), "\n")), 0o644); err != nil {
						t.Fatal(err)
					}
					differ(t, path)
				}
			})
		}
	}
}

// editions are the ones generated code must pass in.
var editions = []string{"2021", "2024"}

// differ fails if rustfmt would change a file.
func differ(t *testing.T, path string) {
	t.Helper()
	for _, edition := range editions {
		out, err := exec.Command("rustfmt", "--edition", edition, "--check", path).CombinedOutput()
		if err != nil {
			t.Errorf("%s: edition %s: %v in %d places\n%.3000s",
				filepath.Base(path), edition, err, len(hunk.FindAll(out, -1)), out)
		}
	}
}

var hunk = regexp.MustCompile(`(?m)^Diff in `)

// TestLayoutIgnoresLineBreaks restores the golden files from joined lines.
func TestLayoutIgnoresLineBreaks(t *testing.T) {
	goldens, err := filepath.Glob("../../../testdata/*/*.rs")
	if err != nil || len(goldens) == 0 {
		t.Fatal("no golden files", err)
	}
	for _, golden := range goldens {
		data, err := os.ReadFile(golden)
		if err != nil {
			t.Fatal(err)
		}
		// Native blocks are arbitrary Rust.
		if strings.Contains(string(data), "_native") || strings.HasSuffix(golden, "_native.rs") {
			continue
		}
		want := string(data)
		got, err := format.Source(join(want))
		if err != nil {
			t.Errorf("%s: %v", golden, err)
		} else if got != want {
			t.Errorf("%s: the layout depends on line breaks", golden)
		}
	}
}

// join puts each function body on the line that opens it.
func join(text string) string {
	var out strings.Builder
	inside := false
	for line := range strings.SplitSeq(text, "\n") {
		plain := strings.Contains(line, "fn ") && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "/")
		inside = inside && line != "}" || plain
		if inside {
			out.WriteString(strings.TrimSpace(line) + " ")
			continue
		}
		out.WriteString(line + "\n")
	}
	return strings.TrimSuffix(out.String(), "\n")
}
