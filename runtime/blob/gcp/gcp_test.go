package gcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/storage"
	"github.com/elaous/polymorph/runtime/blob"
	blobgcp "github.com/elaous/polymorph/runtime/blob/gcp"
	"google.golang.org/api/option"
)

type fakeGCS struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
	page    int
	// failPuts answers every upload with 403.
	failPuts bool
}

func (f *fakeGCS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/upload/storage/v1/b/bucket-1/o"):
		if f.failPuts {
			http.Error(w, `{"error":{"code":403,"message":"forbidden"}}`, http.StatusForbidden)
			return
		}
		f.upload(w, r)
	case r.Method == http.MethodGet && path == "/storage/v1/b/bucket-1/o":
		f.list(w, r)
	case strings.HasPrefix(path, "/storage/v1/b/bucket-1/o/"):
		name := strings.TrimPrefix(path, "/storage/v1/b/bucket-1/o/")
		data, ok := f.objects[name]
		if !ok {
			http.Error(w, `{"error":{"code":404,"message":"No such object"}}`, http.StatusNotFound)
			return
		}
		if r.Method == http.MethodDelete {
			delete(f.objects, name)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"name": name, "bucket": "bucket-1", "size": strconv.Itoa(len(data))})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/bucket-1/"):
		name := strings.TrimPrefix(path, "/bucket-1/")
		data, ok := f.objects[name]
		if !ok {
			http.Error(w, "<Error><Code>NoSuchKey</Code></Error>", http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	default:
		http.Error(w, "unexpected "+r.Method+" "+path, http.StatusBadRequest)
	}
}

func (f *fakeGCS) upload(w http.ResponseWriter, r *http.Request) {
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	reader := multipart.NewReader(r.Body, params["boundary"])
	meta, _ := reader.NextPart()
	var attrs struct{ Name, ContentType string }
	_ = json.NewDecoder(meta).Decode(&attrs)
	body, _ := reader.NextPart()
	data, _ := io.ReadAll(body)
	f.objects[attrs.Name] = data
	f.types[attrs.Name] = attrs.ContentType
	_ = json.NewEncoder(w).Encode(map[string]any{"name": attrs.Name, "bucket": "bucket-1"})
}

func (f *fakeGCS) list(w http.ResponseWriter, r *http.Request) {
	prefix := r.URL.Query().Get("prefix")
	after := r.URL.Query().Get("pageToken")
	var names []string
	for name := range f.objects {
		if strings.HasPrefix(name, prefix) && name > after {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	out := map[string]any{}
	if f.page > 0 && len(names) > f.page {
		names = names[:f.page]
		out["nextPageToken"] = names[len(names)-1]
	}
	items := []map[string]any{}
	for _, name := range names {
		items = append(items, map[string]any{"name": name, "bucket": "bucket-1"})
	}
	out["items"] = items
	_ = json.NewEncoder(w).Encode(out)
}

func open(t *testing.T, fake *fakeGCS) blob.Driver {
	t.Helper()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	t.Setenv("STORAGE_EMULATOR_HOST", strings.TrimPrefix(server.URL, "http://"))
	client, err := storage.NewClient(context.Background(), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	driver, err := blobgcp.New(client).OpenBucket(context.Background(), "bucket-1", "")
	if err != nil {
		t.Fatal(err)
	}
	return driver
}

func newFake() *fakeGCS { return &fakeGCS{objects: map[string][]byte{}, types: map[string]string{}} }

func TestTheGCSDriverReadsAndWritesObjects(t *testing.T) {
	ctx := context.Background()
	fake := newFake()
	d := open(t, fake)
	if _, err := d.Get(ctx, "nope"); !errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("a missing key gave %v", err)
	}
	if err := d.Put(ctx, "a.png", []byte("png"), "image/png"); err != nil {
		t.Fatal(err)
	}
	if fake.types["a.png"] != "image/png" {
		t.Fatalf("content type %q", fake.types["a.png"])
	}
	if data, err := d.Get(ctx, "a.png"); err != nil || string(data) != "png" {
		t.Fatalf("%q %v", data, err)
	}
	if ok, err := d.Exists(ctx, "a.png"); err != nil || !ok {
		t.Fatalf("exists %v %v", ok, err)
	}
	if ok, err := d.Exists(ctx, "b.png"); err != nil || ok {
		t.Fatalf("exists for a missing key %v %v", ok, err)
	}
	if err := d.Delete(ctx, "a.png"); err != nil {
		t.Fatal(err)
	}
	if err := d.Delete(ctx, "a.png"); err != nil {
		t.Fatalf("a second delete failed: %v", err)
	}
}

func TestListPagesThroughEveryKeyAndSorts(t *testing.T) {
	ctx := context.Background()
	fake := newFake()
	fake.page = 2
	d := open(t, fake)
	for _, key := range []string{"d/e", "d/a", "d/d", "d/b", "d/c", "other/x"} {
		if err := d.Put(ctx, key, []byte(key), ""); err != nil {
			t.Fatal(err)
		}
	}
	keys, err := d.List(ctx, "d/")
	if err != nil || strings.Join(keys, ",") != "d/a,d/b,d/c,d/d,d/e" {
		t.Fatalf("%v %v", keys, err)
	}
}

func TestAFailedUploadIsReported(t *testing.T) {
	fake := newFake()
	fake.failPuts = true
	d := open(t, fake)
	if err := d.Put(context.Background(), "k", []byte("v"), ""); err == nil {
		t.Fatal("a refused upload was reported as done")
	}
}

func TestAnEmptyListIsNotNil(t *testing.T) {
	d := open(t, newFake())
	keys, err := d.List(context.Background(), "nothing/")
	if err != nil || keys == nil || len(keys) != 0 {
		t.Fatalf("%#v %v", keys, err)
	}
}

func TestTheOpenerIsForGCP(t *testing.T) {
	if (&blobgcp.Opener{}).Provider() != "gcp" {
		t.Fatal("wrong provider")
	}
}
