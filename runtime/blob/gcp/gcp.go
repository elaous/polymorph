// Package gcp is the Cloud Storage driver for package blob.
package gcp

import (
	"context"
	"errors"
	"io"
	"sort"

	"cloud.google.com/go/storage"
	"github.com/elaous/polymorph/runtime/blob"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

// Opener opens Cloud Storage buckets with one client.
type Opener struct{ client *storage.Client }

// New returns an opener over the client.
func New(client *storage.Client) *Opener { return &Opener{client: client} }

// NewDefault returns an opener whose client uses Application Default Credentials.
func NewDefault(ctx context.Context, opts ...option.ClientOption) (*Opener, error) {
	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, err
	}
	return New(client), nil
}

// Provider is "gcp".
func (*Opener) Provider() string { return "gcp" }

// OpenBucket returns the driver for a bucket; Cloud Storage has no per-store region.
// An empty content type on Put is left to Cloud Storage, which sniffs it from the data.
func (o *Opener) OpenBucket(_ context.Context, bucket, _ string) (blob.Driver, error) {
	return &driver{bucket: o.client.Bucket(bucket)}, nil
}

type driver struct{ bucket *storage.BucketHandle }

func (d *driver) Get(ctx context.Context, key string) ([]byte, error) {
	r, err := d.bucket.Object(key).NewReader(ctx)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotExist) {
			return nil, blob.ErrNotFound
		}
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}

func (d *driver) Put(ctx context.Context, key string, data []byte, contentType string) error {
	w := d.bucket.Object(key).NewWriter(ctx)
	// One request and no buffer of the default chunk size, as the TypeScript driver's non-resumable save.
	w.ChunkSize = 0
	if contentType != "" {
		w.ContentType = contentType
	}
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

func (d *driver) Delete(ctx context.Context, key string) error {
	err := d.bucket.Object(key).Delete(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return nil
	}
	return err
}

func (d *driver) List(ctx context.Context, prefix string) ([]string, error) {
	keys := []string{}
	query := &storage.Query{Prefix: prefix}
	// Names only: the default asks for every attribute, which needs more than list permission.
	if err := query.SetAttrSelection([]string{"Name"}); err != nil {
		return nil, err
	}
	it := d.bucket.Objects(ctx, query)
	for {
		attrs, err := it.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, err
		}
		keys = append(keys, attrs.Name)
	}
	sort.Strings(keys)
	return keys, nil
}

func (d *driver) Exists(ctx context.Context, key string) (bool, error) {
	_, err := d.bucket.Object(key).Attrs(ctx)
	if errors.Is(err, storage.ErrObjectNotExist) {
		return false, nil
	}
	return err == nil, err
}
