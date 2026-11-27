// Package aws is the S3 driver for package blob.
package aws

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sort"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/elaous/polymorph/runtime/blob"
)

// Opener opens S3 buckets with the given configuration.
type Opener struct{ cfg awssdk.Config }

// New returns an opener; a store's own region replaces the configuration's.
func New(cfg awssdk.Config) *Opener { return &Opener{cfg: cfg} }

// Provider is "aws".
func (*Opener) Provider() string { return "aws" }

// OpenBucket returns the driver for a bucket.
func (o *Opener) OpenBucket(_ context.Context, bucket, region string) (blob.Driver, error) {
	cfg := o.cfg.Copy()
	if region != "" {
		cfg.Region = region
	}
	return NewDriver(s3.NewFromConfig(cfg), bucket), nil
}

// API is the part of the S3 client the driver uses.
type API interface {
	GetObject(ctx context.Context, in *s3.GetObjectInput, opts ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	PutObject(ctx context.Context, in *s3.PutObjectInput, opts ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	DeleteObject(ctx context.Context, in *s3.DeleteObjectInput, opts ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	HeadObject(ctx context.Context, in *s3.HeadObjectInput, opts ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	ListObjectsV2(ctx context.Context, in *s3.ListObjectsV2Input, opts ...func(*s3.Options)) (*s3.ListObjectsV2Output, error)
}

type driver struct {
	api    API
	bucket string
}

// NewDriver wraps an S3 client for one bucket.
func NewDriver(api API, bucket string) blob.Driver { return &driver{api: api, bucket: bucket} }

func code(err error) string {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		return apiErr.ErrorCode()
	}
	return ""
}

func isNotFound(err error) bool {
	switch code(err) {
	case "NoSuchKey", "NotFound":
		return true
	}
	return false
}

// S3 answers AccessDenied for a missing key when the caller cannot list the bucket.
func withAccessHint(err error) error {
	// A HEAD answer has no body, so the SDK reports it as Forbidden.
	if c := code(err); c != "AccessDenied" && c != "Forbidden" {
		return err
	}
	return fmt.Errorf("%w (AccessDenied; S3 also returns this for a missing key when the caller cannot list the whole bucket, as with a prefix-scoped store)", err)
}

func (d *driver) Get(ctx context.Context, key string) ([]byte, error) {
	out, err := d.api.GetObject(ctx, &s3.GetObjectInput{Bucket: &d.bucket, Key: &key})
	if err != nil {
		if isNotFound(err) {
			return nil, blob.ErrNotFound
		}
		return nil, withAccessHint(err)
	}
	if out.Body == nil {
		return []byte{}, nil
	}
	defer out.Body.Close()
	return io.ReadAll(out.Body)
}

func (d *driver) Put(ctx context.Context, key string, data []byte, contentType string) error {
	in := &s3.PutObjectInput{Bucket: &d.bucket, Key: &key, Body: bytes.NewReader(data)}
	if contentType != "" {
		in.ContentType = &contentType
	}
	_, err := d.api.PutObject(ctx, in)
	return err
}

func (d *driver) Delete(ctx context.Context, key string) error {
	_, err := d.api.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &d.bucket, Key: &key})
	if isNotFound(err) {
		return nil
	}
	return err
}

func (d *driver) List(ctx context.Context, prefix string) ([]string, error) {
	keys := []string{}
	var token *string
	for {
		out, err := d.api.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: &d.bucket, Prefix: &prefix, ContinuationToken: token})
		if err != nil {
			return nil, err
		}
		for _, object := range out.Contents {
			if object.Key != nil {
				keys = append(keys, *object.Key)
			}
		}
		if out.IsTruncated == nil || !*out.IsTruncated || out.NextContinuationToken == nil {
			break
		}
		token = out.NextContinuationToken
	}
	sort.Strings(keys)
	return keys, nil
}

func (d *driver) Exists(ctx context.Context, key string) (bool, error) {
	_, err := d.api.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &d.bucket, Key: &key})
	if err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, withAccessHint(err)
	}
	return true, nil
}
