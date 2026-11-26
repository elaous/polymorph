package schema_test

import (
	"os"
	"strings"
	"testing"

	"github.com/elaous/polymorph/eval"
	"github.com/elaous/polymorph/schema"
	"github.com/elaous/polymorph/syntax"
	"google.golang.org/protobuf/reflect/protoreflect"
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
	if got != "blob_store,cache" {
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
		{"project \"p\"\ncahce c {\n}", `2:1: unknown resource kind "cahce"; known kinds: blob_store, cache`},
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
