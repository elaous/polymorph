package eval_test

import (
	"strconv"
	"strings"
	"testing"
	"time"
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
		"syntax":                         {"project \"p\"\nlet x = cel(\"1 +\")\n", "2:9: cel: expression 1:4: Syntax error"},
		"undeclared":                     {"project \"p\"\nlet x = cel(\"nothing + 1\")\n", "2:9: cel: expression 1:1: undeclared reference to 'nothing'"},
		"type":                           {"project \"p\"\nlet x = cel(\"1 + 'a'\")\n", "2:9: cel: expression 1:3: found no matching overload"},
		"runtime":                        {"project \"p\"\nlet zero = 0\nlet x = cel(\"1 / zero\")\n", "3:9: cel: division by zero"},
		"no such key":                    {"project \"p\"\nlet m = {a: 1}\nlet x = cel(\"m.b\")\n", "3:9: cel: no such key: b"},
		"arity":                          {"project \"p\"\nlet x = cel()\n", "2:9: cel takes 1 argument(s), got 0"},
		"not a string":                   {"project \"p\"\nlet x = cel(1)\n", "2:9: cel argument 1 must be a string, not int"},
		"too long":                       {"project \"p\"\nlet x = cel(\"" + strings.Repeat("1+", 3000) + "1\")\n", "2:9: a cel expression is limited to 4096 characters"},
		"later":                          {"project \"p\"\nlet x = cel(\"c.size\")\ncache c {\n  size = \"a\"\n}\n", "2:9: cel: expression 1:1: undeclared reference to 'c'"},
		"nothing but a name in a string": {"project \"p\"\nlet x = cel(\"zzz\")\n", "undeclared reference to 'zzz'"},
	} {
		_, err := run(t, c.src, nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

func TestCelResultsPolymorphHasNoValueFor(t *testing.T) {
	for expr, want := range map[string]string{
		"1.5":                     "the result is a double, which polymorph has no value for",
		"null":                    "the result is a null_type, which polymorph has no value for",
		"b'abc'":                  "the result is a bytes, which polymorph has no value for",
		"[1.5]":                   "the result is a double, which polymorph has no value for",
		"{1: 2}":                  "a result map key has the type int; keys must be strings",
		"duration('1h')":          "the result is a google.protobuf.Duration, which polymorph has no value for",
		"18446744073709551615u":   "does not fit an int",
		"9223372036854775807 + 1": "integer overflow",
		"{'a': {'b': [1.5]}}":     "a: b: the result is a double",
	} {
		_, err := run(t, "project \"p\"\nlet x = cel(\""+strings.ReplaceAll(expr, `"`, `\"`)+"\")\n", nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", expr, err, want)
		}
	}
}

func TestCelHasNoClockOrTimestamps(t *testing.T) {
	for _, expr := range []string{"timestamp('2020-01-01T00:00:00Z').getHours('Local')", "timestamp('2020-01-01T00:00:00Z').getHours('Europe/Paris')", "now()"} {
		_, err := run(t, "project \"p\"\nlet x = cel(\""+expr+"\")\n", nil)
		if err == nil || !strings.Contains(err.Error(), "undeclared reference") {
			t.Errorf("%s: got %v", expr, err)
		}
	}
	t.Setenv("TZ", "Asia/Tokyo")
	got := mustRun(t, "project \"p\"\ncache c {\n  size = str(cel(\"duration('90m').getHours()\"))\n}\n", nil)
	if !strings.Contains(got, `"size":"1"`) {
		t.Errorf("a duration getter does not depend on the host: %s", got)
	}
}

func TestCelCostIsLimited(t *testing.T) {
	_, err := run(t, "project \"p\"\nlet xs = range(300)\nlet x = cel(\"xs.map(a, xs.map(b, xs.map(c, a + b + c))).size()\")\n", nil)
	if err == nil || !strings.Contains(err.Error(), "cel: the expression costs more than 1000000") {
		t.Errorf("got %v", err)
	}
}

func TestCelBindsOnlyTheNamesTheExpressionUses(t *testing.T) {
	// l30 holds 2^30 leaves when copied; naming it is refused, mentioning it in text is free.
	src := "project \"p\"\nlet l0 = [0]\n"
	for i := 1; i <= 30; i++ {
		src += "let l" + strconv.Itoa(i) + " = [l" + strconv.Itoa(i-1) + ", l" + strconv.Itoa(i-1) + "]\n"
	}
	start := time.Now()
	got := mustRun(t, src+"cache c {\n  size = str(cel(\"'l30 l29'.size()\"))\n}\n", nil)
	if !strings.Contains(got, `"size":"7"`) {
		t.Errorf("got %s", got)
	}
	_, err := run(t, src+"let x = cel(\"l30.size()\")\n", nil)
	if err == nil || !strings.Contains(err.Error(), "the values the expression names are too large") {
		t.Errorf("got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("took %s", elapsed)
	}
}

func TestCelCallsCountAgainstTheStepLimit(t *testing.T) {
	start := time.Now()
	_, err := run(t, "project \"p\"\nfor i in range(0, 100000) {\n  for j in range(0, 5) {\n    let a = cel(\"1\")\n  }\n}\n", nil)
	if err == nil || !strings.Contains(err.Error(), "needs more than 2000000 steps") {
		t.Errorf("got %v", err)
	}
	_, err = run(t, "project \"p\"\nlet big = range(0, 100000)\nfor i in range(0, 2000) {\n  let a = cel(\"big.size()\")\n}\n", nil)
	if err == nil || !strings.Contains(err.Error(), "needs more than 2000000 steps") {
		t.Errorf("a large value handed over again and again: got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Errorf("took %s", elapsed)
	}
}

func TestCelReusesACompiledExpression(t *testing.T) {
	start := time.Now()
	got := mustRun(t, "project \"p\"\nlet n = 0\nfor i in range(0, 20000) {\n  let a = cel(\"n + 1\")\n}\ncache c {\n  size = str(cel(\"n + 1\"))\n}\n", nil)
	if !strings.Contains(got, `"size":"1"`) {
		t.Errorf("got %s", got)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("20000 calls of one expression took %s", elapsed)
	}
}

func TestCelEnvFieldsOfAResourceAreErrorsWhenTouched(t *testing.T) {
	head := "project \"p\"\nenv DOMAIN = \"x\"\ncache c {\n  size = \"a\"\n  engine = \"x.${DOMAIN}\"\n}\n"
	got := mustRun(t, head+"blob b {\n  path = cel(\"has(c.engine) ? c.size : 'n'\")\n}\n", nil)
	if !strings.Contains(got, `"path":"a"`) {
		t.Errorf("the other fields and has() still work: %s", got)
	}
	for name, src := range map[string]string{
		"direct":         head + "let x = cel(\"c.engine\")\n",
		"through a list": head + "let l = [c]\nlet x = cel(\"l[0].engine\")\n",
		"through a map":  head + "let m = {k: c}\nlet x = cel(\"m.k.engine\")\n",
	} {
		_, err := run(t, src, nil)
		if err == nil || !strings.Contains(err.Error(), "engine of c depends on env DOMAIN") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestCelScoping(t *testing.T) {
	got := mustRun(t, `
project "p"
const (
  A = 1
  B = cel("iota * 10 + A")
)
let n = "outer"
for n in ["inner"] {
  cache c {
    size = cel("n")
  }
}
let size = 3
let string = "s"
cache d {
  engine = str(cel("size(string) + size"))
  size = str(B)
}`, nil)
	for _, want := range []string{`"size":"inner"`, `"engine":"4"`, `"size":"11"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestCelLargeAndEmptyResults(t *testing.T) {
	got := mustRun(t, "project \"p\"\ncache c {\n  size = str(cel(\"9007199254740993\"))\n  engine = cel(\"[]\")\n  network = cel(\"{}\")\n}\n", nil)
	for _, want := range []string{`"size":"9007199254740993"`, `"engine":[]`, `"network":{}`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestCelResultNestingFollowsTheLanguage(t *testing.T) {
	src := "project \"p\"\nlet l0 = [0]\n"
	for i := 1; i <= 70; i++ {
		src += "let l" + strconv.Itoa(i) + " = [l" + strconv.Itoa(i-1) + "]\n"
	}
	got := mustRun(t, src+"cache c {\n  size = cel(\"l70\")\n}\n", nil)
	if !strings.Contains(got, `"size":[[[[`) {
		t.Errorf("a list nested 70 deep is refused: %.80s", got)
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
