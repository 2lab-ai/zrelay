"""Exercise both Play profiles without an SDK, network, credentials or any mutable app state."""
import io
import sys
import tempfile
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from play_bundle import APP, manifest, policy, qa_manifest, source

def rejects(func, *args):
    try:
        func(*args)
    except ValueError:
        return
    raise AssertionError(f"{func.__name__} accepted invalid input")

source("qa")
raw = (APP / "AndroidManifest.xml").read_bytes()
with tempfile.TemporaryDirectory() as work:
    candidate = Path(work) / "AndroidManifest.xml"
    qa_manifest(candidate)
    manifest(candidate, "qa")
    rejects(manifest, candidate, "release")
    rejects(manifest, io.BytesIO(raw), "qa")
    assert raw == (APP / "AndroidManifest.xml").read_bytes()
    for old, new in [(b"neverForLocation", b"0"), (b"android.permission.WAKE_LOCK", b"android.permission.CAMERA"),
                     (b'targetSdkVersion="36"', b'targetSdkVersion="35"'), (b"connectedDevice",b"dataSync")]:
        rejects(manifest, io.BytesIO(raw.replace(old, new)))
draft="Privacy\nDeveloper · [TODO_DEVELOPER_NAME]\nContact · [TODO_PRIVACY_EMAIL]\nBody".encode()
policy(draft, "sample", "qa")
rejects(policy, draft, "sample", "release")
complete=draft.replace(b"[TODO_DEVELOPER_NAME]", b"Test").replace(b"[TODO_PRIVACY_EMAIL]", b"qa@company.dev")
assert policy(complete, "sample", "release") != policy(complete.replace(b"Test", b"Other"), "sample", "release")
rejects(policy, complete.replace(b"Test", b""), "sample", "release")
rejects(policy, complete.replace(b"qa@company.dev", b"bad address"), "sample", "release")
for addr in (b"qa@example.org", b"qa@demo.example.com", b"qa@private.invalid", b"qa@sample.test"):
    rejects(policy, complete.replace(b"qa@company.dev", addr), "sample", "release")
rejects(policy, draft.replace(b"[TODO_PRIVACY_EMAIL]", b"qa@company.dev"), "sample", "qa")
rejects(policy, draft.replace(b"[TODO_DEVELOPER_NAME]", b"Test"), "sample", "qa")
print("Play profiles PASS: QA/release isolation, SDK, permission inventory, location flag, FGS type, contact checks")
