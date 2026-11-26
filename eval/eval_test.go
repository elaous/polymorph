package eval_test

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/syntax"
)

func run(t *testing.T, src string, env map[string]string) (string, error) {
	t.Helper()
	file, err := syntax.Parse(src)
	if err != nil {
		return "", err
	}
	result, err := eval.Evaluate(file, eval.Options{Env: func(name string) (string, bool) {
		v, ok := env[name]
		return v, ok
	}})
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(result)
	return string(out), err
}

func mustRun(t *testing.T, src string, env map[string]string) string {
	t.Helper()
	out, err := run(t, src, env)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return out
}

func TestResourceFieldsAndBlocks(t *testing.T) {
	got := mustRun(t, `
project "shop"
cache sessions {
  size = "small"
  network { vpc = "default" }
}`, nil)
	want := `{"project":"shop","resources":[{"kind":"cache","name":"sessions","fields":{"size":"small","network":{"vpc":"default"}}}]}`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestLoopsCreateOneResourcePerItem(t *testing.T) {
	got := mustRun(t, `
project "p"
for i in range(3) {
  blob "b-${i}" { path = "p${i * 2}" }
}
for region in ["eu", "us"] {
  cache "c-${region}" { size = "micro" }
}`, nil)
	for _, name := range []string{`"b-0"`, `"b-2"`, `"c-eu"`, `"c-us"`, `"path":"p4"`} {
		if !strings.Contains(got, name) {
			t.Errorf("missing %s in %s", name, got)
		}
	}
}

func TestLoopIndexAndMap(t *testing.T) {
	got := mustRun(t, `
project "p"
for i, name in ["a", "b"] { blob "${name}" { order = i } }
for k, v in { x: 1, y: 2 } { cache "${k}" { size = str(v) } }`, nil)
	for _, want := range []string{`"order":0`, `"order":1`, `"name":"y","fields":{"size":"2"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestConditionals(t *testing.T) {
	src := `
project "p"
let prod = env("STAGE", "dev") == "prod"
cache c {
  if prod { size = "medium" } else if env("STAGE", "dev") == "dev" { size = "small" } else { size = "micro" }
}`
	for stage, want := range map[string]string{"prod": "medium", "dev": "small", "x": "micro"} {
		if got := mustRun(t, src, map[string]string{"STAGE": stage}); !strings.Contains(got, `"size":"`+want+`"`) {
			t.Errorf("STAGE=%s: %s", stage, got)
		}
	}
	if got := mustRun(t, src, nil); !strings.Contains(got, `"small"`) {
		t.Errorf("default stage: %s", got)
	}
}

func TestIotaImplicitRepetition(t *testing.T) {
	got := mustRun(t, `
project "p"
const (
  A = iota * 10
  B
  C
)
cache c { a = A; b = B; c = C }
const (
  Free = iota
  Pro
  Team
)
cache d { tier = Team }`, nil)
	for _, want := range []string{`"a":0,"b":10,"c":20`, `"tier":2`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestReferencesBetweenResources(t *testing.T) {
	got := mustRun(t, `
project "p"
cache sessions { size = "small" }
instance web { size = sessions.size }`, nil)
	if !strings.Contains(got, `"name":"web","fields":{"size":"small"}`) {
		t.Fatal(got)
	}
}

var uuidShape = regexp.MustCompile(`"[0-9a-f]{8}-[0-9a-f]{4}-5[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}"`)

func TestUUIDAndRandomAreStable(t *testing.T) {
	src := `
project "p"
blob b {
  id = uuid("main")
  other = uuid("second")
  n = random_int("n", 5, 9)
  s = random_string("s", 12)
}`
	first := mustRun(t, src, nil)
	if first != mustRun(t, src, nil) {
		t.Fatal("output changed between runs")
	}
	if len(uuidShape.FindAllString(first, -1)) != 2 {
		t.Fatalf("expected two version 5 uuids in %s", first)
	}
	var parsed struct {
		Resources []struct {
			Fields struct {
				ID, Other string
				N         int
				S         string
			}
		}
	}
	if err := json.Unmarshal([]byte(first), &parsed); err != nil {
		t.Fatal(err)
	}
	f := parsed.Resources[0].Fields
	if f.ID == f.Other || f.N < 5 || f.N > 9 || !regexp.MustCompile(`^[a-z0-9]{12}$`).MatchString(f.S) {
		t.Fatalf("unexpected values: %+v", f)
	}
	if other := mustRun(t, strings.Replace(src, `"p"`, `"q"`, 1), nil); other == first {
		t.Fatal("values must depend on the project")
	}
}

func TestRandomIntCoversRange(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		out := mustRun(t, `project "p"
blob b { n = random_int("k`+string(rune('a'+i%26))+strings.Repeat("x", i/26)+`", 0, 3) }`, nil)
		seen[out] = true
	}
	if len(seen) != 4 {
		t.Fatalf("expected 4 distinct values, got %d", len(seen))
	}
}

func TestErrorsPointAtTheSource(t *testing.T) {
	cases := map[string]string{
		"no project declared":                   ``,
		"3:10: nope is not defined":             "project \"p\"\ncache c {\n  size = nope\n}",
		"3:1: \"c\" is already used":            "project \"p\"\ncache c {}\ncache c {}",
		"4:3: size is set twice":                "project \"p\"\ncache c {\n  size = \"a\"\n  size = \"b\"\n}",
		"is not set and env has no default":     "project \"p\"\ncache c { size = env(\"MISSING\") }",
		"declare the project before using uuid": "let x = uuid(\"k\")\nproject \"p\"",
		"iota can only be used inside a const":  "project \"p\"\nlet x = iota",
		"division by zero":                      "project \"p\"\nlet x = 1 / 0",
		"+ cannot be applied to string and int": "project \"p\"\nlet x = \"a\" + 1",
		"for needs a list or map, not int":      "project \"p\"\nfor i in 3 { cache c {} }",
		"is a built-in function":                "project \"p\"\nlet len = 1",
		"range of 200000 items is too large":    "project \"p\"\nlet x = range(200000)",
	}
	for want, src := range cases {
		_, err := run(t, src, nil)
		if err == nil {
			t.Errorf("%q: expected an error", want)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("want %q in error, got %q", want, err)
		}
	}
}
