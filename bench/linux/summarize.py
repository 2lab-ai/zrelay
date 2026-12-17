from pathlib import Path
from statistics import median
import re
from collections import defaultdict
import sys

paths = [Path(x) for x in sys.argv[1:]] or [Path('abba.log'),Path('baab.log')]
all_rows = []
native_batches = []
hashes = None
for path in paths:
    text = path.read_text()
    current_hashes = re.findall('^([0-9a-f]{64})  ', text, re.M)
    assert len(current_hashes)==13 and (hashes is None or current_hashes == hashes)
    hashes = current_hashes
    for run in text.split('Run ')[1:]:
        number, version, detail = run.splitlines()[0].split(' · ')
        assert version in ['A', 'B'] and '32 MiB/stream, 3 warmups, 9 rounds.' in run
        assert 'PASS: every payload length and CRC32, total tunnel byte counts.' in run
        if version=='B':
            k=re.search(r'Kernel bytes (\d+), fallbacks 0\n',run)
            assert k and int(k[1])>0
            native_batches.append(int(k[1]))
        measurements = re.findall(r'(Direct|CONNECT)\s+([12])\s+([\d.]+) MiB/s\s+([\d.]+) ms',run)
        assert len(measurements)==4
        all_rows.extend((version,kind,int(n),float(rate),float(ttfb)) for kind,n,rate,ttfb in measurements)
print('Linux x86_64 OpenJDK 21, Xmx96m. Loopback relay transport only.')
print('A: preview 6 / B: working + production JNI, C pump, host-only descriptor adapter.')
print('32 MiB per stream. Each JVM: 3 warmups, 9 measured rounds per path and stream count.')
print('Comparison of medians of per-JVM medians (not pooled raw timings).')
print(f'{len(all_rows)//4} JVMs, {len(all_rows)*18} CRC-valid payloads incl. warmups and direct controls.')
print(f'{sum(native_batches)} bytes kernel-spliced, zero fallbacks, active in all {len(native_batches)} B processes.')
for kind in ['CONNECT', 'Direct']:
    for s in (1,2):
        for i,metric in [(3,'MiB/s'),(4,'ms to first byte')]:
            a,b=([row[i] for row in all_rows if row[:3]==(v,kind,s)] for v in ['A','B'])
            assert len(a)==len(b)
            print(f'{kind} {s} {metric} · A {median(a):.4f} ({min(a)}–{max(a)})  B {median(b):.4f} ({min(b)}–{max(b)})  delta {(median(b)/median(a)-1)*100:+.2f}%')
