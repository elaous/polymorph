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
	"google.golang.org/protobuf/encoding/protowire"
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

// custom writes a one-file schema in package r and generates the module for a source written against it.
func custom(t *testing.T, messages []*descriptorpb.DescriptorProto, src string) string {
	t.Helper()
	data, err := proto.Marshal(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"), MessageType: messages,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	sch, err := schema.Load(data, "r")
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
	out, err := Generate(result, sch, "r.polymorph")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func strField(name string, number int32) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Number: proto.Int32(number), JsonName: proto.String(name),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}
}

func repeated(f *descriptorpb.FieldDescriptorProto) *descriptorpb.FieldDescriptorProto {
	f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	return f
}

func refTo(f *descriptorpb.FieldDescriptorProto, message string) *descriptorpb.FieldDescriptorProto {
	opts := &descriptorpb.FieldOptions{}
	opts.ProtoReflect().SetUnknown(protowire.AppendString(protowire.AppendTag(nil, 50003, protowire.BytesType), message))
	f.Options = opts
	return f
}

func typed(name string, number int32, kind descriptorpb.FieldDescriptorProto_Type, typeName string) *descriptorpb.FieldDescriptorProto {
	f := strField(name, number)
	f.Type = kind.Enum()
	f.TypeName = proto.String(typeName)
	return f
}

func message(name string, fields ...*descriptorpb.FieldDescriptorProto) *descriptorpb.DescriptorProto {
	return &descriptorpb.DescriptorProto{Name: proto.String(name), Field: append([]*descriptorpb.FieldDescriptorProto{strField("name", 1)}, fields...)}
}

func extending(m *descriptorpb.DescriptorProto, parent string) *descriptorpb.DescriptorProto {
	opts := &descriptorpb.MessageOptions{}
	opts.ProtoReflect().SetUnknown(protowire.AppendString(protowire.AppendTag(nil, 50013, protowire.BytesType), parent))
	m.Options = opts
	return m
}

func TestASubtypeThatSortsBeforeItsParentIsDefinedAfterIt(t *testing.T) {
	out := custom(t, []*descriptorpb.DescriptorProto{
		extending(message("Alpha", strField("base", 2), strField("extra", 3)), "Zed"),
		message("Zed", strField("base", 2)),
	}, "project \"p\"\nalpha a {\n  base = \"b\"\n  extra = \"e\"\n}\n")
	got := python(t, out, "import setup\ns = setup.load()\nassert isinstance(s.a, setup.Zed) and s.a.base == 'b' and s.a.extra == 'e'\nprint('ok')\n")
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
}

func TestFieldNamesThatShadowGeneratedNamesStillImport(t *testing.T) {
	many := func(name string, number int32) *descriptorpb.FieldDescriptorProto {
		return repeated(strField(name, number))
	}
	entry := &descriptorpb.DescriptorProto{
		Name:    proto.String("DictEntry"),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("key", 1), strField("value", 2)},
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
	}
	holder := message("Holder", strField("field", 2), many("list", 3), many("other", 4), repeated(typed("dict", 5, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".r.Holder.DictEntry")), strField("str", 6), strField("class", 7))
	holder.NestedType = []*descriptorpb.DescriptorProto{entry}
	out := custom(t, []*descriptorpb.DescriptorProto{holder}, "project \"p\"\nholder h {\n  field = \"f\"\n  list = [\"x\"]\n  other = [\"y\"]\n  dict = { k: \"v\" }\n  class = \"c\"\n}\n")
	got := python(t, out, "import setup\ns = setup.load()\nh = s.h\nassert h.field == 'f' and h.list == ['x'] and h.other == ['y'] and h.dict == {'k': 'v'} and h.class_ == 'c' and h.str == ''\nprint('ok')\n")
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
}

