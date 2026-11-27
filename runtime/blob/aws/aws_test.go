package aws_test

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/elaous/polymorph/runtime/blob"
	blobaws "github.com/elaous/polymorph/runtime/blob/aws"
)

type fakeS3 struct {
	mu       sync.Mutex
	objects  map[string][]byte
	types    map[string]string
	denyGets bool
	pageSize int
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, _ := strings.Cut(path, "/")
	key = strings.TrimPrefix(key, "/")
	if bucket != "bucket-1" {
		http.Error(w, `<Error><Code>NoSuchBucket</Code></Error>`, http.StatusNotFound)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Query().Get("list-type") == "2":
		f.list(w, r)
	case r.Method == http.MethodGet:
		if f.denyGets {
			http.Error(w, `<Error><Code>AccessDenied</Code><Message>denied</Message></Error>`, http.StatusForbidden)
			return
		}
		data, ok := f.objects[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `<Error><Code>NoSuchKey</Code><Message>missing</Message></Error>`)
			return
		}
		_, _ = w.Write(data)
	case r.Method == http.MethodHead:
		if f.denyGets {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if _, ok := f.objects[key]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
	case r.Method == http.MethodPut:
		data, _ := io.ReadAll(r.Body)
		f.objects[key] = data
		f.types[key] = r.Header.Get("Content-Type")
	case r.Method == http.MethodDelete:
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (f *fakeS3) list(w http.ResponseWriter, r *http.Request) {
	prefix := r.URL.Query().Get("prefix")
	after := r.URL.Query().Get("continuation-token")
	var keys []string
	for key := range f.objects {
		if strings.HasPrefix(key, prefix) && key > after {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	truncated := false
	if f.pageSize > 0 && len(keys) > f.pageSize {
		keys, truncated = keys[:f.pageSize], true
	}
	type content struct{ Key string }
	out := struct {
		XMLName               xml.Name `xml:"ListBucketResult"`
		IsTruncated           bool
		NextContinuationToken string `xml:",omitempty"`
		Contents              []content
	}{IsTruncated: truncated}
	for _, key := range keys {
		out.Contents = append(out.Contents, content{key})
	}
	if truncated {
		out.NextContinuationToken = keys[len(keys)-1]
	}
	_ = xml.NewEncoder(w).Encode(out)
}

type handle struct{ path, region string }

func (h handle) Location() (string, string, string, string) {
	return "aws", "bucket-1", h.path, h.region
}

func open(t *testing.T, fake *fakeS3, h handle) *blob.Store {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	cfg := awssdk.Config{Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("id", "secret", ""), BaseEndpoint: &server.URL}
	opener := blobaws.New(cfg)
	driver, err := opener.OpenBucket(context.Background(), "bucket-1", h.region)
	if err != nil {
		t.Fatal(err)
	}
	store, err := blob.New(driver, "bucket-1", h.path)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func newFake() *fakeS3 { return &fakeS3{objects: map[string][]byte{}, types: map[string]string{}} }

func TestTheS3DriverReadsAndWritesObjects(t *testing.T) {
	ctx := context.Background()
	fake := newFake()
	s := open(t, fake, handle{path: "img"})
	if _, err := s.Get(ctx, "nope"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("a missing key gave %v", err)
	}
	if err := s.Put(ctx, "a.png", []byte("png"), "image/png"); err != nil {
		t.Fatal(err)
	}
	if fake.types["img/a.png"] != "image/png" {
		t.Fatalf("content type %q", fake.types["img/a.png"])
	}
	if data, err := s.Get(ctx, "a.png"); err != nil || string(data) != "png" {
		t.Fatalf("%q %v", data, err)
	}
	if ok, err := s.Exists(ctx, "a.png"); err != nil || !ok {
		t.Fatalf("exists %v %v", ok, err)
	}
	if ok, err := s.Exists(ctx, "b.png"); err != nil || ok {
		t.Fatalf("exists for a missing key %v %v", ok, err)
	}
	if err := s.Delete(ctx, "a.png"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "a.png"); err != nil {
		t.Fatalf("a second delete failed: %v", err)
	}
}

func TestListPagesThroughEveryKey(t *testing.T) {
	ctx := context.Background()
	fake := newFake()
	fake.pageSize = 2
	s := open(t, fake, handle{path: "d"})
	for _, key := range []string{"e", "a", "d", "b", "c"} {
		if err := s.PutText(ctx, key, key); err != nil {
			t.Fatal(err)
		}
	}
	fake.objects["other/x"] = nil
	keys, err := s.List(ctx, "")
	if err != nil || strings.Join(keys, ",") != "a,b,c,d,e" {
		t.Fatalf("%v %v", keys, err)
	}
}

func TestAnAccessDeniedGetExplainsTheMissingKeyCase(t *testing.T) {
	fake := newFake()
	fake.denyGets = true
	s := open(t, fake, handle{})
	_, err := s.Get(context.Background(), "k")
	if err == nil || errors.Is(err, blob.ErrNotFound) || !strings.Contains(err.Error(), "cannot list the whole bucket") {
		t.Fatalf("got %v", err)
	}
}

func TestTheOpenerIsForAWS(t *testing.T) {
	if blobaws.New(awssdk.Config{}).Provider() != "aws" {
		t.Fatal("wrong provider")
	}
}

func TestAForbiddenHeadExplainsTheMissingKeyCase(t *testing.T) {
	fake := newFake()
	fake.denyGets = true
	s := open(t, fake, handle{})
	_, err := s.Exists(context.Background(), "k")
	if err == nil || !strings.Contains(err.Error(), "cannot list the whole bucket") {
		t.Fatalf("got %v", err)
	}
}
