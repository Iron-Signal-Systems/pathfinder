#!/usr/bin/env python3
"""Validate latest sender snapshot from the specified service invocation."""
import datetime as dt
import json
import sys

def drained(snapshot, streams, after, final=False):
    try:
        stamp = dt.datetime.fromisoformat(snapshot["observed_at"].replace("Z", "+00:00"))
        if stamp < after or not snapshot["snapshot_complete"] or (final and not snapshot["final"]):
            return False
        lanes = snapshot["lanes"]
        if len(lanes) != len(streams) or {l["stream"] for l in lanes} != set(streams):
            return False
        for lane in lanes:
            if any(lane[key] != 0 for key in ("release_batches","release_bytes","pending_batches","pending_records","pending_encoded_bytes")):
                return False
        pool = snapshot["containers"]
        return all(pool[key] == 0 for key in ("pending","acks","wire_bytes","logical_bytes","reserved_bytes"))
    except (KeyError, TypeError, ValueError, AttributeError):
        return False

def latest(lines):
    result = None
    for line in lines:
        try:
            value = json.loads(line)
            if isinstance(value,dict) and "lanes" in value and "observed_at" in value:
                result = value
        except (ValueError, TypeError):
            pass
    return result

if __name__ == "__main__":
    after = dt.datetime.fromisoformat(sys.argv[1].replace("Z","+00:00"))
    sys.exit(0 if drained(latest(sys.stdin), sys.argv[2].split(","), after, len(sys.argv)==4 and sys.argv[3]=="final") else 1)
