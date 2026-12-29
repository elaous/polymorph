// Command aws-example calls a local S3 stand-in through the generated code.
package main

import (
	"context"
	"crypto/md5"
	"errors"
	"fmt"
	"log"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"

	"github.com/elaous/polymorph/examples/aws/go/blobv1"
)

func main() {
	// Without it the SDK would call AWS.
	if os.Getenv("S3_ENDPOINT") == "" {
		log.Fatal("S3_ENDPOINT is not set")
	}
	store := blobv1.NewBlobStoreNative(s3.New(s3.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")),
		UsePathStyle: true,
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
	}))
	ctx, body := context.Background(), []byte("hello")

	etag, err := blobv1.Upload(ctx, store, "reports", "a.txt", body)
	want := fmt.Sprintf(`"%x"`, md5.Sum([]byte("/reports/a.txt\nhello")))
	if err != nil || etag != want {
		log.Fatalf("upload: got %q, %v; want %q", etag, err, want)
	}
	var api smithy.APIError
	if _, err := blobv1.Upload(ctx, store, "denied", "a.txt", body); !errors.As(err, &api) || api.ErrorCode() != "AccessDenied" {
		log.Fatalf("a refused upload: got %v", err)
	}
	if _, err := blobv1.Upload(ctx, store, "ab", "a.txt", body); err == nil {
		log.Fatal("a short bucket name was accepted")
	}
	fmt.Println("go: ok")
}
