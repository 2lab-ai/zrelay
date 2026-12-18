"""Offline check of zRelay's locally generated, unsigned APK set. No APK installation."""
from io import BytesIO
from pathlib import Path
import struct
import subprocess
import sys
import tempfile
import zipfile

from play_bundle import LIBS, elf, require
import connect_assets


def check_apk(data, expected, seen, downloads):
    # These generated APKs are small and non-ZIP64. Locate the signing-block footer.
    eocd = data.rfind(b'PK\x05\x06')
    require(eocd >= 0 and eocd + 22 == len(data), "unexpected APK ZIP footer")
    cd = struct.unpack_from("<I", data, eocd + 16)[0]
    require(16 <= cd <= eocd and data[cd-16:cd] != b'APK Sig Block 42', "APK signing block found")
    with zipfile.ZipFile(BytesIO(data)) as apk:
        names = set(apk.namelist())
        require(apk.testzip() is None and len(names) == len(apk.namelist()), "invalid APK ZIP")
        require("AndroidManifest.xml" in names, "missing APK manifest")
        if "classes.dex" in names:
            connect_assets.verify_contents(apk)
            for key, value in downloads.items():
                require(apk.getinfo(key).file_size == len(value) and apk.read(key) == value,
                        "Connect asset differs from bundle " + key)
            print("PASS Connect · six ZIPs and hashes · uncompressed · bundle bytes match")
        else:
            require(not any(n.startswith(connect_assets.ROOT) for n in names),
                    "unexpected Connect files outside base split")
        require(not any(n.upper().startswith("META-INF/") and
                        n.upper().endswith((".SF", ".RSA", ".DSA", ".EC")) for n in names),
                "unexpected JAR signature files")
        for n in sorted(names):
            if not n.endswith(".so"):
                continue
            require(n in expected, "unexpected native library " + n)
            info = apk.getinfo(n)
            require(info.compress_type == zipfile.ZIP_STORED, "compressed JNI library " + n)
            start = info.header_offset
            require(data[start:start+4] == b'PK\x03\x04', "bad local header")
            length, extra = struct.unpack_from("<HH", data, start + 26)
            offset = start + 30 + length + extra
            require(offset % 16384 == 0, "JNI data not 16 KiB aligned " + n)
            lib = apk.read(n)
            require(lib == expected[n], "JNI differs from bundle " + n)
            elf(lib, LIBS[n])
            seen.add(n)
            print(f"PASS {n} · uncompressed · offset {offset} · ELF and bundle match")
        return "classes.dex" in names


def verify_splits(aab, apks, zipalign):
    with zipfile.ZipFile(aab) as bundle:
        expected = {n: bundle.read("base/" + n) for n in LIBS}
        downloads = {n: bundle.read("base/" + n) for n in connect_assets.ENTRIES}
    seen = set()
    has_dex = False
    with zipfile.ZipFile(apks) as archive, tempfile.TemporaryDirectory() as tmp:
        files = archive.namelist()
        require(len(files) == len(set(files)) and archive.testzip() is None, "invalid APK set")
        require(archive.getinfo("toc.pb").file_size > 0, "empty APK set table")
        members = [n for n in files if n.startswith("splits/") and n.endswith(".apk")]
        require(members, "no splits in APK set")
        for i, name in enumerate(members):
            payload = archive.read(name)
            path = Path(tmp) / f"split-{i}.apk"
            path.write_bytes(payload)
            has_dex |= check_apk(payload, expected, seen, downloads)
            subprocess.run([str(zipalign), "-c", "-P", "16", "4", str(path)], check=True)
            print("PASS zipalign · " + name)
    require(has_dex and seen == set(expected), "expected a code split and JNI for all four ABIs")
    print(f"PASS {len(members)} unsigned split APKs · packaging only, no runtime test")


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit("Usage: verify-splits.py app.aab unsigned.apks /path/to/zipalign")
    try:
        verify_splits(*(Path(p) for p in sys.argv[1:]))
    except (OSError, ValueError, KeyError, zipfile.BadZipFile, struct.error,
            subprocess.CalledProcessError) as e:
        sys.exit(f"BLOCKED {e}")
