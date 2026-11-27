"""Reads and writes the secrets of a polymorph setup."""

from __future__ import annotations

import os
import re
import threading
from typing import Mapping, Optional, Protocol

from .memory import MemoryDriver, memory_opener

DEFAULT_SERVICE = "ssm"


class NotFoundError(KeyError):
    """Raised by get and env for a secret that does not exist."""

    def __str__(self) -> str:
        return str(self.args[0]) if self.args else ""


class Handle(Protocol):
    """What a generated SecretStore offers."""

    def location(self) -> tuple[str, str, str, str]: ...


class Driver(Protocol):
    """Reads and writes secrets by their full names, such as /app/DATABASE_URL."""

    def get(self, name: str) -> str:
        """Raises NotFoundError for a missing secret."""

    def get_many(self, names: list[str]) -> dict[str, str]:
        """The secrets that exist; a missing name is left out."""

    def list(self, prefix: str) -> dict[str, str]:
        """The secrets directly under prefix."""

    def names(self, prefix: str) -> list[str]:
        """The names directly under prefix, sorted."""

    def put(self, name: str, value: str) -> None: ...


class Opener(Protocol):
    """Makes the Driver for a service of one provider."""

    provider: str

    def open_store(self, service: str, region: str, kms_key: str) -> Driver: ...


_SEGMENT = re.compile(r"^[A-Za-z0-9_.-]+\Z")
_DOTS = re.compile(r"^\.+\Z")
_ENV_NAME = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*\Z")
_MAX_DEPTH = 15


def parse_path(path: str) -> tuple[str, bool]:
    """Splits "/app/prefix" or "/app/prefix/*" into its prefix and whether it ends in the wildcard."""
    all_ = path.endswith("/*")
    prefix = (path[:-2] if all_ else path).rstrip("/")
    segments = prefix.split("/")[1:]
    if (
        not prefix.startswith("/")
        or not segments
        or len(segments) > _MAX_DEPTH - 1
        or any(not _SEGMENT.match(s) or _DOTS.match(s) for s in segments)
    ):
        raise ValueError(f'invalid secret path "{path}": expected "/segment/segment" using letters, digits, "_", "." and "-"')
    return prefix, all_


def check_name(name: str) -> str:
    if not _SEGMENT.match(name) or _DOTS.match(name):
        raise ValueError(f'invalid secret name "{name}": use letters, digits, "_", "." and "-"')
    return name


_hydrated: dict[str, str] = {}
_hydrated_lock = threading.Lock()


def mark_hydrated(env: str, full_name: str) -> None:
    """Records that the environment variable env holds the secret full_name, as a runtime that loads secrets
    into the environment does; get then prefers the variable only for that secret."""
    with _hydrated_lock:
        _hydrated[env] = full_name


class Path:
    """A store path such as /app/prod."""

    def __init__(self, driver: Driver, prefix: str, all_: bool) -> None:
        self._driver = driver
        self.prefix = prefix
        self.all = all_

    def get(self, name: str) -> str:
        """The environment variable of that name first, then the store."""
        check_name(name)
        full = f"{self.prefix}/{name}"
        if name in os.environ:
            with _hydrated_lock:
                source = _hydrated.get(name)
            if source is None or source == full:
                return os.environ[name]
        try:
            return self._driver.get(full)
        except NotFoundError:
            raise NotFoundError(f"Secret {full} was not found; set it with `cloudgear secrets set`") from None

    def put(self, name: str, value: str) -> None:
        check_name(name)
        self._driver.put(f"{self.prefix}/{name}", value)

    def list(self) -> dict[str, str]:
        """The secrets directly under the path, by name relative to it."""
        cut = len(self.prefix) + 1
        return {name[cut:]: value for name, value in self._driver.list(self.prefix).items()}

    def names(self) -> list[str]:
        """The names directly under the path, relative to it and sorted."""
        cut = len(self.prefix) + 1
        return [name[cut:] for name in self._driver.names(self.prefix)]

    def env(self, names: Mapping[str, str]) -> dict[str, str]:
        """Reads the named secrets into a dict keyed by environment variable name.

        names maps each variable to the secret it takes; every missing secret is listed in one error.
        """
        wanted: list[str] = []
        for env_name, name in names.items():
            if not _ENV_NAME.match(env_name):
                raise ValueError(f'invalid environment variable name "{env_name}"')
            full = f"{self.prefix}/{check_name(name)}"
            if full not in wanted:
                wanted.append(full)
        found = self._driver.get_many(wanted)
        missing = sorted({f"{self.prefix}/{name}" for name in names.values() if f"{self.prefix}/{name}" not in found})
        if missing:
            raise NotFoundError(f"Secrets not found: {', '.join(missing)}; set them with `cloudgear secrets set`")
        return {env_name: found[f"{self.prefix}/{name}"] for env_name, name in names.items()}


class Store:
    """A secret store."""

    def __init__(self, driver: Driver) -> None:
        self._driver = driver

    def path(self, path: str) -> Path:
        """Binds the store to a path; "/app/prod/*" says every secret under it is meant."""
        prefix, all_ = parse_path(path)
        return Path(self._driver, prefix, all_)


def open(handle: Optional[Handle], opener: Optional[Opener] = None) -> Store:  # noqa: A001
    """Opens the store. CLOUDGEAR_SECRETS_DRIVER=memory swaps in the in-memory driver, whatever the opener."""
    if handle is None:
        raise ValueError("secrets: no store given")
    provider, service, region, kms_key = handle.location()
    service = service or DEFAULT_SERVICE
    if provider != "aws":
        raise ValueError(f'secrets: provider "{provider}" is not supported yet (supported: aws)')
    if os.environ.get("CLOUDGEAR_SECRETS_DRIVER") == "memory":
        return Store(MemoryDriver())
    if opener is None:
        raise ValueError("secrets: no opener given")
    if opener.provider != provider:
        raise ValueError(f"secrets: the store is on {provider}, but the opener is for {opener.provider}")
    return Store(opener.open_store(service, region, kms_key))


__all__ = [
    "DEFAULT_SERVICE", "Driver", "Handle", "MemoryDriver", "NotFoundError", "Opener", "Path", "Store",
    "check_name", "mark_hydrated", "memory_opener", "parse_path",
]
