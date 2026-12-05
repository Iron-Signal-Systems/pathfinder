#!/usr/bin/env python3
"""One-time source relocation. Never run against installed paths."""
from pathlib import Path, PurePosixPath
import os, re, shutil, subprocess, posixpath, hashlib
ROOT=Path(subprocess.check_output(["git","rev-parse","--show-toplevel"],text=True).strip())
os.chdir(ROOT)
PREFIX="github.com/Iron-Signal-Systems/pathfinder"
BACK="pathfinder-backend"
FRAME="pathfinder-framework/go"
SENSOR="pathfinder-sensors/unifi/udm-pro"
PLAT=f"{BACK}/platform"
DEV=f"{BACK}/dev"
RECV=f"{BACK}/receiver"
SOR=f"{BACK}/sor"
PKG=f"{DEV}/deploy/c220"
oldgo=Path("go/go.mod").read_text()
oldsum=Path("go/go.sum").read_bytes()
oldwire=Path("wire/go.mod").read_text()
oldsensor=Path("sensors/unifi/udm-pro/go.mod").read_text()
oldprobe=Path("tools/unifi/mqprobe/go.mod").read_text()
files=subprocess.check_output(["git","ls-files","-z"]).decode().strip("\0").split("\0")
def dest(p):
    if p.startswith("wire/"):
        return FRAME+"/wire/"+p[5:] if p!="wire/go.mod" else FRAME+"/go.mod"
    if p.startswith("go/internal/"):
        pkg=p.split("/")[2]
        tail=p[len("go/internal/"):]
        if pkg=="hostcpu": return FRAME+"/"+tail
        if pkg in ("sensoringest","sensorreceiver"): return RECV+"/go/"+tail
        if pkg in ("sensorc1","sensorsor"): return SOR+"/go/"+tail
        return PLAT+"/go/internal/"+tail
    if p.startswith("go/cmd/"):
        cmd=p.split("/")[2]
        owner= RECV if cmd=="sensor-receiver" else SOR if cmd=="sensor-c1-live" else PLAT if cmd in ("pathfinder","pathfinder-artifactd") else DEV
        return owner+"/"+p
    if p.startswith("go/queries/"): return SOR+"/sql/"+p[len("go/queries/"):]
    if p.startswith("go/"): return PLAT+"/"+p
    if p.startswith("deploy/sensor-v6-c220/rc.d/"):
        name=Path(p).name
        return (RECV if name.endswith("_receiver") else SOR)+"/deploy/rc.d/"+name
    if p.startswith("deploy/sensor-v6-c220/"): return PKG+"/"+p[len("deploy/sensor-v6-c220/"):]
    if p.startswith("deploy/"): return PLAT+"/"+p
    if p=="install.sh": return PLAT+"/install.sh"
    if p.startswith("sensors/unifi/udm-pro/"):
        tail=p[len("sensors/unifi/udm-pro/"):]
        return SENSOR+"/"+tail if tail=="README.md" or tail.startswith(("deploy/","examples/")) else SENSOR+"/go/"+tail
    if p.startswith("tools/unifi/mqprobe/"): return SENSOR+"/tools/mqprobe/"+p[len("tools/unifi/mqprobe/"):]
    if p=="tools/verify_db_dictionary.py": return DEV+"/tests/verify_db_dictionary.py"
    if p=="docs/SENSOR-RECEIVER.md": return RECV+"/docs/SENSOR-RECEIVER.md"
    if p in ("docs/RELATIONAL-SOR.md","docs/DB-DATA-DICTIONARY.md"): return SOR+"/docs/"+Path(p).name
    if p in ("docs/EVIDENCE-BACKEND-ARCHITECTURE.md","docs/EVIDENCE-BACKEND-EFFICIENCY.md","docs/SENSOR-SOR-ACCEPTANCE.md","docs/SENSOR-OBSERVATION-INGESTION.md"): return BACK+"/docs/"+Path(p).name
    if p==".github/workflows/pathfinder-v6-backend-docs.yml": return ".github/workflows/pathfinder-backend.yml"
    return p
