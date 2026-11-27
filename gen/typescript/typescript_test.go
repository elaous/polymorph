package typescript

import (
	"os"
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

func generate(t *testing.T, src string) (string, error) {
	t.Helper()
	file, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	result, err := eval.Evaluate(file, eval.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sch := load(t)
	if problems := sch.Check(result); len(problems) > 0 {
		t.Fatalf("the source does not match the schema: %v", problems[0])
	}
	return Generate(result, sch, "x.polymorph")
}

func mustGenerate(t *testing.T, src string) string {
	t.Helper()
	out, err := generate(t, src)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func contains(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestTheExamplesMatchTheirGoldenFiles(t *testing.T) {
	for _, c := range []struct{ source, golden string }{
		{"../../examples/tranquilo.polymorph", "../../testdata/tranquilo.setup.ts"},
		{"../../testdata/platform.polymorph", "../../testdata/platform.setup.ts"},
	} {
		file, err := syntax.Parse(mustRead(t, c.source))
		if err != nil {
			t.Fatal(err)
		}
		result, err := eval.Evaluate(file, eval.Options{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := Generate(result, load(t), filepath.Base(c.source))
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(c.golden, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if want := mustRead(t, c.golden); got != want {
			t.Errorf("generated code differs from %s; rerun with UPDATE_GOLDEN=1 if the change is intended\n%s", c.golden, got)
		}
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestEnvironmentVariablesBecomeProcessEnv(t *testing.T) {
	out := mustGenerate(t, `project "p"
env WITH_DEFAULT = "d.test"
env REQUIRED
env ODD_NAME_1
dns a {
  provider = "gandi"
  domain = "x.${WITH_DEFAULT}"
  zone = REQUIRED
}
dns b {
  provider = "gandi"
  domain = WITH_DEFAULT
}
`)
	contains(t, out,
		"new DNS(\"gandi\", `x.${process.env.WITH_DEFAULT ?? \"d.test\"}`, { zone: process.env.REQUIRED! })",
		"new DNS(\"gandi\", process.env.WITH_DEFAULT ?? \"d.test\")",
	)
}

func TestStringsAreEscaped(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nenv E = \"e\"\nblob_store b {\n  provider = \"aws\"\n  bucket = \"a`b\\\\c${E}\"\n}\n")
	contains(t, out, "`s3://a\\`b\\\\c${process.env.E ?? \"e\"}`")
}

func TestBlobStoresUseTheProviderScheme(t *testing.T) {
	out := mustGenerate(t, `project "p"
blob_store a {
  provider = "aws"
  bucket = "bucket-a"
  path = "/img/"
  options = { "x-y": "1", z: "2" }
}
blob_store g {
  provider = "gcp"
  bucket = "bucket-g"
  region = "eu"
}
`)
	contains(t, out,
		`new BlobStore("aws", "s3://bucket-a", { path: "/img/", options: { "x-y": "1", z: "2" } })`,
		`new BlobStore("gcp", "gs://bucket-g", { region: "eu" })`,
	)
}

func TestWebSiteOptionsUseCamelCase(t *testing.T) {
	out := mustGenerate(t, `project "p"
blob_store_web_site w {
  provider = "aws"
  bucket = "site-bucket"
  index_document = "home.html"
  error_document = "404.html"
  files = { dir: "./dist", include: ["**/*.html"], exclude: ["**/*.map"], prune: true, cache_control: [{ match: "a/**", value: "x" }] }
  cors = [{ origins: ["*"], methods: ["GET"], expose_headers: ["etag"], max_age_seconds: 60 }]
}
`)
	contains(t, out,
		`indexDocument: "home.html"`, `errorDocument: "404.html"`,
		`files: { dir: "./dist", include: ["**/*.html"], exclude: ["**/*.map"], prune: true, cacheControl: [{ match: "a/**", value: "x" }] }`,
		`cors: [{ origins: ["*"], methods: ["GET"], exposeHeaders: ["etag"], maxAgeSeconds: 60 }]`,
	)
}

func TestACacheGetsItsNetworkAsADeclaration(t *testing.T) {
	out := mustGenerate(t, `project "p"
cache sessions {
  provider = "aws"
  size = "small"
  allow_destroy = true
  network {
    vpc = "vpc-0123456789abcdef0"
    subnets = ["subnet-0123456789abcdef0"]
  }
}
cache plain {
  provider = "aws"
  network { vpc = "default" }
}
`)
	contains(t, out,
		`const sessions_network = new Network("aws", { vpc: "vpc-0123456789abcdef0", subnets: ["subnet-0123456789abcdef0"] });`,
		`const sessions = new Cache("aws", "sessions", { size: "small", allowDestroy: true, network: sessions_network });`,
		`const plain_network = new Network("aws", {});`,
	)
	if strings.Index(out, "const sessions_network") > strings.Index(out, "const sessions =") {
		t.Error("the network must be declared before the cache")
	}
}

func TestACdnServesExactlyOneOrigin(t *testing.T) {
	base := `project "p"
dns d {
  provider = "gandi"
  domain = "x.test"
}
cert c {
  provider = "aws"
  dns = d
}
blob_store b {
  provider = "aws"
  bucket = "bucket-b"
}
function_router r {
  provider = "aws"
}
`
	for name, body := range map[string]string{
		"none": "cdn x {\n provider = \"aws\"\n cert = c\n}\n",
		"both": "cdn x {\n provider = \"aws\"\n cert = c\n bucket = b\n router = r\n}\n",
	} {
		if _, err := generate(t, base+body); err == nil || !strings.Contains(err.Error(), "exactly one of bucket and router") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	out := mustGenerate(t, base+"cdn x {\n provider = \"aws\"\n cert = c\n router = r\n method_routing = \"function\"\n price_class = \"PriceClass_100\"\n web_acl_arn = \"arn:aws:wafv2:us-east-1:123456789012:global/webacl/n/12345678-1234-1234-1234-123456789012\"\n domain = \"api.x.test\"\n}\n")
	contains(t, out, `new CDN("aws", c, { methodRouting: "function", priceClass: "PriceClass_100", domain: "api.x.test", router: r, webAcl: "arn:aws:wafv2:us-east-1:123456789012:global/webacl/n/12345678-1234-1234-1234-123456789012" })`)
}

func TestWebAclAndItsArnAreNotBothAllowed(t *testing.T) {
	_, err := generate(t, `project "p"
dns d {
  provider = "gandi"
  domain = "x.test"
}
cert c {
  provider = "aws"
  dns = d
}
blob_store b {
  provider = "aws"
  bucket = "bucket-b"
}
cdn x {
  provider = "aws"
  cert = c
  bucket = b
  web_acl = true
  web_acl_arn = "arn:aws:wafv2:us-east-1:123456789012:global/webacl/n/12345678-1234-1234-1234-123456789012"
}
`)
	if err == nil || !strings.Contains(err.Error(), "web_acl or web_acl_arn, not both") {
		t.Errorf("got %v", err)
	}
}

func TestSecretBindingsAndRoutes(t *testing.T) {
	out := mustGenerate(t, `project "p"
secret_store s {
  provider = "aws"
  service = "secretsmanager"
  region = "eu-west-1"
  kms_key = "alias/app"
}
function_router r {
  provider = "aws"
  authenticated = "none"
  secrets = [{ store: s, path: "/app", all: true }]
  function_options = { "env.X": "1" }
  routes = [
    { method: "GET", path: "/a/{id}", handler: "./a.ts", name: "a", public: true, response: "helper",
      secrets: [{ store: s, path: "/app", names: ["A", "B"] }, { store: s, path: "/other", names: ["C"], renamed: { D: "d-secret" } }],
      schedule: [{ cron: "0 * * * *" }, { cron: "5 4 * * *", query: { job: "x" } }] },
    { method: "POST", path: "/b", handler: "./b.ts", include: ["./f.txt"], options: { memory: "256" } },
  ]
}
`)
	contains(t, out,
		`const s = new SecretStore("aws", { service: "secretsmanager", region: "eu-west-1", kmsKey: "alias/app" });`,
		`new FunctionRouter("aws", { authenticated: "none", functionOptions: { "env.X": "1" }, env: s.path("/app/*") })`,
		"r.url(\"GET\", \"/a/{id}\", \"./a.ts\", { name: \"a\", public: true, response: response, env: [s.path(\"/app\")([\"A\", \"B\"]), s.path(\"/other\")({ C: \"C\", D: \"d-secret\" })], schedule: [cron`0 * * * *`, { cron: cron`5 4 * * *`, query: { job: \"x\" } }] });",
		`r.url("POST", "/b", "./b.ts", { include: ["./f.txt"], options: { memory: "256" } });`,
		`import { FunctionRouter, cron, response } from "@cloudgear/functions";`,
	)
}

func TestABindingMustSayWhatItBinds(t *testing.T) {
	for name, binding := range map[string]string{
		"empty":     `{ store: s, path: "/app" }`,
		"all+names": `{ store: s, path: "/app", all: true, names: ["A"] }`,
	} {
		_, err := generate(t, "project \"p\"\nsecret_store s {\n provider = \"aws\"\n}\nfunction_router r {\n provider = \"aws\"\n secrets = ["+binding+"]\n}\n")
		if err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestADnsTokenIsASecretOfAStore(t *testing.T) {
	out := mustGenerate(t, `project "p"
secret_store s {
  provider = "aws"
}
dns d {
  provider = "gandi"
  domain = "x.test"
  token = { store: s, path: "/app", secret: "GANDI_TOKEN" }
}
`)
	contains(t, out, `new DNS("gandi", "x.test", { token: s.path("/app")("GANDI_TOKEN") })`)
}

func TestNamesBecomeUniqueIdentifiers(t *testing.T) {
	out := mustGenerate(t, `project "p"
blob_store "uploads-0" {
  provider = "aws"
  bucket = "bucket-a"
}
blob_store "uploads_0" {
  provider = "aws"
  bucket = "bucket-b"
}
blob_store "class" {
  provider = "aws"
  bucket = "bucket-c"
}
blob_store "0lead" {
  provider = "aws"
  bucket = "bucket-d"
}
`)
	contains(t, out, "const uploads_0 = new BlobStore", "const uploads_0_ = new BlobStore", "const class_ = new BlobStore", "const _0lead = new BlobStore")
}

func TestLoopsGenerateOneDeclarationEach(t *testing.T) {
	out := mustGenerate(t, `project "p"
for i, region in ["eu-west-1", "us-east-1"] {
  blob_store "uploads-${i}" {
    provider = "aws"
    bucket = "uploads-${i}"
    region = region
  }
}
`)
	contains(t, out,
		`const uploads_0 = new BlobStore("aws", "s3://uploads-0", { region: "eu-west-1" });`,
		`const uploads_1 = new BlobStore("aws", "s3://uploads-1", { region: "us-east-1" });`,
	)
}

func TestCacheAndRouterNetworksStayDistinct(t *testing.T) {
	out := mustGenerate(t, `project "p"
cache c {
  provider = "aws"
  network { vpc = "vpc-0123456789abcdef0" }
}
function_router r {
  provider = "aws"
  network { vpc = "vpc-0123456789abcdef1" }
}
`)
	contains(t, out, "const c_network = ", "const r_network = ", "network: c_network", "network: r_network")
}

func TestTheHeaderNamesTheSource(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\n")
	if !strings.HasPrefix(out, "// Generated by polymorph from x.polymorph; do not edit.\n") {
		t.Errorf("got %q", out)
	}
}

func TestDollarBraceInTextIsEscaped(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nblob_store b {\n  provider = \"aws\"\n  bucket = \"a\\${b}c\"\n}\n")
	contains(t, out, "new BlobStore(\"aws\", \"s3://a${b}c\")")
	if strings.Contains(out, "`") {
		t.Errorf("a plain string must not become a template literal: %s", out)
	}
	env := mustGenerate(t, "project \"p\"\nenv E = \"e\"\nblob_store b {\n  provider = \"aws\"\n  bucket = \"a\\${b}${E}\"\n}\n")
	contains(t, env, "`s3://a\\${b}${process.env.E ?? \"e\"}`")
}

func TestNamesThatMatchImportedClassesAreRenamed(t *testing.T) {
	out := mustGenerate(t, `project "p"
dns DNS {
  provider = "gandi"
  domain = "x.test"
}
cert Cert {
  provider = "aws"
  dns = DNS
}
cache Network {
  provider = "aws"
  network { vpc = "vpc-0123456789abcdef0" }
}
dns public {
  provider = "gandi"
  domain = "y.test"
}
`)
	contains(t, out,
		`export const DNS_ = new DNS("gandi", "x.test");`,
		`export const Cert_ = new Cert("aws", DNS_);`,
		`const Network_network = new Network("aws"`,
		`export const Network_ = new Cache("aws", "Network"`,
		`export const public_ = new DNS(`,
	)
}

func TestEveryResourceIsExported(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\ncache c {\n  provider = \"aws\"\n}\n")
	contains(t, out, "export const c = new Cache(")
}

func TestTheHeaderCarriesTheProjectName(t *testing.T) {
	out := mustGenerate(t, "project \"my-shop\"\n")
	contains(t, out, `// Project "my-shop": run cloudgear generate with --project my-shop.`)
}

func TestEnvironmentValuesAreRefusedWhereCloudgearReadsLiterals(t *testing.T) {
	head := "project \"p\"\nenv E = \"x\"\nsecret_store s {\n  provider = \"aws\"\n}\n"
	for name, body := range map[string]string{
		"route path":     "function_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/${E}\", handler: \"./h.ts\" }]\n}\n",
		"route handler":  "function_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./${E}.ts\" }]\n}\n",
		"route name":     "function_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./h.ts\", name: E }]\n}\n",
		"route include":  "function_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./h.ts\", include: [E] }]\n}\n",
		"route options":  "function_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./h.ts\", options: { a: E } }]\n}\n",
		"function opts":  "function_router r {\n provider = \"aws\"\n function_options = { a: E }\n}\n",
		"optional env":   "function_router r {\n provider = \"aws\"\n optional_env = [E]\n}\n",
		"schedule query": "function_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./h.ts\", schedule: [{ cron: \"0 * * * *\", query: { j: E } }] }]\n}\n",
		"blob options":   "blob_store b {\n provider = \"aws\"\n bucket = \"bb\"\n options = { a: E }\n}\n",
	} {
		_, err := generate(t, head+body)
		if err == nil || !strings.Contains(err.Error(), "must be known when polymorph runs") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestEnvironmentValuesStayWhereCloudgearAllowsThem(t *testing.T) {
	out := mustGenerate(t, `project "p"
env E = "x"
blob_store_web_site w {
  provider = "aws"
  bucket = "site-${E}"
  region = E
  files = { dir: "./${E}" }
  cors = [{ origins: ["https://${E}.test"], methods: ["GET"] }]
}
`)
	contains(t, out, "region: process.env.E ?? \"x\"", "dir: `./${process.env.E ?? \"x\"}`", "origins: [`https://${process.env.E ?? \"x\"}.test`]")
}

func TestEmptyListsAreLeftOut(t *testing.T) {
	out := mustGenerate(t, `project "p"
blob_store_web_site w {
  provider = "aws"
  bucket = "site-bucket"
  cors = []
}
cache c {
  provider = "aws"
  network {
    vpc = "vpc-0123456789abcdef0"
    subnets = []
  }
}
function_router r {
  provider = "aws"
  optional_env = []
  routes = [{ method: "GET", path: "/a", handler: "./h.ts", include: [], secrets: [], schedule: [] }]
}
`)
	for _, unwanted := range []string{"cors", "subnets", "optionalEnv", "include", "env:", "schedule"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%q should be left out:\n%s", unwanted, out)
		}
	}
}

func TestANetworkNeedsAwsAndAVpcForSubnets(t *testing.T) {
	_, err := generate(t, "project \"p\"\nfunction_router r {\n provider = \"gcp\"\n network { vpc = \"vpc-0123456789abcdef0\" }\n}\n")
	if err == nil || !strings.Contains(err.Error(), "network needs provider aws") {
		t.Errorf("got %v", err)
	}
	_, err = generate(t, "project \"p\"\ncache c {\n provider = \"aws\"\n network {\n  vpc = \"default\"\n  subnets = [\"subnet-0123456789abcdef0\"]\n }\n}\n")
	if err == nil || !strings.Contains(err.Error(), "subnets need a vpc id") {
		t.Errorf("got %v", err)
	}
}

func TestANameCannotBeBothPlainAndRenamed(t *testing.T) {
	_, err := generate(t, "project \"p\"\nsecret_store s {\n provider = \"aws\"\n}\nfunction_router r {\n provider = \"aws\"\n secrets = [{ store: s, path: \"/a\", names: [\"A\"], renamed: { A: \"x\" } }]\n}\n")
	if err == nil || !strings.Contains(err.Error(), "A is in names and in renamed") {
		t.Errorf("got %v", err)
	}
}

func TestBindingErrorsSaySo(t *testing.T) {
	head := "project \"p\"\nsecret_store s {\n provider = \"aws\"\n}\nfunction_router r {\n provider = \"aws\"\n secrets = ["
	for binding, want := range map[string]string{
		`{ store: s, path: "/app" }`:                          "give names, renamed or all",
		`{ store: s, path: "/app", all: true, names: ["A"] }`: "all cannot be combined",
	} {
		_, err := generate(t, head+binding+"]\n}\n")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", binding, err)
		}
	}
}

func TestWebAclFalseAddsNothingAndAzureHasItsScheme(t *testing.T) {
	out := mustGenerate(t, `project "p"
dns d {
  provider = "gandi"
  domain = "x.test"
}
cert c {
  provider = "aws"
  dns = d
}
blob_store b {
  provider = "aws"
  bucket = "bucket-b"
}
cdn x {
  provider = "aws"
  cert = c
  bucket = b
  web_acl = false
}
blob_store z {
  provider = "azure"
  bucket = "container"
}
`)
	if strings.Contains(out, "webAcl") {
		t.Errorf("web_acl = false must add nothing:\n%s", out)
	}
	contains(t, out, `new BlobStore("azure", "az://container")`)
}

func TestAScheduleWithoutQueryIsJustTheCronTag(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nfunction_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./h.ts\", schedule: [{ cron: \"0 * * * *\", query: {} }] }]\n}\n")
	contains(t, out, "schedule: [cron`0 * * * *`]")
}

func TestBindingKeysThatAreNotIdentifiersAreQuoted(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nsecret_store s {\n provider = \"aws\"\n}\nfunction_router r {\n provider = \"aws\"\n secrets = [{ store: s, path: \"/a\", names: [\"A-B\"], renamed: { C: \"c\" } }]\n}\n")
	contains(t, out, `{ "A-B": "A-B", C: "c" }`)
}

func TestAnUnknownKindIsReportedBeforeItsFields(t *testing.T) {
	file, err := syntax.Parse("project \"p\"\nfoo f {\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	result, err := eval.Evaluate(file, eval.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(result, load(t), "x.polymorph"); err == nil || !strings.Contains(err.Error(), `does not know the kind "foo"`) {
		t.Errorf("got %v", err)
	}
}

func TestACarriageReturnInTextIsEscaped(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nenv E = \"e\"\nblob_store b {\n  provider = \"aws\"\n  bucket = \"a\rb${E}\"\n}\n")
	contains(t, out, "`s3://a\\rb${process.env.E ?? \"e\"}`")
}

func TestEventBusesAndPolicies(t *testing.T) {
	out := mustGenerate(t, `project "p"
event_bus orders {
  provider = "aws"
}
event_bus default {
  provider = "aws"
}
policy read_logs {
  provider = "aws"
  document = {
    Version: "2012-10-17"
    Statement: [{ Effect: "Allow", Action: ["logs:GetLogEvents"], Resource: "*", "Sid": "One" }]
    Count: 2
    Flag: true
  }
}
function_router r {
  provider = "aws"
  policies = [read_logs]
  routes = [
    { method: "POST", path: "/a", handler: "./a.ts", policies: [read_logs],
      on: [{ bus: orders, type: "order.created" }, { bus: default, type: "x", source: "shop" }] },
  ]
}
`)
	contains(t, out,
		`export const orders = new EventBus("aws", { name: "orders" });`,
		`export const default_ = new EventBus("aws");`,
		`export const read_logs = new Policy("aws", { name: "read_logs", document: { Version: "2012-10-17", Statement: [{ Effect: "Allow", Action: ["logs:GetLogEvents"], Resource: "*", Sid: "One" }], Count: 2, Flag: true } });`,
		`new FunctionRouter("aws", { policies: [read_logs] })`,
		`r.url("POST", "/a", "./a.ts", { policies: [read_logs], on: [orders.event("order.created"), default_.event({ type: "x", source: "shop" })] });`,
		`import { EventBus } from "@cloudgear/events";`,
		`import { Policy } from "@cloudgear/iam";`,
	)
}

func TestPolicyDocumentsAndTriggersAreLiterals(t *testing.T) {
	head := "project \"p\"\nenv E = \"x\"\nevent_bus b {\n  provider = \"aws\"\n}\n"
	for name, src := range map[string]string{
		"document value":  head + "policy p {\n provider = \"aws\"\n document = { Version: \"2012-10-17\", Statement: [{ Resource: E }] }\n}\n",
		"document nested": head + "policy p {\n provider = \"aws\"\n document = { Version: \"2012-10-17\", Statement: [{ Resource: \"a-${E}\" }] }\n}\n",
		"trigger type":    head + "function_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./a.ts\", on: [{ bus: b, type: E }] }]\n}\n",
		"trigger source":  head + "function_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./a.ts\", on: [{ bus: b, type: \"t\", source: E }] }]\n}\n",
	} {
		_, err := generate(t, src)
		if err == nil || !strings.Contains(err.Error(), "must be known when polymorph runs") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestNewClassNamesAreReserved(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nevent_bus EventBus {\n  provider = \"aws\"\n}\npolicy Policy {\n  provider = \"aws\"\n  document = { Version: \"2012-10-17\", Statement: [{ Effect: \"Allow\", Action: \"s3:*\", Resource: \"x\" }] }\n}\n")
	contains(t, out, `export const EventBus_ = new EventBus("aws", { name: "EventBus" });`, `export const Policy_ = new Policy("aws", { name: "Policy",`)
}

func TestCloudgearRulesForPoliciesBusesAndEventsAreChecked(t *testing.T) {
	okDoc := `{ Version: "2012-10-17", Statement: [{ Effect: "Allow", Action: "a:b", Resource: "*" }] }`
	for name, c := range map[string]struct{ src, want string }{
		"reserved policy name": {"policy cloudgear_x {\n provider = \"aws\"\n document = " + okDoc + "\n}\n", `does not start with "cloudgear"`},
		"policy name chars":    {"policy \"a b\" {\n provider = \"aws\"\n document = " + okDoc + "\n}\n", "1 to 128 letters, digits"},
		"no version":           {"policy p {\n provider = \"aws\"\n document = { Statement: [{ Effect: \"Allow\" }] }\n}\n", `document needs Version "2012-10-17"`},
		"old version":          {"policy p {\n provider = \"aws\"\n document = { Version: \"2008-10-17\", Statement: [{}] }\n}\n", `document needs Version "2012-10-17"`},
		"empty document":       {"policy p {\n provider = \"aws\"\n document = {}\n}\n", `document needs Version "2012-10-17"`},
		"no statement":         {"policy p {\n provider = \"aws\"\n document = { Version: \"2012-10-17\", Statement: [] }\n}\n", "at least one Statement"},
		"bus name":             {"event_bus \"a b\" {\n provider = \"aws\"\n}\n", "a bus name uses letters"},
		"proto key":            {"policy p {\n provider = \"aws\"\n document = { Version: \"2012-10-17\", Statement: [{ __proto__: 1 }] }\n}\n", "document.Statement[0]: the key __proto__ cannot be written"},
		"env in document":      {"env E = \"x\"\npolicy p {\n provider = \"aws\"\n document = { Version: \"2012-10-17\", Statement: [{ Resource: E }] }\n}\n", "document.Statement[0].Resource must be known when polymorph runs"},
	} {
		_, err := generate(t, "project \"p\"\n"+c.src)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
	head := "project \"p\"\nevent_bus b {\n provider = \"aws\"\n}\nfunction_router r {\n provider = \"aws\"\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./a.ts\", on: [{ bus: b, "
	for name, c := range map[string]struct{ trigger, want string }{
		"bad type":   {`type: "bad!" }]`, "an event type uses letters"},
		"empty type": {`type: "" }]`, "an event type uses letters"},
		"aws source": {`type: "t", source: "aws.x" }]`, `does not start with "aws."`},
		"bad source": {`type: "t", source: "a!" }]`, "an event source uses letters"},
	} {
		_, err := generate(t, head+c.trigger+" }]\n}\n")
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

func TestEmptyTriggerAndPolicyListsAreLeftOut(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nfunction_router r {\n provider = \"aws\"\n policies = []\n routes = [{ method: \"GET\", path: \"/a\", handler: \"./a.ts\", on: [], policies: [] }]\n}\n")
	for _, unwanted := range []string{"on:", "policies"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("%q should be left out:\n%s", unwanted, out)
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
	contains(t, out, `new Cert("gcp", d)`, `new CDN("gcp", c, { bucket: b })`)
}

func TestAccessIsRefusedBecauseTheAnalyzerReadsTheCalls(t *testing.T) {
	_, err := generate(t, `project "p"
blob_store uploads {
  provider = "aws"
  bucket = "bucket-u"
  path = "img"
}
function_router api {
  provider = "aws"
  routes = [{ method: "GET", path: "/a", handler: "./a.go", access: [{ store: uploads, intents: ["read", "list"], path: "img/x" }] }]
}
`)
	if err == nil || !strings.Contains(err.Error(), "access is not supported by this generator") {
		t.Fatalf("got %v", err)
	}
}