func TestEnumMembersAndKindNamesAlwaysBecomeIdentifiers(t *testing.T) {
	mode := &descriptorpb.EnumDescriptorProto{Name: proto.String("Mode"), Value: []*descriptorpb.EnumValueDescriptorProto{
		{Name: proto.String("MODE_UNSPECIFIED"), Number: proto.Int32(0)},
		{Name: proto.String("MODE__X_"), Number: proto.Int32(1)},
		{Name: proto.String("MODE_1ST"), Number: proto.Int32(2)},
	}}
	none := message("None")
	holder := message("Holder", typed("mode", 2, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".r.Holder.Mode"))
	holder.EnumType = []*descriptorpb.EnumDescriptorProto{mode}
	out := custom(t, []*descriptorpb.DescriptorProto{none, holder}, "project \"p\"\nholder h {\n  mode = \"mode__x_\"\n}\nnone n {\n}\n")
	got := python(t, out, "import setup\ns = setup.load()\nassert s.h.mode.value == 'mode__x_'\nprint('ok')\n")
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
}

func TestResourcesCanBeHashedAndCompareByIdentity(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\ndns a {\n  provider = \"gandi\"\n  domain = \"x.test\"\n  zone = \"x.test\"\n}\ndns b {\n  provider = \"gandi\"\n  domain = \"x.test\"\n  zone = \"x.test\"\n}\n")
	got := python(t, out, "import setup\ns = setup.load()\nassert len({s.a, s.b}) == 2 and s.a != s.b\nprint('ok')\n")
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
}

func TestASetupWithoutEnvironmentVariablesHasNoLoader(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\n")
	if strings.Contains(out, "_Loader") {
		t.Error("an unused loader was written")
	}
	got := python(t, out, "import setup\nsetup.load()\nprint('ok')\n")
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
}

func TestAFileNameCannotBreakOutOfTheHeaderComment(t *testing.T) {
	out, err := Generate(evaluate(t, "project \"p\"\n"), load(t), "a\nimport os; os.system('x')\n.polymorph")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "\nimport os; os.system") {
		t.Errorf("the file name started a line of code:\n%s", out)
	}
}

func TestTheChecksOfTheGoGeneratorApplyHere(t *testing.T) {
	head := "project \"p\"\ndns d {\n  provider = \"gandi\"\n  domain = \"x.test\"\n}\ncert c {\n  provider = \"aws\"\n  dns = d\n}\nblob_store b {\n  provider = \"aws\"\n  bucket = \"bucket-b\"\n}\n"
	if _, err := generate(t, head+"cdn x {\n provider = \"aws\"\n cert = c\n bucket = b\n web_acl = true\n web_acl_arn = \"arn:aws:wafv2:us-east-1:123456789012:global/webacl/n/12345678-1234-1234-1234-123456789012\"\n}\n"); err == nil || !strings.Contains(err.Error(), "web_acl or web_acl_arn, not both") {
		t.Errorf("got %v", err)
	}
}

func TestASecretStoreHasALocationTheRuntimeCanOpen(t *testing.T) {
	out := mustGenerate(t, `project "p"
secret_store a {
  provider = "aws"
  service = "secretsmanager"
  region = "eu-west-1"
  kms_key = "alias/app"
}
secret_store b {
  provider = "aws"
}
`)
	got := python(t, out, "import setup\ns = setup.load()\nassert s.a.location() == ('aws', 'secretsmanager', 'eu-west-1', 'alias/app'), s.a.location()\nassert s.b.location() == ('aws', '', '', '')\nprint('ok')\n")
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
}

func TestAccessIsGeneratedAndChecked(t *testing.T) {
	const src = `project "p"
blob_store uploads {
  provider = "aws"
  bucket = "bucket-u"
  path = "img"
}
function_router api {
  provider = "aws"
  routes = [{ method: "GET", path: "/a", handler: "./a.go", access: [{ store: uploads, intents: ["read", "list"], path: "img/x" }] }]
}
`
	out := mustGenerate(t, src)
	got := python(t, out, "import setup\ns = setup.load()\naccess = s.api.routes[0].access[0]\nassert access.store is s.uploads and access.path == 'img/x'\nassert [i.value for i in access.intents] == ['read', 'list']\nprint('ok')\n")
	if !strings.Contains(got, "ok") {
		t.Fatal(got)
	}
	if _, err := generate(t, strings.Replace(src, `["read", "list"]`, `[]`, 1)); err == nil || !strings.Contains(err.Error(), "give at least one intent") {
		t.Errorf("an empty intent list was accepted: %v", err)
	}
}