mapping={p:dest(p) for p in files}
assert len(set(mapping.values()))==len(mapping), "destination collision"
sql={p:hashlib.sha256(Path(p).read_bytes()).hexdigest() for p in files if p.endswith(".sql")}
# Explicit directory destinations used by links and build references.
dirs={
 "go/cmd/pathfinder/migrations":PLAT+"/go/cmd/pathfinder/migrations",
 "go/cmd/pathfinder":PLAT+"/go/cmd/pathfinder",
 "go/cmd/sensor-receiver":RECV+"/go/cmd/sensor-receiver",
 "go/cmd/sensor-c1-live":SOR+"/go/cmd/sensor-c1-live",
 "go/internal/sensorc1":SOR+"/go/sensorc1",
 "go/internal/sensorsor":SOR+"/go/sensorsor",
 "go/internal/sensoringest":RECV+"/go/sensoringest",
 "go/internal/sensorreceiver":RECV+"/go/sensorreceiver",
 "go/internal/hostcpu":FRAME+"/hostcpu",
 "go/queries":SOR+"/sql",
 "deploy/sensor-v6-c220":PKG,
 "deploy":PLAT+"/deploy",
 "wire":FRAME+"/wire",
 "sensors/unifi/udm-pro":SENSOR,
 "tools/unifi/mqprobe":SENSOR+"/tools/mqprobe",
}
for p,q in mapping.items():
    # Unambiguous directory mappings; mixed ownership needs explicit mapping.
    a,b=PurePosixPath(p),PurePosixPath(q)
    if p==q: continue
    for i in range(1,min(len(a.parts),len(b.parts))):
        pass
def mapped(p):
    if p in mapping: return mapping[p]
    if p in dirs: return dirs[p]
    if p in ("","."): return "."
    matches=[(k,v) for k,v in dirs.items() if p.startswith(k+"/")]
    if matches:
        k,v=max(matches,key=lambda t:len(t[0]))
        return v+p[len(k):]
    return p
imports={
 PREFIX+"/wire":PREFIX+"/"+FRAME+"/wire",
 PREFIX+"/sensors/unifi/udm-pro":PREFIX+"/"+SENSOR+"/go",
 PREFIX+"/tools/unifi/mqprobe":PREFIX+"/"+SENSOR+"/tools/mqprobe",
}
for p in files:
    if p.startswith("go/internal/"):
        pkg=p.split("/")[2]
        k="go/internal/"+pkg
        imports[PREFIX+"/"+k]=PREFIX+"/"+dest(k+"/x.go").rsplit("/",1)[0]
# Replace old import paths in one pass, including comments and go.mod declarations.
irx=re.compile("|".join(re.escape(k) for k in sorted(imports,key=len,reverse=True))+r"(?=/|[\"'\s]|$)")
# Explicit source paths, not runtime /var paths, service names, or SQL identifiers.
prules={p:q for p,q in mapping.items() if p!=q and ("/" in p or p=="install.sh")}
prules.update(dirs)
prules.pop("wire",None)
prules.pop("deploy",None)
# Prefer exact file references before prefixes. Do not rewrite substrings of new paths.
prx=re.compile(r"(?<![A-Za-z0-9_./-])(?:"+ "|".join(re.escape(k) for k in sorted(prules,key=len,reverse=True))+r")(?=$|[ /'\"\x60:#)\],*])")
def rewrite_rel(p,q,s):
    def relative(raw):
        if not raw or raw.startswith(("/", "#")) or "://" in raw or raw.startswith("mailto:"): return raw
        path,sep,frag=raw.partition("#")
        old=posixpath.normpath(posixpath.join(posixpath.dirname(p),path))
        if old not in mapping and old not in dirs: return raw
        return posixpath.relpath(mapped(old),posixpath.dirname(q) or ".")+(sep+frag if sep else "")
    if p.endswith(".md"):
        tokens=[]
        def link(m):
            tokens.append("]("+relative(m.group(1))+")")
            return "PF_LINK_PLACEHOLDER_"+str(len(tokens)-1)+"_END"
        s=re.sub(r"\]\(([^)\s]+)\)",link,s)
        s=prx.sub(lambda m:prules[m.group()],s)
        for i,l in enumerate(tokens): s=s.replace("PF_LINK_PLACEHOLDER_"+str(i)+"_END",l)
        return s
    if p.endswith(".go"):
        # Relative source references in tests, including filepath.Join literals.
        def joined(m):
            pieces=re.findall(r'"([^"]*)"',m.group(1))
            if not pieces or pieces[0]!="..": return m.group()
            raw="/".join(pieces)
            new=relative(raw)
            if new==raw: return m.group()
            return 'filepath.Join('+', '.join('"'+x+'"' for x in new.split("/"))+')'
        s=re.sub(r'filepath\.Join\(((?:"[^"\n]*"\s*,?\s*)+)\)',joined,s)
        s=re.sub(r'"(\.\./[^"\n]+)"',lambda m:'"'+relative(m.group(1))+'"',s)
    return s
