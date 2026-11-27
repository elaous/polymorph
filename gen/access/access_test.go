package access

import (
	"os"
	"strings"
	"testing"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/schema"
	"github.com/elaous/polymorph/syntax"
)

func evaluate(t *testing.T, src string) *eval.Result {
	t.Helper()
	data, err := os.ReadFile("../../testdata/cloudgear.binpb")
	if err != nil {
		t.Fatal(err)
	}
	sch, err := schema.Load(data, "cloudgear")
	if err != nil {
		t.Fatal(err)
	}
	file, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	result, err := eval.Evaluate(file, eval.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if problems := sch.Check(result); len(problems) > 0 {
		t.Fatalf("the source does not match the schema: %v", problems[0])
	}
	return result
}

const head = `project "p"
blob_store uploads {
  provider = "aws"
  bucket = "bucket-u"
  path = "img"
}
blob_store_web_site site {
  provider = "aws"
  bucket = "bucket-s"
}
`

func router(access string) string {
	return head + "function_router api {\n  provider = \"aws\"\n  routes = [{ method: \"GET\", path: \"/a\", handler: \"./a.go\", access: " + access + " }]\n}\n"
}

func TestAnAccessListThatFollowsTheRulesPasses(t *testing.T) {
	for _, access := range []string{
		`[{ store: uploads, intents: ["read", "list"] }]`,
		`[{ store: uploads, intents: ["read"], path: "img/x" }, { store: site, intents: ["write", "delete"], path: "a/b/" }]`,
		`[]`,
	} {
		if err := Check(evaluate(t, router(access)), true); err != nil {
			t.Errorf("%s: %v", access, err)
		}
	}
}

func TestEveryRuleHasItsOwnError(t *testing.T) {
	cases := map[string]string{
		`[{ store: uploads, intents: [] }]`:                                     "give at least one intent",
		`[{ store: uploads, intents: ["read", "read"] }]`:                       `intent "read" is listed twice`,
		`[{ store: uploads, intents: ["read"], path: "other/x" }]`:              `is not inside the path "img/" of store uploads`,
		`[{ store: uploads, intents: ["read"], path: "img" }]`:                  "",
		`[{ store: uploads, intents: ["read"], path: "img/../x" }]`:             `invalid path "img/../x"`,
		`[{ store: uploads, intents: ["read"], path: "img/*" }]`:                `"*", "?" and "$" are not allowed`,
		`[{ store: uploads, intents: ["read"], path: "imgs" }]`:                 `is not inside the path "img/"`,
		`[{ store: site, intents: ["read"], path: "../x" }]`:                    `invalid path "../x"`,
		`[{ store: uploads, intents: ["read"] }, { store: site, intents: [] }]`: "access[1]: give at least one intent",
	}
	for access, want := range cases {
		err := Check(evaluate(t, router(access)), true)
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", access, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", access, err, want)
		}
	}
}

func TestAGeneratorWithoutAccessRefusesIt(t *testing.T) {
	err := Check(evaluate(t, router(`[{ store: uploads, intents: ["read"] }]`)), false)
	if err == nil || !strings.Contains(err.Error(), "access is not supported by this generator") {
		t.Fatalf("got %v", err)
	}
	if err := Check(evaluate(t, router(`[]`)), false); err != nil {
		t.Fatalf("an empty list is no access: %v", err)
	}
}

func TestTheErrorNamesTheRouteAndTheEntry(t *testing.T) {
	err := Check(evaluate(t, router(`[{ store: uploads, intents: [] }]`)), true)
	if err == nil || !strings.HasPrefix(err.Error(), "function_router api routes[0] access[0]: ") {
		t.Fatalf("got %v", err)
	}
}

func envSource(storePath, accessPath string) string {
	return `project "p"
env ENVP = "x"
blob_store tpl {
  provider = "aws"
  bucket = "bucket-t"
  path = ` + storePath + `
}
function_router api {
  provider = "aws"
  routes = [{ method: "GET", path: "/a", handler: "./a.go", access: [{ store: tpl, intents: ["read"], path: ` + accessPath + ` }] }]
}
`
}

func TestPathsSetFromTheEnvironmentAreRefusedWithAdvice(t *testing.T) {
	err := Check(evaluate(t, envSource(`"a/" + ENVP`, `"a/x"`)), true)
	if err == nil || !strings.Contains(err.Error(), "the path of store tpl is set from an environment variable") {
		t.Errorf("store path: %v", err)
	}
	err = Check(evaluate(t, envSource(`"a"`, `"a/" + ENVP`)), true)
	if err == nil || !strings.Contains(err.Error(), "the access path of store tpl must be a literal string") || !strings.Contains(err.Error(), "use a param") {
		t.Errorf("access path: %v", err)
	}
}

func TestMorePathCases(t *testing.T) {
	cases := map[string]string{
		`[{ store: uploads, intents: ["read"], path: "" }]`:        `is not inside the path "img/"`,
		`[{ store: uploads, intents: ["read"], path: "/" }]`:       `is not inside the path "img/"`,
		`[{ store: uploads, intents: ["read"], path: "img/a?" }]`:  `"*", "?" and "$" are not allowed`,
		`[{ store: uploads, intents: ["read"], path: "img/$x" }]`:  `"*", "?" and "$" are not allowed`,
		`[{ store: uploads, intents: ["read"], path: "/img/x/" }]`: "",
	}
	for access, want := range cases {
		err := Check(evaluate(t, router(access)), true)
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", access, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", access, err, want)
		}
	}
}

func TestAWebSiteWithItsOwnPathAndASecondRouter(t *testing.T) {
	src := `project "p"
blob_store_web_site site {
  provider = "aws"
  bucket = "bucket-s"
  path = "www"
}
function_router a1 {
  provider = "aws"
  routes = [{ method: "GET", path: "/a", handler: "./a.go", access: [{ store: site, intents: ["read"], path: "www/css" }] }]
}
function_router a2 {
  provider = "aws"
  routes = [{ method: "GET", path: "/b", handler: "./b.go", access: [{ store: site, intents: ["read"], path: "other" }] }]
}
`
	err := Check(evaluate(t, src), true)
	if err == nil || !strings.HasPrefix(err.Error(), "function_router a2 routes[0] access[0]: ") || !strings.Contains(err.Error(), `inside the path "www/" of store site`) {
		t.Fatalf("got %v", err)
	}
}
