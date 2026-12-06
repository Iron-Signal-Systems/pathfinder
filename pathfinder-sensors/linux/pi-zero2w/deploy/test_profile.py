#!/usr/bin/env python3
"""Static profile agreement; does not claim runtime acceptance."""
import json
from pathlib import Path
p=Path(__file__).parent
v6=json.loads((p/"producer-v6.example.json").read_text())
v7=json.loads((p/"producer-v7.example.json").read_text())
s=json.loads((p/"sender-v6.example.json").read_text())
for k in ("sensor_id","root","min_free_bytes","settlement_reserve_bytes"):
    assert v6[k]==s[k], k
assert v6["root"]!=v7["root"]
assert v6["observation_schema"]=="6" and v7["observation_schema"]=="7"
assert set(v6["lanes"])==set(v7["lanes"])==set(s["release_bytes"])=={"observations","health"}
assert v6["interfaces"]==v7["interfaces"]==["eth0"]
assert s["egress_interface"]=="wlan0"
for n,l in v6["lanes"].items():
    assert l["release_bytes"]==s["release_bytes"][n]
    assert l["release_bytes"]>=l["batch_safety_bytes"]+16388
    assert s["bulk_bytes"]>=l["batch_safety_bytes"]+(4<<20)+12
    assert l["link_releases"] and not l["pipeline_releases"]
assert s["pool_bytes"]>=s["bulk_bytes"]+(4<<20)
for unit in p.glob("*.service"):
    assert "[Install]" not in unit.read_text().replace("# Candidate static unit: intentionally no Install section.","")
assert "--candidate-local-only" in (p/"pathfinder-pi-v7-sensor.service").read_text()
assert not (p/"pathfinder-pi-v7-sender.service").exists()
print("PI PROFILE STATIC PASS")
