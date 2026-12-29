"""Calls a local S3 stand-in through the generated code."""

import hashlib
import os

import boto3
from botocore.config import Config
from botocore.exceptions import ClientError

from blob_v1.blob import upload
from blob_v1.blob_native import BlobStoreNative

store = BlobStoreNative(
    boto3.client(
        "s3",
        region_name="us-east-1",
        endpoint_url=os.environ["S3_ENDPOINT"],
        aws_access_key_id="test",
        aws_secret_access_key="test",
        config=Config(s3={"addressing_style": "path"}),
    )
)

want = hashlib.md5(b"/reports/a.txt\nhello").hexdigest()
etag = upload(store, "reports", "a.txt", b"hello")
assert etag == f'"{want}"', etag
try:
    upload(store, "denied", "a.txt", b"hello")
except ClientError as error:
    assert error.response["Error"]["Code"] == "AccessDenied", error
else:
    raise AssertionError("a refused upload succeeded")
try:
    upload(store, "ab", "a.txt", b"hello")
except ValueError:
    pass
else:
    raise AssertionError("a short bucket name was accepted")
print("python: ok")
