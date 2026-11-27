package python

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/schema"
	"github.com/elaous/polymorph/syntax"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"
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

func contains(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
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

const prelude = `import importlib.util
import sys
import unittest

spec = importlib.util.spec_from_file_location("setup_under_test", "setup.py")
setup = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = setup
spec.loader.exec_module(setup)

`

const epilogue = "\n\nif __name__ == \"__main__\":\n    unittest.main()\n"

// python writes the generated module and a unittest script into a temporary directory and runs it.
func python(t *testing.T, code, test string) {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not on the path")
	}
	dir := t.TempDir()
	for name, content := range map[string]string{"setup.py": code, "check.py": prelude + test + epilogue} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("python3", "-I", "check.py")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python3: %v\n%s", err, out)
	}
}

func TestEveryGoldenFileDeclaresTheResourcesAndRoutesOfItsSource(t *testing.T) {
	type declared struct {
		Name   string `json:"name"`
		Routes int    `json:"routes"`
	}
	for _, c := range goldens {
		var want []declared
		for _, res := range evaluate(t, mustRead(t, c.source)).Resources {
			d := declared{Name: res.Name}
			if routes, ok := res.Fields.Get("routes"); ok && res.Kind == "function_router" {
				d.Routes = len(routes.([]any))
			}
			want = append(want, d)
		}
		expected, _ := json.Marshal(want)
		python(t, mustRead(t, c.golden), `
class Declared(unittest.TestCase):
    def test_declared(self):
        import dataclasses
        import json
        import os
        for name in list(os.environ):
            if name.startswith("ENV_"):
                del os.environ[name]
        s = setup.load()
        got = []
        for f in dataclasses.fields(s):
            resource = getattr(s, f.name)
            got.append({"name": resource.name, "routes": len(getattr(resource, "routes", []))})
        self.assertEqual(got, json.loads('`+string(expected)+`'))
`)
	}
}

const tranquiloTest = `
class Tranquilo(unittest.TestCase):
    def test_load_reads_the_environment(self):
        import os
        os.environ.pop("ENV_DOMAIN", None)
        os.environ.pop("ENV_ZONE", None)
        s = setup.load()
        self.assertEqual(setup.PROJECT, "tranquilo-app")
        self.assertEqual((s.web_dns.domain, s.web_dns.zone, s.web_dns.name), ("web.tranquilo.art", "tranquilo.art", "web_dns"))
        os.environ["ENV_DOMAIN"] = "example.org"
        os.environ["ENV_ZONE"] = "example.org"
        s = setup.load()
        self.assertEqual((s.web_dns.domain, s.web_dns.zone, s.web_bucket.bucket), ("web.example.org", "example.org", "web.example.org"))
        self.assertEqual(s.web_bucket.cors[0].origins[0], "https://web.example.org")

    def test_references_point_at_the_resources(self):
        s = setup.load()
        self.assertIs(s.web_cert.dns, s.web_dns)
        self.assertIs(s.api_cert.dns, s.api_dns)
        self.assertIs(s.web_cdn.cert, s.web_cert)
        self.assertIs(s.web_cdn.bucket, s.web_bucket)
        self.assertIs(s.cdn_cdn.bucket, s.cdn_bucket)
        self.assertIs(s.api_cdn.router, s.api)
        self.assertIsNone(s.api_cdn.bucket)
        self.assertIsNone(s.web_cdn.router)
        self.assertIsInstance(s.web_bucket, setup.BlobStore)
        self.assertEqual(s.web_bucket.name, "web_bucket")
        self.assertEqual(s.web_bucket.files.dir, "./dist")
        self.assertEqual(s.web_bucket.files.cache_control[0].match, "assets/**")

    def test_the_router_keeps_its_routes(self):
        routes = setup.load().api.routes
        self.assertEqual(len(routes), 2)
        self.assertIs(routes[0].method, setup.RouteMethod.ANY)
        self.assertIs(routes[1].method, setup.RouteMethod.GET)
        self.assertEqual(len(routes[1].schedule), 6)
        self.assertEqual(routes[1].schedule[1].cron, "27 7 1 * *")
        self.assertEqual(routes[1].schedule[1].query["job"], "db-backup")
        self.assertEqual(len(routes[0].secrets[0].names), 10)
        self.assertIs(routes[0].response, setup.ResponseKind.VERCEL)
        self.assertEqual(setup.RouteMethod.ANY.value, "*")
        self.assertEqual(setup.PriceClass.PRICE_CLASS_100.value, "PriceClass_100")
`

func TestTheTranquiloSetupLoadsAndKeepsItsReferences(t *testing.T) {
	python(t, mustRead(t, "../../testdata/tranquilo.setup.py"), tranquiloTest)
}

