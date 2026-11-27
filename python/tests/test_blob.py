import pytest

from polymorph_runtime import blob
from polymorph_runtime.blob.gcs import GcsOpener
from polymorph_runtime.blob.s3 import S3Opener


class Handle:
    def __init__(self, provider="aws", bucket="bucket-1", path="", region=""):
        self._location = (provider, bucket, path, region)

    def location(self):
        return self._location


def test_normalize_path():
    assert blob.normalize_path("") == ""
    assert blob.normalize_path("/") == ""
    assert blob.normalize_path("img") == "img/"
    assert blob.normalize_path("/a/b/") == "a/b/"
    assert blob.normalize_path("a//") == "a/"
    for bad in ["a//b", "a/./b", "a/../b", "a*", "a?", "a$b"]:
        with pytest.raises(ValueError):
            blob.normalize_path(bad)


def test_env_var_for():
    assert blob.env_var_for("my-bucket.1") == "CLOUDGEAR_BLOB_MY_BUCKET_1"


def test_a_store_over_memory():
    store = blob.open(Handle(bucket="store-a", path="img"), blob.memory_opener("aws"))
    with pytest.raises(blob.NotFoundError):
        store.get("x.txt")
    store.put_text("b.txt", "hello")
    store.put_json("a.json", {"n": 1})
    assert store.get_text("b.txt") == "hello"
    assert store.get_json("a.json") == {"n": 1}
    assert store.list() == ["a.json", "b.txt"]
    assert store.exists("b.txt")
    store.delete("b.txt")
    store.delete("b.txt")
    assert not store.exists("b.txt")


def test_stores_on_one_bucket_share_objects_but_not_paths():
    a = blob.open(Handle(bucket="shared", path="a"), blob.memory_opener("aws"))
    b = blob.open(Handle(bucket="shared", path="b"), blob.memory_opener("aws"))
    a.put_text("k", "1")
    assert b.list() == []


def test_the_physical_bucket_comes_from_the_environment(monkeypatch):
    monkeypatch.setenv("CLOUDGEAR_BLOB_LOGICAL_NAME", "physical-1")
    assert blob.open(Handle(bucket="logical-name"), blob.memory_opener("aws")).bucket == "physical-1"
    monkeypatch.setenv("CLOUDGEAR_BLOB_LOGICAL_NAME", "")
    assert blob.open(Handle(bucket="logical-name"), blob.memory_opener("aws")).bucket == "logical-name"


def test_open_refuses_another_provider_and_a_bad_path():
    with pytest.raises(ValueError, match="is on aws, but the opener is for gcp"):
        blob.open(Handle(), blob.memory_opener("gcp"))
    with pytest.raises(ValueError):
        blob.open(Handle(path="../x"), blob.memory_opener("aws"))
    with pytest.raises(ValueError, match="no opener"):
        blob.open(Handle())


def test_the_memory_switch_needs_no_opener(monkeypatch):
    monkeypatch.setenv("CLOUDGEAR_BLOB_DRIVER", "memory")
    store = blob.open(Handle(bucket="switched"))
    store.put_text("k", "v")
    assert store.get_text("k") == "v"


def test_url_escapes_like_encode_uri_component():
    store = blob.Store(blob.MemoryDriver(), "u", "p")
    assert store.url("a+b:c@d=e&f,g;h$i!j*k'(l)~m n/x") == "https://u/p/a%2Bb%3Ac%40d%3De%26f%2Cg%3Bh%24i!j*k'(l)~m%20n/x"
    assert store.url("é.txt") == "https://u/p/%C3%A9.txt"


def test_put_content_types():
    seen = []

    class Recorder(blob.MemoryDriver):
        def put(self, key, data, content_type=None):
            seen.append((key, content_type))
            super().put(key, data, content_type)

    store = blob.Store(Recorder(), "r", "")
    store.put("a", "text")
    store.put("b", b"\x00", "image/png")
    store.put("c", b"\x00")
    store.put_json("d", [1])
    assert seen == [("a", "text/plain"), ("b", "image/png"), ("c", None), ("d", "application/json")]


# --- S3 ---------------------------------------------------------------------------------------------


class ClientError(Exception):
    def __init__(self, code):
        super().__init__(f"An error occurred ({code})")
        self.response = {"Error": {"Code": code}}


class Body:
    def __init__(self, data):
        self._data = data

    def read(self):
        return self._data


