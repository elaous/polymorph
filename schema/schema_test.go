package schema_test

import (
	"os"
	"strings"
	"testing"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/schema"
	"github.com/elaous/polymorph/syntax"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/structpb"
)

func load(t *testing.T) *schema.Schema {
	t.Helper()
	data, err := os.ReadFile("../testdata/cloudgear.binpb")
	if err != nil {
		t.Fatal(err)
	}
	s, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func problems(t *testing.T, s *schema.Schema, src string) []string {
	t.Helper()
	file, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	result, err := eval.Evaluate(file, eval.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range s.Check(result) {
		out = append(out, p.Error())
	}
	return out
}

func TestKinds(t *testing.T) {
	got := strings.Join(load(t).Kinds(), ",")
	if got != "blob_store,blob_store_web_site,cache,cdn,cert,dns,event_bus,function_router,policy,secret_store" {
		t.Fatalf("got %s", got)
	}
}

func TestValidResourcesHaveNoProblems(t *testing.T) {
	s := load(t)
	src := `project "p"
cache c {
  provider = "aws"
  engine = "redis"
  size = "micro"
  allow_destroy = true
  network {
    vpc = "vpc-0123456789abcdef0"
    subnets = ["subnet-aaaaaaaa", "subnet-bbbbbbbb"]
  }
}
blob_store b {
  provider = "gcp"
  bucket = "b"
  path = "files"
  options = { a: "1" }
}`
	if got := problems(t, s, src); len(got) != 0 {
		t.Fatalf("unexpected problems: %v", got)
	}
}

func TestProblemsAreReportedWithPositions(t *testing.T) {
	s := load(t)
	cases := []struct{ src, want string }{
		{"project \"p\"\ncahce c {\n}", `2:1: unknown resource kind "cahce"; known kinds: blob_store, blob_store_web_site, cache, cdn, cert, dns, event_bus, function_router, policy, secret_store`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  sze = \"small\"\n}", `4:3: cache c: unknown field "sze"; valid fields: provider, engine, size, network, allow_destroy`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  size = \"huge\"\n}", `4:3: cache c: size must be one of micro, small, medium, not "huge"`},
		{"project \"p\"\ncache c {\n  provider = \"azure\"\n}", `provider must be one of aws, not "azure"`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  size = 3\n}", `size must be a string, not int`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  allow_destroy = \"yes\"\n}", `allow_destroy must be a bool, not string`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  network {\n    vpc = 1\n  }\n}", `5:5: cache c: network.vpc must be a string, not int`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  network {\n    zone = \"a\"\n  }\n}", `network.zone"; valid fields: vpc, subnets, security_groups`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  network { subnets = \"subnet-aaaaaaaa\" }\n}", `network.subnets must be a list, not string`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  network { subnets = [1] }\n}", `network.subnets[0] must be a string, not int`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  network = \"x\"\n}", `network must be a block or map, not string`},
		{"project \"p\"\ncache c {\n  provider = \"aws\"\n  name = \"x\"\n}", `name comes from the declaration`},
		{"project \"p\"\nblob_store b {\n  provider = \"aws\"\n  options = { a: 1 }\n}", `options.a must be a string, not int`},
		{"project \"p\"\nblob_store b {\n  provider = \"aws\"\n  options = \"x\"\n}", `options must be a map, not string`},
		{"project \"p\"\nblob_store b {\n}", `blob_store b: provider is required; one of aws, gcp, azure`},
	}
	for _, c := range cases {
		got := problems(t, s, c.src)
		found := false
		for _, g := range got {
			if strings.Contains(g, c.want) {
				found = true
			}
		}
		if !found {
			t.Errorf("source %q: want %q in %v", c.src, c.want, got)
		}
	}
}

func TestEveryProblemIsListedInSourceOrder(t *testing.T) {
	got := problems(t, load(t), "project \"p\"\ncache c {\n  size = \"huge\"\n  engine = \"x\"\n}")
	if len(got) != 3 || !strings.HasPrefix(got[0], "2:1:") || !strings.HasPrefix(got[1], "3:3:") || !strings.HasPrefix(got[2], "4:3:") {
		t.Fatalf("got %v", got)
	}
}

