import importlib.util
import pathlib
import sys

from polymorph_runtime import blob, secrets

GOLDEN = pathlib.Path(__file__).resolve().parents[2] / "testdata" / "tranquilo.setup.py"


def load_setup():
    spec = importlib.util.spec_from_file_location("tranquilo_setup", GOLDEN)
    module = importlib.util.module_from_spec(spec)
    # dataclasses looks the module up by name while it processes string annotations.
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def test_a_generated_blob_store_opens_with_the_runtime():
    setup = load_setup().load()
    store = blob.open(setup.cdn_bucket, blob.memory_opener("aws"))
    store.put_text("hello.txt", "hi")
    assert store.get_text("hello.txt") == "hi"
    assert store.bucket == "cdn.prod.tranquilo.art"


def test_a_generated_web_site_is_a_blob_store():
    setup = load_setup().load()
    store = blob.open(setup.web_bucket, blob.memory_opener("aws"))
    assert store.bucket == "web.tranquilo.art"


def test_a_generated_secret_store_opens_with_the_runtime(monkeypatch):
    setup = load_setup().load()
    assert setup.app_secrets.location() == ("aws", "ssm", "", "")
    store = secrets.open(setup.app_secrets, secrets.memory_opener("aws"))
    path = store.path("/cloudgear/tranquilo-app")
    path.put("TOKEN", "t")
    assert path.get("TOKEN") == "t"
