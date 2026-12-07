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
    body=unit.read_text()
    if "-v7-" in unit.name:
        assert "[Install]" in body and "WantedBy=multi-user.target" in body
        assert "Restart=on-failure" in body and "RestartSec=10s" in body
    else:
        assert "[Install]" not in body.replace("# Candidate static unit: intentionally no Install section.","")
assert "--candidate-local-only" in (p/"pathfinder-pi-v7-sensor.service").read_text()
s7=json.loads((p/"sender-v7.example.json").read_text())
for k in ("sensor_id","root","min_free_bytes","settlement_reserve_bytes","observation_schema"):
    assert v7[k]==s7[k], k
assert s7["egress_interface"]=="wlan0" and s7["bulk_bytes"]==256<<20
assert set(s7["release_bytes"])==set(v7["lanes"])
for n,l in v7["lanes"].items():
    assert l["release_bytes"]==s7["release_bytes"][n]
    assert s7["bulk_bytes"]>=l["batch_safety_bytes"]+(4<<20)+12
unit7=(p/"pathfinder-pi-v7-sender.service").read_text()
assert "--enable-v7-bulk" in unit7 and "--producer-config" in unit7
assert "Conflicts=pathfinder-pi-v6-sensor.service" in unit7
print("PI PROFILE STATIC PASS")
