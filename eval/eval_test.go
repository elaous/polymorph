package eval_test

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/syntax"
)

func run(t *testing.T, src string, params map[string]string) (string, error) {
	t.Helper()
	file, err := syntax.Parse(src)
	if err != nil {
		return "", err
	}
	result, err := eval.Evaluate(file, eval.Options{Params: params})
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(result)
	return string(out), err
}

func mustRun(t *testing.T, src string, params map[string]string) string {
	t.Helper()
	out, err := run(t, src, params)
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
	want := `{"project":"shop","env":[],"resources":[{"kind":"cache","name":"sessions","fields":{"size":"small","network":{"vpc":"default"}}}]}`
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
param stage = "dev"
let prod = stage == "prod"
cache c {
  if prod { size = "medium" } else if stage == "dev" { size = "small" } else { size = "micro" }
}`
	for stage, want := range map[string]string{"prod": "medium", "dev": "small", "x": "micro"} {
		if got := mustRun(t, src, map[string]string{"stage": stage}); !strings.Contains(got, `"size":"`+want+`"`) {
			t.Errorf("stage=%s: %s", stage, got)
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

func TestLogicalOperators(t *testing.T) {
	got := mustRun(t, `project "p"
cache c { a = true && false; b = true || false; c = !(true && false); d = 1 < 2 && "a" < "b" }`, nil)
	if !strings.Contains(got, `"a":false,"b":true,"c":true,"d":true`) {
		t.Fatal(got)
	}
	if _, err := run(t, "project \"p\"\nlet x = false && nope", nil); err != nil {
		t.Fatalf("&& must not evaluate its right side after false: %v", err)
	}
}

func TestLimitsAndOverflowAreErrors(t *testing.T) {
	grow := "project \"p\"\nlet a = \"0123456789\"\n"
	prev := "a"
	for i := 0; i < 12; i++ {
		name := "s" + strings.Repeat("x", i)
		grow += "let " + name + " = \"" + strings.Repeat("${"+prev+"}", 8) + "\"\n"
		prev = name
	}
	cases := map[string]string{
		"integer overflow":          "project \"p\"\nlet n = 9223372036854775807 + 1",
		"integer overflow ":         "project \"p\"\nlet n = 9223372036854775807 * 2",
		"integer overflow  ":        "project \"p\"\nlet n = -9223372036854775807 - 2",
		"integer overflow   ":       "project \"p\"\nlet n = -(-9223372036854775807 - 1)",
		"is too large":              "project \"p\"\nlet r = range(-9223372036854775807 - 1, 9223372036854775807)",
		"more than 2000000 steps":   "project \"p\"\nfor i in range(100000) { for j in range(100000) { let a = 1 } }",
		"string is longer":          grow,
		"list is longer":            "project \"p\"\nlet a = range(100000)\nlet b = a + a",
		"more than 10000 resources": "project \"p\"\nfor i in range(10001) { cache \"c${i}\" {} }",
	}
	for want, src := range cases {
		if _, err := run(t, src, nil); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if got := mustRun(t, "project \"p\"\nlet n = 9223372036854775806 + 1\ncache c { n = n }", nil); !strings.Contains(got, "9223372036854775807") {
		t.Fatal(got)
	}
}

func TestProjectRules(t *testing.T) {
	cases := map[string]string{
		"before the first resource": "cache a {}\nproject \"x\"",
		"at the top level":          "if true { project \"x\" }",
	}
	for want, src := range cases {
		if _, err := run(t, src, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if _, err := run(t, "param stage = \"d\"\nproject \"x\"\ncache c { s = stage }", nil); err != nil {
		t.Fatalf("let before project is allowed: %v", err)
	}
}

func TestLoopScopes(t *testing.T) {
	if got := mustRun(t, "project \"p\"\nfor a in [2] { let a = 3; cache \"c${a}\" {} }", nil); !strings.Contains(got, `"c3"`) {
		t.Fatal(got)
	}
	if _, err := run(t, "project \"p\"\nfor len in [1] { cache c {} }", nil); err == nil || !strings.Contains(err.Error(), "built-in") {
		t.Fatalf("got %v", err)
	}
}

func TestSmallDetails(t *testing.T) {
	if got := mustRun(t, `project "p"`, nil); got != `{"project":"p","env":[],"resources":[]}` {
		t.Fatal(got)
	}
	if got := mustRun(t, "project \"p\"\ncache c { n = len(\"é\") }", nil); !strings.Contains(got, `"n":1`) {
		t.Fatal(got)
	}
	_, err := run(t, "project \"p\"\nlet x = 1 + len(1)", nil)
	if err == nil || !strings.HasPrefix(err.Error(), "2:13:") {
		t.Fatalf("builtin errors point at the function name, got %v", err)
	}
}

func TestParams(t *testing.T) {
	src := `project "p"
param region = "eu"
param replicas int
param debug bool = false
for i in range(replicas) { cache "c-${region}-${i}" { debug = debug } }`
	got := mustRun(t, src, map[string]string{"region": "us", "replicas": "2", "debug": "true"})
	for _, want := range []string{`"c-us-0"`, `"c-us-1"`, `"debug":true`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if got := mustRun(t, src, map[string]string{"replicas": "1"}); !strings.Contains(got, `"c-eu-0"`) || !strings.Contains(got, `"debug":false`) {
		t.Errorf("defaults: %s", got)
	}
	cases := map[string]struct {
		src    string
		params map[string]string
	}{
		"param replicas has no default; pass -p replicas=<value>": {src, nil},
		`"x" is not one`:                           {src, map[string]string{"replicas": "x"}},
		"no param named other is declared":         {src, map[string]string{"replicas": "1", "other": "1"}},
		"param n is int but its default is string": {"project \"p\"\nparam n int = \"a\"", nil},
		"param must be declared at the top level":  {"project \"p\"\nif true { param n = 1 }", nil},
	}
	for want, c := range cases {
		if _, err := run(t, c.src, c.params); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestEnvSurvivesEvaluation(t *testing.T) {
	got := mustRun(t, `project "p"
env ENV_DOMAIN
env STAGE = "dev"
param region = "eu"
blob_store b {
  host = "api.${ENV_DOMAIN}"
  stage = STAGE
  plain = "${region}.example"
  joined = "a-" + ENV_DOMAIN + "-b"
  opts = { k: STAGE }
  list = [ENV_DOMAIN, "x"]
}`, nil)
	for _, want := range []string{
		`"env":[{"name":"ENV_DOMAIN"},{"name":"STAGE","default":"dev"}]`,
		`"host":{"$template":["api.",{"$env":"ENV_DOMAIN"}]}`,
		`"stage":{"$env":"STAGE","default":"dev"}`,
		`"plain":"eu.example"`,
		`"joined":{"$template":["a-",{"$env":"ENV_DOMAIN"},"-b"]}`,
		`"opts":{"k":{"$env":"STAGE","default":"dev"}}`,
		`"list":[{"$env":"ENV_DOMAIN"},"x"]`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
}

func TestEnvValuesCannotDriveEvaluation(t *testing.T) {
	prefix := "project \"p\"\nenv X\nenv N = \"3\"\n"
	cases := map[string]string{
		"this condition depends on env X":          "if X { cache c {} }",
		"this expression depends on env X":         "let a = X == \"a\"",
		"this loop depends on env N":               "for i in N { cache c {} }",
		"the name of the cache depends on env X":   "cache \"${X}\" {}",
		"the arguments of upper depends on env X":  "let a = upper(X)",
		"a map key depends on env X":               "let a = { \"${X}\": 1 }",
		"this index depends on env X":              "let a = [1][X]",
		"this selection depends on env X":          "let a = X.y",
		"this expression depends on env N":         "let a = -N",
		"Y is not defined":                         "let a = Y",
		"env X is already declared":                "env X",
		"env must be declared at the top level":    "if true { env Z }",
		"the default of env Z must be a string":    "env Z = 1",
		"the default of env Z depends on env X":    "env Z = X",
		"+ cannot be applied to env value and int": "let a = X + 1",
	}
	for want, body := range cases {
		if _, err := run(t, prefix+body, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	for want, body := range map[string]string{
		"X is already declared in this scope": "let X = 1",
		"X is an env variable":                "for X in [1] { cache c {} }",
		"is an env variable; pick another":    "if true { let X = 1 }",
	} {
		if _, err := run(t, prefix+body, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestNestedEnvValuesAreAlsoDeferred(t *testing.T) {
	prefix := "project \"p\"\nenv A = \"a\"\n"
	cases := map[string]string{
		"this comparison depends on env A":           "let v = [A] == [A]",
		"this comparison depends on env A ":          "let v = {a: A} != {a: \"a\"}",
		"the arguments of contains depends on env A": "let v = contains([A], \"a\")",
		"the arguments of join depends on env A":     "let v = join([A], \",\")",
		"the arguments of str depends on env A":      "let v = str([A])",
		"map keys cannot start with $":               "let v = {\"$env\": 1}",
	}
	for want, body := range cases {
		if _, err := run(t, prefix+body, nil); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	// Reading an element does not look inside the list it came from.
	if got := mustRun(t, prefix+"let l = [A, \"x\"]\ncache c { first = l[0]; all = l }", nil); !strings.Contains(got, `"first":{"$env":"A","default":"a"}`) {
		t.Fatal(got)
	}
}

func TestTemplatesAreSizeLimited(t *testing.T) {
	src := "project \"p\"\nenv A = \"a\"\nlet a0 = A\n"
	for i := 1; i <= 27; i++ {
		src += "let a" + strconv.Itoa(i) + " = a" + strconv.Itoa(i-1) + " + a" + strconv.Itoa(i-1) + "\n"
	}
	if _, err := run(t, src, nil); err == nil || !strings.Contains(err.Error(), "string is longer than") {
		t.Fatalf("got %v", err)
	}
	src = "project \"p\"\nenv A = \"a\"\nlet a0 = \"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\" + A\n"
	for i := 1; i <= 24; i++ {
		src += "let a" + strconv.Itoa(i) + " = \"${a" + strconv.Itoa(i-1) + "}${a" + strconv.Itoa(i-1) + "}\"\n"
	}
	if _, err := run(t, src, nil); err == nil || !strings.Contains(err.Error(), "string is longer than") {
		t.Fatalf("got %v", err)
	}
}

func TestParamAndEnvAreOnlyDeclarationsBeforeAName(t *testing.T) {
	got := mustRun(t, `project "p"
let param = 1
cache c { param = param; env = 2 }`, nil)
	if !strings.Contains(got, `"param":1,"env":2`) {
		t.Fatal(got)
	}
}

func TestEnvNamesCannotBeShadowedOrReused(t *testing.T) {
	prefix := "project \"p\"\nenv X = \"a\"\n"
	cases := map[string]string{
		"X is an env variable":                    "for X in [1] { cache c {} }",
		"X is an env variable ":                   "for i, X in [1] { cache c {} }",
		"X is already declared in this scope":     "const X = 1",
		"X is already declared in this scope ":    "param X = 1",
		"X is an env variable; pick another name": "cache c { let X = 1 }",
		`"X" is an env variable; give the cache`:  "cache X {}",
		"iota is reserved":                        "const ( A = iota )\nenv iota",
		"env is not defined; declare a variable":  "let a = env.X",
	}
	for want, body := range cases {
		if _, err := run(t, prefix+body, nil); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if _, err := run(t, "project \"p\"\ncache X {}\nenv X = \"a\"", nil); err == nil || !strings.Contains(err.Error(), `"X" is already used by the cache`) {
		t.Errorf("env after a resource of the same name: %v", err)
	}
	if _, err := run(t, "project \"p\"\nlet X = 1\nenv X", nil); err == nil || !strings.Contains(err.Error(), "X is already declared in this scope") {
		t.Errorf("env after a let of the same name: %v", err)
	}
}

func TestResourcesAreValuesThatOtherResourcesCanReference(t *testing.T) {
	got := mustRun(t, `project "p"
cache base { provider = "aws" }
cache top { parent = base; peers = [base] }
for n in ["a", "b"] {
  let d = cache "${n}_cache" { provider = "aws" }
  blob_store "${n}_store" { cache = d }
}`, nil)
	for _, want := range []string{
		`"name":"top","fields":{"parent":{"$ref":"base"},"peers":[{"$ref":"base"}]}`,
		`"name":"b_store","fields":{"cache":{"$ref":"b_cache"}}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	if strings.Count(got, `"kind":"cache"`) != 4 {
		t.Errorf("each resource is listed once: %s", got)
	}
}

