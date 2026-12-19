"""Read-only zRelay Play disclosure inventory. Standard library, no subprocesses."""
import argparse
import hashlib
import re
import struct
from pathlib import Path
from zipfile import ZipFile

PERMISSIONS = set("""
ACCESS_COARSE_LOCATION ACCESS_FINE_LOCATION ACCESS_NETWORK_STATE ACCESS_WIFI_STATE
CHANGE_WIFI_STATE FOREGROUND_SERVICE FOREGROUND_SERVICE_CONNECTED_DEVICE INTERNET
NEARBY_WIFI_DEVICES POST_NOTIFICATIONS REQUEST_IGNORE_BATTERY_OPTIMIZATIONS WAKE_LOCK
""".split())
URI = re.compile(rb'https?://([a-zA-Z0-9._-]+)')
PLACEHOLDER = re.compile(r'\b(?:TODO|TBD|FIXME|PLACEHOLDER)(?:_\w+)?\b', re.I)


def check(condition, message):
    if not condition:
        raise ValueError(message)


def dex_inventory(d):
    check(d.startswith(b'dex\n') and len(d) >= 112, 'Unknown DEX format')
    word = lambda i: struct.unpack_from('<I', d, i)[0]
    n_strings, string_off = word(56), word(60)
    n_types, types_off = word(64), word(68)
    n_classes, classes_off = word(96), word(100)
    check(all(0 < n <= len(d) // size and off + n * size <= len(d) for n, off, size in (
        (n_strings, string_off, 4), (n_types, types_off, 4), (n_classes, classes_off, 32)
    )), 'Out-of-range DEX table')
    def string(i):
        check(i < n_strings, 'Out-of-range string')
        pos = word(string_off + i*4)
        for _ in range(5):
            pos += 1
            if d[pos-1] < 128:
                return d[pos:d.index(0, pos)]
        raise ValueError('Invalid string length')
    for i in range(n_classes):
        t = word(classes_off + i*32)
        check(t < n_types, 'Out-of-range type')
        name = string(word(types_off + t*4))
        check(name.startswith(b'Lai/twolab/relay/'), 'Review a class outside the first-party namespace')
    hosts = {host.lower() for i in range(n_strings) for host in URI.findall(string(i))}
    return n_classes, hosts


def verify(file, source, qa):
    print('Profile', 'QA' if qa else 'release')
    print('SHA256', hashlib.sha256(file.read_bytes()).hexdigest())
    with ZipFile(file) as z:
        files = z.namelist()
        check(len(files) == len(set(files)), 'Duplicate AAB member')
        check(sum(x.file_size for x in z.infolist()) < 100*1024*1024, 'Review oversized input')
        check(z.testzip() is None, 'Damaged ZIP member')
        manifest = z.read('base/manifest/AndroidManifest.xml')
        permissions = {m.decode() for m in re.findall(rb'android\.permission\.([A-Z0-9_]+)', manifest)}
        check(permissions == PERMISSIONS, 'Permission review needed '+str(sorted(permissions ^ PERMISSIONS)))
        check(b'ai.twolab.relay' in manifest and b'connectedDevice' in manifest, 'Review package and FGS')
        check((b'zRelay QA' in manifest) == qa, 'Wrong profile label')
        print('Manifest markers', len(permissions), 'permissions and connectedDevice')
        dexes = [f for f in files if f.endswith('.dex')]
        check(dexes == ['base/dex/classes.dex'], 'Review DEX set')
        count, hosts = dex_inventory(z.read(dexes[0]))
        libs = [f for f in files if f.endswith('.so')]
        check(set(libs) == {'base/lib/'+a+'/libzrelay.so' for a in
                ('arm64-v8a','armeabi-v7a','x86','x86_64')}, 'Review native modules')
        for f in libs:
            payload = re.sub(rb'clang version [0-9.]+ \(https://android\.googlesource\.com/toolchain/llvm-project [0-9a-f]{40}\)', b'', z.read(f))
            hosts.update(h.lower() for h in URI.findall(payload))
        check(hosts <= {b'example.com'}, 'Review new literal URL hosts')
        print('DEX', count, 'defined classes under ai.twolab.relay,', len(libs), 'native modules')
        print('Literal HTTP(S) hosts in DEX strings and native files excluding Clang provenance', sorted(x.decode() for x in hosts))
        contacts = []
        for lang in ('en','ko'):
            name = 'privacy-'+lang+'.txt'
            raw = z.read('base/assets/'+name)
            if source:
                check(raw == (source/'app/src/main/assets'/name).read_bytes(), 'Policy differs from source '+lang)
            data = raw.decode('utf-8')
            fields = [s.split('·',1)[-1].strip() for s in data.splitlines() if '·' in s][:2]
            check(len(fields) == 2 and all(fields), 'Missing policy contacts '+lang)
            contacts.append(fields)
            draft = bool(PLACEHOLDER.search(data))
            if not qa:
                check(not draft and re.fullmatch(r'[^@\s]+@[^@\s]+\.[^@\s]+',fields[1]),
                      'Unresolved policy '+lang)
            print(lang, 'draft markers', draft, 'SHA256', hashlib.sha256(raw).hexdigest())
        check(contacts[0] == contacts[1], 'Contacts differ across languages')
        print('Policy contacts identical across languages. Source compared', bool(source))
    print('PASS static inventory only. No verification of ownership, runtime traffic, signature or Play status.')


if __name__ == '__main__':
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('bundle', type=Path)
    ap.add_argument('--source', type=Path, help='Repository root for byte comparison of the policy files')
    ap.add_argument('--qa', action='store_true', help='Check a QA artifact, allowing draft fields')
    a = ap.parse_args()
    try:
        verify(a.bundle, a.source, a.qa)
    except (ValueError, IndexError, KeyError, OSError, struct.error) as e:
        ap.exit(1, 'CHECK FAILED  '+str(e)+'\n')
