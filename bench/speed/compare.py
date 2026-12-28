"""compare.py LOG...: old against new from the logs of run.sh, one log for each computer.

p is the probability that a difference like this one comes by chance. The runs
of each computer are only mixed with each other.
"""
import collections
import random
import re
import statistics as st
import sys

random.seed(1)
LIVE = re.compile(r'R (old|new) (up|down) (\d+) ms (\d) conn ([\d.]+) MB/s .*?echo ([\d.]+)')
SMALL = re.compile(r'R (old|new) (\w+) ([\d.]+)$')
logs = []
for path in sys.argv[1:]:
    runs = collections.defaultdict(list)
    for line in open(path, errors='replace'):
        line = re.sub(r'^\S+Z ', '', line.rstrip('\n'))
        if m := LIVE.match(line):
            cell = f'{m[2]:4s} {int(m[3]):3d} ms, {m[4]} at once'
            runs[cell, 'MB/s', m[1]].append(float(m[5]))
            runs[cell, 'small message, ms', m[1]].append(float(m[6]))
        elif m := SMALL.match(line):
            runs[m[2], 'MB/s', m[1]].append(float(m[3]))
        elif line.startswith(('FAIL', 'C ')):
            print(path, line)
    logs.append(runs)


def gain(pairs):
    return sum(len(a) * (st.mean(b) - st.mean(a)) for a, b in pairs) / sum(len(a) for a, _ in pairs)


for cell, unit in sorted({key[:2] for runs in logs for key in runs}):
    pairs = [(runs[cell, unit, 'old'], runs[cell, unit, 'new']) for runs in logs]
    pairs = [(a, b) for a, b in pairs if a and b]
    seen, more = gain(pairs), 0
    for _ in range(3000):
        mixed = []
        for a, b in pairs:
            both = random.sample(a + b, len(a) + len(b))
            mixed.append((both[:len(a)], both[len(a):]))
        more += abs(gain(mixed)) >= abs(seen)
    old, new = (sum((pair[i] for pair in pairs), []) for i in (0, 1))
    print(f'{cell:22s} {unit:18s} {st.mean(old):7.1f} -> {st.mean(new):7.1f}  p {more / 3000:.3f}  runs {len(old)} and {len(new)}')