for p,q in mapping.items():
    if p==q: continue
    Path(q).parent.mkdir(parents=True,exist_ok=True)
    shutil.move(p,q)
for p,q in mapping.items():
    if p.startswith(".github/workflows/") or p.endswith(".sql") or p.endswith(("go.mod","go.sum")) or p.startswith("pathfinder-backend/dev/restructure/"): continue
    if Path(q).suffix not in (".go",".md",".py",".sh",".json",".conf",".example",".txt",".yml",".yaml") and "/rc.d/" not in q: continue
    try: s=Path(q).read_text()
    except UnicodeDecodeError: continue
    # Avoid changing embedded migration bytes or runtime paths.
    s=irx.sub(lambda m:imports[m.group()],s)
    s=rewrite_rel(p,q,s)
    if p.endswith((".md",".py",".sh")) and not p.endswith(".md"): s=prx.sub(lambda m:prules[m.group()],s)
    if p=="tools/verify_db_dictionary.py":
        s=s.replace("parents[1]","parents[3]").replace('ROOT / "go" / "cmd" / "pathfinder" / "migrations"',f'ROOT / "{PLAT}" / "go" / "cmd" / "pathfinder" / "migrations"').replace('ROOT / "docs" / "DB-DATA-DICTIONARY.md"',f'ROOT / "{SOR}" / "docs" / "DB-DATA-DICTIONARY.md"')
    if p=="deploy/sensor-v6-c220/build-package.sh":
        s=s.replace('root=$(CDPATH= cd -- "$(dirname -- "$0")/../.." && pwd -P)','root=$(git -C "$(dirname -- "$0")" rev-parse --show-toplevel)')
        s=s.replace('(cd go &&','case "$name" in sensor-receiver) module="'+RECV+'/go";; sensor-c1-live) module="'+SOR+'/go";; esac\n (cd "$module" &&')
        s=s.replace('cp "'+PKG+'/rc.d/$name"', 'case "$name" in *_receiver) component="'+RECV+'";; *) component="'+SOR+'";; esac\n cp "$component/deploy/rc.d/$name"')
    if p=="sensors/unifi/udm-pro/deploy/build-package.sh":
        s=s.replace(' CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=true -o "$out/bin/$name" "./cmd/$name"',' (cd go && GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -buildvcs=true -o "$out/bin/$name" "./cmd/$name")')
    if p=="sensors/unifi/udm-pro/deploy/INSTALL.md":
        s=s.replace("from the sensor module","from the sensor component root")
    if p=="sensors/unifi/udm-pro/README.md":
        s=s.replace("go test ./...","cd go\ngo test ./...").replace("go build \\\n","cd go\ngo build \\\n")
    if p=="wire/README.md":
        s=s.replace("Backend module resolution uses the local ../wire replacement.","Consumers use explicit local framework module replacements.")
    # The existing platform installer is component-local: its relative deploy/ paths are unchanged.
    if p=="install.sh" or p.startswith("deploy/") and not p.startswith("deploy/sensor-v6-c220/"):
        # root-relative rewrites of platform-local paths must not double the component prefix.
        s=s.replace(PLAT+"/deploy/","deploy/").replace(PLAT+"/go/","go/")
    Path(q).write_text(s)
for p,digest in sql.items():
    assert hashlib.sha256(Path(mapping[p]).read_bytes()).hexdigest()==digest, "SQL byte change: "+p
# Independent modules: dependency replacement is explicit in every consuming module.
mods=[FRAME,RECV+"/go",SOR+"/go",PLAT+"/go",DEV+"/go",SENSOR+"/go",SENSOR+"/tools/mqprobe"]
dep={}
for mod in mods:
    dep[mod]=set()
    for f in Path(mod).rglob("*.go"):
        text=f.read_text()
        for target in mods:
            if target!=mod and re.search(re.escape(PREFIX+"/"+target)+r'(?=/|")',text): dep[mod].add(target)
