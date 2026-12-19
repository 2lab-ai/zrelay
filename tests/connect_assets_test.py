"""Check APK, Play bundle and split archive integrity using in-memory header fixtures."""
from hashlib import sha256
from io import BytesIO
import json
import runpy
import subprocess
import sys
import tempfile
import zipfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "scripts"))
from connect_assets import MAC_ROOT, MAC_HELPER, MAC_GUI, WINTUN, ENTRIES, check_driver, drivers, TARGETS, check_header, embed, package, verify, verify_bundle, verify_contents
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
    (work / "COPYING").write_text("dependency license")
    (work / "modules.json").write_text(json.dumps({"Dir": str(work), "Path": "fixture", "Version": "v1"}))

    # Keep host tests offline. Real production pins must reject these synthetic files.
    license_text = b"driver license"
    with zipfile.ZipFile(work / "wintun.zip", "w") as z:
        z.writestr("wintun/LICENSE.txt", license_text)
        for cpu in ("amd64", "arm64"):
            z.writestr(f"wintun/bin/{cpu}/wintun.dll", headers["windows-" + cpu])
    rejects(drivers, work)
    WINTUN["archive"] = sha256((work / "wintun.zip").read_bytes()).hexdigest()
    rejects(drivers, work)
    WINTUN["license"] = sha256(license_text).hexdigest()
    for key in ("windows-amd64", "windows-arm64"):
        WINTUN[key] = sha256(headers[key]).hexdigest()
    rejects(check_driver, "windows-amd64", headers["windows-arm64"], license_text)
    rejects(check_driver, "windows-amd64", headers["windows-amd64"] + b"changed", license_text)
    rejects(check_driver, "windows-amd64", headers["windows-amd64"], b"other terms")
    for target, data in headers.items():
        for wrong in set(headers) - {target}:
            rejects(check_header, wrong, data)
        suffix = ".exe" if target.startswith("windows-") else ""
        (work / ("cli-" + target + suffix)).write_bytes(data)
        if target.startswith("macos-"):
            with zipfile.ZipFile(work / (target + ".zip"), "w") as z:
                z.writestr(MAC_GUI, data + b"swift")
                z.writestr(MAC_HELPER, data)
                z.writestr(MAC_ROOT + "Info.plist", Path("ui/macos/Info.plist").read_bytes())
                z.writestr(MAC_ROOT + "Resources/zRelay.icns", b"icns")
                z.writestr(MAC_ROOT + "Resources/Check.command", Path("scripts/Check.command").read_bytes())
                z.writestr(MAC_ROOT + "_CodeSignature/CodeResources", b"fixture")
        elif target.startswith("windows-"):
            (work / ("ui-" + target + ".exe")).write_bytes(data.ljust(64 + 24 + 68, b"\0") + b"\x02\0")
        else:
            (work / target).write_bytes(data + b"gtk")
    package(work, out)
    for target in TARGETS:
        with zipfile.ZipFile(out / f"zRelay-Connect-{target}.zip") as z:
            gui_name = {"macos": MAC_GUI, "windows": "zRelay.exe", "linux": "zrelay"}[target.split("-")[0]]
            assert z.getinfo(gui_name).external_attr >> 16 == 0o100755
            check_header(target, z.read(gui_name))
            assert b"dependency license" in z.read("GO-LICENSE.txt")
            assert ("wintun.dll" in z.namelist()) == target.startswith("windows-")
            assert ("WINTUN-LICENSE.txt" in z.namelist()) == target.startswith("windows-")
            for script in ("zRelay.command", "zRelay-Tailscale.command", "Check.command"):
                assert (script in z.namelist()) == target.startswith("macos-")
                if target.startswith("macos-"):
                    assert z.getinfo(script).external_attr >> 16 == 0o100755
                    assert z.read(script) == (Path("scripts") / script).read_bytes()
            if target == "macos-arm64":
                # The caller's directory and shell metacharacters must not affect launching.
                folder = work / "test space ' $(exit 1)"
                folder.mkdir()
                launcher = folder / "zRelay.command"
                launcher.write_bytes(z.read("zRelay.command"))
                launcher.chmod(0o755)
                program = folder / "zRelay-Connect"
                program.write_text('#!/bin/sh\necho "$PWD"\necho "$1"\n')
                program.chmod(0o755)
                lines = subprocess.check_output([launcher, "$HOME text"], cwd=out, text=True).splitlines()
                assert lines == [str(folder.resolve()), "$HOME text"]
                assert subprocess.check_output([launcher], cwd=out, text=True).splitlines() == [str(folder.resolve()), "--wifi-setup"]
                launcher.write_bytes(z.read("zRelay-Tailscale.command"))
                program.write_text('#!/bin/sh\necho "$@"\n')
                assert subprocess.check_output([launcher], cwd=out, text=True).strip() == "-lang ko -mac-primary"
    apk = work / "test.apk"
    with zipfile.ZipFile(apk, "w") as z:
        z.writestr("classes.dex", b"untouched")
        z.writestr("AndroidManifest.xml", b"test")
    embed(apk, out)
    verify(apk, out)
    rejects(embed, apk, out)

    # Render from the exact ZIPs packaged above. Each target needs its own archive digest.
    render = runpy.run_path("scripts/render-homebrew.py")["render"]
    files = {file.name: file.read_bytes() for file in out.glob("*.zip*")}
    files["zRelay.apk"] = apk.read_bytes()
    files["zRelay.apk.sha256"] = sha256(files["zRelay.apk"]).hexdigest().encode()
    assets = [
        {"name": name, "id": i, "size": len(data), "state": "uploaded", "digest": "sha256:" + sha256(data).hexdigest()}
        for i, (name, data) in enumerate(files.items(), 1)
    ]
    release = {"tag_name": "v1.2.3", "draft": False, "prerelease": False, "assets": assets}
    formula = render(release)
    project = "https://github.com/2lab-ai/zrelay"
    assert 'version "1.2.3"' in formula
    assert f'url "{project}/releases/download/v1.2.3/zRelay-Connect-#{{target}}.zip"' in formula
    assert "sha256 CHECKSUMS.fetch(target)" in formula
    # Keep the menu bar smoke test in the runner's GUI session. Homebrew's
    # package test must also work when there is no desktop session.
    mac_test = formula.split("  test do", 1)[1].split("    elsif", 1)[0]
    assert "if OS.mac?" in mac_test
    assert "zRelay.app/Contents/MacOS/zRelay" in mac_test and ":executable?" in mac_test
    assert "zrelay-connect -h" in mac_test and "-mac-primary" in mac_test
    assert "--self-test" not in mac_test
    for target in TARGETS:
        digest = sha256(files[f"zRelay-Connect-{target}.zip"]).hexdigest()
        assert f'"{target}" => "{digest}"' in formula
    for forbidden in ("api.github.com", "using:", "GH_TOKEN", "GITHUB_API_TOKEN", '"gh"'):
        assert forbidden not in formula
    rejects(render, dict(release, draft=True))
    rejects(render, dict(release, prerelease=True))
    rejects(render, dict(release, tag_name="v1.2.3/extra"))
    rejects(render, dict(release, assets=assets[:-1]))
    rejects(render, dict(release, assets=assets + [assets[0]]))
    rejects(render, dict(release, assets=[dict(assets[0], digest="sha256:bad"), *assets[1:]]))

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
    # A maliciously rehashed ZIP must still fail content and executable checks.
    key = "assets/connect/zRelay-Connect-macos-arm64.zip"
    for fault in ("missing", "mode", "contents", "wrong-arch", "helper", "gui-mode"):
        buf = BytesIO()
        with zipfile.ZipFile(BytesIO(downloads[key])) as original, zipfile.ZipFile(buf, "w") as changed:
            for info in original.infolist():
                data = original.read(info)
                if info.filename == MAC_GUI and fault == "wrong-arch":
                    data = headers["macos-amd64"]
                if info.filename == MAC_HELPER and fault == "helper":
                    data += b"changed"
                if info.filename == MAC_GUI and fault == "gui-mode":
                    info.external_attr = 0o100644 << 16
                if info.filename == "Check.command":
                    if fault == "missing":
                        continue
                    if fault == "mode":
                        info.external_attr = 0o100644 << 16
                    elif fault == "contents":
                        data += b"exit 0"
                changed.writestr(info, data)
        amended = dict(downloads)
        amended[key] = buf.getvalue()
        amended[key + ".sha256"] = (sha256(amended[key]).hexdigest() + "  " + Path(key).name + "\n").encode()
        test_app = BytesIO()
        with zipfile.ZipFile(test_app, "w") as rebuilt:
            for entry, data in amended.items():
                rebuilt.writestr(entry, data)
        with zipfile.ZipFile(test_app) as rebuilt:
            rejects(verify_contents, rebuilt)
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
