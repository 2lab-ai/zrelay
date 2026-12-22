"""Standard-library checks for the optional unsigned zRelay Play build."""
import json
from pathlib import Path
import re
import struct
import sys
import xml.etree.ElementTree as ET
import zipfile
import connect_assets

APP = Path("app/src/main")
ANDROID = "{http://schemas.android.com/apk/res/android}"
ABIS = {"arm64-v8a": (2, 183), "armeabi-v7a": (1, 40), "x86_64": (2, 62), "x86": (1, 3)}
LIBS = {f"lib/{abi}/libzrelay.so": abi for abi in ABIS}
ASSETS = ["MANIFESTO.md", "MANIFESTO.ko.md", "privacy-en.txt", "privacy-ko.txt"]
CONFIG = {
    "compression": {"uncompressedGlob": ["assets/connect/*"]},
    "optimizations": {"uncompressNativeLibraries": {
        "enabled": True, "alignment": "PAGE_ALIGNMENT_16K"
    }}
}


def require(condition, message):
    if not condition:
        raise ValueError(message)


def manifest(xml, profile="release"):
    require(profile in ("release", "qa"), "unknown profile")
    root = ET.parse(xml).getroot()
    sdk = root.find("uses-sdk")
    app = root.find("application")
    require(root.get("package") == "ai.twolab.relay", "unexpected package name")
    version = "1.0.1-qa" if profile == "qa" else "1.0.1"
    require(root.get(ANDROID + "versionCode") == "1142" and
            root.get(ANDROID + "versionName") == version, "expected " + version + " (1142)")
    require(sdk is not None and sdk.get(ANDROID + "minSdkVersion") == "30" and
            sdk.get(ANDROID + "targetSdkVersion") == "36", "expected min SDK 30 and target SDK 36")
    require(app is not None, "missing application")
    require(app.get(ANDROID + "label") == ("zRelay QA" if profile == "qa" else "zRelay"),
            "wrong label for " + profile)
    for flag in ["testOnly", "debuggable", "allowBackup", "usesCleartextTraffic"]:
        require(app.get(ANDROID + flag, "true" if flag in ("allowBackup", "usesCleartextTraffic") else "false")
                == "false", "unsafe application flag " + flag)
    service = next((s for s in app.findall("service")
                    if s.get(ANDROID + "name") in (".RelayService", "ai.twolab.relay.RelayService")), None)
    require(service is not None and service.get(ANDROID + "exported") == "false"
            and service.get(ANDROID + "foregroundServiceType") in
            ("connectedDevice", "0x00000010", "0x10", "16"), "check connectedDevice foreground service")
    permissions = {e.get(ANDROID + "name"): e for e in root.findall("uses-permission")}
    expected = {"INTERNET", "WAKE_LOCK", "REQUEST_IGNORE_BATTERY_OPTIMIZATIONS",
                "ACCESS_NETWORK_STATE", "ACCESS_WIFI_STATE",
                "CHANGE_WIFI_STATE", "NEARBY_WIFI_DEVICES", "ACCESS_COARSE_LOCATION",
                "ACCESS_FINE_LOCATION", "FOREGROUND_SERVICE", "FOREGROUND_SERVICE_CONNECTED_DEVICE",
                "POST_NOTIFICATIONS"}
    require(set(permissions) == {"android.permission." + name for name in expected}
            and len(root.findall("uses-permission")) == len(expected)
            and not root.findall("uses-permission-sdk-23"), "unexpected Android permission inventory")
    nearby = permissions["android.permission.NEARBY_WIFI_DEVICES"]
    require(nearby.get(ANDROID + "usesPermissionFlags") in ("neverForLocation","0x00010000","0x10000","65536"),
            "check Nearby Wi-Fi location flag")
    for name in ["ACCESS_FINE_LOCATION", "ACCESS_COARSE_LOCATION"]:
        p = permissions.get("android.permission." + name)
        require(p is not None and p.get(ANDROID + "maxSdkVersion") == "32",
                "check Wi-Fi location permission on Android 11 and 12 " + name)


