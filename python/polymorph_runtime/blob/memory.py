"""The in-memory blob driver, for tests."""

from __future__ import annotations

import threading
from typing import Optional

_lock = threading.Lock()
_buckets: dict[str, "MemoryDriver"] = {}


class MemoryDriver:
    """Objects held in memory; the same bucket shares its objects."""

    def __init__(self) -> None:
        self._objects: dict[str, bytes] = {}
        self._mutex = threading.Lock()

    @classmethod
    def for_bucket(cls, bucket: str) -> "MemoryDriver":
        with _lock:
            if bucket not in _buckets:
                _buckets[bucket] = cls()
            return _buckets[bucket]

    def get(self, key: str) -> bytes:
        from . import NotFoundError

        with self._mutex:
            if key not in self._objects:
                raise NotFoundError(key)
            return self._objects[key]

    def put(self, key: str, data: bytes, content_type: Optional[str] = None) -> None:
        with self._mutex:
            self._objects[key] = bytes(data)

    def delete(self, key: str) -> None:
        with self._mutex:
            self._objects.pop(key, None)

    def list(self, prefix: str) -> list[str]:
        with self._mutex:
            return sorted(key for key in self._objects if key.startswith(prefix))

    def exists(self, key: str) -> bool:
        with self._mutex:
            return key in self._objects


class _MemoryOpener:
    def __init__(self, provider: str) -> None:
        self.provider = provider

    def open_bucket(self, bucket: str, region: str) -> MemoryDriver:
        return MemoryDriver.for_bucket(bucket)


def memory_opener(provider: str) -> _MemoryOpener:
    """Opens in-memory buckets for any provider name; for tests."""
    return _MemoryOpener(provider)
