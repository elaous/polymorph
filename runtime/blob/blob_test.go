package blob_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/elaous/polymorph/runtime/blob"
)

type handle struct{ provider, bucket, path, region string }

func (h handle) Location() (string, string, string, string) {
	return h.provider, h.bucket, h.path, h.region
}

func TestNormalizePath(t *testing.T) {
	good := map[string]string{"": "", "/": "", "img": "img/", "/a/b/": "a/b/", "a//": "a/"}
	for in, want := range good {
		got, err := blob.NormalizePath(in)
		if err != nil || got != want {
			t.Errorf("NormalizePath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"a//b", "a/./b", "a/../b", "a*", "a?", "a$b"} {
		if _, err := blob.NormalizePath(in); err == nil {
			t.Errorf("NormalizePath(%q) accepted", in)
		}
	}
}

func TestEnvVarFor(t *testing.T) {
	if got := blob.EnvVarFor("my-bucket.1"); got != "CLOUDGEAR_BLOB_MY_BUCKET_1" {
		t.Fatal(got)
	}
}

func TestStoreOverMemory(t *testing.T) {
	ctx := context.Background()
	s, err := blob.Open(ctx, blob.MemoryOpener("aws"), handle{"aws", "store-a", "img", ""})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "x.txt"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("a missing key gave %v", err)
	}
	if err := s.PutText(ctx, "b.txt", "hello"); err != nil {
		t.Fatal(err)
	}
	if err := s.PutJSON(ctx, "a.json", map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	if text, _ := s.GetText(ctx, "b.txt"); text != "hello" {
		t.Fatalf("got %q", text)
	}
	var v map[string]int
	if err := s.GetJSON(ctx, "a.json", &v); err != nil || v["n"] != 1 {
		t.Fatalf("got %v, %v", v, err)
	}
	keys, _ := s.List(ctx, "")
	if !reflect.DeepEqual(keys, []string{"a.json", "b.txt"}) {
		t.Fatalf("list gave %v", keys)
	}
	if ok, _ := s.Exists(ctx, "b.txt"); !ok {
		t.Fatal("exists is false")
	}
	if err := s.Delete(ctx, "b.txt"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "b.txt"); err != nil {
		t.Fatalf("a second delete failed: %v", err)
	}
	if ok, _ := s.Exists(ctx, "b.txt"); ok {
		t.Fatal("exists after delete")
	}
	if got := s.URL("a b/é.txt"); got != "https://store-a/img/a%20b/%C3%A9.txt" {
		t.Fatalf("url %s", got)
	}
}

func TestStoresOnOneBucketShareObjectsButNotPaths(t *testing.T) {
	ctx := context.Background()
	a, _ := blob.Open(ctx, blob.MemoryOpener("aws"), handle{"aws", "shared", "a", ""})
	b, _ := blob.Open(ctx, blob.MemoryOpener("aws"), handle{"aws", "shared", "b", ""})
	_ = a.PutText(ctx, "k", "1")
	if keys, _ := b.List(ctx, ""); len(keys) != 0 {
		t.Fatalf("b sees %v", keys)
	}
}

func TestOpenUsesThePhysicalBucketFromTheEnvironment(t *testing.T) {
	ctx := context.Background()
	t.Setenv("CLOUDGEAR_BLOB_LOGICAL_NAME", "physical-1")
	s, err := blob.Open(ctx, blob.MemoryOpener("aws"), handle{"aws", "logical-name", "", ""})
	if err != nil || s.Bucket() != "physical-1" {
		t.Fatalf("%v %v", s, err)
	}
}

func TestOpenRefusesAnotherProviderAndABadPath(t *testing.T) {
	ctx := context.Background()
	if _, err := blob.Open(ctx, blob.MemoryOpener("gcp"), handle{"aws", "b", "", ""}); err == nil || !strings.Contains(err.Error(), "is on aws, but the opener is for gcp") {
		t.Fatalf("got %v", err)
	}
	if _, err := blob.Open(ctx, blob.MemoryOpener("aws"), handle{"aws", "b", "../x", ""}); err == nil {
		t.Fatal("a bad path was accepted")
	}
}

func TestTheMemorySwitchWorksWithoutAnOpener(t *testing.T) {
	t.Setenv("CLOUDGEAR_BLOB_DRIVER", "memory")
	s, err := blob.Open(context.Background(), nil, handle{"aws", "switched", "", ""})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.PutText(context.Background(), "k", "v"); err != nil {
		t.Fatal(err)
	}
}

func TestURLEscapesLikeEncodeURIComponent(t *testing.T) {
	s, _ := blob.New(blob.NewMemory("u"), "u", "p")
	got := s.URL("a+b:c@d=e&f,g;h$i!j*k'(l)~m n/x")
	want := "https://u/p/a%2Bb%3Ac%40d%3De%26f%2Cg%3Bh%24i!j*k'(l)~m%20n/x"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestListDoesNotChangeTheDriversSlice(t *testing.T) {
	keys := []string{"p/a", "p/b"}
	s, _ := blob.New(listDriver{keys}, "b", "p")
	if got, _ := s.List(context.Background(), ""); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatal(got)
	}
	if keys[0] != "p/a" {
		t.Fatal("the driver's slice was rewritten")
	}
}

type listDriver struct{ keys []string }

func (l listDriver) Get(context.Context, string) ([]byte, error)       { return nil, nil }
func (l listDriver) Put(context.Context, string, []byte, string) error { return nil }
func (l listDriver) Delete(context.Context, string) error              { return nil }
func (l listDriver) List(context.Context, string) ([]string, error)    { return l.keys, nil }
func (l listDriver) Exists(context.Context, string) (bool, error)      { return false, nil }