for mod in mods:
    closure=set(dep[mod])
    while True:
        expanded=closure.union(*(dep[x] for x in closure))-{mod}
        if expanded==closure: break
        closure=expanded
    if mod==FRAME: template=oldwire
    elif mod==SENSOR+"/go":
        template="\n".join(l for l in oldsensor.splitlines() if PREFIX+"/wire" not in l)+"\n"
        template=re.sub(r"^go .*$","go 1.27.4",template,flags=re.M)
    elif mod==SENSOR+"/tools/mqprobe": template=oldprobe
    else:
        template="\n".join(l for l in oldgo.splitlines() if PREFIX+"/wire" not in l)+"\n"
        Path(mod,"go.sum").write_bytes(oldsum)
    template=re.sub(r"^module .*$","module "+PREFIX+"/"+mod,template,flags=re.M).strip()+"\n"
    if mod==FRAME:
        template=re.sub(r"^go .*$","go 1.27.4",template,flags=re.M)
    for target in sorted(closure):
        template+="\nrequire "+PREFIX+"/"+target+" v0.0.0\nreplace "+PREFIX+"/"+target+" => "+posixpath.relpath(target,mod)+"\n"
    Path(mod).mkdir(parents=True,exist_ok=True)
    Path(mod,"go.mod").write_text(template)
    print("MODULE",mod,"depends on",sorted(closure))
# Functional component ownership, no claim that the separate OPTIC branch is merged.
readmes={
 BACK:"# Pathfinder backend\n\nServer suite: development/build tooling, receiver, evidence SoR and existing platform runtime. OPTIC remains independently developed until its integration is accepted. See [architecture](docs/EVIDENCE-BACKEND-ARCHITECTURE.md).\n",
 DEV:"# Development and build\n\nDevelopment tools, shared backend acceptance, and the source-pinned C220 package. No deployed service or evidence is changed by this layout.\n",
 RECV:"# Receiver\n\nOwns authenticated batch admission, durable READY custody, replay and proof-gated retirement. Go packages are used by the receiver executable and explicitly scoped evidence readers.\n",
 SOR:"# Evidence SoR\n\nOwns independent A/B services, relational projection and verification, and SQL diagnostics. Embedded migration bytes and the existing migration ledger remain under the platform runtime until a separately tested migration-authority change.\n",
 PLAT:"# Platform runtime\n\nExisting source foundation, artifact service, installation and migration authority. This directory is source ownership, not a new jail. Existing embedded migration identities and checksums are preserved.\n",
 "pathfinder-framework":"# Pathfinder framework\n\nShared Go wire contracts and host CPU utilities. Component-neutral shared tests live alongside the framework packages; component-specific tests remain with their owner. The framework is a library, not a service.\n",
}
for d,s in readmes.items():
    Path(d).mkdir(parents=True,exist_ok=True)
    Path(d,"README.md").write_text(s)
# Retain the root installer entry point as a small forwarding wrapper, not duplicate implementation.
Path("install.sh").write_text('#!/bin/sh\nset -eu\nroot=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd -P)\nexec /bin/sh "$root/'+PLAT+'/install.sh" "$@"\n')
os.chmod("install.sh",0o755)
with Path("README.md").open("a") as f:
    f.write("\n## Repository ownership\n\n- [Backend suite]("+BACK+"/README.md): independent component source and deployment assets.\n- [Sensors]("+SENSOR+"/README.md): device implementation.\n- [Framework](pathfinder-framework/README.md): common Go contracts and utilities.\n\nThe repository layout does not change deployed service identifiers, custody, database identities or configuration.\n")
# Existing module readme described the old combined layout; document its real ownership.
Path(PLAT,"go/README.md").write_text("# Platform Go runtime\n\nBuild and test from this module. Existing migration SQL remains embedded here; no migration bytes were changed. Receiver and A/B executables have their own modules. See the [backend suite](../../README.md).\n")
# Explicit source-root audit; no orphaned source modules or source directory duplicates.
for p in ("go","wire","sensors","tools","deploy"):
    assert not any(x.is_file() for x in Path(p).rglob("*")), "unmoved source: "+p
for f in Path(".").rglob("*.go"):
    if ".git" in f.parts: continue
    assert not re.search(re.escape(PREFIX)+r"/(?:go/internal/|wire/|sensors/unifi/udm-pro/)",f.read_text()), "old import "+str(f)
# Script and one-shot writer are not retained in the result.
Path("pathfinder-backend/dev/restructure/relocate.py").unlink()
print("RELOCATION_PASS",len(mapping),"tracked files,",len(sql),"SQL files byte-identical")
