// Package blob opens the buckets of a polymorph setup and reads and writes their objects.
package blob

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// ErrNotFound is returned by Get and GetText for a key that does not exist.
var ErrNotFound = errors.New("blob: not found")

// Handle is what a generated BlobStore (or BlobStoreWebSite) offers.
type Handle interface {
	Location() (provider, bucket, path, region string)
}

// Driver reads and writes the objects of one bucket. Keys are the full object names.
type Driver interface {
	// Get returns ErrNotFound for a missing key.
	Get(ctx context.Context, key string) ([]byte, error)
	Put(ctx context.Context, key string, data []byte, contentType string) error
	// Delete succeeds when the key does not exist.
	Delete(ctx context.Context, key string) error
	// List returns every key that starts with prefix, sorted.
	List(ctx context.Context, prefix string) ([]string, error)
	Exists(ctx context.Context, key string) (bool, error)
}

// Opener makes the Driver for a bucket of one provider.
type Opener interface {
	Provider() string
	OpenBucket(ctx context.Context, bucket, region string) (Driver, error)
}

// Store is a bucket and a path inside it.
type Store struct {
	driver Driver
	bucket string
	path   string
}

// EnvVarFor is the variable a deployed function reads the physical bucket name from.
func EnvVarFor(name string) string {
	return "CLOUDGEAR_BLOB_" + nonName.ReplaceAllString(strings.ToUpper(name), "_")
}

var nonName = regexp.MustCompile(`[^A-Z0-9]`)

// Open finds the physical bucket (CLOUDGEAR_BLOB_<NAME>, else the declared bucket; an empty variable counts as unset)
// and opens it. The handle's Location has a pointer receiver, so pass the pointer a Setup holds.
// CLOUDGEAR_BLOB_DRIVER=memory swaps in the in-memory driver, whatever the opener.
func Open(ctx context.Context, opener Opener, h Handle) (*Store, error) {
	provider, name, path, region := h.Location()
	normalized, err := NormalizePath(path)
	if err != nil {
		return nil, err
	}
	bucket := name
	if physical := os.Getenv(EnvVarFor(name)); physical != "" {
		bucket = physical
	}
	var driver Driver
	if os.Getenv("CLOUDGEAR_BLOB_DRIVER") == "memory" {
		driver = NewMemory(bucket)
	} else {
		if opener == nil {
			return nil, errors.New("blob: no opener given")
		}
		if opener.Provider() != provider {
			return nil, fmt.Errorf("blob: the store %q is on %s, but the opener is for %s", name, provider, opener.Provider())
		}
		if driver, err = opener.OpenBucket(ctx, bucket, region); err != nil {
			return nil, err
		}
	}
	return &Store{driver: driver, bucket: bucket, path: normalized}, nil
}

// New builds a Store over a driver, for tests and for providers without an Opener.
func New(driver Driver, bucket, path string) (*Store, error) {
	normalized, err := NormalizePath(path)
	if err != nil {
		return nil, err
	}
	return &Store{driver: driver, bucket: bucket, path: normalized}, nil
}

var wildcards = regexp.MustCompile(`[*?$]`)

// NormalizePath gives a store path a trailing slash; the bucket root is "".
// It rejects empty, "." and ".." segments, and the characters * ? and $.
func NormalizePath(path string) (string, error) {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return "", nil
	}
	for _, segment := range strings.Split(trimmed, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf(`blob: invalid path %q: empty, "." and ".." segments are not allowed`, path)
		}
	}
	if wildcards.MatchString(trimmed) {
		return "", fmt.Errorf(`blob: invalid path %q: "*", "?" and "$" are not allowed`, path)
	}
	return trimmed + "/", nil
}

// Bucket is the physical bucket name.
func (s *Store) Bucket() string { return s.bucket }

// Path is the store's path inside the bucket, with a trailing slash, or "".
func (s *Store) Path() string { return s.path }

// URL is the https address of an object, with each key segment escaped.
func (s *Store) URL(key string) string {
	segments := strings.Split(key, "/")
	for i, segment := range segments {
		segments[i] = escapeSegment(segment)
	}
	return "https://" + s.bucket + "/" + s.path + strings.Join(segments, "/")
}

// escapeSegment is JavaScript's encodeURIComponent: only A-Z a-z 0-9 - _ . ! ~ * ' ( ) stay as they are.
func escapeSegment(segment string) string {
	var b strings.Builder
	for _, c := range []byte(segment) {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// Get returns the object, or ErrNotFound.
func (s *Store) Get(ctx context.Context, key string) ([]byte, error) {
	return s.driver.Get(ctx, s.path+key)
}

// GetText is Get as a string.
func (s *Store) GetText(ctx context.Context, key string) (string, error) {
	data, err := s.Get(ctx, key)
	return string(data), err
}

// GetJSON decodes the object into v.
func (s *Store) GetJSON(ctx context.Context, key string, v any) error {
	data, err := s.Get(ctx, key)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// Exists reports whether the key is there.
func (s *Store) Exists(ctx context.Context, key string) (bool, error) {
	return s.driver.Exists(ctx, s.path+key)
}

// Put writes the object; an empty contentType leaves the provider's default.
func (s *Store) Put(ctx context.Context, key string, data []byte, contentType string) error {
	return s.driver.Put(ctx, s.path+key, data, contentType)
}

// PutText writes text as text/plain; use Put for another content type.
func (s *Store) PutText(ctx context.Context, key, text string) error {
	return s.Put(ctx, key, []byte(text), "text/plain")
}

// PutJSON writes v as application/json; use Put for another content type.
func (s *Store) PutJSON(ctx context.Context, key string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.Put(ctx, key, data, "application/json")
}

// Delete removes the object; a missing key is not an error.
func (s *Store) Delete(ctx context.Context, key string) error {
	return s.driver.Delete(ctx, s.path+key)
}

// List returns every key under prefix, relative to the store's path.
func (s *Store) List(ctx context.Context, prefix string) ([]string, error) {
	keys, err := s.driver.List(ctx, s.path+prefix)
	if err != nil {
		return nil, err
	}
	relative := make([]string, len(keys))
	for i, key := range keys {
		relative[i] = strings.TrimPrefix(key, s.path)
	}
	return relative, nil
}
