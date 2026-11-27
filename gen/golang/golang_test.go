package golang

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	return Generate(evaluate(t, src), load(t), "x.polymorph", "setup")
}

func mustGenerate(t *testing.T, src string) string {
	t.Helper()
	out, err := generate(t, src)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var spaces = regexp.MustCompile(`[ \t]+`)

// contains ignores the runs of spaces gofmt uses to align columns.
func contains(t *testing.T, out string, wants ...string) {
	t.Helper()
	squashed := spaces.ReplaceAllString(out, " ")
	for _, want := range wants {
		if !strings.Contains(squashed, spaces.ReplaceAllString(want, " ")) {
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
	{"../../examples/tranquilo.polymorph", "../../testdata/tranquilo.setup.go"},
	{"../../testdata/platform.polymorph", "../../testdata/platform.setup.go"},
	{"../../examples/shop.polymorph", "../../testdata/shop.setup.go"},
}

func TestTheExamplesMatchTheirGoldenFiles(t *testing.T) {
	for _, c := range goldens {
		got, err := Generate(evaluate(t, mustRead(t, c.source)), load(t), filepath.Base(c.source), "setup")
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

// module writes the generated files into a temporary module with a test of their own and runs the Go tools on it.
func module(t *testing.T, code, test string) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("the go tool is not on the path")
	}
	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":        "module example.com/setup\n\ngo 1.21\n",
		"setup.go":      code,
		"setup_test.go": test,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runGo(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func TestEveryGoldenFileBuildsAndVets(t *testing.T) {
	for _, c := range goldens {
		dir := module(t, mustRead(t, c.golden), "package setup\n")
		runGo(t, dir, "vet", "./...")
		if unformatted := runGo(t, dir, "run", "cmd/gofmt", "-l", "."); strings.TrimSpace(unformatted) != "" {
			t.Errorf("%s is not gofmt-formatted: %s", c.golden, unformatted)
		}
	}
}

const tranquiloTest = `package setup

import "testing"

func TestLoadReadsTheEnvironment(t *testing.T) {
	t.Setenv("ENV_DOMAIN", "")
	t.Setenv("ENV_ZONE", "")
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if Project != "tranquilo-app" {
		t.Errorf("project %q", Project)
	}
	if s.WebDns.Domain != "web.tranquilo.art" || s.WebDns.Zone != "tranquilo.art" || s.WebDns.Name != "web_dns" {
		t.Errorf("web dns: %+v", s.WebDns)
	}
	t.Setenv("ENV_DOMAIN", "example.org")
	t.Setenv("ENV_ZONE", "example.org")
	s, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.WebDns.Domain != "web.example.org" || s.WebDns.Zone != "example.org" || s.WebBucket.Bucket != "web.example.org" {
		t.Errorf("after setting the environment: %+v %+v", s.WebDns, s.WebBucket)
	}
	if got := s.WebBucket.Cors[0].Origins[0]; got != "https://web.example.org" {
		t.Errorf("cors origin %q", got)
	}
}

func TestReferencesPointAtTheResources(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.WebCert.Dns != s.WebDns || s.CdnCert.Dns != s.CdnDns || s.ApiCert.Dns != s.ApiDns {
		t.Error("a cert does not refer to its dns")
	}
	if s.WebCdn.Cert != s.WebCert || s.WebCdn.Bucket != &s.WebBucket.BlobStore || s.CdnCdn.Bucket != s.CdnBucket {
		t.Error("a cdn does not refer to its cert and bucket")
	}
	if s.ApiCdn.Router != s.Api || s.ApiCdn.Bucket != nil || s.WebCdn.Router != nil {
		t.Error("the api cdn serves the router, the others a bucket")
	}
	if s.WebBucket.IndexDocument != "" || s.WebBucket.Files.Dir != "./dist" || s.WebBucket.Files.CacheControl[0].Match != "assets/**" {
		t.Errorf("site bucket: %+v", s.WebBucket)
	}
	if s.WebBucket.Name != "web_bucket" || s.WebBucket.BlobStore.Name != "web_bucket" {
		t.Errorf("the embedded bucket has the name %q", s.WebBucket.BlobStore.Name)
	}
}

func TestTheRouterKeepsItsRoutes(t *testing.T) {
	s, _ := Load()
	routes := s.Api.Routes
	if len(routes) != 2 || routes[0].Method != RouteMethodAny || routes[1].Method != RouteMethodGet {
		t.Fatalf("routes: %+v", routes)
	}
	if len(routes[1].Schedule) != 6 || routes[1].Schedule[1].Cron != "27 7 1 * *" || routes[1].Schedule[1].Query["job"] != "db-backup" {
		t.Errorf("schedule: %+v", routes[1].Schedule)
	}
	if len(routes[0].Secrets) != 1 || len(routes[0].Secrets[0].Names) != 10 || routes[0].Secrets[0].Store != s.AppSecrets || routes[0].Response != ResponseKindVercel {
		t.Errorf("first route: %+v", routes[0])
	}
	if s.WebCdn.WebAcl != true || s.WebCdn.Options["default_root_object"] != "" {
		t.Errorf("cdn: %+v", s.WebCdn)
	}
}
`

func TestTheTranquiloSetupLoadsAndKeepsItsReferences(t *testing.T) {
	dir := module(t, mustRead(t, "../../testdata/tranquilo.setup.go"), tranquiloTest)
	runGo(t, dir, "test", "./...")
}

func TestARequiredVariableThatIsNotSetIsAnError(t *testing.T) {
	code := mustGenerate(t, `project "p"
env NEEDED
env OTHER_NEEDED
env OPTIONAL = "fallback"
dns d {
  provider = "gandi"
  domain = "x.${NEEDED}.${OPTIONAL}"
  zone = OTHER_NEEDED
}
`)
	dir := module(t, code, `package setup

import (
	"strings"
	"testing"
)

func TestRequired(t *testing.T) {
	t.Setenv("NEEDED", "")
	t.Setenv("OTHER_NEEDED", "")
	s, err := Load()
	if s != nil || err == nil || !strings.Contains(err.Error(), "NEEDED, OTHER_NEEDED") {
		t.Fatalf("got %v %v", s, err)
	}
	t.Setenv("NEEDED", "a")
	t.Setenv("OTHER_NEEDED", "b")
	t.Setenv("OPTIONAL", "c")
	s, err = Load()
	if err != nil || s.D.Domain != "x.a.c" || s.D.Zone != "b" {
		t.Fatalf("got %+v %v", s, err)
	}
}
`)
	runGo(t, dir, "test", "./...")
}

func TestASetupWithoutEnvironmentNeedsNoLoader(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\ncache c {\n  provider = \"aws\"\n}\n")
	if strings.Contains(out, "loader") || strings.Contains(out, "\"os\"") {
		t.Errorf("unused helper in\n%s", out)
	}
	dir := module(t, out, "package setup\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) {\n\tif s, err := Load(); err != nil || s.C.Name != \"c\" {\n\t\tt.Fatal(err)\n\t}\n}\n")
	runGo(t, dir, "test", "./...")
}

func TestAnEmptySetupBuilds(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\n")
	dir := module(t, out, "package setup\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) {\n\tif _, err := Load(); err != nil || Project != \"p\" {\n\t\tt.Fatal(err)\n\t}\n}\n")
	runGo(t, dir, "test", "./...")
}

func TestNamesBecomeUniqueFields(t *testing.T) {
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
cache Setup {
  provider = "aws"
}
`)
	contains(t, out, "Uploads0 *Cache", "Uploads0_ *Cache", "R0lead *Cache", "Setup *Cache")
}

func TestEnumValuesBecomeConstants(t *testing.T) {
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
	contains(t, out, "PriceClass100 PriceClass = \"PriceClass_100\"", "PriceClass: PriceClass100", "MethodRouting: MethodRoutingFunction")
}

func TestASubtypeEmbedsItsParent(t *testing.T) {
	out := mustGenerate(t, `project "p"
blob_store_web_site w {
  provider = "aws"
  bucket = "site-bucket"
  index_document = "home.html"
}
`)
	contains(t, out, "type BlobStoreWebSite struct {\n\tBlobStore\n", "BlobStoreWebSite{BlobStore: BlobStore{Provider: BlobProviderAws, Name: \"w\", Bucket: \"site-bucket\"}, IndexDocument: \"home.html\"}")
}

func TestStringsAreQuotedAsGoStrings(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nblob_store b {\n  provider = \"aws\"\n  bucket = \"a\\\\b\\\"c\"\n  options = { \"x y\": \"1\\\\2\" }\n}\n")
	contains(t, out, `Bucket: "a\\b\"c"`, `map[string]string{"x y": "1\\2"}`)
}

func TestAnInvalidPackageNameIsRefused(t *testing.T) {
	for _, name := range []string{"", "1abc", "a-b", "type", "a b"} {
		if _, err := Generate(evaluate(t, "project \"p\"\n"), load(t), "x.polymorph", name); err == nil {
			t.Errorf("package %q was accepted", name)
		}
	}
}

func TestAnUnknownKindIsRefused(t *testing.T) {
	result := evaluate(t, "project \"p\"\n")
	result.Resources = append(result.Resources, &eval.Resource{Kind: "foo", Name: "f", Fields: eval.NewMap()})
	if _, err := Generate(result, load(t), "x.polymorph", "setup"); err == nil || !strings.Contains(err.Error(), `unknown resource kind "foo"`) {
		t.Errorf("got %v", err)
	}
}

func TestASubtypeAloneDeclaresItsParent(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nblob_store_web_site w {\n  provider = \"aws\"\n  bucket = \"site-bucket\"\n}\n")
	contains(t, out, "type BlobStore struct", "type BlobStoreWebSite struct")
	dir := module(t, out, "package setup\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) {\n\ts, err := Load()\n\tif err != nil || s.W.Bucket != \"site-bucket\" || s.W.BlobStore.Name != \"w\" {\n\t\tt.Fatal(err)\n\t}\n}\n")
	runGo(t, dir, "test", "./...")
}

func TestAnUnexpectedRequiredVariableIsListedOnce(t *testing.T) {
	code := mustGenerate(t, `project "p"
env NEEDED
dns a {
  provider = "gandi"
  domain = "a.${NEEDED}"
  zone = NEEDED
}
dns b {
  provider = "gandi"
  domain = "b.${NEEDED}"
  zone = NEEDED
}
`)
	dir := module(t, code, `package setup

import "testing"

func TestOnce(t *testing.T) {
	t.Setenv("NEEDED", "")
	if _, err := Load(); err == nil || err.Error() != "environment variables not set: NEEDED" {
		t.Fatalf("got %v", err)
	}
}
`)
	runGo(t, dir, "test", "./...")
}

func TestTheGoGeneratorRefusesWhatTheSchemaCannotSay(t *testing.T) {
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

func TestListsOfStructsLeaveOutTheElementType(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nblob_store_web_site w {\n  provider = \"aws\"\n  bucket = \"site-bucket\"\n  cors = [{ origins: [\"*\"], methods: [\"GET\"] }]\n}\n")
	contains(t, out, "Cors: []CorsRule{{Origins: []string{\"*\"}, Methods: []CorsMethod{CorsMethodGet}}}")
}

func TestPackageNamesThatDoNotBuildAreRefused(t *testing.T) {
	for _, name := range []string{"_", "main"} {
		if _, err := Generate(evaluate(t, "project \"p\"\n"), load(t), "x.polymorph", name); err == nil {
			t.Errorf("package %q was accepted", name)
		}
	}
}

// custom writes a one-file schema in package r and generates the package for a source written against it.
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
	out, err := Generate(result, sch, "r.polymorph", "setup")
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

func refTo(f *descriptorpb.FieldDescriptorProto, message string) *descriptorpb.FieldDescriptorProto {
	opts := &descriptorpb.FieldOptions{}
	opts.ProtoReflect().SetUnknown(protowire.AppendString(protowire.AppendTag(nil, 50003, protowire.BytesType), message))
	f.Options = opts
	return f
}

func repeated(f *descriptorpb.FieldDescriptorProto) *descriptorpb.FieldDescriptorProto {
	f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	return f
}

func typed(name string, number int32, kind descriptorpb.FieldDescriptorProto_Type, typeName string) *descriptorpb.FieldDescriptorProto {
	f := strField(name, number)
	f.Type = kind.Enum()
	f.TypeName = proto.String(typeName)
	return f
}

func TestRepeatedAndMappedReferencesAreLists(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{
		Name:    proto.String("ByEntry"),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("key", 1), strField("value", 2)},
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
	}
	by := repeated(typed("by", 3, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".r.Holder.ByEntry"))
	out := custom(t, []*descriptorpb.DescriptorProto{
		{Name: proto.String("Store"), Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1)}},
		{
			Name:       proto.String("Holder"),
			NestedType: []*descriptorpb.DescriptorProto{entry},
			Field:      []*descriptorpb.FieldDescriptorProto{strField("name", 1), refTo(repeated(strField("many", 2)), "Store"), by},
		},
	}, "project \"p\"\nstore a {\n}\nstore b {\n}\nholder h {\n  many = [a, b]\n}\n")
	contains(t, out, "Many []*Store", "Many: []*Store{s.A, s.B}")
}

func TestNestedEnumsAndNestedMessagesDoNotCollide(t *testing.T) {
	mode := func() *descriptorpb.EnumDescriptorProto {
		return &descriptorpb.EnumDescriptorProto{Name: proto.String("Mode"), Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("MODE_UNSPECIFIED"), Number: proto.Int32(0)},
			{Name: proto.String("FAST"), Number: proto.Int32(1)},
		}}
	}
	inner := func(name, field string) *descriptorpb.DescriptorProto {
		return &descriptorpb.DescriptorProto{Name: proto.String(name), Field: []*descriptorpb.FieldDescriptorProto{strField(field, 1)}}
	}
	out := custom(t, []*descriptorpb.DescriptorProto{
		{Name: proto.String("One"), EnumType: []*descriptorpb.EnumDescriptorProto{mode()}, Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1), typed("mode", 2, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".r.One.Mode")}},
		{Name: proto.String("Two"), EnumType: []*descriptorpb.EnumDescriptorProto{mode()}, Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1), typed("mode", 2, descriptorpb.FieldDescriptorProto_TYPE_ENUM, ".r.Two.Mode")}},
		{Name: proto.String("AB"), NestedType: []*descriptorpb.DescriptorProto{inner("C", "x")}, Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1), typed("c", 2, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".r.AB.C")}},
		{Name: proto.String("A"), NestedType: []*descriptorpb.DescriptorProto{inner("BC", "y")}, Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1), typed("bc", 2, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".r.A.BC")}},
		{Name: proto.String("Setup"), Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1)}},
		{Name: proto.String("Load"), Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1)}},
	}, "project \"p\"\none o {\n  mode = \"fast\"\n}\ntwo t {\n  mode = \"fast\"\n}\nab q {\n  c { x = \"1\" }\n}\na z {\n  bc { y = \"2\" }\n}\nsetup s {\n}\nload l {\n}\n")
	dir := module(t, out, "package setup\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) {\n\tif _, err := Load(); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n")
	runGo(t, dir, "vet", "./...")
	runGo(t, dir, "test", "./...")
}

const platformTest = `package setup

import "testing"

func TestEventsAndPolicies(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if s.Orders.Name != "orders" || s.Orders.Provider != EventProviderAws {
		t.Errorf("bus: %+v", s.Orders)
	}
	statements := s.ReadLogs.Document["Statement"].([]any)
	first := statements[0].(map[string]any)
	if s.ReadLogs.Document["Version"] != "2012-10-17" || first["Effect"] != "Allow" || first["Resource"] != "*" || len(first["Action"].([]any)) != 2 {
		t.Errorf("document: %+v", s.ReadLogs.Document)
	}
	if len(s.Api.Policies) != 1 || s.Api.Policies[0] != s.ReadLogs {
		t.Errorf("router policies: %+v", s.Api.Policies)
	}
	routes := s.Api.Routes
	last := routes[len(routes)-1]
	if len(last.On) != 2 || last.On[0].Bus != s.Orders || last.On[0].Type != "order.created" || last.On[1].Source != "shop" || len(last.Policies) != 1 || last.Policies[0] != s.AuditOrders {
		t.Errorf("route: %+v", last)
	}
}
`

func TestThePlatformSetupLoadsEventsAndPolicies(t *testing.T) {
	dir := module(t, mustRead(t, "../../testdata/platform.setup.go"), platformTest)
	runGo(t, dir, "test", "./...")
}

func TestAFreeFormDocumentMayHoldEnvironmentValuesInGo(t *testing.T) {
	out := mustGenerate(t, "project \"p\"\nenv E = \"x\"\npolicy p {\n  provider = \"aws\"\n  document = { Id: \"a-${E}\", N: 3, Ok: false, L: [1, \"b\"] }\n}\n")
	contains(t, out, `Document: map[string]any{"Id": "a-" + l.envOr("E", "x"), "N": int64(3), "Ok": false, "L": []any{int64(1), "b"}}`, "Document map[string]any")
	dir := module(t, out, "package setup\n\nimport \"testing\"\n\nfunc TestLoad(t *testing.T) {\n\tt.Setenv(\"E\", \"y\")\n\ts, err := Load()\n\tif err != nil || s.P.Document[\"Id\"] != \"a-y\" {\n\t\tt.Fatal(err, s)\n\t}\n}\n")
	runGo(t, dir, "test", "./...")
}

func TestAMapOfMessagesIsRefusedClearly(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{
		Name:    proto.String("ByEntry"),
		Field:   []*descriptorpb.FieldDescriptorProto{strField("key", 1), typed("value", 2, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".r.Part")},
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
	}
	data, err := proto.Marshal(&descriptorpb.FileDescriptorSet{File: []*descriptorpb.FileDescriptorProto{{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Part"), Field: []*descriptorpb.FieldDescriptorProto{strField("x", 1)}},
			{Name: proto.String("Holder"), NestedType: []*descriptorpb.DescriptorProto{entry}, Field: []*descriptorpb.FieldDescriptorProto{strField("name", 1), repeated(typed("by", 2, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, ".r.Holder.ByEntry"))}},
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
	if _, err := Generate(result, sch, "r.polymorph", "setup"); err == nil || !strings.Contains(err.Error(), "a map of messages is not supported by the Go generator") {
		t.Errorf("got %v", err)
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
	contains(t, out, "Provider: CertProviderGcp", "Provider: CdnProviderGcp, Name: \"x\", Cert: s.C, Bucket: s.B")
}

func TestABlobStoreHasALocationTheRuntimeCanOpen(t *testing.T) {
	out := mustGenerate(t, `project "p"
blob_store b {
  provider = "aws"
  bucket = "bucket-b"
}
blob_store_web_site w {
  provider = "aws"
  bucket = "bucket-w"
}
`)
	contains(t, out, "func (b *BlobStore) Location() (provider, bucket, path, region string) {", "return string(b.Provider), b.Bucket, b.Path, b.Region")
	if strings.Count(out, ") Location()") != 1 {
		t.Error("the web site has to inherit Location from the embedded BlobStore")
	}
}

func TestASecretStoreHasALocationTheRuntimeCanOpen(t *testing.T) {
	out := mustGenerate(t, `project "p"
secret_store s {
  provider = "aws"
  service = "secretsmanager"
  kms_key = "alias/app"
}
`)
	contains(t, out, "func (s *SecretStore) Location() (provider, service, region, kmsKey string) {", "return string(s.Provider), string(s.Service), s.Region, s.KmsKey")
}

func TestAccessIsGeneratedAndChecked(t *testing.T) {
	out := mustGenerate(t, `project "p"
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
	contains(t, out, "Access []Access", "Intents: []Intent{IntentRead, IntentList}", "Path: \"img/x\"", "Store: s.Uploads")
	if _, err := generate(t, strings.Replace(`project "p"
blob_store uploads {
  provider = "aws"
  bucket = "bucket-u"
  path = "img"
}
function_router api {
  provider = "aws"
  routes = [{ method: "GET", path: "/a", handler: "./a.go", access: [{ store: uploads, intents: ["read", "list"], path: "img/x" }] }]
}
`, `["read", "list"]`, `[]`, 1)); err == nil || !strings.Contains(err.Error(), "give at least one intent") {
		t.Errorf("an empty intent list was accepted: %v", err)
	}
}
