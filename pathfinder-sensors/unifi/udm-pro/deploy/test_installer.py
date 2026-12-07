#!/usr/bin/env python3
"""Exercise production installer shell logic in disposable namespaces.

No real systemctl, service registration, capture, network or data mount.
Only the target/owner/TTY boundary and fixed path literals are substituted
in a test-only copy. The real installer exposes no test bypass.
"""
import hashlib
import json
import os
from pathlib import Path
import shlex
import subprocess
import tempfile
import unittest

HERE = Path(__file__).resolve().parent
SENSOR = "pathfinder-managed-sensor.service"
SENDER = "pathfinder-managed-sender.service"

def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()

class InstallerTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.base = Path(self.temp.name).resolve()
        self.root = self.base / "managed"
        self.units = self.base / "units"
        self.package = self.base / "package"
        self.mock = self.base / "mock"
        self.state = self.base / "state"
        for d in (self.root, self.units, self.package, self.mock, self.state):
            d.mkdir(mode=0o700)
        for d in ("bin", "config", "pki", "pki-state", "custody"):
            (self.root / d).mkdir(mode=0o700)
        for d in ("bin", "config", "units"):
            (self.package / d).mkdir(mode=0o700)
        self.sentinel = self.root / "custody/evidence"
        self.sentinel.write_bytes(b"immutable evidence")
        self.legacy = self.units / "legacy.service"
        self.legacy.write_bytes(b"legacy must survive")
        self.log = self.base / "calls"
        self.env = dict(os.environ, PATH=str(self.mock)+":"+os.environ["PATH"],
                        MOCK_UNITS=str(self.units), MOCK_STATE=str(self.state),
                        MOCK_LOG=str(self.log), MOCK_FAIL="")
        for name in ("pathfinder-sensor", "pathfinder-sender"):
            data = b'#!/bin/sh\nexit 0\n'
            for parent in (self.root, self.package):
                f = parent / "bin" / name
                f.write_bytes(data)
                f.chmod(0o700)
        for name in ("producer", "sender"):
            (self.root / "config" / (name+".json")).write_text("{}")
            (self.root / "config" / (name+".json")).chmod(0o600)
            (self.package / "config" / (name+".example.json")).write_text("{}")
        (self.package / "BUILD-INFO").write_text("TARGET=linux/arm64\n")
        (self.package / "INSTALL.md").write_text("fixture")
        (self.package / "install-services.sh").write_bytes((HERE/"install-services.sh").read_bytes())
        (self.package / "discover-target.sh").write_bytes((HERE/"discover-target.sh").read_bytes())
        for name in (SENSOR,SENDER):
            (self.package / "units" / name).write_bytes((HERE/name).read_bytes())
        self.reseal()
        script = (HERE/"install-services.sh").read_text()
        replacements = {
            '[ "$(id -u)" -eq 0 ] || fail "root required"': ': # isolated fixture owner',
            '[ "$(uname -s)" = Linux ] && [ "$(uname -m)" = aarch64 ] || fail "Linux ARM64 target required"': ': # isolated target fixture',
            '[ "$(cat /proc/1/comm)" = systemd ] || fail "systemd is not PID 1"': ': # mock systemctl only',
            'root=/data/pathfinder-managed': 'root='+shlex.quote(str(self.root)),
            'unitdir=/etc/systemd/system': 'unitdir='+shlex.quote(str(self.units)),
            '0:700': str(os.getuid())+':700',
            '0:600': str(os.getuid())+':600',
            '0:644': str(os.getuid())+':644',
            'install -o root -g root -m 0644': 'install -m 0644',
            ' </dev/tty': '',
        }
        for old,new in replacements.items():
            if old not in script:
                raise AssertionError("installer test substitution drift: "+old)
            script = script.replace(old,new)
        self.script = self.base/"installer-fixture.sh"
        self.script.write_text(script)
        self.stub("systemd-analyze", '#!/bin/sh\nexit 0\n')
        self.stub("findmnt", '#!/bin/sh\n[ "$MOCK_FAIL" != mount ] || exit 1\nprintf "/data\\n"\n')
        self.stub("ln", """#!/bin/sh
case "$*" in *pathfinder-managed-sender.service) [ "$MOCK_FAIL" != link ] || exit 1;; */release/published) [ "$MOCK_FAIL" != probe_link ] || exit 1;; esac
exec /usr/bin/ln "$@"
""")
        self.stub("systemctl", """#!/bin/sh
set -eu
printf '%s\\n' "$*" >> "$MOCK_LOG"
op=$1
shift
case "$op" in
 show)
   prop=$2; unit=$4
   case "$prop" in
    LoadState) if [ -f "$MOCK_UNITS/$unit" ]; then echo loaded; else echo not-found; fi;;
    FragmentPath) echo "$MOCK_UNITS/$unit";;
    DropInPaths) if [ "$MOCK_FAIL" = override ]; then echo unexpected.conf; fi;;
    ActiveState) if [ -f "$MOCK_STATE/$unit" ]; then echo active; else echo inactive; fi;;
    MainPID) if [ -f "$MOCK_STATE/$unit" ]; then echo 123; else echo 0; fi;;
    *) exit 2;;
   esac;;
 daemon-reload) [ "$MOCK_FAIL" != reload ];;
 is-enabled) echo disabled; exit 1;;
 start) [ "$MOCK_FAIL:$1" != "start:pathfinder-managed-sender.service" ] || exit 1
        touch "$MOCK_STATE/$1";;
 stop) for unit in "$@"; do rm -f "$MOCK_STATE/$unit"; done;;
 is-active) shift; [ -f "$MOCK_STATE/$1" ];;
 disable) :;;
 *) exit 2;;
esac
""")
    def stub(self,name,body):
        p=self.mock/name
        p.write_text(body)
        p.chmod(0o700)

    def reseal(self):
        files=sorted(p for p in self.package.rglob("*") if p.is_file() and p.name!="SHA256SUMS")
        manifest=self.package/"SHA256SUMS"
        manifest.write_text("".join(f"{sha(p)}  {p.relative_to(self.package)}\n" for p in files))
        self.digest=sha(manifest)

    def invoke(self,action,approval="",failure="",ok=True):
        env=dict(self.env,MOCK_FAIL=failure)
        r=subprocess.run(["sh",str(self.script),action,str(self.package),self.digest],
                         input=approval+"\n",text=True,env=env,capture_output=True,timeout=10)
        self.assertEqual(r.returncode==0,ok,r.stdout+r.stderr)
        self.assertEqual(self.sentinel.read_bytes(),b"immutable evidence")
        self.assertEqual(self.legacy.read_bytes(),b"legacy must survive")
        return r.stdout+r.stderr

    def register(self):
        self.invoke("register","REGISTER_PATHFINDER_SERVICES")

    def assert_absent(self):
        self.assertFalse((self.units/SENSOR).exists())
        self.assertFalse((self.units/SENDER).exists())

    def test_v7_profile_agreement(self):
        p=json.loads((HERE/"producer.example.json").read_text())
        s=json.loads((HERE/"sender.example.json").read_text())
        for k in ("sensor_id","root","min_free_bytes","settlement_reserve_bytes","observation_schema"):
            self.assertEqual(p[k],s[k],k)
        self.assertEqual(p["observation_schema"],"7")
        self.assertEqual(set(p["lanes"]),{"observations","conntrack","identity","health"})
        self.assertEqual({k:v["release_bytes"] for k,v in p["lanes"].items()},s["release_bytes"])
        for lane in p["lanes"].values():
            self.assertTrue(lane["link_releases"])
            self.assertFalse(lane["pipeline_releases"])
            self.assertGreaterEqual(s["bulk_bytes"],lane["batch_safety_bytes"]+(4<<20)+12)
        self.assertGreaterEqual(s["pool_bytes"],s["bulk_bytes"]+(4<<20))
        for line in (HERE/SENSOR).read_text().splitlines():
            if line.startswith("ExecStart"):
                self.assertIn("--candidate-local-only",line)
        self.assertIn("--enable-v7-bulk",(HERE/SENDER).read_text())
        script=(HERE/"install-services.sh").read_text()
        self.assertRegex(script,r'pathfinder-sensor.*--check-config.*--candidate-local-only')
        self.assertRegex(script,r'pathfinder-sender.*--check-config.*--enable-v7-bulk')

    def test_plan_and_approval(self):
        self.invoke("plan")
        self.assert_absent()
        self.invoke("register","WRONG",ok=False)
        self.assert_absent()

    def test_storage_probe_isolated(self):
        self.invoke("probe","WRONG",ok=False)
        self.assert_absent()
        self.assertEqual(list(self.root.glob(".storage-probe.*")),[])
        out=self.invoke("probe","PROBE_PATHFINDER_STORAGE")
        self.assertIn("PATHFINDER_STORAGE_PROBE_PASS",out)
        self.assertEqual(list(self.root.glob(".storage-probe.*")),[])
        self.invoke("probe","PROBE_PATHFINDER_STORAGE",failure="probe_link",ok=False)
        self.assertEqual(list(self.root.glob(".storage-probe.*")),[])
        self.assert_absent()
        self.assertEqual(list(self.state.iterdir()),[])

    def test_register_activate_rollback(self):
        self.register()
        self.assertEqual(list(self.state.iterdir()),[])
        self.invoke("activate","ACTIVATE_ISOLATED_PATHFINDER_TEST")
        self.assertEqual({p.name for p in self.state.iterdir()},{SENSOR,SENDER})
        self.invoke("rollback","ROLLBACK_PATHFINDER_SERVICES")
        self.assert_absent()
        self.assertEqual(list(self.state.iterdir()),[])

    def test_second_publication_failure(self):
        self.invoke("register","REGISTER_PATHFINDER_SERVICES",failure="link",ok=False)
        self.assert_absent()

    def test_daemon_reload_failure(self):
        self.invoke("register","REGISTER_PATHFINDER_SERVICES",failure="reload",ok=False)
        self.assert_absent()

    def test_sender_start_failure(self):
        self.register()
        self.invoke("activate","ACTIVATE_ISOLATED_PATHFINDER_TEST",failure="start",ok=False)
        self.assertEqual(list(self.state.iterdir()),[])
        self.assertTrue((self.units/SENSOR).exists())

    def test_existing_unit_and_override(self):
        (self.units/SENSOR).write_text("foreign")
        self.invoke("register","REGISTER_PATHFINDER_SERVICES",ok=False)
        self.assertEqual((self.units/SENSOR).read_text(),"foreign")
        (self.units/SENSOR).unlink()
        self.register()
        self.invoke("activate","ACTIVATE_ISOLATED_PATHFINDER_TEST",failure="override",ok=False)
        self.assertEqual(list(self.state.iterdir()),[])

    def test_manifest_and_mount(self):
        self.invoke("plan",failure="mount",ok=False)
        (self.package/"BUILD-INFO").write_text("tampered")
        self.invoke("plan",ok=False)
        self.assert_absent()

if __name__ == "__main__":
    unittest.main(verbosity=2)