const platformTest = `
class Platform(unittest.TestCase):
    def test_events_and_policies(self):
        s = setup.load()
        self.assertEqual((s.orders.name, s.orders.provider), ("orders", setup.EventProvider.AWS))
        doc = s.read_logs.document
        first = doc["Statement"][0]
        self.assertEqual((doc["Version"], first["Effect"], first["Resource"], len(first["Action"])), ("2012-10-17", "Allow", "*", 2))
        self.assertEqual(len(s.api.policies), 1)
        self.assertIs(s.api.policies[0], s.read_logs)
        last = s.api.routes[-1]
        self.assertEqual(len(last.on), 2)
        self.assertIs(last.on[0].bus, s.orders)
        self.assertEqual((last.on[0].type, last.on[1].source), ("order.created", "shop"))
        self.assertIs(last.policies[0], s.audit_orders)
`

func TestThePlatformSetupLoadsEventsAndPolicies(t *testing.T) {
	python(t, mustRead(t, "../../testdata/platform.setup.py"), platformTest)
}

func TestARequiredVariableThatIsNotSetIsAnError(t *testing.T) {
	code := mustGenerate(t, `project "p"
env NEEDED
env OTHER_NEEDED
env OPTIONAL = "fallback"
secret_store st {
  provider = "aws"
}
dns d {
  provider = "gandi"
  domain = "x.${NEEDED}.${OPTIONAL}"
  zone = OTHER_NEEDED
  token = { store: st, path: "/t", secret: NEEDED }
}
`)
	python(t, code, `
class Required(unittest.TestCase):
    def test_required(self):
        import os
        for name in ("NEEDED", "OTHER_NEEDED", "OPTIONAL"):
            os.environ.pop(name, None)
        os.environ["NEEDED"] = ""
        with self.assertRaises(setup.MissingEnvironmentError) as raised:
            setup.load()
        self.assertTrue(str(raised.exception).endswith(": NEEDED, OTHER_NEEDED"))
        os.environ["NEEDED"] = "a"
        os.environ["OTHER_NEEDED"] = "b"
        os.environ["OPTIONAL"] = "c"
        s = setup.load()
        self.assertEqual((s.d.domain, s.d.zone, s.d.token.secret), ("x.a.c", "b", "a"))
        self.assertEqual(hash(s.d), hash(s.d))
        self.assertNotEqual(s.d, setup.Dns(name="d"))
`)
}

func TestASetupWithoutEnvironmentNeedsNoLoader(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\ncache c {\n  provider = \"aws\"\n}\n")
	if strings.Contains(out, "_Loader") || strings.Contains(out, "import os") {
		t.Errorf("unused helper in\n%s", out)
	}
	python(t, out, "\nclass T(unittest.TestCase):\n    def test_load(self):\n        self.assertEqual(setup.load().c.name, \"c\")\n")
}

func TestAnEmptySetupLoads(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\n")
	python(t, out, "\nclass T(unittest.TestCase):\n    def test_load(self):\n        self.assertEqual(setup.PROJECT, \"p\")\n        setup.load()\n")
}

func TestNamesBecomeUniqueAttributes(t *testing.T) {
	out := mustGenerate(t, `project "p"
cache "uploads-0" {
  provider = "aws"
}
cache "uploads_0" {
  provider = "aws"
}
cache "0lead" {
  provider = "aws"
}
cache class {
  provider = "aws"
}
cache list {
  provider = "aws"
}
cache Setup {
  provider = "aws"
}
`)
	contains(t, out, "    uploads_0: Cache\n", "    uploads_0_: Cache\n", "    r_0lead: Cache\n", "    class_: Cache\n", "    list_: Cache\n", "    Setup: Cache\n")
	python(t, out, `
class T(unittest.TestCase):
    def test_names(self):
        s = setup.load()
        self.assertEqual([s.uploads_0.name, s.uploads_0_.name, s.r_0lead.name, s.class_.name, s.list_.name, s.Setup.name],
                         ["uploads-0", "uploads_0", "0lead", "class", "list", "Setup"])
`)
}

func TestEnumValuesBecomeMembers(t *testing.T) {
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
  price_class = "PriceClass_100"
  method_routing = "function"
}
`)
	contains(t, out, `PRICE_CLASS_100 = "PriceClass_100"`, "price_class=PriceClass.PRICE_CLASS_100", "method_routing=MethodRouting.FUNCTION")
}

func TestASubtypeInheritsItsParent(t *testing.T) {
	out := mustGenerate(t, `project "p"
