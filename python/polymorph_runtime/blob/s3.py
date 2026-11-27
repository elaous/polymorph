"""The S3 blob driver; needs boto3 (pip install polymorph-runtime[aws])."""

from __future__ import annotations

from typing import Any, Optional

from . import NotFoundError


def _code(err: BaseException) -> str:
    response = getattr(err, "response", None)
    if isinstance(response, dict):
        return str(response.get("Error", {}).get("Code", ""))
    return ""


class S3Driver:
    """One bucket, through a boto3 S3 client."""

    def __init__(self, client: Any, bucket: str) -> None:
        self._client = client
        self._bucket = bucket

    def get(self, key: str) -> bytes:
        try:
            response = self._client.get_object(Bucket=self._bucket, Key=key)
        except Exception as err:
            if _code(err) in ("NoSuchKey", "404", "NotFound"):
                raise NotFoundError(key) from err
            raise _with_access_hint(err)
        body = response.get("Body")
        return body.read() if body is not None else b""

    def put(self, key: str, data: bytes, content_type: Optional[str] = None) -> None:
        extra = {"ContentType": content_type} if content_type else {}
        self._client.put_object(Bucket=self._bucket, Key=key, Body=data, **extra)

    def delete(self, key: str) -> None:
        self._client.delete_object(Bucket=self._bucket, Key=key)

    def list(self, prefix: str) -> list[str]:
        keys: list[str] = []
        token: Optional[str] = None
        while True:
            args: dict[str, Any] = {"Bucket": self._bucket, "Prefix": prefix}
            if token:
                args["ContinuationToken"] = token
            page = self._client.list_objects_v2(**args)
            keys.extend(item["Key"] for item in page.get("Contents", []))
            if not page.get("IsTruncated") or not page.get("NextContinuationToken"):
                break
            token = page["NextContinuationToken"]
        return sorted(keys)

    def exists(self, key: str) -> bool:
        try:
            self._client.head_object(Bucket=self._bucket, Key=key)
        except Exception as err:
            if _code(err) in ("404", "NoSuchKey", "NotFound"):
                return False
            raise _with_access_hint(err)
        return True


def _with_access_hint(err: Exception) -> Exception:
    # A HEAD answer has no body, so the code is 403 or Forbidden. The error keeps its type and response.
    if _code(err) not in ("AccessDenied", "Forbidden", "403"):
        return err
    err.args = (
        f"{err} (AccessDenied; S3 also returns this for a missing key when the caller cannot list the whole bucket, as with a prefix-scoped store)",
        *err.args[1:],
    )
    return err


class S3Opener:
    """Opens S3 buckets with a boto3 client, made on first use when none is given."""

    provider = "aws"

    def __init__(self, client: Any = None, session: Any = None) -> None:
        self._client = client
        self._session = session

    def open_bucket(self, bucket: str, region: str) -> S3Driver:
        if self._client is not None:
            return S3Driver(self._client, bucket)
        session = self._session
        if session is None:
            import boto3  # imported here so a program without S3 does not need it

            session = boto3.session.Session()
        client = session.client("s3", region_name=region) if region else session.client("s3")
        return S3Driver(client, bucket)


def s3(client: Any = None, session: Any = None) -> S3Opener:
    """An opener for stores on aws."""
    return S3Opener(client, session)