class FakeS3:
    def __init__(self, page_size=0, deny=False):
        self.objects = {}
        self.types = {}
        self.page_size = page_size
        self.deny = deny
        self.bodies_missing = False

    def get_object(self, Bucket, Key):
        if self.deny:
            raise ClientError("AccessDenied")
        if Key not in self.objects:
            raise ClientError("NoSuchKey")
        return {"Body": None if self.bodies_missing else Body(self.objects[Key])}

    def put_object(self, Bucket, Key, Body, ContentType=None):
        self.objects[Key] = Body
        self.types[Key] = ContentType

    def delete_object(self, Bucket, Key):
        self.objects.pop(Key, None)

    def head_object(self, Bucket, Key):
        if self.deny:
            raise ClientError("403")
        if Key not in self.objects:
            raise ClientError("404")
        return {}

    def list_objects_v2(self, Bucket, Prefix, ContinuationToken=None):
        keys = sorted(k for k in self.objects if k.startswith(Prefix) and (not ContinuationToken or k > ContinuationToken))
        truncated = bool(self.page_size) and len(keys) > self.page_size
        if truncated:
            keys = keys[: self.page_size]
        page = {"Contents": [{"Key": k} for k in keys], "IsTruncated": truncated}
        if truncated:
            page["NextContinuationToken"] = keys[-1]
        return page


def s3_store(fake, path=""):
    return blob.open(Handle(path=path), S3Opener(client=fake))


def test_s3_reads_and_writes():
    fake = FakeS3()
    store = s3_store(fake, "img")
    with pytest.raises(blob.NotFoundError):
        store.get("nope")
    store.put("a.png", b"png", "image/png")
    assert fake.types["img/a.png"] == "image/png"
    assert store.get("a.png") == b"png"
    assert store.exists("a.png") and not store.exists("b.png")
    store.delete("a.png")
    store.delete("a.png")
    assert not store.exists("a.png")


def test_s3_list_pages_through_every_key():
    fake = FakeS3(page_size=2)
    store = s3_store(fake, "d")
    for key in ["e", "a", "d", "b", "c"]:
        store.put_text(key, key)
    fake.objects["other/x"] = b""
    assert store.list() == ["a", "b", "c", "d", "e"]


def test_s3_access_denied_explains_the_missing_key_case():
    fake = FakeS3(deny=True)
    store = s3_store(fake)
    with pytest.raises(ClientError, match="cannot list the whole bucket"):
        store.get("k")
    with pytest.raises(ClientError, match="cannot list the whole bucket"):
        store.exists("k")


def test_s3_get_without_a_body_is_empty():
    fake = FakeS3()
    fake.objects["k"] = b"x"
    fake.bodies_missing = True
    assert s3_store(fake).get("k") == b""


def test_s3_opener_is_for_aws():
    assert S3Opener(client=object()).provider == "aws"


# --- GCS --------------------------------------------------------------------------------------------


class GcsNotFound(Exception):
    code = 404


class FakeBlob:
    def __init__(self, bucket, name):
        self.bucket, self.name = bucket, name

    def download_as_bytes(self):
        if self.name not in self.bucket.objects:
            raise GcsNotFound()
        return self.bucket.objects[self.name]

    def upload_from_string(self, data, content_type=None):
        self.bucket.objects[self.name] = data
        self.bucket.types[self.name] = content_type

    def delete(self):
        if self.name not in self.bucket.objects:
            raise GcsNotFound()
        del self.bucket.objects[self.name]

    def exists(self):
        return self.name in self.bucket.objects


class FakeBucket:
    def __init__(self):
        self.objects, self.types = {}, {}

    def blob(self, name):
        return FakeBlob(self, name)


class FakeGcs:
    def __init__(self):
        self.buckets = {}
        self.listed = []

    def bucket(self, name):
        return self.buckets.setdefault(name, FakeBucket())

    def list_blobs(self, bucket, prefix="", fields=None):
        self.listed.append(fields)
        return [FakeBlob(bucket, n) for n in sorted(bucket.objects) if n.startswith(prefix)]


def test_gcs_reads_and_writes():
    fake = FakeGcs()
    store = blob.open(Handle(provider="gcp", path="img"), GcsOpener(client=fake))
    with pytest.raises(blob.NotFoundError):
        store.get("nope")
    store.put("a.png", b"png", "image/png")
    assert fake.buckets["bucket-1"].types["img/a.png"] == "image/png"
    assert store.get("a.png") == b"png"
    assert store.exists("a.png") and not store.exists("b.png")
    assert store.list() == ["a.png"]
    assert fake.listed == ["items(name),nextPageToken"]
    store.delete("a.png")
    store.delete("a.png")
    assert not store.exists("a.png")


def test_gcs_opener_is_for_gcp():
    assert GcsOpener(client=object()).provider == "gcp"
    with pytest.raises(ValueError):
        blob.open(Handle(provider="aws"), GcsOpener(client=FakeGcs()))