func TestResourceBindingRules(t *testing.T) {
	cases := map[string]string{
		"a resource cannot be declared inside another resource": "cache c { let d = cache d {} }",
		"is already used by the cache declared before it":       "let a = cache x {}\nlet b = cache x {}",
		"later is not defined":                                  "cache c { r = later }\ncache later {}",
	}
	for want, body := range cases {
		if _, err := run(t, "project \"p\"\n"+body, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestResourceNamesAndVariablesDoNotShareNames(t *testing.T) {
	cases := map[string]string{
		`"region" is already a variable in scope`:                "let region = \"eu\"\ncache region {}",
		"a is already the name of the cache declared before":     "cache a {}\nlet a = 1",
		"a is already the name of the cache declared before ":    "cache a {}\nfor a in [1] { cache c {} }",
		"a is already the name of the cache declared before  ":   "cache a {}\nparam a = 1",
		"a resource cannot be declared inside another resource":  "cache c {\n  if false { let d = cache d {} }\n}",
		"a resource cannot be declared inside another resource ": "cache c {\n  for i in [] { let d = cache d {} }\n}",
	}
	for want, body := range cases {
		if _, err := run(t, "project \"p\"\n"+body, nil); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

func TestResourceNameAndKindAreReadable(t *testing.T) {
	got := mustRun(t, "project \"p\"\ncache base { size = \"small\" }\nblob_store b { label = base.name; type = base.kind; size = base.size }", nil)
	if !strings.Contains(got, `"label":"base","type":"cache","size":"small"`) {
		t.Fatal(got)
	}
}

func TestLoopDeclaredResourcesAreUsableByTheirComputedNameAfterTheLoop(t *testing.T) {
	got := mustRun(t, `project "p"
for n in ["a", "b"] {
  cache "${n}_cache" { provider = "aws" }
}
blob_store s { first = a_cache; second = b_cache; name = a_cache.name }`, nil)
	if !strings.Contains(got, `"first":{"$ref":"a_cache"},"second":{"$ref":"b_cache"},"name":"a_cache"`) {
		t.Fatal(got)
	}
	if _, err := run(t, "project \"p\"\nblob_store s { x = c_cache }\nfor n in [\"c\"] {\n  cache \"${n}_cache\" {}\n}", nil); err == nil || !strings.Contains(err.Error(), "c_cache is not defined") {
		t.Fatalf("a computed name is not usable before its loop: %v", err)
	}
}
