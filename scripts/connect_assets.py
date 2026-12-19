"""Package native Connect downloads and verify APK, app bundle and split contents."""
import argparse
import json
import plistlib
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import zipfile

TARGETS = tuple(f"{os}-{cpu}" for os in ("macos", "windows", "linux") for cpu in ("amd64", "arm64"))
ROOT = "assets/connect/"
NAMES = tuple(f"zRelay-Connect-{target}.zip" for target in TARGETS)
ENTRIES = {ROOT + name + suffix for name in NAMES for suffix in ("", ".sha256")}
GUIDES = (Path("docs/CONNECT.md"), Path("docs/PROXY-SETUP.md"), Path("docs/PROXY-SETUP.ko.md"))

# Pinned to the signed release listed at https://www.wintun.net/.
WINTUN = {
    "archive": "07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51",
    "windows-amd64": "e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce",
    "windows-arm64": "f7ba89005544be9d85231a9e0d5f23b2d15b3311667e2dad0debd344918a3f80",
    "license": "183adac21e7d96c508c8fd34d394b7b6708bc81564ad1bad61ab66143a008cd2",
}
MAC_SCRIPTS = {name: Path(__file__).with_name(name).read_bytes()
               for name in ("zRelay.command", "zRelay-Tailscale.command", "Check.command")}


def require(ok, message):
    if not ok:
        raise ValueError(message)


def executable(target):
    return "zRelay-Connect.exe" if target.startswith("windows-") else "zRelay-Connect"


def check_header(target, data):
    """Reject a swapped OS or CPU before making its installer available."""
    os, cpu = target.split("-")
    arm = cpu == "arm64"
    if os == "linux":
        good = (data[:6] == b"\x7fELF\x02\x01" and
                int.from_bytes(data[18:20], "little") == (183 if arm else 62))
    elif os == "macos":
        good = (data[:4] == b"\xcf\xfa\xed\xfe" and
                int.from_bytes(data[4:8], "little") == (0x100000c if arm else 0x1000007))
    else:
        pos = int.from_bytes(data[60:64], "little")
        good = (data[:2] == b"MZ" and data[pos:pos+4] == b"PE\0\0" and
                int.from_bytes(data[pos+4:pos+6], "little") == (0xaa64 if arm else 0x8664))
    require(good, "wrong desktop executable for " + target)


def checksum(path):
    return (sha256(path.read_bytes()).hexdigest() + "  " + path.name + "\n").encode("ascii")


def go_licenses(work):
    text = [(work / "GO-LICENSE.txt").read_bytes()]
    # go mod download -json emits consecutive objects, one per pinned module.
    modules = (work / "modules.json").read_text().strip()
    decoder = json.JSONDecoder()
    while modules:
        mod, end = decoder.raw_decode(modules)
        modules = modules[end:].lstrip()
        root = Path(mod["Dir"])
        label = mod["Path"] + " " + mod["Version"]
        text.append(label.encode())
        if mod["Path"] in ("golang.zx2c4.com/wintun", "golang.zx2c4.com/wireguard"):
            text.append(b"Copyright (C) 2017-2025 WireGuard LLC. All Rights Reserved.")
        license_file = root / "LICENSE"
        if not license_file.is_file():
            license_file = root / "COPYING"
        text.append(license_file.read_bytes())
        for name in ("NOTICE", "PATENTS"):
            if (root / name).is_file():
                text.append((root / name).read_bytes())
    return b"\n\n".join(text)


def check_driver(target, dll, license_text):
    check_header(target, dll)
    require(sha256(dll).hexdigest() == WINTUN[target], "wrong Wintun DLL for " + target)
    require(sha256(license_text).hexdigest() == WINTUN["license"], "wrong Wintun license")


def drivers(work):
    raw = (work / "wintun.zip").read_bytes()
    require(sha256(raw).hexdigest() == WINTUN["archive"], "wrong Wintun download")
    files = {}
    with zipfile.ZipFile(BytesIO(raw)) as archive:
        license_text = archive.read("wintun/LICENSE.txt")
        for cpu in ("amd64", "arm64"):
            target = "windows-" + cpu
            dll = archive.read(f"wintun/bin/{cpu}/wintun.dll")
            check_driver(target, dll, license_text)
            files[target] = [("wintun.dll", dll), ("WINTUN-LICENSE.txt", license_text)]
    return files