def test_put_refuses_values_that_are_not_text_or_bytes():
    store = blob.open(Handle(bucket="typed"), blob.memory_opener("aws"))
    for bad in (5, [1, 2], {"a": 1}, None):
        with pytest.raises(TypeError):
            store.put("k", bad)
    store.put("k", bytearray(b"ab"))
    store.put("m", memoryview(b"cd"))
    assert store.get("k") == b"ab" and store.get("m") == b"cd"


def test_put_json_is_compact_utf8_and_refuses_nan():
    store = blob.open(Handle(bucket="json"), blob.memory_opener("aws"))
    store.put_json("a", {"a": 1, "é": [1, 2]})
    assert store.get("a") == '{"a":1,"é":[1,2]}'.encode("utf-8")
    with pytest.raises(ValueError):
        store.put_json("n", float("nan"))


def test_list_honors_its_prefix_and_not_found_names_the_relative_key():
    store = blob.open(Handle(bucket="prefixes", path="p"), blob.memory_opener("aws"))
    for key in ["a/1", "a/2", "b/1"]:
        store.put_text(key, key)
    assert store.list("a/") == ["a/1", "a/2"]
    with pytest.raises(blob.NotFoundError) as caught:
        store.get("nope")
    assert caught.value.args == ("nope",)


def test_the_memory_driver_survives_concurrent_writers():
    import threading

    driver = blob.MemoryDriver()
    store = blob.Store(driver, "threads", "")

    def write(n):
        for i in range(200):
            store.put_text(f"{n}/{i}", "x")
            if i % 3 == 0:
                store.delete(f"{n}/{i}")

    threads = [threading.Thread(target=write, args=(n,)) for n in range(8)]
    for thread in threads:
        thread.start()
    for thread in threads:
        thread.join()
    assert len(store.list()) == 8 * (200 - 67)


def test_s3_not_found_codes_and_the_forbidden_hint_keep_the_error_type():
    for code in ("NoSuchKey", "404", "NotFound"):
        fake = FakeS3()

        def missing(Bucket, Key, code=code):
            raise ClientError(code)

        fake.get_object = missing
        with pytest.raises(blob.NotFoundError):
            s3_store(fake).get("k")

    fake = FakeS3()

    def forbidden(Bucket, Key):
        raise ClientError("Forbidden")

    fake.head_object = forbidden
    with pytest.raises(ClientError, match="cannot list the whole bucket") as caught:
        s3_store(fake).exists("k")
    assert caught.value.response["Error"]["Code"] == "Forbidden"


def test_list_results_are_sorted_even_when_a_driver_returns_them_unsorted():
    class Unsorted(FakeS3):
        def list_objects_v2(self, Bucket, Prefix, ContinuationToken=None):
            return {"Contents": [{"Key": "p/b"}, {"Key": "p/a"}], "IsTruncated": False}

    assert s3_store(Unsorted(), "p").list() == ["a", "b"]

    class UnsortedGcs(FakeGcs):
        def list_blobs(self, bucket, prefix="", fields=None):
            return [FakeBlob(bucket, "p/b"), FakeBlob(bucket, "p/a")]

    assert blob.open(Handle(provider="gcp", path="p"), GcsOpener(client=UnsortedGcs())).list() == ["a", "b"]


def test_the_real_botocore_error_is_understood():
    exceptions = pytest.importorskip("botocore.exceptions")

    def error(code):
        return exceptions.ClientError({"Error": {"Code": code, "Message": "m"}}, "GetObject")

    fake = FakeS3()

    def missing(Bucket, Key):
        raise error("NoSuchKey")

    fake.get_object = missing
    with pytest.raises(blob.NotFoundError):
        s3_store(fake).get("k")

    def denied(Bucket, Key):
        raise error("AccessDenied")

    fake.get_object = denied
    with pytest.raises(exceptions.ClientError, match="cannot list the whole bucket"):
        s3_store(fake).get("k")


def test_the_real_google_not_found_is_understood():
    api = pytest.importorskip("google.api_core.exceptions")

    class Raising(FakeGcs):
        def bucket(self, name):
            bucket = FakeBucket()

            class B:
                def download_as_bytes(self):
                    raise api.NotFound("gone")

                def delete(self):
                    raise api.NotFound("gone")

                def exists(self):
                    return False

            bucket.blob = lambda name: B()
            return bucket

    store = blob.open(Handle(provider="gcp"), GcsOpener(client=Raising()))
    with pytest.raises(blob.NotFoundError):
        store.get("k")
    store.delete("k")