func TestReferencesKeepTheirPositionsAndTypes(t *testing.T) {
	got := problems(t, load(t), "project \"p\"\ncache a {\n  provider = \"aws\"\n  network { vpc = \"default\" }\n}\ncache b {\n  provider = \"aws\"\n  network = a.network\n}")
	if len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestLoadRejectsBadInput(t *testing.T) {
	if _, err := schema.Load([]byte("not a descriptor set")); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := schema.Load(nil); err == nil || !strings.Contains(err.Error(), "no resource kinds") {
		t.Fatalf("got %v", err)
	}
}

func TestKindName(t *testing.T) {
	for in, want := range map[string]string{"Cache": "cache", "BlobStore": "blob_store", "HTTPApi": "httpapi"} {
		if got := schema.KindName(protoName(in)); got != want {
			t.Errorf("%s: got %s", in, got)
		}
	}
}

func protoName(s string) protoreflect.Name { return protoreflect.Name(s) }

func descriptorSet(t *testing.T, files ...*descriptorpb.FileDescriptorProto) []byte {
	t.Helper()
	data, err := proto.Marshal(&descriptorpb.FileDescriptorSet{File: files})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func stringField(name string, number int32) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name: proto.String(name), Number: proto.Int32(number), JsonName: proto.String(name),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
	}
}

func thingFile(pkg, path string) *descriptorpb.FileDescriptorProto {
	return &descriptorpb.FileDescriptorProto{
		Name: proto.String(path), Package: proto.String(pkg), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Thing"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1)}}},
	}
}

func TestKindCollisionsAreAnError(t *testing.T) {
	data := descriptorSet(t, thingFile("a.v1", "a.proto"), thingFile("b.v1", "b.proto"))
	for i := 0; i < 20; i++ {
		_, err := schema.Load(data)
		if err == nil || !strings.Contains(err.Error(), `both the resource kind "thing"`) {
			t.Fatalf("run %d: got %v", i, err)
		}
	}
}

func TestPackagesLimitTheKinds(t *testing.T) {
	data := descriptorSet(t, thingFile("a.v1", "a.proto"), thingFile("b.v1", "b.proto"))
	s, err := schema.Load(data, "b")
	if err != nil {
		t.Fatal(err)
	}
	md, ok := s.Message("thing")
	if !ok || md.FullName() != "b.v1.Thing" {
		t.Fatalf("got %v %v", md, ok)
	}
	if _, err := schema.Load(data, "c"); err == nil {
		t.Fatal("a package with no kinds must fail")
	}
}

func TestEnumInsideAOneofIsNotRequired(t *testing.T) {
	enumField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("e"), Number: proto.Int32(2), JsonName: proto.String("e"), OneofIndex: proto.Int32(0),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".p.E"),
	}
	file := &descriptorpb.FileDescriptorProto{
		Name: proto.String("p.proto"), Package: proto.String("p"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{Name: proto.String("E"), Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("E_UNSPECIFIED"), Number: proto.Int32(0)}, {Name: proto.String("E_A"), Number: proto.Int32(1)},
		}}},
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Thing"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1), enumField},
			OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("o")}},
		}},
	}
	s, err := schema.Load(descriptorSet(t, file))
	if err != nil {
		t.Fatal(err)
	}
	if got := problems(t, s, "project \"p\"\nthing x {\n}"); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestEnvValuesFitStringFieldsOnly(t *testing.T) {
	s := load(t)
	ok := "project \"p\"\nenv D\nblob_store b {\n  provider = \"aws\"\n  bucket = \"b\"\n  path = \"x/${D}\"\n  options = { host: D }\n}"
	if got := problems(t, s, ok); len(got) != 0 {
		t.Fatalf("string fields accept env values: %v", got)
	}
	bad := "project \"p\"\nenv S\ncache c {\n  provider = \"aws\"\n  size = S\n  allow_destroy = S\n}"
	got := problems(t, s, bad)
	if len(got) != 2 || !strings.Contains(got[0], "size cannot be set from an environment variable") || !strings.Contains(got[1], "allow_destroy cannot be set from an environment variable") {
		t.Fatalf("got %v", got)
	}
}

