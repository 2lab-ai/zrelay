#!/usr/bin/env bash
# Compares UploadPace of an older commit with the working tree on emulated networks.
#   bash bench/pace/compare.sh COMMIT            1358 networks, a table of what got worse
#   bash bench/pace/compare.sh COMMIT A B C ...  families with 30 runs each (SEEDS=30), see Families.java.txt
#   bash bench/pace/compare.sh COMMIT T -Dfam=F  one run as a timeline, both versions
set -euo pipefail
cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.."
old=${1:?commit}; shift
pace=app/src/main/java/ai/twolab/relay/UploadPace.java
work=$(mktemp -d); trap 'rm -rf -- "$work"' EXIT
mkdir -p "$work/old" "$work/new"
git show "$old:$pace" > "$work/old/UploadPace.java"; cp "$pace" "$work/new/"
for v in old new; do
  for kind in Nets Families; do
    python3 - "$kind" "$work/$v" <<'P'
import sys
kind, out = sys.argv[1:]
t = open('tests/UploadPaceTest.java').read()
b = t[:t.index('    public static void main')].replace('UploadPaceTest', kind).replace('private static final class Cell', 'static final class Cell')
if kind == 'Families':
    b = b[:b.index('    // The worst value of each case.')]
    b += '    static void note(String what, long middle, long most, int share, int half, int tenth, int least) {}\n'
open(f'{out}/{kind}.java', 'w').write(b + open(f'bench/pace/{kind}.java.txt').read() + '}\n')
P
  done
  javac -nowarn --release 8 -Xlint:-options -encoding UTF-8 -d "$work/$v/o" "$work/$v"/*.java
done
if [[ ${1:-} == T ]]; then
  shift
  for v in old new; do echo "== $v"; java "$@" -cp "$work/$v/o" ai.twolab.relay.Families T; done
elif [[ $# -gt 0 ]]; then
  for family; do
    for v in old new; do java -Dseeds="${SEEDS:-30}" -Donly="${ONLY:-}" -cp "$work/$v/o" ai.twolab.relay.Families "$family" > "$work/$family-$v"; done
    echo "== $family"; python3 bench/pace/windows.py "$work/$family-old" "$work/$family-new" "${POINTS:-1}" bad 10
  done
else
  for v in old new; do java -cp "$work/$v/o" ai.twolab.relay.Nets > "$work/$v.txt"; done
  python3 bench/pace/nets.py "$work/old.txt" "$work/new.txt"
fi
