"""windows.py OLD NEW [points] [bad|good|all] [rows]: the same networks and seeds with two versions."""
import sys, collections, statistics as st
def load(p):
    d = collections.OrderedDict()
    for l in open(p):
        l = l.rstrip('\n')
        if '|' not in l: continue
        f = l.split('|'); d.setdefault(f[0], {})[int(f[1])] = [[float(x) for x in w.split(',')] for w in f[2:]]
    return d
a, b = load(sys.argv[1]), load(sys.argv[2])
assert a.keys() == b.keys(), (len(a), len(b))
thr = float(sys.argv[3]) if len(sys.argv) > 3 else 3
rows = []; same = 0; differ = 0
for k in a:
    seeds = sorted(a[k]); assert seeds == sorted(b[k])
    if all(a[k][s] == b[k][s] for s in seeds): same += 1; continue
    differ += 1
    nw = len(a[k][seeds[0]])
    for w in range(nw):
        va = [a[k][s][w] for s in seeds]; vb = [b[k][s][w] for s in seeds]
        if va[0][0] < 0: continue
        def col(v, i): return [x[i] for x in v]
        sa, sb = col(va, 0), col(vb, 0); ma, mb = col(va, 1), col(vb, 1); fa, fb = col(va, 4), col(vb, 4); pa, pb = col(va, 2), col(vb, 2)
        d_share = st.mean(sb) - st.mean(sa); d_f100 = st.mean(fb) - st.mean(fa); d_med = st.median(mb) - st.median(ma)
        worse_share = sum(1 for x, y in zip(sa, sb) if y < x - 5); better_share = sum(1 for x, y in zip(sa, sb) if y > x + 5)
        worse_line = sum(1 for x, y in zip(fa, fb) if y > x + 5); better_line = sum(1 for x, y in zip(fa, fb) if y < x - 5)
        rows.append((k, w, d_share, d_f100, d_med, min(sa), min(sb), st.mean(sa), st.mean(sb), st.mean(fa), st.mean(fb), max(fa), max(fb), st.median(ma), st.median(mb), max(ma), max(mb), worse_share, better_share, worse_line, better_line, len(seeds), st.mean(pa), st.mean(pb)))
print(f'cells {len(a)}: identical on all seeds {same}, different {differ}')
bad = [r for r in rows if r[2] < -thr or r[3] > thr or r[6] < r[5] - 8 or r[12] > r[11] + 15]
good = [r for r in rows if r[2] > thr or r[3] < -thr]
print(f'windows where the second version is worse (mean share -{thr} pts, or mean line time +{thr} pts, or worst seed clearly worse): {len(bad)}; better: {len(good)}')
def show(r): return f'{r[0]} w{r[1]}: share mean {r[7]:.1f}->{r[8]:.1f} worst {r[5]:.0f}->{r[6]:.0f} | line>100ms %time mean {r[9]:.1f}->{r[10]:.1f} worst {r[11]:.0f}->{r[12]:.0f} | median ms {r[13]:.0f}->{r[14]:.0f} worst {r[15]:.0f}->{r[16]:.0f} | p90 mean {r[22]:.0f}->{r[23]:.0f} | seeds share worse/better {r[17]}/{r[18]} line worse/better {r[19]}/{r[20]} of {r[21]}'
mode = sys.argv[4] if len(sys.argv) > 4 else 'bad'
for r in sorted(bad if mode == 'bad' else good if mode == 'good' else rows, key=lambda r: (r[2] - r[3]))[:int(sys.argv[5]) if len(sys.argv) > 5 else 60]: print('  ' + show(r))