func referenceField(name string, number int32, target string, repeated bool) *descriptorpb.FieldDescriptorProto {
	f := stringField(name, number)
	if repeated {
		f.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	}
	opts := &descriptorpb.FieldOptions{}
	raw := protowire.AppendTag(nil, 50003, protowire.BytesType)
	raw = protowire.AppendString(raw, target)
	opts.ProtoReflect().SetUnknown(raw)
	f.Options = opts
	return f
}

func referenceSchema(t *testing.T) *schema.Schema {
	t.Helper()
	file := &descriptorpb.FileDescriptorProto{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Dns"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1), stringField("domain", 2)}},
			{Name: proto.String("Bucket"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1)}},
			{Name: proto.String("Cert"), Field: []*descriptorpb.FieldDescriptorProto{
				stringField("name", 1), referenceField("dns", 2, "Dns", false), referenceField("extra", 3, "Dns", true),
			}},
		},
	}
	s, err := schema.Load(descriptorSet(t, file))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReferencesMustBeResourcesOfTheRightKind(t *testing.T) {
	s := referenceSchema(t)
	prefix := "project \"p\"\nenv E\ndns a { domain = \"x\" }\ndns b {}\nbucket store {}\n"
	if got := problems(t, s, prefix+"cert c {\n  dns = a\n  extra = [a, b]\n}"); len(got) != 0 {
		t.Fatalf("valid references: %v", got)
	}
	cases := []struct{ body, want string }{
		{"cert c {\n  dns = store\n}", `7:3: cert c: dns refers to "store", a bucket, but it must be a dns`},
		{"cert c {\n  dns = a\n  extra = [a, store]\n}", `extra[1] refers to "store", a bucket, but it must be a dns`},
		{"cert c {\n  dns = \"a\"\n}", `dns must be a dns resource, not a string; write its name without quotes`},
		{"cert c {\n  dns = E\n}", `dns must be a dns resource, not an environment variable`},
		{"cert c {\n  dns = 1\n}", `dns must be a dns resource, not int`},
		{"cert c {\n  dns = a.domain\n}", `dns must be a dns resource, not a string`},
	}
	for _, c := range cases {
		got := problems(t, s, prefix+c.body)
		found := false
		for _, g := range got {
			found = found || strings.Contains(g, c.want)
		}
		if !found {
			t.Errorf("%q: want %q in %v", c.body, c.want, got)
		}
	}
}

func TestReferencesCannotPointForward(t *testing.T) {
	file, err := syntax.Parse("project \"p\"\ncert c {\n  dns = later\n}\ndns later {}")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eval.Evaluate(file, eval.Options{}); err == nil || !strings.Contains(err.Error(), "later is not defined") {
		t.Fatalf("got %v", err)
	}
}

func TestReferencesInsideLoops(t *testing.T) {
	s := referenceSchema(t)
	src := "project \"p\"\nfor n in [\"a\", \"b\"] {\n  let d = dns \"${n}_dns\" {}\n  cert \"${n}_cert\" { dns = d }\n}"
	if got := problems(t, s, src); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestLoadRejectsReferencesToNonKinds(t *testing.T) {
	build := func(target string, numberField bool) []byte {
		field := referenceField("dns", 2, target, false)
		if numberField {
			field.Type = descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum()
		}
		return descriptorSet(t, &descriptorpb.FileDescriptorProto{
			Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
			MessageType: []*descriptorpb.DescriptorProto{
				{Name: proto.String("Dns"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1)}},
				{Name: proto.String("Cert"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1), field}},
			},
		})
	}
	if _, err := schema.Load(build("Dns", false)); err != nil {
		t.Fatalf("valid: %v", err)
	}
	for target, want := range map[string]string{
		"Nope":  `r.Cert.dns references "nope", which is not a resource kind`,
		"r.Dns": `references "r.dns"`,
	} {
		if _, err := schema.Load(build(target, false)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", target, err)
		}
	}
	if _, err := schema.Load(build("Dns", true)); err == nil || !strings.Contains(err.Error(), "is not a string field") {
		t.Errorf("non-string field: %v", err)
	}
}

