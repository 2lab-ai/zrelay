"""nets.py OLD NEW: networks where only the new version has a line above 170 ms or uses less than 60 percent."""
import collections
import sys


def load(path):
    rows = collections.OrderedDict()
    for line in open(path):
        group, cell, middle, share = line.rstrip('\n').split('|')
        rows[group, cell] = int(middle), int(share)
    return rows


old, new = map(load, sys.argv[1:])
assert old.keys() == new.keys()
groups = collections.OrderedDict()
for key in old:
    groups.setdefault(key[0], []).append(key)
long, low, worse = 170, 60, []
for group, keys in groups.items():
    def count(rows, bad): return sum(bad(rows[k]) for k in keys)
    bad = [k for k in keys if new[k][0] > long >= old[k][0] or new[k][1] < low <= old[k][1]]
    worse += bad
    print(f'{group:38s} {len(keys):4d} networks | long line {count(old, lambda r: r[0] > long):4d} -> {count(new, lambda r: r[0] > long):4d}'
          f' | below 60 % {count(old, lambda r: r[1] < low):4d} -> {count(new, lambda r: r[1] < low):4d} | worse {len(bad)}')
print('networks', len(old), 'worse', len(worse))
for key in worse[:40]:
    print('  ', *key, 'old', old[key], 'new', new[key])
