"""SSM Parameter Store and Secrets Manager drivers; need boto3 (pip install polymorph-runtime[aws])."""

from __future__ import annotations

from concurrent.futures import ThreadPoolExecutor
from typing import Any, Optional

from . import NotFoundError

# GetParameters takes at most this many names.
_BATCH = 10
# How many Secrets Manager secrets are read at once.
_READERS = 8


def _code(err: BaseException) -> str:
    response = getattr(err, "response", None)
    return str(response.get("Error", {}).get("Code", "")) if isinstance(response, dict) else ""


class SsmDriver:
    def __init__(self, client: Any, kms_key: str = "") -> None:
        self._client = client
        self._kms_key = kms_key

    def get(self, name: str) -> str:
        try:
            response = self._client.get_parameter(Name=name, WithDecryption=True)
        except Exception as err:
            if _code(err) == "ParameterNotFound":
                raise NotFoundError(name) from err
            raise
        value = (response.get("Parameter") or {}).get("Value")
        if value is None:
            raise NotFoundError(name)
        return value

    def get_many(self, names: list[str]) -> dict[str, str]:
        found: dict[str, str] = {}
        for start in range(0, len(names), _BATCH):
            response = self._client.get_parameters(Names=names[start : start + _BATCH], WithDecryption=True)
            for parameter in response.get("Parameters", []):
                found[parameter["Name"]] = parameter["Value"]
        return found

    def _by_path(self, prefix: str, decrypt: bool) -> dict[str, str]:
        found: dict[str, str] = {}
        token: Optional[str] = None
        while True:
            args: dict[str, Any] = {"Path": prefix, "WithDecryption": decrypt}
            if token:
                args["NextToken"] = token
            response = self._client.get_parameters_by_path(**args)
            for parameter in response.get("Parameters", []):
                found[parameter["Name"]] = parameter.get("Value", "")
            token = response.get("NextToken")
            if not token:
                return found

    def list(self, prefix: str) -> dict[str, str]:
        return self._by_path(prefix, True)

    def names(self, prefix: str) -> list[str]:
        return sorted(self._by_path(prefix, False))

    def put(self, name: str, value: str) -> None:
        args: dict[str, Any] = {"Name": name, "Value": value, "Type": "SecureString", "Overwrite": True}
        if self._kms_key:
            args["KeyId"] = self._kms_key
        self._client.put_parameter(**args)


class SecretsManagerDriver:
    def __init__(self, client: Any, kms_key: str = "") -> None:
        self._client = client
        self._kms_key = kms_key

    def get(self, name: str) -> str:
        try:
            response = self._client.get_secret_value(SecretId=name)
        except Exception as err:
            if _code(err) == "ResourceNotFoundException":
                raise NotFoundError(name) from err
            raise
        value = response.get("SecretString")
        if value is None:
            raise NotFoundError(name)
        return value

    def get_many(self, names: list[str]) -> dict[str, str]:
        def read(name: str) -> Optional[str]:
            try:
                return self.get(name)
            except NotFoundError:
                return None

        with ThreadPoolExecutor(max_workers=_READERS) as pool:
            values = list(pool.map(read, names))
        return {name: value for name, value in zip(names, values) if value is not None}

    def names(self, prefix: str) -> list[str]:
        found: list[str] = []
        token: Optional[str] = None
        while True:
            args: dict[str, Any] = {"Filters": [{"Key": "name", "Values": [prefix + "/"]}]}
            if token:
                args["NextToken"] = token
            response = self._client.list_secrets(**args)
            for secret in response.get("SecretList", []):
                name = secret["Name"]
                if name.startswith(prefix + "/") and "/" not in name[len(prefix) + 1 :]:
                    found.append(name)
            token = response.get("NextToken")
            if not token:
                return sorted(found)

    def list(self, prefix: str) -> dict[str, str]:
        return self.get_many(self.names(prefix))

    def put(self, name: str, value: str) -> None:
        try:
            self._client.put_secret_value(SecretId=name, SecretString=value)
        except Exception as err:
            if _code(err) != "ResourceNotFoundException":
                raise
            args: dict[str, Any] = {"Name": name, "SecretString": value}
            if self._kms_key:
                args["KmsKeyId"] = self._kms_key
            self._client.create_secret(**args)


class AwsOpener:
    """Opens SSM and Secrets Manager stores; clients are made on first use with boto3 unless given."""

    provider = "aws"

    def __init__(self, ssm_client: Any = None, secretsmanager_client: Any = None, session: Any = None) -> None:
        self._clients = {"ssm": ssm_client, "secretsmanager": secretsmanager_client}
        self._session = session

    def open_store(self, service: str, region: str, kms_key: str) -> Any:
        if service not in self._clients:
            raise ValueError(f'secrets: aws has no service "{service}" (use ssm or secretsmanager)')
        client = self._clients[service]
        if client is None:
            session = self._session
            if session is None:
                import boto3  # imported here so a program without AWS secrets does not need it

                session = boto3.session.Session()
            client = session.client(service, region_name=region) if region else session.client(service)
        return (SsmDriver if service == "ssm" else SecretsManagerDriver)(client, kms_key)


def aws(ssm_client: Any = None, secretsmanager_client: Any = None, session: Any = None) -> AwsOpener:
    """An opener for stores on aws."""
    return AwsOpener(ssm_client, secretsmanager_client, session)