blob_store_web_site w {
  provider = "aws"
  bucket = "site-bucket"
  index_document = "home.html"
}
`)
	contains(t, out, "class BlobStoreWebSite(BlobStore):\n", `w = BlobStoreWebSite(provider=BlobProvider.AWS, name="w", bucket="site-bucket", index_document="home.html")`)
}

func TestStringsAreQuotedAsPythonStrings(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nblob_store b {\n  provider = \"aws\"\n  bucket = \"a\\\\b\\\"c\"\n  options = { \"x y\": \"1\\\\2\" }\n}\n")
	contains(t, out, `bucket="a\\b\"c"`, `options={"x y": "1\\2"}`)
	for in, want := range map[string]string{"a\nb": `"a\nb"`, "tab\t": `"tab\t"`, "nul\x00": `"nul\x00"`, "\u00e9": "\"\u00e9\"", "\u2028": `"\u2028"`, "\x7f": `"\x7f"`} {
		if got := quote(in); got != want {
			t.Errorf("quote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestAFreeFormDocumentMayHoldEnvironmentValues(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nenv E = \"x\"\npolicy p {\n  provider = \"aws\"\n  document = { Id: \"a-${E}\", N: 3, Ok: false, L: [1, \"b\"] }\n}\n")
	contains(t, out, `document={"Id": "a-" + env.get_or("E", "x"), "N": 3, "Ok": False, "L": [1, "b"]}`, "document: dict[str, Any]", "from typing import Any\n")
	python(t, out, `
class T(unittest.TestCase):
    def test_load(self):
        import os
        os.environ["E"] = "y"
        s = setup.load()
        self.assertEqual(s.p.document, {"Id": "a-y", "N": 3, "Ok": False, "L": [1, "b"]})
`)
}

func TestThePythonGeneratorRefusesWhatTheSchemaCannotSay(t *testing.T) {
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
secret_store st {
  provider = "aws"
}
`
	for name, c := range map[string]struct{ body, want string }{
		"no origin":       {"cdn x {\n provider = \"aws\"\n cert = c\n}\n", "exactly one of bucket and router"},
		"both origins":    {"cdn x {\n provider = \"aws\"\n cert = c\n bucket = b\n router = r\n}\n", "exactly one of bucket and router"},
		"both acls":       {"cdn x {\n provider = \"aws\"\n cert = c\n bucket = b\n web_acl = true\n web_acl_arn = \"arn:aws:wafv2:us-east-1:123456789012:global/webacl/n/12345678-1234-1234-1234-123456789012\"\n}\n", "web_acl or web_acl_arn, not both"},
		"empty binding":   {"function_router r2 {\n provider = \"aws\"\n secrets = [{ store: st, path: \"/a\" }]\n}\n", "give names, renamed or all"},
		"all and names":   {"function_router r2 {\n provider = \"aws\"\n secrets = [{ store: st, path: \"/a\", all: true, names: [\"A\"] }]\n}\n", "all cannot be combined"},
		"name and rename": {"function_router r2 {\n provider = \"aws\"\n secrets = [{ store: st, path: \"/a\", names: [\"A\"], renamed: { A: \"x\" } }]\n}\n", "A is in names and in renamed"},
	} {
		if _, err := generate(t, base+c.body); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestAnUnknownKindIsRefused(t *testing.T) {
	result := &eval.Result{Project: "p", Resources: []*eval.Resource{{Kind: "nope", Name: "n", Fields: &eval.Map{Values: map[string]any{}}}}}
	if _, err := Generate(result, load(t), "x.polymorph"); err == nil || !strings.Contains(err.Error(), `unknown resource kind "nope"`) {
		t.Errorf("got %v", err)
	}
}

func TestAMapOfMessagesIsRefusedClearly(t *testing.T) {
	str := func(name string, number int32) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name: proto.String(name), Number: proto.Int32(number),
			Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(), Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		}
	}
	message := func(name string, number int32, typeName string, label descriptorpb.FieldDescriptorProto_Label) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name: proto.String(name), Number: proto.Int32(number), TypeName: proto.String(typeName),
			Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), Label: label.Enum(),
		}
	}
	entry := &descriptorpb.DescriptorProto{
		Name:    proto.String("ByEntry"),
		Field:   []*descriptorpb.FieldDescriptorProto{str("key", 1), message("value", 2, ".r.Part", descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL)},
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
	}
	data, err := proto.Marshal(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Part"), Field: []*descriptorpb.FieldDescriptorProto{str("x", 1)}},
			{Name: proto.String("Holder"), NestedType: []*descriptorpb.DescriptorProto{entry}, Field: []*descriptorpb.FieldDescriptorProto{str("name", 1), message("by", 2, ".r.Holder.ByEntry", descriptorpb.FieldDescriptorProto_LABEL_REPEATED)}},
		},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	sch, err := schema.Load(data, "r")
	if err != nil {
		t.Fatal(err)
	}
	file, err := syntax.Parse("project \"p\"\nholder h {\n  by = { a: { x: \"1\" } }\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	result, err := eval.Evaluate(file, eval.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Generate(result, sch, "r.polymorph"); err == nil || !strings.Contains(err.Error(), "a map of messages is not supported by the Python generator") {
		t.Errorf("got %v", err)
	}
}
