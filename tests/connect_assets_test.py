"""Check APK, Play bundle and split archive integrity using in-memory header fixtures."""
import runpy
import sys
import tempfile
import zipfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from connect_assets import ENTRIES, TARGETS, check_header, embed, package, verify, verify_bundle, verify_contents
from play_bundle import ASSETS, CONFIG, verify_assets


def rejects(action, *args):
    try:
        action(*args)
    except ValueError:
        return
    raise AssertionError("bad input accepted by " + action.__name__)


headers = {
    "macos-amd64": bytes.fromhex("cffaedfe07000001"),
    "macos-arm64": bytes.fromhex("cffaedfe0c000001"),
    "linux-amd64": bytes.fromhex("7f454c460201") + bytes(12) + b"\x3e\x00",
    "linux-arm64": bytes.fromhex("7f454c460201") + bytes(12) + b"\xb7\x00",
    "windows-amd64": b"MZ" + bytes(58) + b"\x40\0\0\0PE\0\0\x64\x86",
    "windows-arm64": b"MZ" + bytes(58) + b"\x40\0\0\0PE\0\0\x64\xaa",
}
assert set(headers) == set(TARGETS)
assert "assets/connect/*" in CONFIG["compression"]["uncompressedGlob"]
play = {"base/assets/" + name for name in ASSETS} | {"base/" + name for name in ENTRIES}
verify_assets(play)
for name in play:
    rejects(verify_assets, play - {name})
for module in ("", "base/", "feature/"):
    rejects(verify_assets, play | {module + "assets/connect/unexpected.zip"})
with tempfile.TemporaryDirectory() as work:
    work = Path(work)
    out = work / "out"
    out.mkdir()
    (work / "GO-LICENSE.txt").write_text("test fixture")
    for target, data in headers.items():
        for wrong in set(headers) - {target}:
            rejects(check_header, wrong, data)
        suffix = ".exe" if target.startswith("windows-") else ""
        (work / (target + suffix)).write_bytes(data)
    package(work, out)
    apk = work / "test.apk"
    with zipfile.ZipFile(apk, "w") as z:
        z.writestr("classes.dex", b"untouched")
        z.writestr("AndroidManifest.xml", b"test")
    embed(apk, out)
    verify(apk, out)
    rejects(embed, apk, out)
    bundle = work / "test.aab"
    with zipfile.ZipFile(apk) as src, zipfile.ZipFile(bundle, "w", zipfile.ZIP_DEFLATED) as dst:
        downloads = {name: src.read(name) for name in ENTRIES}
        for name, data in downloads.items():
            dst.writestr("base/" + name, data)
    verify_bundle(bundle, out)
    with zipfile.ZipFile(bundle) as src:
        verify_contents(src, "base/")
    check_apk = runpy.run_path("scripts/verify-splits.py")["check_apk"]
    assert check_apk(apk.read_bytes(), {}, set(), downloads)
    swapped = dict(downloads)
    key = next(iter(swapped))
    swapped[key] = bytes(len(swapped[key]))
    rejects(check_apk, apk.read_bytes(), {}, set(), swapped)
    tampered = work / "tampered.aab"
    with zipfile.ZipFile(tampered, "w") as dst:
        for name, data in downloads.items():
            dst.writestr("base/" + name, bytes(len(data)) if name.endswith(".sha256") else data)
    with zipfile.ZipFile(tampered) as src:
        rejects(verify_contents, src, "base/")
    digest = next(out.glob("*.zip.sha256"))
    correct = digest.read_bytes()
    digest.write_bytes(b"invalid")
    rejects(verify, apk, out)
    rejects(verify_bundle, bundle, out)
    digest.write_bytes(correct)
    compressed = work / "compressed.apk"
    with zipfile.ZipFile(apk) as src, zipfile.ZipFile(compressed, "w", zipfile.ZIP_DEFLATED) as dst:
        assert src.read("classes.dex") == b"untouched"
        assert len(src.namelist()) == 14
        for name in src.namelist():
            dst.writestr(name, src.read(name))
    rejects(verify, compressed, out)
    with zipfile.ZipFile(apk, "a") as z:
        z.writestr("assets/connect/unexpected.zip", b"unexpected")
    rejects(verify, apk, out)
print("Connect packaging PASS: six targets, permissions, checksums, APK, Play bundle and split")
