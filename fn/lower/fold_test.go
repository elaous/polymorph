package lower_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elaous/polymorph/fn/ir"
	"github.com/elaous/polymorph/fn/load"
	"github.com/elaous/polymorph/fn/lower"
)

func TestContradictionsFoldInEitherOrder(t *testing.T) {
	for _, body := range []string{
		"size(s) > 0 && size(s) == 0",
		"size(s) == 0 && size(s) > 0",
	} {
		path := filepath.Join(t.TempDir(), "p.poly")
		source := "package p.v1\nfunction f(s: string) -> bool { " + body + " }\n"
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		file, err := lower.File(loaded)
		if err != nil {
			t.Fatal(err)
		}
		result := file.Functions[0].Body[0].(*ir.Return).Value
		if c, ok := result.(*ir.Const); !ok || c.Value != false {
			t.Errorf("%s: not folded to false", body)
		}
	}
}

func TestFoldsKeepTheOnlyReadOfAFallibleValue(t *testing.T) {
	for name, source := range map[string]string{
		"contradiction": `function f(xs: list<string>, i: int64) -> bool { let s = xs[i]
			size(s) > 0 && size(s) == 0 }`,
		"reversed": `function f(xs: list<string>, i: int64) -> bool { let s = xs[i]
			size(s) == 0 && size(s) > 0 }`,
		"mapped": `function f(xs: list<int64>) -> bool { let ys = xs.map(v, 100 / v)
			let r = size(ys) > 0 ? true : true
			r }`,
		"two folds": `function f(xs: list<string>, i: int64) -> bool { let ys = xs[i]
			let p = size(ys) > 0 && size(ys) == 0
			let q = size(ys) > 0 && size(ys) == 0
			p || q }`,
		"after a constant condition": `function f(xs: list<string>, i: int64) -> bool { let ys = xs[i]
			let a = false ? size(ys) : 0
			a == 0 && size(ys) > 0 && size(ys) == 0 }`,
		"two conditions": `function f(xs: list<bool>, i: int64) -> bool { let b = xs[i]
			let p = b ? true : true
			let q = b ? false : false
			p || q }`,
		"temporary": `function f(x: int64) -> bool { let v = x > 0 ? (x > 1 ? 100 / x : 0) : 0
			let r = v == 1 ? true : true
			r }`,
		"derived": `function f(xs: list<bool>, i: int64, c: bool) -> bool { let a = xs[i]
			let t = c ? a : false
			let r = t ? true : true
			r }`,
	} {
		path := filepath.Join(t.TempDir(), "p.poly")
		if err := os.WriteFile(path, []byte("package p.v1\n"+source+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		loaded, err := load.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := lower.File(loaded); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