MAC_ROOT = "zRelay.app/Contents/"
MAC_GUI = MAC_ROOT + "MacOS/zRelay"
MAC_HELPER = MAC_ROOT + "Resources/zRelay-Connect"
MAC_FILES = (MAC_GUI, MAC_HELPER, MAC_ROOT + "Resources/Check.command",
             MAC_ROOT + "Resources/zRelay.icns", MAC_ROOT + "Info.plist",
             MAC_ROOT + "_CodeSignature/CodeResources")
LINUX_FILES = ("zrelay", "zrelay.desktop", "zrelay.svg")
GUI_EXECUTABLES = {MAC_GUI, MAC_HELPER, MAC_ROOT + "Resources/Check.command", "zrelay", "zRelay.exe"}


def gui_names(target):
    if target.startswith("macos-"):
        return MAC_FILES
    if target.startswith("linux-"):
        return LINUX_FILES
    return ("zRelay.exe",)


def verify_gui(target, files, binary):
    if target.startswith("macos-"):
        require(files[MAC_HELPER] == binary, "Mac app and CLI must use the same engine")
        require(files[MAC_ROOT + "Resources/Check.command"] == MAC_SCRIPTS["Check.command"],
                "Mac diagnostics mismatch")
        info = plistlib.loads(files[MAC_ROOT + "Info.plist"])
        require(info["CFBundleExecutable"] == "zRelay" and info["LSUIElement"] is True and
                info["CFBundleIdentifier"] == "ai.twolab.zrelay.connect", "invalid menu app")
        require(files[MAC_ROOT + "Resources/zRelay.icns"].startswith(b"icns") and
                files[MAC_ROOT + "_CodeSignature/CodeResources"], "incomplete Mac app")
    elif target.startswith("linux-"):
        for name in LINUX_FILES[1:]:
            require(files[name] == (Path("ui/linux") / name).read_bytes(), "wrong GTK resource")
    else:
        pe = files["zRelay.exe"]
        offset = int.from_bytes(pe[60:64], "little") + 24 + 68
        require(pe[offset:offset+2] == b"\x02\0", "Windows interface must be a GUI executable")
    check_header(target, files[gui_names(target)[0]])


def read_desktop(work, target):
    if target.startswith("macos-"):
        with zipfile.ZipFile(work / (target + ".zip")) as z:
            require(sorted(z.namelist()) == sorted(MAC_FILES), "unexpected Mac app bundle")
            files = {name: z.read(name) for name in MAC_FILES}
            binary = files[MAC_HELPER]
    elif target.startswith("windows-"):
        binary = (work / ("cli-" + target + ".exe")).read_bytes()
        files = {"zRelay.exe": (work / ("ui-" + target + ".exe")).read_bytes()}
    else:
        binary = (work / ("cli-" + target)).read_bytes()
        files = {"zrelay": (work / target).read_bytes()}
        for name in LINUX_FILES[1:]:
            files[name] = (Path("ui/linux") / name).read_bytes()
    check_header(target, binary)
    verify_gui(target, files, binary)
    return binary, files


def package(work, out):
    docs = [(p.name, p.read_bytes()) for p in (Path("LICENSE"), *GUIDES)]
    docs.append(("GO-LICENSE.txt", go_licenses(work)))
    extras = drivers(work)
    for target in TARGETS:
        name = executable(target)
        binary, gui = read_desktop(work, target)
        path = out / f"zRelay-Connect-{target}.zip"
        files = [(name, binary)] + list(gui.items()) + docs + extras.get(target, [])
        if target.startswith("macos-"):
            files.extend(MAC_SCRIPTS.items())
        with zipfile.ZipFile(path, "w") as archive:
            # Stable timestamp, permissions and order for identical inputs.
            for filename, data in files:
                item = zipfile.ZipInfo(filename)
                item.create_system = 3
                item.external_attr = (0o100755 if filename == name or filename in MAC_SCRIPTS or filename in GUI_EXECUTABLES else 0o100644) << 16
                archive.writestr(item, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=9)
        path.with_suffix(".zip.sha256").write_bytes(checksum(path))
        print("Packaged", path.name, path.stat().st_size, "bytes")


