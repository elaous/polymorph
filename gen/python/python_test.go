package python

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/schema"
	"github.com/elaous/polymorph/syntax"
)

const schemaPath = "../../testdata/cloudgear.binpb"

func load(t *testing.T) *schema.Schema {
	t.Helper()
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	sch, err := schema.Load(data, "cloudgear")
	if err != nil {
		t.Fatal(err)
	}
	return sch
}

func evaluate(t *testing.T, src string) *eval.Result {
	t.Helper()
	file, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	result, err := eval.Evaluate(file, eval.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if problems := load(t).Check(result); len(problems) > 0 {
		t.Fatalf("the source does not match the schema: %v", problems[0])
	}
	return result
}

func generate(t *testing.T, src string) (string, error) {
	t.Helper()
	return Generate(evaluate(t, src), load(t), "x.polymorph")
}

func mustGenerate(t *testing.T, src string) string {
	t.Helper()
	out, err := generate(t, src)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

var goldens = []struct{ source, golden string }{
	{"../../examples/tranquilo.polymorph", "../../testdata/tranquilo.setup.py"},
	{"../../testdata/platform.polymorph", "../../testdata/platform.setup.py"},
	{"../../examples/shop.polymorph", "../../testdata/shop.setup.py"},
}

func TestTheExamplesMatchTheirGoldenFiles(t *testing.T) {
	for _, c := range goldens {
		got, err := Generate(evaluate(t, mustRead(t, c.source)), load(t), filepath.Base(c.source))
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(c.golden, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if want := mustRead(t, c.golden); got != want {
			t.Errorf("generated code differs from %s; rerun with UPDATE_GOLDEN=1 if the change is intended", c.golden)
		}
	}
}

// python runs a script against the generated module in a temporary directory.
func python(t *testing.T, code, script string, env ...string) string {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not on the path")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "setup.py"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("python3", "-I", "-c", "import sys; sys.path.insert(0, '.')\n"+script)
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python failed: %v\n%s\n--- code ---\n%s", err, out, code)
	}
	return string(out)
}

func TestTheGoldenModulesImportAndLoad(t *testing.T) {
	for _, c := range goldens {
		out := python(t, mustRead(t, c.golden), "import setup\ns = setup.load()\nprint(setup.Project, type(s).__name__)\n")
		if !strings.Contains(out, "Setup") {
			t.Errorf("%s: %s", c.golden, out)
		}
	}
}

const base = `project "p"
env ENV_DOMAIN = "example.com"
env REQUIRED
dns d {
  provider = "gandi"
  domain = "www." + ENV_DOMAIN
  zone = REQUIRED
}
cert c {
  provider = "aws"
  dns = d
}
blob_store_web_site site {
  provider = "aws"
  bucket = "bucket-a"
  path = "img"
  index_document = "home.html"
}
cdn x {
  provider = "aws"
  cert = c
  bucket = site
  price_class = "PriceClass_100"
}
`

func TestAGeneratedSetupHoldsResourcesReferencesEnumsAndSubtypes(t *testing.T) {
	out := mustGenerate(t, base)
	got := python(t, out, `
import setup
s = setup.load()
assert s.x.cert is s.c and s.c.dns is s.d
assert s.x.bucket is s.site
assert isinstance(s.site, setup.BlobStore) and isinstance(s.site, setup.BlobStoreWebSite)
assert s.x.price_class is setup.PriceClass.PRICE_CLASS_100 and s.x.price_class.value == "PriceClass_100"
assert s.site.location() == ("aws", "bucket-a", "img", "")
assert s.d.domain == "www.override.test", s.d.domain
print("ok")
`, "ENV_DOMAIN=override.test", "REQUIRED=example.com")
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
}

func TestAMissingRequiredEnvironmentVariableIsAnErrorWhenLoading(t *testing.T) {
	out := mustGenerate(t, base)
	got := python(t, out, `
import setup
try:
    setup.load()
except RuntimeError as err:
    print(err)
`)
	if !strings.Contains(got, "environment variables not set: REQUIRED") {
		t.Fatal(got)
	}
}

func TestStringsKeepTheirCharactersAndPythonKeywordsAreRenamed(t *testing.T) {
	out := mustGenerate(t, `project "p"
dns class {
  provider = "gandi"
  domain = "é\"q\\u.test"
  zone = "q.test"
}
`)
	got := python(t, out, `
import setup
s = setup.load()
assert s.class_.domain == 'é"q\\u.test', s.class_.domain
print("ok")
`)
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
}

func TestACdnServesExactlyOneOrigin(t *testing.T) {
	cases := map[string]string{
		"none": "cdn x {\n provider = \"aws\"\n cert = c\n}\n",
	}
	head := `project "p"
dns d {
  provider = "gandi"
  domain = "x.test"
}
cert c {
  provider = "aws"
  dns = d
}
`
	for name, body := range cases {
		if _, err := generate(t, head+body); err == nil || !strings.Contains(err.Error(), "exactly one of bucket and router") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestAGcpCdnServesAGcpBucket(t *testing.T) {
	out := mustGenerate(t, `project "p"
dns d {
  provider = "gandi"
  domain = "x.test"
}
cert c {
  provider = "gcp"
  dns = d
}
blob_store b {
  provider = "gcp"
  bucket = "bucket-b"
  options = { public_read: "true" }
}
cdn x {
  provider = "gcp"
  cert = c
  bucket = b
}
`)
	for _, want := range []string{"Cert(provider=CertProvider.GCP", "Cdn(provider=CdnProvider.GCP, name=\"x\", cert=s.c, bucket=s.b)"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}
