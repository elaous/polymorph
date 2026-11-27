import pytest

from polymorph_runtime import secrets
from polymorph_runtime.secrets.aws import AwsOpener, SecretsManagerDriver, SsmDriver
from polymorph_runtime.secrets.memory import reset_memory


class Handle:
    def __init__(self, provider="aws", service="", region="", kms=""):
        self._location = (provider, service, region, kms)

    def location(self):
        return self._location


@pytest.fixture(autouse=True)
def fresh_memory():
    reset_memory()


def memory_store():
    return secrets.open(Handle(), secrets.memory_opener("aws"))


def test_parse_path():
    assert secrets.parse_path("/app") == ("/app", False)
    assert secrets.parse_path("/app/prod/") == ("/app/prod", False)
    assert secrets.parse_path("/app/prod/*") == ("/app/prod", True)
    assert secrets.parse_path("/a.b/c_d-e/*") == ("/a.b/c_d-e", True)
    for bad in ["", "/", "app", "/app//x", "/app/..", "/app/a b", "/app/a*", "/a\n", "/" + "a/" * 15]:
        with pytest.raises(ValueError):
            secrets.parse_path(bad)
    assert secrets.parse_path("/a" * 14)[0] == "/a" * 14
    with pytest.raises(ValueError):
        secrets.parse_path("/a" * 15)


def test_check_name():
    for bad in ["", ".", "..", "a/b", "a b", "é", "a\n"]:
        with pytest.raises(ValueError):
            secrets.check_name(bad)
    assert secrets.check_name("DATABASE_URL.v-2") == "DATABASE_URL.v-2"


def test_reading_and_writing():
    path = memory_store().path("/app/prod")
    with pytest.raises(secrets.NotFoundError) as caught:
        path.get("MISSING_ONE")
    assert str(caught.value) == "Secret /app/prod/MISSING_ONE was not found; set it with `cloudgear secrets set`"
    path.put("A", "1")
    assert path.get("A") == "1"


def test_list_and_names_are_direct_children_relative_to_the_path():
    store = memory_store()
    path = store.path("/app/prod")
    path.put("B", "2")
    path.put("A", "1")
    store.path("/app/prod/deep").put("C", "3")
    store.path("/app/production").put("D", "4")
    assert path.names() == ["A", "B"]
    assert path.list() == {"A": "1", "B": "2"}


def test_the_environment_comes_first_unless_another_secret_filled_it(monkeypatch):
    path = memory_store().path("/app/prod")
    path.put("TOKEN_X", "from-store")
    monkeypatch.setenv("TOKEN_X", "from-env")
    assert path.get("TOKEN_X") == "from-env"
    secrets.mark_hydrated("TOKEN_X", "/app/other/TOKEN_X")
    assert path.get("TOKEN_X") == "from-store"
    secrets.mark_hydrated("TOKEN_X", "/app/prod/TOKEN_X")
    assert path.get("TOKEN_X") == "from-env"


def test_env_reads_named_secrets_once_and_lists_every_missing_one():
    class Counting(secrets.MemoryDriver):
        asked = []

        def get_many(self, names):
            self.asked.append(list(names))
            return super().get_many(names)

    driver = Counting()
    path = secrets.Path(driver, "/p", False)
    path.put = lambda name, value: driver.put(f"/p/{name}", value)
    path.put("X", "v")
    assert path.env({"A": "X", "B": "X"}) == {"A": "v", "B": "v"}
    assert driver.asked == [["/p/X"]]
    with pytest.raises(secrets.NotFoundError) as caught:
        path.env({"A_ENV": "NOPE_B", "B_ENV": "NOPE_A", "C_ENV": "X"})
    assert str(caught.value) == "Secrets not found: /p/NOPE_A, /p/NOPE_B; set them with `cloudgear secrets set`"
    with pytest.raises(ValueError):
        path.env({"1BAD": "X"})


def test_open_defaults_and_refusals(monkeypatch):
    seen = {}

    class Recording:
        provider = "aws"

        def open_store(self, service, region, kms_key):
            seen.update(service=service, region=region, kms=kms_key)
            return secrets.MemoryDriver()

    secrets.open(Handle(region="eu-west-1", kms="alias/k"), Recording())
    assert seen == {"service": "ssm", "region": "eu-west-1", "kms": "alias/k"}
    with pytest.raises(ValueError, match="is on aws, but the opener is for gcp"):
        secrets.open(Handle(), secrets.memory_opener("gcp"))
    with pytest.raises(ValueError, match="no opener"):
        secrets.open(Handle())
    with pytest.raises(ValueError, match="no store"):
        secrets.open(None)
    monkeypatch.setenv("CLOUDGEAR_SECRETS_DRIVER", "memory")
    secrets.open(Handle())
    with pytest.raises(ValueError, match="supported: aws"):
        secrets.open(Handle(provider="gcp"))


