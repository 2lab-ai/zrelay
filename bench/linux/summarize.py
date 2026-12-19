"""Validate a matched comparison from bench/linux/run.sh and report process medians."""
from collections import Counter, defaultdict
from pathlib import Path
import re
from statistics import median
import sys


def require(condition, detail):
    if not condition:
        raise SystemExit(f"Invalid measurement: {detail}")


def summarize(paths):
    hashes = spec = None
    samples = defaultdict(list)
    counts = Counter()
    kernel = 0
    expected = {(kind, streams) for kind in ("Direct", "CONNECT") for streams in ("1", "2")}
    for path in paths:
        text = Path(path).read_text(encoding="utf-8")
        current = re.findall(r"^([0-9a-f]{64})  (.+)$", text, re.M)
        require(len(current) == 11 and (hashes is None or hashes == current), f"{path} source hashes")
        hashes = current
        order = re.findall(r"^Order ([AB]+)$", text, re.M)
        runs = re.split(r"^Run ", text, flags=re.M)[1:]
        require(len(order) == 1 and len(runs) == len(order[0]), f"{path} incomplete run")
        for n, (mode, run) in enumerate(zip(order[0], runs), 1):
            label = f"{path}, run {n}"
            require(run.splitlines()[0] == f"{n} · {mode}", label)
            require("Mbit/s per stream" not in run, label + " paced origin, use unrestricted runs for this summary")
            header = re.search(r"(\d+) MiB/stream, (\d+) warmups, (\d+) rounds\.", run)
            require(header and (spec is None or header.groups() == spec), label + " payload or rounds")
            spec = header.groups()
            require("PASS: every payload length and CRC32, total tunnel byte counts." in run,
                    label + " integrity checks")
            native = re.findall(r"^Kernel bytes (\d+), fallbacks (\d+)$", run, re.M)
            if mode == "B":
                require(len(native) == 1 and int(native[0][0]) > 0 and native[0][1] == "0",
                        label + " missing splice or nonzero fallbacks")
                kernel += int(native[0][0])
            else:
                require(not native, label + " unexpected splice")
            rows = re.findall(r"^(Direct|CONNECT)\s+([12])\s+([\d.]+) MiB/s\s+([\d.]+) ms$", run, re.M)
            require(len(rows) == 4 and {(r[0], r[1]) for r in rows} == expected, label + " measurements")
            for kind, streams, rate, latency in rows:
                samples[mode, kind, streams, "MiB/s"].append(float(rate))
                samples[mode, kind, streams, "ms to first byte"].append(float(latency))
            counts[mode] += 1
    require(counts["A"] == counts["B"] > 0, "supply equal numbers of Java and splice runs")
    mib, warmups, rounds = map(int, spec)
    processes = sum(counts.values())
    transfers = processes * (warmups + rounds) * 2 * (1 + 2)
    print(f"Linux loopback · A Java · B JNI splice · {processes} JVMs")
    print(f"{mib} MiB/stream, {warmups} warmups, {rounds} measured rounds per configuration")
    print(f"{transfers} verified transfers including direct controls and warmups")
    print(f"{kernel} bytes spliced with zero fallbacks")
    print("Median of JVM medians (range)")
    for kind in ("CONNECT", "Direct"):
        for streams in ("1", "2"):
            for metric in ("MiB/s", "ms to first byte"):
                a, b = (samples[mode, kind, streams, metric] for mode in "AB")
                change = f"{(median(b) / median(a) - 1) * 100:+.2f}%" if median(a) else "n/a"
                print(f"{kind} {streams} {metric} · A {median(a):.4f} ({min(a)}–{max(a)})  "
                      f"B {median(b):.4f} ({min(b)}–{max(b)})  delta {change}")


if __name__ == "__main__":
    if not sys.argv[1:]:
        sys.exit("Usage: python3 bench/linux/summarize.py LOG [LOG ...]")
    summarize(sys.argv[1:])