def assets(out):
    for target in TARGETS:
        path = out / f"zRelay-Connect-{target}.zip"
        digest = path.with_suffix(".zip.sha256")
        require(checksum(path) == digest.read_bytes(), "checksum mismatch for " + target)
        yield path
        yield digest


def embed(apk, out):
    with zipfile.ZipFile(apk, "a") as archive:
        require(not any(n.startswith(ROOT) for n in archive.namelist()), "duplicate Connect assets")
        for path in assets(out):
            # Android can seek directly into these entries via AssetManager.openFd.
            archive.write(path, ROOT + path.name, compress_type=zipfile.ZIP_STORED)


def verify_contents(app, prefix="", out=None):
    keys = sorted(n for n in app.namelist() if n.startswith(prefix + ROOT) and not n.endswith("/"))
    require(keys == sorted(prefix + entry for entry in ENTRIES), "wrong Connect download inventory")
    for key in keys:
        info = app.getinfo(key)
        require(0 < info.file_size <= 32 * 1024 * 1024, "unexpected size for " + key)
        if not prefix:
            require(info.compress_type == zipfile.ZIP_STORED, "compressed APK asset " + key)
        if out is not None:
            path = out / Path(key).name
            require(info.file_size == path.stat().st_size and app.read(key) == path.read_bytes(),
                    "size or byte mismatch for " + key)
    for target, filename in zip(TARGETS, NAMES):
        key = prefix + ROOT + filename
        data = app.read(key)
        expected = (sha256(data).hexdigest() + "  " + filename + "\n").encode("ascii")
        require(app.read(key + ".sha256") == expected, "checksum mismatch for " + key)
        name = executable(target)
        with zipfile.ZipFile(BytesIO(data)) as archive:
            expected_files = [name, *gui_names(target), "LICENSE", *(p.name for p in GUIDES), "GO-LICENSE.txt"]
            if target.startswith("windows-"):
                expected_files.extend(("wintun.dll", "WINTUN-LICENSE.txt"))
            if target.startswith("macos-"):
                expected_files.extend(MAC_SCRIPTS)
            require(archive.namelist() == expected_files
                    and sum(i.file_size for i in archive.infolist()) <= 64 * 1024 * 1024
                    and archive.testzip() is None and archive.getinfo(name).external_attr >> 16 == 0o100755,
                    "invalid contents or permissions in " + key)
            binary = archive.read(name)
            check_header(target, binary)
            verify_gui(target, {f: archive.read(f) for f in gui_names(target)}, binary)
            for filename in gui_names(target):
                mode = 0o100755 if filename in GUI_EXECUTABLES else 0o100644
                require(archive.getinfo(filename).external_attr >> 16 == mode, "bad GUI permissions")
            if target.startswith("windows-"):
                check_driver(target, archive.read("wintun.dll"), archive.read("WINTUN-LICENSE.txt"))
            if target.startswith("macos-"):
                for script, content in MAC_SCRIPTS.items():
                    require(archive.read(script) == content and
                            archive.getinfo(script).external_attr >> 16 == 0o100755,
                            "invalid macOS launcher " + script)


def verify(apk, out):
    with zipfile.ZipFile(apk) as app:
        verify_contents(app, out=out)
    print("Verified six offline Connect archives and matching release checksums in", apk)


def verify_bundle(bundle, out):
    with zipfile.ZipFile(bundle) as app:
        verify_contents(app, prefix="base/", out=out)
    print("Verified six offline Connect archives and matching release checksums in", bundle)


if __name__ == "__main__":
    actions = {"package": package, "embed": embed, "verify": verify, "verify-bundle": verify_bundle}
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=actions)
    parser.add_argument("path", type=Path)
    args = parser.parse_args()
    actions[args.action](args.path, Path("out"))
