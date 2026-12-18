"""Package native Connect downloads and check what the direct APK serves."""
import argparse
from hashlib import sha256
from io import BytesIO
from pathlib import Path
import zipfile

TARGETS = tuple(f"{os}-{cpu}" for os in ("macos", "windows", "linux") for cpu in ("amd64", "arm64"))
ROOT = "assets/connect/"
GUIDES = (Path("docs/CONNECT.md"), Path("docs/PROXY-SETUP.md"), Path("docs/PROXY-SETUP.ko.md"))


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


def package(work, out):
    docs = [Path("LICENSE"), *GUIDES, work / "GO-LICENSE.txt"]
    for target in TARGETS:
        name = executable(target)
        binary = (work / (target + Path(name).suffix)).read_bytes()
        check_header(target, binary)
        path = out / f"zRelay-Connect-{target}.zip"
        with zipfile.ZipFile(path, "w") as archive:
            # Stable timestamp, permissions and order for identical inputs.
            for filename, data in [(name, binary)] + [(p.name, p.read_bytes()) for p in docs]:
                item = zipfile.ZipInfo(filename)
                item.create_system = 3
                item.external_attr = (0o100755 if filename == name else 0o100644) << 16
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


def verify(apk, out):
    with zipfile.ZipFile(apk) as app:
        paths = list(assets(out))
        require(sorted(n for n in app.namelist() if n.startswith(ROOT)) ==
                sorted(ROOT + path.name for path in paths), "wrong APK download inventory")
        for path in paths:
            key = ROOT + path.name
            data = app.read(key)
            require(app.getinfo(key).compress_type == zipfile.ZIP_STORED and
                    data == path.read_bytes(), "compressed or stale asset " + key)
            if path.suffix == ".zip":
                target = path.stem.removeprefix("zRelay-Connect-")
                name = executable(target)
                with zipfile.ZipFile(BytesIO(data)) as archive:
                    require(archive.namelist() == [name, "LICENSE", *(p.name for p in GUIDES), "GO-LICENSE.txt"]
                            and archive.testzip() is None and archive.getinfo(name).external_attr >> 16 == 0o100755,
                            "invalid contents or permissions in " + key)
                    check_header(target, archive.read(name))
    print("Verified six offline Connect archives and matching release checksums in", apk)


if __name__ == "__main__":
    actions = {"package": package, "embed": embed, "verify": verify}
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=actions)
    parser.add_argument("path", type=Path)
    args = parser.parse_args()
    actions[args.action](args.path, Path("out"))