func TestReferencesOnMapValues(t *testing.T) {
	entry := &descriptorpb.DescriptorProto{
		Name:    proto.String("MEntry"),
		Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
		Field:   []*descriptorpb.FieldDescriptorProto{stringField("key", 1), stringField("value", 2)},
	}
	m := referenceField("m", 2, "Dns", true)
	m.Type = descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum()
	m.TypeName = proto.String(".r.Holder.MEntry")
	data := descriptorSet(t, &descriptorpb.FileDescriptorProto{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Dns"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1)}},
			{Name: proto.String("Bucket"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1)}},
			{Name: proto.String("Holder"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1), m}, NestedType: []*descriptorpb.DescriptorProto{entry}},
		},
	})
	s, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := problems(t, s, "project \"p\"\ndns a {}\nholder h { m = { k: a } }"); len(got) != 0 {
		t.Fatalf("valid: %v", got)
	}
	got := problems(t, s, "project \"p\"\ndns a {}\nbucket b {}\nholder h { m = { k: b } }")
	if len(got) != 1 || !strings.Contains(got[0], `m.k refers to "b", a bucket, but it must be a dns`) {
		t.Fatalf("got %v", got)
	}
}

func sharedRefSchema(t *testing.T, target string) ([]byte, error) {
	t.Helper()
	refField := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("ref"), Number: proto.Int32(2), JsonName: proto.String("ref"),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".r.Ref"),
	}
	return descriptorSet(t, &descriptorpb.FileDescriptorProto{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Store"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1)}},
			{Name: proto.String("Holder"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1), refField}},
			{Name: proto.String("Ref"), Field: []*descriptorpb.FieldDescriptorProto{referenceField("store", 1, target, false), stringField("path", 2)}},
		},
	}), nil
}

func TestReferencesInASharedNonKindMessage(t *testing.T) {
	bad, _ := sharedRefSchema(t, "Nope")
	if _, err := schema.Load(bad); err == nil || !strings.Contains(err.Error(), `r.Ref.store references "nope"`) {
		t.Fatalf("a bad reference inside a shared message must fail at load: %v", err)
	}
	good, _ := sharedRefSchema(t, "Store")
	s, err := schema.Load(good)
	if err != nil {
		t.Fatal(err)
	}
	prefix := "project \"p\"\nstore s {}\nholder other {}\n"
	if got := problems(t, s, prefix+"holder h { ref = { store: s, path: \"/x\" } }"); len(got) != 0 {
		t.Fatalf("valid: %v", got)
	}
	got := problems(t, s, prefix+"holder h { ref = { store: other } }")
	if len(got) != 1 || !strings.Contains(got[0], `ref.store refers to "other", a holder, but it must be a store`) {
		t.Fatalf("got %v", got)
	}
	got = problems(t, s, prefix+"holder h { ref = { store: \"s\" } }")
	if len(got) != 1 || !strings.Contains(got[0], "ref.store must be a store resource, not a string") {
		t.Fatalf("got %v", got)
	}
}

func TestLoadChecksNestedMessagesNoFieldUses(t *testing.T) {
	inner := &descriptorpb.DescriptorProto{Name: proto.String("Inner"), Field: []*descriptorpb.FieldDescriptorProto{referenceField("store", 1, "Nope", false)}}
	data := descriptorSet(t, &descriptorpb.FileDescriptorProto{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Holder"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1)}, NestedType: []*descriptorpb.DescriptorProto{inner}},
		},
	})
	if _, err := schema.Load(data); err == nil || !strings.Contains(err.Error(), `r.Holder.Inner.store references "nope"`) {
		t.Fatalf("got %v", err)
	}
}

func requiredField(name string, number int32) *descriptorpb.FieldDescriptorProto {
	f := stringField(name, number)
	opts := &descriptorpb.FieldOptions{}
	opts.ProtoReflect().SetUnknown(protowire.AppendVarint(protowire.AppendTag(nil, 50004, protowire.VarintType), 1))
	f.Options = opts
	return f
}

