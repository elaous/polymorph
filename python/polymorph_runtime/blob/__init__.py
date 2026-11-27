"""Opens the buckets of a polymorph setup and reads and writes their objects."""

from __future__ import annotations

import json
import os
import re
from typing import Any, Optional, Protocol, Union
from urllib.parse import quote

from .memory import MemoryDriver, memory_opener


class NotFoundError(KeyError):
    """Raised by get, get_text and get_json for a key that does not exist."""


class Handle(Protocol):
    """What a generated BlobStore (or BlobStoreWebSite) offers."""

    def location(self) -> tuple[str, str, str, str]: ...


class Driver(Protocol):
    """Reads and writes the objects of one bucket. Keys are the full object names."""

    def get(self, key: str) -> bytes:
        """Returns the object, or raises NotFoundError."""

    def put(self, key: str, data: bytes, content_type: Optional[str]) -> None: ...

    def delete(self, key: str) -> None:
        """Succeeds when the key does not exist."""

    def list(self, prefix: str) -> list[str]:
        """Every key that starts with prefix, sorted."""

    def exists(self, key: str) -> bool: ...


class Opener(Protocol):
    """Makes the Driver for a bucket of one provider."""

    provider: str

    def open_bucket(self, bucket: str, region: str) -> Driver: ...


def env_var_for(name: str) -> str:
    """The variable a deployed function reads the physical bucket name from."""
    return "CLOUDGEAR_BLOB_" + re.sub(r"[^A-Z0-9]", "_", name.upper())


_WILDCARDS = re.compile(r"[*?$]")


def normalize_path(path: str) -> str:
    """Gives a store path a trailing slash; the bucket root is "".

    Rejects empty, "." and ".." segments, and the characters * ? and $.
    """
    trimmed = path.strip("/")
    if not trimmed:
        return ""
    if any(segment in ("", ".", "..") for segment in trimmed.split("/")):
        raise ValueError(f'invalid blob path "{path}": empty, "." and ".." segments are not allowed')
    if _WILDCARDS.search(trimmed):
        raise ValueError(f'invalid blob path "{path}": "*", "?" and "$" are not allowed')
    return trimmed + "/"


class Store:
    """A bucket and a path inside it."""

    def __init__(self, driver: Driver, bucket: str, path: str = "") -> None:
        self._driver = driver
        self.bucket = bucket
        self.path = normalize_path(path)

    def url(self, key: str = "") -> str:
        """The https address of an object, with each key segment escaped like encodeURIComponent."""
        encoded = "/".join(quote(segment, safe="-_.!~*'()") for segment in key.split("/"))
        return f"https://{self.bucket}/{self.path}{encoded}"

    def get(self, key: str) -> bytes:
        try:
            return self._driver.get(self.path + key)
        except NotFoundError:
            raise NotFoundError(key) from None

    def get_text(self, key: str) -> str:
        return self.get(key).decode("utf-8")

    def get_json(self, key: str) -> Any:
        return json.loads(self.get_text(key))

    def exists(self, key: str) -> bool:
        return self._driver.exists(self.path + key)

    def put(self, key: str, data: Union[bytes, str], content_type: Optional[str] = None) -> None:
        """Writes the object; a str is text/plain unless content_type says otherwise."""
        if isinstance(data, str):
            self._driver.put(self.path + key, data.encode("utf-8"), content_type or "text/plain")
        elif isinstance(data, (bytes, bytearray, memoryview)):
            self._driver.put(self.path + key, bytes(data), content_type)
        else:
            raise TypeError(f"put takes str or bytes, not {type(data).__name__}; use put_json for other values")

    def put_text(self, key: str, text: str, content_type: Optional[str] = None) -> None:
        self.put(key, text, content_type)

    def put_json(self, key: str, value: Any, content_type: str = "application/json") -> None:
        text = json.dumps(value, separators=(",", ":"), ensure_ascii=False, allow_nan=False)
        self._driver.put(self.path + key, text.encode("utf-8"), content_type)

    def delete(self, key: str) -> None:
        self._driver.delete(self.path + key)

    def list(self, prefix: str = "") -> list[str]:
        """Every key under prefix, relative to the store's path."""
        keys = self._driver.list(self.path + prefix)
        return [key[len(self.path):] if key.startswith(self.path) else key for key in keys]


def open(handle: Handle, opener: Optional[Opener] = None) -> Store:  # noqa: A001
    """Finds the physical bucket and opens it.

    The bucket is CLOUDGEAR_BLOB_<NAME> when set and not empty, the declared bucket otherwise.
    CLOUDGEAR_BLOB_DRIVER=memory swaps in the in-memory driver, whatever the opener.
    """
    provider, name, path, region = handle.location()
    normalized = normalize_path(path)
    bucket = os.environ.get(env_var_for(name)) or name
    if os.environ.get("CLOUDGEAR_BLOB_DRIVER") == "memory":
        return Store(MemoryDriver.for_bucket(bucket), bucket, normalized)
    if opener is None:
        raise ValueError("blob: no opener given")
    if opener.provider != provider:
        raise ValueError(f'blob: the store "{name}" is on {provider}, but the opener is for {opener.provider}')
    return Store(opener.open_bucket(bucket, region), bucket, normalized)


__all__ = [
    "Driver", "Handle", "MemoryDriver", "NotFoundError", "Opener", "Store",
    "env_var_for", "memory_opener", "normalize_path",
]