# --- AWS --------------------------------------------------------------------------------------------


class ClientError(Exception):
    def __init__(self, code):
        super().__init__(code)
        self.response = {"Error": {"Code": code}}


class FakeSsm:
    def __init__(self, values, page_size=0):
        self.values = dict(values)
        self.page_size = page_size
        self.batches = []
        self.decrypt = []
        self.put_args = None

    def get_parameter(self, Name, WithDecryption):
        assert WithDecryption
        if Name not in self.values:
            raise ClientError("ParameterNotFound")
        return {"Parameter": {"Name": Name, "Value": self.values[Name]}}

    def get_parameters(self, Names, WithDecryption):
        self.batches.append(len(Names))
        assert len(Names) <= 10
        return {"Parameters": [{"Name": n, "Value": self.values[n]} for n in Names if n in self.values]}

    def get_parameters_by_path(self, Path, WithDecryption, NextToken=None, Recursive=False):
        assert not Recursive
        self.decrypt.append(WithDecryption)
        names = sorted(n for n in self.values if n.startswith(Path + "/") and "/" not in n[len(Path) + 1 :] and (not NextToken or n > NextToken))
        out = {}
        if self.page_size and len(names) > self.page_size:
            names = names[: self.page_size]
            out["NextToken"] = names[-1]
        out["Parameters"] = [{"Name": n, "Value": self.values[n]} for n in names]
        return out

    def put_parameter(self, **args):
        self.put_args = args
        self.values[args["Name"]] = args["Value"]


def test_ssm_reads_and_writes():
    fake = FakeSsm({"/app/A": "1"})
    driver = SsmDriver(fake, "alias/key")
    assert driver.get("/app/A") == "1"
    with pytest.raises(secrets.NotFoundError):
        driver.get("/app/NOPE")
    driver.put("/app/B", "2")
    assert fake.put_args == {"Name": "/app/B", "Value": "2", "Type": "SecureString", "Overwrite": True, "KeyId": "alias/key"}
    SsmDriver(fake).put("/app/C", "3")
    assert "KeyId" not in fake.put_args


def test_ssm_get_many_batches_by_ten_and_skips_missing():
    values = {f"/app/N{i:02d}": "v" for i in range(25) if i != 7}
    fake = FakeSsm(values)
    found = SsmDriver(fake).get_many([f"/app/N{i:02d}" for i in range(25)])
    assert len(found) == 24 and fake.batches == [10, 10, 5]


def test_ssm_list_pages_and_names_do_not_decrypt():
    fake = FakeSsm({"/app/C": "3", "/app/A": "1", "/app/B": "2", "/app/deep/X": "x"}, page_size=2)
    driver = SsmDriver(fake)
    assert driver.list("/app") == {"/app/A": "1", "/app/B": "2", "/app/C": "3"}
    assert driver.names("/app") == ["/app/A", "/app/B", "/app/C"]
    assert fake.decrypt == [True, True, False, False]


class FakeSecretsManager:
    def __init__(self, values, page_size=0):
        self.values = dict(values)
        self.page_size = page_size
        self.created = None
        self.filters = []

    def get_secret_value(self, SecretId):
        if SecretId not in self.values:
            raise ClientError("ResourceNotFoundException")
        return {"SecretString": self.values[SecretId]}

    def list_secrets(self, Filters, NextToken=None):
        prefix = Filters[0]["Values"][0]
        self.filters.append(prefix)
        names = sorted(n for n in self.values if n.startswith(prefix) and (not NextToken or n > NextToken))
        out = {}
        if self.page_size and len(names) > self.page_size:
            names = names[: self.page_size]
            out["NextToken"] = names[-1]
        out["SecretList"] = [{"Name": n} for n in names]
        return out

    def put_secret_value(self, SecretId, SecretString):
        if SecretId not in self.values:
            raise ClientError("ResourceNotFoundException")
        self.values[SecretId] = SecretString

    def create_secret(self, **args):
        self.created = args
        self.values[args["Name"]] = args["SecretString"]