def qa_manifest(path):
    # Keep the release package and classes intact, mark only the disposable manifest.
    ET.register_namespace("android", ANDROID[1:-1])
    doc = ET.parse(APP / "AndroidManifest.xml")
    doc.getroot().set(ANDROID + "versionName", "1.0.1-qa")
    doc.find("application").set(ANDROID + "label", "zRelay QA")
    with path.open("xb") as stream:
        doc.write(stream, encoding="utf-8", xml_declaration=True)
    manifest(path, "qa")


def policy(data, name, profile="release"):
    text = data.decode("utf-8")
    rows = [line.strip() for line in text.splitlines() if line.strip()]
    require(len(rows) >= 4 and all("·" in s for s in rows[1:3]), name + " incomplete policy")
    publisher, email = [s.split("·", 1)[1].strip() for s in rows[1:3]]
    require(publisher and email, name + " needs publisher and privacy contact")
    if profile == "qa" and email == "[TODO_PRIVACY_EMAIL]" and publisher == "[TODO_DEVELOPER_NAME]":
        return (publisher, email)
    require(not re.search(r"\b(TODO|TBD|FIXME|PLACEHOLDER)(?:_\w+)?\b", text, re.I),
            name + " needs publisher and privacy contact")
    require(re.fullmatch(r"[^\s@]+@[^\s@]+\.[^\s@]+", email), name + " needs a privacy contact email")
    domain = email.rsplit("@", 1)[1].lower().rstrip(".")
    require(not any(domain == suffix or domain.endswith("." + suffix)
                    for suffix in ("example", "invalid", "test", "localhost", "example.org", "example.com", "example.net")),
            name + " needs a real public email domain")
    return (publisher, email)


def source(profile="release"):
    require(profile in ("qa", "release"), "unknown profile")
    problems = []
    contacts = set()
    try:
        manifest(APP / "AndroidManifest.xml")
    except (ValueError, ET.ParseError, OSError) as e:
        problems.append(str(e))
    for name in ASSETS:
        path = APP / "assets" / name if name.startswith("privacy-") else Path(name)
        try:
            data = path.read_bytes()
            require(data, "empty " + str(path))
            if name.startswith("privacy-"):
                contacts.add(policy(data, name, profile))
        except (ValueError, OSError) as e:
            problems.append(str(e))
    if problems:
        raise ValueError("\nBLOCKED ".join(problems))
    require(len(contacts) == 1, "privacy publisher or email does not match")
    print("Source metadata and required assets OK for " + profile)


def elf(data, abi):
    # Read the ELF program headers directly, including those in the final bundle.
    kind, machine = ABIS[abi]
    require(data[:6] == b"\x7fELF" + bytes([kind, 1]) and
            struct.unpack_from("<HH", data, 16) == (3, machine), "wrong ELF type or ABI for " + abi)
    if kind == 2:
        start = struct.unpack_from("<Q", data, 32)[0]
        size, count = struct.unpack_from("<HH", data, 54)
        fmt = "<IIQQQQQQ"
    else:
        start = struct.unpack_from("<I", data, 28)[0]
        size, count = struct.unpack_from("<HH", data, 42)
        fmt = "<IIIIIIII"
    require(size == struct.calcsize(fmt), "bad ELF program header in " + abi)
    loads = 0
    for i in range(count):
        row = struct.unpack_from(fmt, data, start + size * i)
        if row[0] != 1:  # PT_LOAD
            continue
        offset, address = row[2:4] if kind == 2 else row[1:3]
        alignment = row[-1]
        require(alignment >= 16384 and not (alignment & (alignment - 1)) and
                (address - offset) % alignment == 0, "incompatible PT_LOAD in " + abi)
        loads += 1
    require(loads, "no PT_LOAD in " + abi)


