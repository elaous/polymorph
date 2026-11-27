"""The Cloud Storage blob driver; needs google-cloud-storage (pip install polymorph-runtime[gcp])."""

from __future__ import annotations

from typing import Any, Optional

from . import NotFoundError


class GcsDriver:
    """One bucket, through a google-cloud-storage client."""

    def __init__(self, client: Any, bucket: str) -> None:
        self._client = client
        self._bucket = client.bucket(bucket)

    def get(self, key: str) -> bytes:
        blob = self._bucket.blob(key)
        try:
            return blob.download_as_bytes()
        except Exception as err:
            if getattr(err, "code", None) == 404:
                raise NotFoundError(key) from err
            raise

    def put(self, key: str, data: bytes, content_type: Optional[str] = None) -> None:
        # Without a content type the SDK stores application/octet-stream; pass one for objects that are served.
        self._bucket.blob(key).upload_from_string(data, content_type=content_type)

    def delete(self, key: str) -> None:
        try:
            self._bucket.blob(key).delete()
        except Exception as err:
            if getattr(err, "code", None) != 404:
                raise

    def list(self, prefix: str) -> list[str]:
        # Names only, so list permission is enough; the client pages through every result.
        return sorted(blob.name for blob in self._client.list_blobs(self._bucket, prefix=prefix, fields="items(name),nextPageToken"))

    def exists(self, key: str) -> bool:
        return bool(self._bucket.blob(key).exists())


class GcsOpener:
    """Opens Cloud Storage buckets with one client, made on first use when none is given."""

    provider = "gcp"

    def __init__(self, client: Any = None) -> None:
        self._client = client

    def open_bucket(self, bucket: str, region: str) -> GcsDriver:
        if self._client is None:
            from google.cloud import storage  # imported here so a program without GCS does not need it

            self._client = storage.Client()
        return GcsDriver(self._client, bucket)


def gcs(client: Any = None) -> GcsOpener:
    """An opener for stores on gcp."""
    return GcsOpener(client)