def test_secrets_manager_reads_lists_and_writes():
    fake = FakeSecretsManager({"/app/B": "2", "/app/A": "1", "/app/deep/X": "x", "/apple/Z": "z"}, page_size=1)
    driver = SecretsManagerDriver(fake, "alias/key")
    with pytest.raises(secrets.NotFoundError):
        driver.get("/app/NOPE")
    assert driver.names("/app") == ["/app/A", "/app/B"]
    assert driver.list("/app") == {"/app/A": "1", "/app/B": "2"}
    assert fake.filters[0] == "/app/"
    assert driver.get_many(["/app/A", "/app/NOPE"]) == {"/app/A": "1"}
    driver.put("/app/A", "changed")
    assert fake.created is None
    driver.put("/app/NEW", "n")
    assert fake.created == {"Name": "/app/NEW", "SecretString": "n", "KmsKeyId": "alias/key"}


def test_secrets_manager_get_many_reads_every_name():
    fake = FakeSecretsManager({f"/app/N{i:02d}": str(i) for i in range(40) if i % 5})
    found = SecretsManagerDriver(fake).get_many([f"/app/N{i:02d}" for i in range(40)])
    assert len(found) == 32 and found["/app/N01"] == "1"


def test_the_opener_names_its_services():
    opener = AwsOpener(ssm_client=FakeSsm({}), secretsmanager_client=FakeSecretsManager({}))
    assert opener.provider == "aws"
    assert isinstance(opener.open_store("ssm", "", ""), SsmDriver)
    assert isinstance(opener.open_store("secretsmanager", "", ""), SecretsManagerDriver)
    with pytest.raises(ValueError, match='no service "kms"'):
        opener.open_store("kms", "", "")


def test_the_real_botocore_error_is_understood():
    exceptions = pytest.importorskip("botocore.exceptions")

    class Raising(FakeSsm):
        def get_parameter(self, Name, WithDecryption):
            raise exceptions.ClientError({"Error": {"Code": "ParameterNotFound", "Message": "m"}}, "GetParameter")

    with pytest.raises(secrets.NotFoundError):
        SsmDriver(Raising({})).get("/app/A")


def test_validation_messages_are_the_typescript_ones():
    with pytest.raises(ValueError, match='^Invalid secret path "app": expected "/segment/segment"'):
        secrets.parse_path("app")
    with pytest.raises(ValueError, match='^Invalid secret name "a b": use letters'):
        secrets.check_name("a b")
    path = memory_store().path("/p")
    with pytest.raises(ValueError, match='^Invalid environment variable name "1BAD"$'):
        path.env({"1BAD": "X"})


def test_names_are_checked_before_any_lookup():
    path = memory_store().path("/app/prod")
    for bad in ["a/b", "..", "a b", ""]:
        with pytest.raises(ValueError):
            path.get(bad)
        with pytest.raises(ValueError):
            path.put(bad, "x")
    for bad in ["A\n", "É", "١"]:
        with pytest.raises(ValueError):
            path.env({bad: "X"})


def test_a_name_that_only_starts_like_the_prefix_is_not_a_child():
    store = memory_store()
    store.path("/app/prod").put("A", "1")
    store.path("/app").put("prodX", "2")
    assert store.path("/app/prod").names() == ["A"]
    assert store.path("/app").names() == ["prodX"]


def test_secrets_manager_put_only_creates_on_a_missing_secret():
    class Denied(FakeSecretsManager):
        def put_secret_value(self, SecretId, SecretString):
            raise ClientError("AccessDeniedException")

    fake = Denied({})
    with pytest.raises(ClientError):
        SecretsManagerDriver(fake).put("/app/A", "1")
    assert fake.created is None


def test_a_secret_without_a_string_value_is_not_found():
    class Binary(FakeSecretsManager):
        def get_secret_value(self, SecretId):
            return {"SecretBinary": b"x"}

    class NoValue(FakeSsm):
        def get_parameter(self, Name, WithDecryption):
            return {"Parameter": {"Name": Name}}

    with pytest.raises(secrets.NotFoundError):
        SecretsManagerDriver(Binary({})).get("/app/A")
    with pytest.raises(secrets.NotFoundError):
        SsmDriver(NoValue({})).get("/app/A")


def test_the_opener_makes_a_boto3_client_for_the_stores_region():
    made = []

    class Session:
        def client(self, service, region_name=None):
            made.append((service, region_name))
            return FakeSsm({}) if service == "ssm" else FakeSecretsManager({})

    opener = AwsOpener(session=Session())
    opener.open_store("ssm", "eu-west-1", "")
    opener.open_store("secretsmanager", "", "")
    assert made == [("ssm", "eu-west-1"), ("secretsmanager", None)]
