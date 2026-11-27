package eval_test

import (
	"strings"
	"testing"
)

func TestCelDecidesAConditionFromParamsAndValues(t *testing.T) {
	src := `
project "p"
param stage = "prod"
let regions = ["eu-west-1", "us-east-1", "eu-central-1"]
if cel("stage == 'prod' && regions.filter(r, r.startsWith('eu')).size() == 2") {
  cache c {
    size = "medium"
  }
} else {
  cache c {
    size = "micro"
  }
}`
	if got := mustRun(t, src, nil); !strings.Contains(got, `"size":"medium"`) {
		t.Errorf("prod: %s", got)
	}
	if got := mustRun(t, src, map[string]string{"stage": "dev"}); !strings.Contains(got, `"size":"micro"`) {
		t.Errorf("dev: %s", got)
	}
}

func TestCelResultsAreInts(t *testing.T) {
	got := mustRun(t, `
project "p"
let sizes = [1, 2, 3]
cache c {
  engine = str(cel("sizes.map(s, s * 10)[2]"))
  size = str(cel("size(sizes) + 1"))
}`, nil)
	if !strings.Contains(got, `"engine":"30"`) || !strings.Contains(got, `"size":"4"`) {
		t.Errorf("got %s", got)
	}
}

func TestCelReturnsStringsListsAndMaps(t *testing.T) {
	got := mustRun(t, `
project "p"
let names = ["b", "a"]
cache c {
  engine = cel("'x-' + names[0] + 'y'.upperAscii()")
  size = cel("names.map(n, n + '!')")
  network = cel("{'vpc': 'v', 'a': 'z'}")
}`, nil)
	for _, want := range []string{`"engine":"x-bY"`, `"size":["b!","a!"]`, `"network":{"a":"z","vpc":"v"}`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestCelSeesLoopVariablesAndResources(t *testing.T) {
	got := mustRun(t, `
project "p"
cache base {
  size = "small"
}
for i, region in ["eu", "us"] {
  blob "b-${region}" {
    path = cel("region + '/' + string(i) + '/' + base.size + '/' + base.name + '/' + base.kind")
  }
}`, nil)
	for _, want := range []string{`"path":"eu/0/small/base/cache"`, `"path":"us/1/small/base/cache"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestCelSeesAResourceThatReferencesAnother(t *testing.T) {
	got := mustRun(t, `
project "p"
dns d {
  domain = "x.test"
}
cert c {
  dns = d
}
blob b {
  path = cel("c.dns + ':' + c.name")
}`, nil)
	if !strings.Contains(got, `"path":"d:c"`) {
		t.Errorf("got %s", got)
	}
}

func TestCelCannotReadEnvValues(t *testing.T) {
	_, err := run(t, "project \"p\"\nenv DOMAIN = \"x\"\nlet host = \"a.${DOMAIN}\"\nif cel(\"DOMAIN == 'x'\") {\n}\n", nil)
	if err == nil || !strings.Contains(err.Error(), "cel cannot use DOMAIN: it is an env variable") {
		t.Errorf("got %v", err)
	}
	_, err = run(t, "project \"p\"\nenv DOMAIN = \"x\"\nlet host = \"a.${DOMAIN}\"\nif cel(\"host == 'a.x'\") {\n}\n", nil)
	if err == nil || !strings.Contains(err.Error(), "cel cannot use host: it depends on env DOMAIN") {
		t.Errorf("got %v", err)
	}
	_, err = run(t, "project \"p\"\nenv DOMAIN = \"x\"\nif cel(\"'a' == '${DOMAIN}'\") {\n}\n", nil)
	if err == nil || !strings.Contains(err.Error(), "the expression of cel depends on env DOMAIN") {
		t.Errorf("got %v", err)
	}
}

func TestCelErrorsPointAtTheCall(t *testing.T) {
	for name, c := range map[string]struct{ src, want string }{
		"syntax":       {"project \"p\"\nlet x = cel(\"1 +\")\n", "2:9: cel:"},
		"undeclared":   {"project \"p\"\nlet x = cel(\"nothing + 1\")\n", "undeclared reference to 'nothing'"},
		"type":         {"project \"p\"\nlet x = cel(\"1 + 'a'\")\n", "cel:"},
		"runtime":      {"project \"p\"\nlet zero = 0\nlet x = cel(\"1 / zero\")\n", "3:9: cel:"},
		"no such key":  {"project \"p\"\nlet m = {a: 1}\nlet x = cel(\"m.b\")\n", "cel:"},
		"arity":        {"project \"p\"\nlet x = cel()\n", "cel takes 1 argument(s), got 0"},
		"not a string": {"project \"p\"\nlet x = cel(1)\n", "cel argument 1 must be a string, not int"},
		"too long":     {"project \"p\"\nlet x = cel(\"" + strings.Repeat("1+", 3000) + "1\")\n", "limited to 4096 characters"},
	} {
		_, err := run(t, c.src, nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

func TestCelResultsPolymorphHasNoValueFor(t *testing.T) {
	for name, expr := range map[string]string{"double": "1.5", "null": "null", "bytes": "b'abc'", "double in a list": "[1.5]", "int keys": "{1: 2}", "timestamp": "timestamp('2020-01-01T00:00:00Z')"} {
		_, err := run(t, "project \"p\"\nlet x = cel(\""+strings.ReplaceAll(expr, `"`, `\"`)+"\")\n", nil)
		if err == nil || !strings.Contains(err.Error(), "cel:") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestCelCostIsLimited(t *testing.T) {
	_, err := run(t, "project \"p\"\nlet xs = range(300)\nlet x = cel(\"xs.map(a, xs.map(b, xs.map(c, a + b + c))).size()\")\n", nil)
	if err == nil || !strings.Contains(err.Error(), "cel:") {
		t.Errorf("got %v", err)
	}
}

func TestCelIsDeterministic(t *testing.T) {
	src := "project \"p\"\nlet m = {z: 1, a: 2, m: 3}\ncache c {\n  network = cel(\"m\")\n}\n"
	first := mustRun(t, src, nil)
	for i := 0; i < 20; i++ {
		if got := mustRun(t, src, nil); got != first {
			t.Fatalf("run %d differs: %s vs %s", i, got, first)
		}
	}
	if !strings.Contains(first, `"network":{"a":2,"m":3,"z":1}`) {
		t.Errorf("keys are not sorted: %s", first)
	}
}

func TestCelIsABuiltinNameAndWorksInsideLoopsAndNames(t *testing.T) {
	if _, err := run(t, "project \"p\"\nlet cel = 1\n", nil); err == nil || !strings.Contains(err.Error(), "cel is a built-in function") {
		t.Errorf("got %v", err)
	}
	got := mustRun(t, "project \"p\"\nfor i in range(cel(\"1 + 2\")) {\n  cache \"c-${i}\" {\n    size = \"micro\"\n  }\n}\n", nil)
	for _, want := range []string{`"c-0"`, `"c-1"`, `"c-2"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestCelIgnoresVariablesItDoesNotName(t *testing.T) {
	got := mustRun(t, "project \"p\"\nenv DOMAIN = \"x\"\nlet host = \"a.${DOMAIN}\"\nlet n = 2\ncache c {\n  size = str(cel(\"n * 2\"))\n}\n", nil)
	if !strings.Contains(got, `"size":"4"`) {
		t.Errorf("got %s", got)
	}
}