func requiredSchema(t *testing.T) *schema.Schema {
	t.Helper()
	sub := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("sub"), Number: proto.Int32(4), JsonName: proto.String("sub"),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".r.Sub"),
	}
	s, err := schema.Load(descriptorSet(t, &descriptorpb.FileDescriptorProto{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
		MessageType: []*descriptorpb.DescriptorProto{
			{Name: proto.String("Thing"), Field: []*descriptorpb.FieldDescriptorProto{requiredField("name", 1), requiredField("domain", 2), stringField("label", 3), sub}},
			{Name: proto.String("Sub"), Field: []*descriptorpb.FieldDescriptorProto{requiredField("a", 1), stringField("b", 2)}},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRequiredFields(t *testing.T) {
	s := requiredSchema(t)
	if got := problems(t, s, "project \"p\"\nthing t { domain = \"x\" }"); len(got) != 0 {
		t.Fatalf("name comes from the declaration and a nested message is optional: %v", got)
	}
	cases := []struct{ body, want string }{
		{"thing t {\n  label = \"l\"\n}", `2:1: thing t: domain is required`},
		{"thing t {\n  domain = \"x\"\n  sub { b = \"y\" }\n}", `4:3: thing t: sub.a is required`},
	}
	for _, c := range cases {
		got := problems(t, s, "project \"p\"\n"+c.body)
		found := false
		for _, g := range got {
			found = found || strings.Contains(g, c.want)
		}
		if !found || len(got) != 1 {
			t.Errorf("%q: want only %q, got %v", c.body, c.want, got)
		}
	}
	if got := problems(t, s, "project \"p\"\nenv D\nthing t {\n  domain = D\n  sub { a = D }\n}"); len(got) != 0 {
		t.Fatalf("an env value counts as set: %v", got)
	}
	if got := problems(t, s, "project \"p\"\nthing t {\n  domain = \"\"\n}"); len(got) != 0 {
		t.Fatalf("an empty string is set: %v", got)
	}
}

func optionsWith(raw []byte) *descriptorpb.FieldOptions {
	opts := &descriptorpb.FieldOptions{}
	opts.ProtoReflect().SetUnknown(raw)
	return opts
}

func requiredVarint(value uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(nil, 50004, protowire.VarintType), value)
}

func TestRequiredFieldEdgeCases(t *testing.T) {
	enumField := func(name string, number int32, raw []byte) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name: proto.String(name), Number: proto.Int32(number), JsonName: proto.String(name), Options: optionsWith(raw),
			Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(), TypeName: proto.String(".r.Mode"),
		}
	}
	defaultFast := protowire.AppendString(protowire.AppendTag(nil, 50002, protowire.BytesType), "fast")
	oneofMember := func(name string, number int32) *descriptorpb.FieldDescriptorProto {
		f := stringField(name, number)
		f.OneofIndex = proto.Int32(0)
		f.Options = optionsWith(requiredVarint(1))
		return f
	}
	tags := stringField("tags", 8)
	tags.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
	tags.Options = optionsWith(requiredVarint(1))
	lastWins := stringField("lastwins", 9)
	lastWins.Options = optionsWith(append(requiredVarint(1), requiredVarint(0)...))
	sub := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("sub"), Number: proto.Int32(10), JsonName: proto.String("sub"),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".r.Sub"),
	}
	s, err := schema.Load(descriptorSet(t, &descriptorpb.FileDescriptorProto{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"),
		EnumType: []*descriptorpb.EnumDescriptorProto{{Name: proto.String("Mode"), Value: []*descriptorpb.EnumValueDescriptorProto{
			{Name: proto.String("MODE_UNSPECIFIED"), Number: proto.Int32(0)},
			{Name: proto.String("MODE_FAST"), Number: proto.Int32(1)},
			{Name: proto.String("MODE_SLOW"), Number: proto.Int32(2)},
		}}},
		MessageType: []*descriptorpb.DescriptorProto{
			{
				Name:      proto.String("Thing"),
				OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: proto.String("pick")}},
				Field: []*descriptorpb.FieldDescriptorProto{
					stringField("name", 1), enumField("mode", 2, requiredVarint(1)), enumField("withdefault", 3, append(requiredVarint(1), defaultFast...)),
					oneofMember("a", 4), oneofMember("b", 5), tags, lastWins, sub,
				},
			},
			{Name: proto.String("Sub"), Field: []*descriptorpb.FieldDescriptorProto{requiredField("name", 1)}},
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := problems(t, s, "project \"p\"\nthing t {\n  tags = []\n  sub {}\n}")
	want := []string{`thing t: mode is required; one of mode_fast, mode_slow`, `sub.name is required`}
	if len(got) != len(want) {
		t.Fatalf("got %v, want problems containing %v", got, want)
	}
	for i, w := range want {
		if !strings.Contains(got[i], w) {
			t.Errorf("problem %d: want %q in %q", i, w, got[i])
		}
	}
	if got := problems(t, s, "project \"p\"\nthing t {\n  mode = \"mode_slow\"\n  tags = [\"x\"]\n}"); len(got) != 0 {
		t.Fatalf("a oneof, a default, the last option value and a missing nested message are not reported: %v", got)
	}
}

func extendsOption(parent string) *descriptorpb.MessageOptions {
	opts := &descriptorpb.MessageOptions{}
	opts.ProtoReflect().SetUnknown(protowire.AppendString(protowire.AppendTag(nil, 50013, protowire.BytesType), parent))
	return opts
}

func kindMessage(name string, extends string, fields ...*descriptorpb.FieldDescriptorProto) *descriptorpb.DescriptorProto {
	m := &descriptorpb.DescriptorProto{Name: proto.String(name), Field: append([]*descriptorpb.FieldDescriptorProto{stringField("name", 1)}, fields...)}
	if extends != "" {
		m.Options = extendsOption(extends)
	}
	return m
}

func extendsSchema(t *testing.T, messages ...*descriptorpb.DescriptorProto) ([]byte, error) {
	t.Helper()
	return descriptorSet(t, &descriptorpb.FileDescriptorProto{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"), MessageType: messages,
	}), nil
}

func TestExtendedKindsSatisfyReferencesToTheirParent(t *testing.T) {
	data, _ := extendsSchema(t,
		kindMessage("Store", ""),
		kindMessage("WebStore", "Store"),
		kindMessage("CdnStore", "WebStore"),
		kindMessage("Other", ""),
		kindMessage("Cdn", "", referenceField("store", 2, "Store", false)),
	)
	s, err := schema.Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if !s.IsA("cdn_store", "store") || !s.IsA("web_store", "store") || s.IsA("store", "web_store") || s.IsA("other", "store") {
		t.Fatal("IsA does not follow the extends chain")
	}
	prefix := "project \"p\"\nstore a {}\nweb_store b {}\ncdn_store c {}\nother o {}\n"
	for _, ok := range []string{"a", "b", "c"} {
		if got := problems(t, s, prefix+"cdn x { store = "+ok+" }"); len(got) != 0 {
			t.Errorf("%s should be accepted: %v", ok, got)
		}
	}
	got := problems(t, s, prefix+"cdn x { store = o }")
	if len(got) != 1 || !strings.Contains(got[0], `store refers to "o", an other, but it must be a store or a kind that extends it`) {
		t.Fatalf("got %v", got)
	}
}

func TestLoadRejectsBadExtends(t *testing.T) {
	unknown, _ := extendsSchema(t, kindMessage("Web", "Nope"))
	if _, err := schema.Load(unknown); err == nil || !strings.Contains(err.Error(), `r.Web extends "Nope", which is not a resource kind in the loaded packages`) {
		t.Errorf("unknown parent: %v", err)
	}
	cycle, _ := extendsSchema(t, kindMessage("A", "B"), kindMessage("B", "A"))
	if _, err := schema.Load(cycle); err == nil || !strings.Contains(err.Error(), "is part of an extends loop") {
		t.Errorf("cycle: %v", err)
	}
	self, _ := extendsSchema(t, kindMessage("A", "A"))
	if _, err := schema.Load(self); err == nil || !strings.Contains(err.Error(), `kind "a" is part of an extends loop`) {
		t.Errorf("self: %v", err)
	}
	tail, _ := extendsSchema(t, kindMessage("A", "B"), kindMessage("B", "C"), kindMessage("C", "B"))
	if _, err := schema.Load(tail); err == nil || strings.Contains(err.Error(), `kind "a"`) {
		t.Errorf("a kind that only leads into a loop is not named: %v", err)
	}
	helper := &descriptorpb.DescriptorProto{Name: proto.String("Helper"), Field: []*descriptorpb.FieldDescriptorProto{stringField("x", 1)}, Options: extendsOption("Store")}
	noName, _ := extendsSchema(t, kindMessage("Store", ""), helper)
	if _, err := schema.Load(noName); err == nil || !strings.Contains(err.Error(), `r.Helper has an extends option but no string field "name"`) {
		t.Errorf("an extends option on a non-kind: %v", err)
	}
}

func TestFreeFormObjectsAreChecked(t *testing.T) {
	s := load(t)
	head := "project \"p\"\n"
	if got := problems(t, s, head+"policy p {\n  provider = \"aws\"\n  document = { Version: \"1\", Statement: [{ Action: [\"a\"], N: 1, Ok: true }] }\n}\n"); len(got) != 0 {
		t.Fatalf("a nested document is fine: %v", got)
	}
	for name, c := range map[string]struct{ src, want string }{
		"missing":    {"policy p {\n  provider = \"aws\"\n}\n", "policy p: document is required"},
		"not a map":  {"policy p {\n  provider = \"aws\"\n  document = \"x\"\n}\n", "policy p: document must be a map, not string"},
		"a resource": {"cache c {\n  provider = \"aws\"\n}\npolicy p {\n  provider = \"aws\"\n  document = { X: c }\n}\n", "document.X cannot hold resource"},
		"deeper":     {"cache c {\n  provider = \"aws\"\n}\npolicy p {\n  provider = \"aws\"\n  document = { L: [{ X: c }] }\n}\n", "document.L[0].X cannot hold resource"},
	} {
		got := problems(t, s, head+c.src)
		found := false
		for _, g := range got {
			found = found || strings.Contains(g, c.want)
		}
		if !found {
			t.Errorf("%s: got %v, want %q", name, got, c.want)
		}
	}
}

func TestEventTriggersAndPoliciesAreChecked(t *testing.T) {
	s := load(t)
	src := "project \"p\"\nevent_bus b {\n  provider = \"aws\"\n}\ncache c {\n  provider = \"aws\"\n}\nfunction_router r {\n  provider = \"aws\"\n  routes = [{ method: \"GET\", path: \"/a\", handler: \"./a.ts\", on: [{ bus: c }], policies: [b] }]\n}\n"
	got := strings.Join(problems(t, s, src), "\n")
	for _, want := range []string{"routes[0].on[0].bus refers to \"c\", a cache, but it must be an event_bus", "routes[0].on[0].type is required", "routes[0].policies[0] refers to \"b\", an event_bus, but it must be a policy"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestAFieldOfTypeValueIsReportedNotChecked(t *testing.T) {
	value := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("v"), Number: proto.Int32(2), JsonName: proto.String("v"),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(), TypeName: proto.String(".google.protobuf.Value"),
	}
	s, err := schema.Load(descriptorSet(t, &descriptorpb.FileDescriptorProto{
		Name: proto.String("r.proto"), Package: proto.String("r"), Syntax: proto.String("proto3"), Dependency: []string{"google/protobuf/struct.proto"},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Thing"), Field: []*descriptorpb.FieldDescriptorProto{stringField("name", 1), value}}},
	}, structFile()), "r")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(problems(t, s, "project \"p\"\nthing t {\n  v = { A: 1 }\n}\n"), "\n")
	if !strings.Contains(got, "thing t: v has the type google.protobuf.Value, which polymorph cannot check; the schema should use google.protobuf.Struct") {
		t.Errorf("got %s", got)
	}
}

// structFile is the descriptor of google/protobuf/struct.proto, for schemas that import it.
func structFile() *descriptorpb.FileDescriptorProto {
	return protodesc.ToFileDescriptorProto(structpb.File_google_protobuf_struct_proto)
}
