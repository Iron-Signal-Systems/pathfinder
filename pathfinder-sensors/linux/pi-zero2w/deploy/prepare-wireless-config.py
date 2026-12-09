#!/usr/bin/env python3
"""Derive an isolated wireless candidate from the site's existing V7 profile."""
import copy
import json
import os
from pathlib import Path
import stat
import sys

OLD = Path("/var/lib/pathfinder-pi-v7")
NEW = Path("/var/lib/pathfinder-pi-wireless")
SOCKET = "/run/pathfinder-pi-wireless/upload.sock"

def derive(producer, sender, template, hostname):
    p, s = copy.deepcopy(producer), copy.deepcopy(sender)
    for key in ("sensor_id", "root", "observation_schema", "min_free_bytes", "settlement_reserve_bytes"):
        if p.get(key) != s.get(key):
            raise ValueError("existing producer/sender disagreement: " + key)
    if p["sensor_id"] != hostname or p["observation_schema"] != "7" or p["root"] != str(OLD / "custody"):
        raise ValueError("expected existing V7 hostname and custody root")
    if set(p["lanes"]) != {"observations", "health"} or set(s["release_bytes"]) != set(p["lanes"]):
        raise ValueError("expected Pi V7 two-lane profile")
    for name, lane in p["lanes"].items():
        if s["release_bytes"][name] != lane["release_bytes"]:
            raise ValueError("existing release capacity disagreement")
    if s.get("egress_interface") != "wlan0":
        raise ValueError("expected tested wlan0 egress; review site configuration")
    p["root"] = s["root"] = str(NEW / "custody")
    p["interfaces"] = []
    p.pop("self_exclusions", None)
    p["upload_registration_socket"] = s["upload_registration_socket"] = SOCKET
    for name in ("dynamic_capture", "wifi", "bluetooth"):
        p[name] = copy.deepcopy(template[name])
    for name in ("wifi", "bluetooth_classic", "bluetooth_le"):
        p["lanes"][name] = copy.deepcopy(template["lanes"][name])
        s["release_bytes"][name] = p["lanes"][name]["release_bytes"]
    s["wireless_admission"] = True
    s["crl_checkpoint"] = str(NEW / "pki-state/receiver-crl.checkpoint.pem")
    return p, s

def read_regular(path, limit):
    path = Path(path)
    if not path.is_absolute() or path.resolve(strict=True) != path:
        raise ValueError("noncanonical input file")
    with path.open("rb") as f:
        info = os.fstat(f.fileno())
        if not stat.S_ISREG(info.st_mode) or info.st_uid != 0 or info.st_mode & 0o022 or info.st_size > limit:
            raise ValueError("unsafe input file")
        raw = f.read(limit + 1)
        if len(raw) != info.st_size or len(raw) > limit:
            raise ValueError("input changed")
        return raw

def write_new(path, raw):
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "wb") as f:
        f.write(raw)
        f.flush()
        os.fsync(f.fileno())

def main(stage):
    oldp = json.loads(read_regular(OLD / "config/producer.json", 256 << 10))
    olds = json.loads(read_regular(OLD / "config/sender.json", 256 << 10))
    template = json.loads(read_regular(stage / "config/producer-wireless.example.json", 256 << 10))
    p, s = derive(oldp, olds, template, os.uname().nodename)
    # Preserve the accepted CRL generation, not just the older bootstrap.
    checkpoint = Path(olds["crl_checkpoint"])
    if checkpoint.exists():
        write_new(stage / "pki-state/receiver-crl.checkpoint.pem", read_regular(checkpoint, 1 << 20))
    elif olds.get("crl_source_url"):
        raise ValueError("existing dynamic CRL checkpoint absent; review before staging")
    for name, obj in (("producer", p), ("sender", s)):
        write_new(stage / "config" / (name + ".json"), (json.dumps(obj, indent=2) + "\n").encode())
    print("PATHFINDER_WIRELESS_SITE_CONFIG_PREPARED existing_custody_unchanged=true")

if __name__ == "__main__":
    if len(sys.argv) != 2 or os.geteuid() != 0:
        raise SystemExit("root and private staging directory required")
    main(Path(sys.argv[1]))
