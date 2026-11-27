"""The in-memory secrets driver, for tests."""

from __future__ import annotations

import threading

_lock = threading.Lock()
_values: dict[str, str] = {}


def reset_memory() -> None:
    """Forgets every in-memory secret."""
    with _lock:
        _values.clear()


def _direct_child(name: str, prefix: str) -> bool:
    return name.startswith(prefix + "/") and "/" not in name[len(prefix) + 1 :]


class MemoryDriver:
    """Secrets held in memory; every instance shares them."""

    def get(self, name: str) -> str:
        from . import NotFoundError

        with _lock:
            if name not in _values:
                raise NotFoundError(name)
            return _values[name]

    def get_many(self, names: list[str]) -> dict[str, str]:
        with _lock:
            return {name: _values[name] for name in names if name in _values}

    def list(self, prefix: str) -> dict[str, str]:
        with _lock:
            return {name: value for name, value in _values.items() if _direct_child(name, prefix)}

    def names(self, prefix: str) -> list[str]:
        with _lock:
            return sorted(name for name in _values if _direct_child(name, prefix))

    def put(self, name: str, value: str) -> None:
        with _lock:
            _values[name] = value


class _MemoryOpener:
    def __init__(self, provider: str) -> None:
        self.provider = provider

    def open_store(self, service: str, region: str, kms_key: str) -> MemoryDriver:
        return MemoryDriver()


def memory_opener(provider: str) -> _MemoryOpener:
    """Opens the in-memory store for a provider name; for tests."""
    return _MemoryOpener(provider)
