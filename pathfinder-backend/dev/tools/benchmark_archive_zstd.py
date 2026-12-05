#!/usr/bin/env python3
"""Read-only READY compression comparison; private scratch, no service changes."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import tempfile
import time

p = argparse.ArgumentParser(description=__doc__)
p.add_argument("--ready", required=True, type=Path)
p.add_argument("--scratch", required=True, type=Path)
p.add_argument("--wait-seconds", type=int, default=330)
p.add_argument("--levels", nargs="+", type=int, default=[3, 5, 8])
p.add_argument("--records-per-second", type=float, default=1367)
p.add_argument("--zstd", default=shutil.which("zstd"))
a = p.parse_args()
if not a.zstd or not os.path.isabs(a.zstd):
    p.error("absolute installed zstd path required")
if not a.ready.is_dir() or not a.scratch.is_dir():
    p.error("existing READY and scratch directories required")
if a.scratch.resolve().is_relative_to(a.ready.resolve()) or a.ready.resolve().is_relative_to(a.scratch.resolve()):
    p.error("scratch must be separate from custody")
if not 0 <= a.wait_seconds <= 900 or not 0 < a.records_per_second < 10000000:
    p.error("invalid wait or rate")
if any(not 1 <= x <= 22 for x in a.levels) or len(set(a.levels)) != len(a.levels) or 3 not in a.levels:
    p.error("unique levels 1..22, including baseline 3, required")
os.umask(0o077)
print(subprocess.check_output([a.zstd, "--version"], text=True).strip(), flush=True)
print("Waiting for a naturally arriving observations READY original; no services changed.", flush=True)
def digest(path):
    h = hashlib.sha256()
    size = count = 0
    last = b""
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            size += len(chunk)
            count += chunk.count(b"\n")
            last = chunk[-1:]
            h.update(chunk)
    return size, count, last, h.hexdigest()

def open_regular(path):
    fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    f = os.fdopen(fd, "rb")
    if not stat.S_ISREG(os.fstat(fd).st_mode):
        f.close()
        raise ValueError("not regular")
    return f

with tempfile.TemporaryDirectory(prefix="pathfinder-zstd-", dir=a.scratch) as d:
    root = Path(d)
    sample = root / "original.ndjson"
    deadline = time.monotonic() + a.wait_seconds
    while True:
        found = False
        for receipt in a.ready.glob("*.ready.json"):
            key = receipt.name.removesuffix(".ready.json")
            if not re.fullmatch("[0-9a-f]{64}", key):
                continue
            try:
                with open_regular(receipt) as f:
                    data = json.loads(f.read(65537))
                if data["format"] != "pathfinder-receiver-ready-v1" or data["stream"] != "observations":
                    continue
                n = data["payload_bytes"]
                if not isinstance(n, int) or not 0 < n <= 1 << 30:
                    continue
                if shutil.disk_usage(root).free < 4*n + (64 << 20):
                    raise SystemExit("Insufficient private scratch capacity")
                with open_regular(a.ready / (key + ".ndjson")) as f:
                    if os.fstat(f.fileno()).st_size != n:
                        continue
                    # Open descriptor remains valid if receiver retires the name.
                    with sample.open("wb") as dst:
                        remaining = n + 1
                        while remaining:
                            b = f.read(min(1 << 20, remaining))
                            if not b:
                                break
                            dst.write(b)
                            remaining -= len(b)
                expected = (n, data["record_count"], b"\n", data["sha256"])
                if digest(sample) != expected:
                    raise SystemExit("Copied original does not match READY receipt; aborting")
                found = True
                break
            except FileNotFoundError:
                continue
        if found:
            break
        if time.monotonic() >= deadline:
            raise SystemExit("No observations original captured; retry during natural rollover")
        time.sleep(1)
    print("original_bytes=%d records=%d sha256=%s" % (expected[0], expected[1], expected[3]), flush=True)
    results = {}
    for level in a.levels:
        out = root / "encoded.zst"
        restored = root / "restored.ndjson"
        args = [a.zstd, "-q", "-c", "-T1", "--check"]
        if level > 19:
            args.append("--ultra")
        args.append("-" + str(level))
        def timed(cmd, src, dst):
            # FreeBSD /usr/bin/time -l reports elapsed, user/system and peak RSS.
            start = time.monotonic()
            with src.open("rb") as inf, dst.open("wb") as outf:
                run = subprocess.run(["/usr/bin/time", "-l", *cmd], stdin=inf, stdout=outf,
                                     stderr=subprocess.PIPE, text=True, check=True)
            rss = re.search(r"(?m)^\s*(\d+)\s+maximum resident set size", run.stderr)
            if not rss:
                raise SystemExit("FreeBSD time -l RSS unavailable")
            return time.monotonic()-start, int(rss.group(1))/1024
        enc_s, enc_mib = timed(args, sample, out)
        dec_s, dec_mib = timed([a.zstd, "-q", "-d", "-c", "-M128MB"], out, restored)
        if digest(restored) != expected:
            raise SystemExit("Restoration failed integrity check")
        size = out.stat().st_size
        projected = size / expected[1] * a.records_per_second * 86400 * 30 / (1 << 30)
        results[level] = (size, projected, enc_s, enc_mib, dec_s, dec_mib)
        out.unlink()
        restored.unlink()
    baseline = results[3][1]
    print("level encoded_bytes 30day_GiB saved_vs3_GiB enc_s enc_RSS_MiB dec_s dec_RSS_MiB integrity")
    for level, (size, projected, enc_s, enc_mib, dec_s, dec_mib) in results.items():
        print(f"{level:5d} {size:13d} {projected:9.2f} {baseline-projected:13.2f} {enc_s:7.3f} {enc_mib:11.2f} {dec_s:7.3f} {dec_mib:11.2f} PASS")
    print("Projection assumes constant record rate and sample compressibility; no archive acceptance or retirement.")