def module(work):
    # AAPT2 places the protobuf manifest at the ZIP root. bundletool expects it in manifest/.
    with zipfile.ZipFile(work / "linked.zip") as linked, \
            zipfile.ZipFile(work / "base.zip", "x", zipfile.ZIP_DEFLATED) as out:
        out.writestr("manifest/AndroidManifest.xml", linked.read("AndroidManifest.xml"))
        out.writestr("resources.pb", linked.read("resources.pb"))
        for name in sorted(linked.namelist()):
            if name.startswith("res/") and not name.endswith("/"):
                out.writestr(name, linked.read(name))
        for name in ASSETS:
            out.writestr("assets/" + name, linked.read("assets/" + name))
        require((work / "dex/classes.dex").is_file(), "missing primary dex")
        for path in sorted((work / "dex").glob("classes*.dex")):
            out.write(path, "dex/" + path.name)
        for name, abi in LIBS.items():
            data = (work / name).read_bytes()
            elf(data, abi)
            out.writestr(name, data, compress_type=zipfile.ZIP_STORED)
    connect_assets.embed(work / "base.zip", Path("out"))
    (work / "bundle-config.json").write_text(json.dumps(CONFIG), encoding="utf-8")


def verify_assets(entries):
    assets = {n for n in entries if "assets" in n.split("/")[:-1] and not n.endswith("/")}
    expected = {"base/assets/" + a for a in ASSETS} | {"base/" + n for n in connect_assets.ENTRIES}
    require(assets == expected, "missing or unexpected assets in Play bundle")


def verify(path, xml, config, profile="release"):
    manifest(xml, profile)
    options = json.loads(config.read_text(encoding="utf-8"))
    require("assets/connect/*" in options["compression"]["uncompressedGlob"],
            "missing uncompressed Connect assets configuration")
    native = options["optimizations"]["uncompressNativeLibraries"]
    require(native.get("enabled") is True and native.get("alignment") == "PAGE_ALIGNMENT_16K",
            "bundle must request 16 KiB alignment for uncompressed JNI libraries")
    with zipfile.ZipFile(path) as bundle:
        entries = set(bundle.namelist())
        require(len(entries) == len(bundle.namelist()) and bundle.testzip() is None,
                "duplicate bundle entries or bad ZIP CRC")
        verify_assets(entries)
        connect_assets.verify_contents(bundle, prefix="base/")
        for name in ["BundleConfig.pb", "base/manifest/AndroidManifest.xml", "base/resources.pb",
                     "base/dex/classes.dex"] + ["base/assets/" + a for a in ASSETS]:
            require(bundle.getinfo(name).file_size, "empty bundle entry " + name)
        contacts = {policy(bundle.read("base/assets/" + name), name, profile)
                    for name in ("privacy-en.txt", "privacy-ko.txt")}
        require(len(contacts) == 1, "privacy publisher or email does not match")
        require({n for n in entries if n.endswith(".so")} == {"base/" + n for n in LIBS},
                "unexpected native library inventory")
        for name, abi in LIBS.items():
            elf(bundle.read("base/" + name), abi)
    print("Bundle checks OK · " + profile + " · ai.twolab.relay (1142) · SDK 30/36 · 4 ABIs · 16 KiB ELF and config")
    print("These checks do not authenticate any signature or test generated split APKs.")


if __name__ == "__main__":
    try:
        action = sys.argv[1]
        if action == "source":
            source(*sys.argv[2:])
        elif action == "verify":
            verify(*map(Path,sys.argv[2:5]), *sys.argv[5:])
        else:
            {"qa-manifest": qa_manifest, "module": module}[action](*map(Path, sys.argv[2:]))
    except (OSError, ValueError, ET.ParseError, KeyError, zipfile.BadZipFile, struct.error) as error:
        sys.exit(f"BLOCKED {error}")
