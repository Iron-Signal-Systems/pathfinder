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

w=json.loads((p/"producer-wireless.example.json").read_text())
ws=json.loads((p/"sender-wireless.example.json").read_text())
assert w["root"] not in (v6["root"],v7["root"])
for k in ("sensor_id","root","min_free_bytes","settlement_reserve_bytes","observation_schema","upload_registration_socket"):
    assert w[k]==ws[k],k
assert ws["wireless_admission"] is True and w["interfaces"]==[] and w["dynamic_capture"]["max_workers"]==8
assert set(w["lanes"])==set(ws["release_bytes"])=={"observations","health","wifi","bluetooth_classic","bluetooth_le"}
for n,l in w["lanes"].items():
    assert l["release_bytes"]==ws["release_bytes"][n]
    assert l["release_bytes"]>=l["batch_safety_bytes"]+16388
    assert ws["bulk_bytes"]>=l["batch_safety_bytes"]+(4<<20)+12
    assert l["link_releases"] and not l["pipeline_releases"]
sensor=(p/"pathfinder-pi-wireless-sensor.service").read_text()
sender=(p/"pathfinder-pi-wireless-sender.service").read_text()
assert "AF_BLUETOOTH" in sensor and "RuntimeDirectoryMode=0700" in sensor
assert "--enable-wireless-bulk" in sensor and "--enable-wireless-bulk" in sender
assert "Conflicts=pathfinder-pi-v6-sensor.service pathfinder-pi-v7-sensor.service" in sensor
assert "Conflicts=pathfinder-pi-v6-sender.service pathfinder-pi-v7-sender.service" in sender
assert ws["crl_checkpoint"]!=s7["crl_checkpoint"]
print("PI WIRELESS PROFILE STATIC PASS")

# Derivation keeps site-specific PKI and operating limits, without touching V7.
import importlib.util
spec=importlib.util.spec_from_file_location("prepare_wireless",p/"prepare-wireless-config.py")
mod=importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)
import copy
oldp=copy.deepcopy(v7)
olds=copy.deepcopy(s7)
oldp["sensor_id"]=olds["sensor_id"]="pi-zero2"
oldp["self_exclusions"]=[{"interface":"eth0"}]
olds["endpoint"]="https://actual-receiver.example:9443/v1/sensor/batches"
olds["crl_source_url"]="https://actual-pki.example/crl"
oldp_before=copy.deepcopy(oldp)
olds_before=copy.deepcopy(olds)
derived,derived_sender=mod.derive(oldp,olds,w,"pi-zero2")
assert oldp==oldp_before and olds==olds_before
assert derived["root"]==derived_sender["root"]==w["root"]
assert derived["interfaces"]==[] and "self_exclusions" not in derived
assert derived["lanes"]["observations"]==oldp["lanes"]["observations"]
assert derived["lanes"]["health"]==oldp["lanes"]["health"]
assert derived_sender["endpoint"]==olds["endpoint"]
assert derived_sender["crl_source_url"]==olds["crl_source_url"]
assert derived_sender["pool_bytes"]==olds["pool_bytes"]
assert derived_sender["crl_checkpoint"]!=olds["crl_checkpoint"]
assert "wait-wireless-ready.sh" in sender and "--check-config" in sender
for bad in ("sensor_id","root","min_free_bytes"):
    wrong=copy.deepcopy(olds)
    wrong[bad]="invalid"
    try: mod.derive(oldp,wrong,w,"pi-zero2")
    except ValueError: pass
    else: raise AssertionError("site mismatch accepted")
print("PI WIRELESS SITE DERIVATION PASS")

spec=importlib.util.spec_from_file_location("wireless_drain",p/"wireless-drain.py")
drain=importlib.util.module_from_spec(spec)
spec.loader.exec_module(drain)
import datetime as dt
after=dt.datetime(2026,12,8,tzinfo=dt.timezone.utc)
lane=dict(stream="observations", release_batches=0,release_bytes=0,pending_batches=0,pending_records=0,pending_encoded_bytes=0)
snapshot=dict(observed_at="2026-12-08T00:00:01Z", snapshot_complete=True, final=False, lanes=[lane,dict(lane,stream="health")],containers=dict(pending=0,acks=0,wire_bytes=0,logical_bytes=0,reserved_bytes=0))
assert drain.drained(snapshot,["observations","health"],after)
assert not drain.drained(snapshot,["observations","health"],after,True)
for field in ("release_batches","pending_records"):
    bad=copy.deepcopy(snapshot)
    bad["lanes"][0][field]=1
    assert not drain.drained(bad,["observations","health"],after)
bad=copy.deepcopy(snapshot)
bad["containers"]["acks"]=1
assert not drain.drained(bad,["observations","health"],after)
assert not drain.drained(snapshot,["wifi","bluetooth"],after)
assert not drain.drained(snapshot,["observations","health"],after+dt.timedelta(seconds=2))
assert drain.latest(["not json",json.dumps(snapshot)])==snapshot
print("PI WIRELESS CUTOVER DRAIN PASS")

archive=(p/"archive-inactive-candidate.sh").read_text()
assert 'custody_deleted=false' in archive and 'ExecMainStartTimestampMonotonic' in archive
assert 'find "$root/custody" -mindepth 1' in archive
assert 'rm -rf' not in archive
cutover=(p/"cutover-wireless.sh").read_text()
assert cutover.index('cmp "$root/CONTRACT-INFO" "$gate"') < cutover.index('systemctl stop "$os"')
print("PI WIRELESS REPLACEMENT AND BACKEND GATE STATIC PASS")
