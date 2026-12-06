#!/bin/sh
# C220 development live archive integration. No reset or existing DB migration.
set -eu
umask 022
fail(){ echo "ARCHIVE_LIVE_CUTOVER_FAIL: $*" >&2; exit 1; }
[ "$#" = 3 ] || fail "usage: integrate-live.sh PACKAGE EXACT_SHA TRUSTED_MANIFEST_SHA256"
pkg=$1; sha=$2; manifest=$3
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] || fail "C220 host root required"
case "$pkg" in /*) ;; *) fail "absolute package path";; esac
case "$pkg" in *[!a-zA-Z0-9_./-]*) fail "unsafe package path";; esac
[ "$(realpath "$pkg")" = "$pkg" ] || fail "canonical package path"
case "$sha$manifest" in *[!0-9a-f]*) fail "invalid pins";; esac
[ "${#sha}" = 40 ] && [ "${#manifest}" = 64 ] || fail "invalid pin length"
[ "$(sha256 -q "$pkg/SHA256SUMS")" = "$manifest" ] || fail "manifest mismatch"
for f in BUILD-INFO bin/pathfinder-archive bin/sensor-receiver sql/0001-catalog.sql sql/0002-ingester-role.sql rc.d/pathfinder_archive_writer rc.d/pathfinder_archive_verifier rc.d/pathfinder_archive_catalog integrate-live.sh; do
 h=$(awk -v name="$f" '$2==name{print $1}' "$pkg/SHA256SUMS")
 [ "${#h}" = 64 ] && [ -f "$pkg/$f" ] && [ ! -L "$pkg/$f" ] && [ "$(sha256 -q "$pkg/$f")" = "$h" ] || fail "package file $f"
done
grep -Fxq "SOURCE_COMMIT=$sha" "$pkg/BUILD-INFO" || fail "source mismatch"
recv=pathfinder-receiver; sor=pathfinder-sor; arch=pathfinder-archive
rr="/fast/jails/roots/$recv"; sr="/fast/jails/roots/$sor"; ar="/fast/jails/roots/$arch"
ready="$rr/var/db/pathfinder-v6-ready"; b="$sr/var/db/pathfinder-v6-verified"
fast=/fast/data/pathfinder/archive; warm=/work/pathfinder/archive; cold=/cold/pathfinder/archive
template=fast/jails/templates/15.1-RELEASE@p6-20261114
fstab=/etc/jail.fstab.d/pathfinder-archive.fstab
rfstab=/etc/jail.fstab.d/pathfinder-receiver.fstab
jconf=/etc/jail.conf.d/pathfinder-archive.conf
db=pathfinder_archive_catalog
rsvc=pathfinder_v6_receiver
runtime=$(jexec "$recv" /bin/sh -c '. /etc/rc.subr; load_rc_config pathfinder_v6_receiver; printf "%s" "$pathfinder_v6_receiver_runtime"')
flags=$(jexec "$recv" /bin/sh -c '. /etc/rc.subr; load_rc_config pathfinder_v6_receiver; printf "%s" "$pathfinder_v6_receiver_flags"')
ruser=$(jexec "$recv" /bin/sh -c '. /etc/rc.subr; load_rc_config pathfinder_v6_receiver; printf "%s" "${pathfinder_v6_receiver_user:-pf-c1-receiver}"')
case "$runtime" in /usr/local/libexec/pathfinder-v6-*) ;; *) fail "unexpected receiver runtime";; esac
case "$runtime" in *[!a-zA-Z0-9_./-]*|*/../*|*/..) fail "unsafe receiver runtime";; esac
case "$flags" in ''|*[!a-zA-Z0-9_./:=\ -]*) fail "unexpected receiver flags; inspect manually";; esac
case " $flags " in *" -ready-dir /var/db/pathfinder-v6-ready "*|*" --ready-dir /var/db/pathfinder-v6-ready "*) ;; *) fail "READY flags mismatch";; esac
case " $flags " in *" -verified-dir /mnt/pathfinder-v6-verified "*|*" --verified-dir /mnt/pathfinder-v6-verified "*) ;; *) fail "B proof flags mismatch";; esac
case "$flags" in *archive-completion-dir*|*archive-proof-dir*|*archive-catalog-ack-dir*) fail "already tiered";; esac
[ -x "$rr$runtime/sensor-receiver" ] || fail "receiver binary missing"
[ -d "$ready/retired" ] && [ -d "$b" ] && [ ! -e "$ready/.retirement-policy" ] || fail "unexpected custody policy"
[ -f "$rfstab" ] && [ ! -L "$rfstab" ] || fail "receiver persistent fstab missing"
awk -v s="$b" -v d="$rr/mnt/pathfinder-v6-verified" '$1==s && $2==d && $3=="nullfs" && $4=="ro"{found=1} END{exit !found}' "$rfstab" || fail "receiver B mount not persistent"
for d in "$ready" "$ready/retired" "$b"; do case "$(stat -f '%Lp' "$d")" in 750|2750) ;; *) fail "unexpected custody mode $d";; esac; done
gid=$(stat -f '%g' "$ready")
[ "$gid" -gt 0 ] && [ "$(jexec "$recv" id -g "$ruser")" = "$gid" ] || fail "receiver reader GID mismatch"
[ "$(stat -f '%u' "$ready")" = "$(jexec "$recv" id -u "$ruser")" ] || fail "receiver custody ownership mismatch"
[ "$(stat -f '%g' "$ready/retired")" = "$gid" ] || fail "retired GID mismatch"
jexec "$sor" service pathfinder_v6_a onestatus || fail "A not running"
jexec "$sor" service pathfinder_v6_b onestatus || fail "B not running"
zfs list -H -t snapshot "$template" >/dev/null || fail "template missing"
for pool in fast work cold; do
 [ "$(zpool list -H -o health "$pool")" = ONLINE ] || fail "pool $pool health"
 [ "$(zfs get -H -o value mountpoint "$pool")" = "/$pool" ] || fail "pool mount mismatch"
 [ "$(zfs get -Hp -o value available "$pool")" -ge 12884901888 ] || fail "pool $pool insufficient headroom"
done
for path in "$ar" "$fast" "$warm" "$cold" "$fstab" "$jconf" "$rr/mnt/pathfinder-archive-completion" "$rr/mnt/pathfinder-archive-proof" "$rr/mnt/pathfinder-archive-ack"; do
 [ ! -e "$path" ] && [ ! -L "$path" ] || fail "already exists: $path"
done
for ds in "fast/jails/roots/$arch" fast/pathfinder-archive work/pathfinder-archive cold/pathfinder-archive; do if zfs list -H "$ds" >/dev/null 2>&1; then fail "dataset already exists: $ds"; fi; done
if jls -j "$arch" jid >/dev/null 2>&1; then fail "archive jail already exists"; fi
pgsrc="$sr/usr/local"
for d in bin lib libexec share; do [ -d "$pgsrc/$d" ] || fail "missing PostgreSQL program directory"; done
echo "ARCHIVE_LIVE_PREFLIGHT_PASS receiver_runtime=$runtime gid=$gid"
# Provision before stopping ingress. The old receiver remains untouched.
zfs clone -o mountpoint="$ar" -o readonly=off -o sync=standard -o quota=2G "$template" "fast/jails/roots/$arch"
 # Create only leaf datasets. Never create an intermediate dataset that
# could obscure an existing ordinary directory containing live evidence.
mkdir -p "${fast%/*}" "${warm%/*}" "${cold%/*}"
zfs create -o mountpoint="$fast" -o sync=standard -o atime=off -o compression=lz4 fast/pathfinder-archive
zfs create -o mountpoint="$warm" -o sync=standard -o atime=off -o compression=lz4 work/pathfinder-archive
zfs create -o mountpoint="$cold" -o sync=standard -o atime=off -o compression=off cold/pathfinder-archive
mkdir -p "$ar/mnt/ready" "$ar/mnt/fast" "$ar/mnt/warm" "$ar/mnt/cold" "$ar/usr/local"
for d in bin lib libexec share; do mkdir -p "$ar/usr/local/$d"; done
mkdir -p /etc/jail.fstab.d /etc/jail.conf.d
{
 for d in bin lib libexec share; do printf '%s %s nullfs ro 0 0\n' "$pgsrc/$d" "$ar/usr/local/$d"; done
 printf '%s %s nullfs ro 0 0\n' "$ready" "$ar/mnt/ready"
 printf '%s %s nullfs rw 0 0\n' "$fast" "$ar/mnt/fast"
 printf '%s %s nullfs rw 0 0\n' "$warm" "$ar/mnt/warm"
 printf '%s %s nullfs rw 0 0\n' "$cold" "$ar/mnt/cold"
} > "$fstab"
cat > "$jconf" <<EOF
$arch {
 path = "$ar";
 host.hostname = "$arch";
 ip4 = disable;
 ip6 = disable;
 sysvshm = new;
 sysvsem = new;
 sysvmsg = new;
 mount.devfs;
 devfs_ruleset = 4;
 mount.fstab = "$fstab";
 exec.start = "/bin/sh /etc/rc";
 exec.stop = "/bin/sh /etc/rc.shutdown";
 persist;
}
EOF
# Initial start uses the same tested jail parameters as isolated acceptance.
# Host fstab mounts are applied explicitly; no initial rc boot.
while read -r src dst type opts dump pass; do mount -t "$type" -o "$opts" "$src" "$dst"; done < "$fstab"
jail -c name="$arch" path="$ar" host.hostname="$arch" persist ip4=disable ip6=disable sysvshm=new sysvsem=new sysvmsg=new mount.devfs devfs_ruleset=4
jexec "$arch" /sbin/ldconfig -m /usr/local/lib
jexec "$arch" /usr/local/bin/initdb --version | grep -Eq 'PostgreSQL\) 18\.' || fail "PG18 required"
jexec "$arch" /usr/bin/zstd --version
jexec "$arch" /usr/sbin/pw usermod root -s /bin/sh
jexec "$arch" /usr/sbin/pw groupadd pfarchread -g "$gid"
for u in pfarchivewriter pfarchiveverify pfarchivecat; do
 jexec "$arch" /usr/sbin/pw useradd "$u" -g pfarchread -d /nonexistent -s /bin/sh -w no
done
if ! jexec "$arch" id postgres >/dev/null 2>&1; then
 jexec "$arch" /usr/sbin/pw groupadd postgres
 jexec "$arch" /usr/sbin/pw useradd postgres -g postgres -d /nonexistent -s /bin/sh -w no
fi
# Ensure no archive identity aliases the receiver's UID. Shared GID
# grants read only, never writes to the receiver root or other role roots.
ruid=$(stat -f '%u' "$ready")
for u in pfarchivewriter pfarchiveverify pfarchivecat; do
 [ "$(jexec "$arch" id -u "$u")" != "$ruid" ] || fail "role aliases receiver UID"
done
for pair in pfarchivewriter:completion pfarchiveverify:proof pfarchivecat:ack; do
 u=${pair%%:*}; d=${pair#*:}
 jexec "$arch" install -d -o "$u" -g pfarchread -m 0750 "/mnt/fast/$d"
 jexec "$arch" install -d -o "$u" -g pfarchread -m 0700 "/mnt/fast/state-$d"
done
jexec "$arch" install -d -o pfarchivewriter -g pfarchread -m 0750 /mnt/cold/originals
jexec "$arch" install -d -o postgres -g postgres -m 0700 /mnt/warm/pgdata
jexec "$arch" install -d -o postgres -g postgres -m 0755 /mnt/warm/socket
jexec "$arch" install -o postgres -g postgres -m 0600 /dev/null /mnt/warm/postgres.log
jexec -U postgres "$arch" /usr/local/bin/initdb --no-locale --encoding=UTF8 --auth-local=peer --auth-host=scram-sha-256 -D /mnt/warm/pgdata
cat >> "$warm/pgdata/postgresql.conf" <<'PGCONF'
listen_addresses = ''
port = 55432
unix_socket_directories = '/mnt/warm/socket'
fsync = on
synchronous_commit = on
full_page_writes = on
shared_buffers = '128MB'
max_connections = 10
PGCONF
cat > "$warm/pgdata/pg_hba.conf" <<'PGHBA'
local all postgres peer
local pathfinder_archive_catalog pathfinder_archive_ingester peer map=archive_catalog
PGHBA
printf 'archive_catalog pfarchivecat pathfinder_archive_ingester\n' > "$warm/pgdata/pg_ident.conf"
# Root-owned service script for the dedicated socket-only cluster.
mkdir -p "$ar/etc/rc.conf.d" "$ar/usr/local/etc/rc.d" "$ar/usr/local/libexec/pathfinder-archive-$sha" "$ar/opt/archive-sql"
cat > "$ar/usr/local/etc/rc.d/pathfinder_archive_pg" <<'RC'
#!/bin/sh
# PROVIDE: pathfinder_archive_pg
# REQUIRE: FILESYSTEMS
# BEFORE: pathfinder_archive_catalog
# KEYWORD: shutdown
. /etc/rc.subr
name=pathfinder_archive_pg
rcvar=${name}_enable
load_rc_config "$name"
: ${pathfinder_archive_pg_enable:=NO}
start_cmd=archive_pg_start
stop_cmd=archive_pg_stop
status_cmd=archive_pg_status
archive_pg_start(){ su -m postgres -c '/usr/local/bin/pg_ctl -D /mnt/warm/pgdata -l /mnt/warm/postgres.log -w -t 60 start'; }
archive_pg_stop(){ su -m postgres -c '/usr/local/bin/pg_ctl -D /mnt/warm/pgdata -w -t 60 -m fast stop'; }
archive_pg_status(){ su -m postgres -c '/usr/local/bin/pg_ctl -D /mnt/warm/pgdata status'; }
run_rc_command "$1"
RC
chmod 0555 "$ar/usr/local/etc/rc.d/pathfinder_archive_pg"
for f in "$pkg"/rc.d/pathfinder_archive_*; do install -o root -g wheel -m 0555 "$f" "$ar/usr/local/etc/rc.d/${f##*/}"; done
install -o root -g wheel -m 0555 "$pkg/bin/pathfinder-archive" "$ar/usr/local/libexec/pathfinder-archive-$sha/pathfinder-archive"
for f in "$pkg"/sql/*.sql; do install -o root -g wheel -m 0444 "$f" "$ar/opt/archive-sql/${f##*/}"; done
jexec "$arch" service pathfinder_archive_pg onestart
psql_archive(){ jexec -U postgres "$arch" /usr/local/bin/psql -X -v ON_ERROR_STOP=1 -h /mnt/warm/socket -p 55432 -U postgres "$@"; }
psql_archive -d postgres <<'SQL'
CREATE ROLE pathfinder_archive_catalog_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_archive_ingester LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE DATABASE pathfinder_archive_catalog OWNER pathfinder_archive_catalog_owner;
REVOKE CONNECT ON DATABASE pathfinder_archive_catalog FROM PUBLIC;
GRANT CONNECT ON DATABASE pathfinder_archive_catalog TO pathfinder_archive_ingester;
SQL
psql_archive -d "$db" -1 -c 'SET ROLE pathfinder_archive_catalog_owner' -f /opt/archive-sql/0001-catalog.sql
psql_archive -d "$db" -c 'SET ROLE pathfinder_archive_catalog_owner' -f /opt/archive-sql/0002-ingester-role.sql
for pair in writer:completion verifier:proof catalog:ack; do
 role=${pair%%:*}; state=${pair#*:}; svc=pathfinder_archive_$role
 case "$role" in
 writer) af="--ready /mnt/ready --cold /mnt/cold/originals --completion /mnt/fast/completion --state /mnt/fast/state-$state --compression-level 8 --min-free-bytes 8589934592";;
 verifier) af="--ready /mnt/ready --cold /mnt/cold/originals --completion /mnt/fast/completion --proof /mnt/fast/proof --state /mnt/fast/state-$state";;
 catalog) af="--ready /mnt/ready --cold /mnt/cold/originals --completion /mnt/fast/completion --proof /mnt/fast/proof --ack /mnt/fast/ack --state /mnt/fast/state-$state --database $db";;
 esac
 printf '%s_enable="NO"\n%s_runtime="/usr/local/libexec/pathfinder-archive-%s"\n%s_flags="%s"\n' "$svc" "$svc" "$sha" "$svc" "$af" > "$ar/etc/rc.conf.d/$svc"
done
cat >> "$ar/etc/rc.conf.d/pathfinder_archive_catalog" <<'RC'
pathfinder_archive_catalog_pghost="/mnt/warm/socket"
pathfinder_archive_catalog_pgport="55432"
pathfinder_archive_catalog_pgdatabase="pathfinder_archive_catalog"
pathfinder_archive_catalog_pguser="pathfinder_archive_ingester"
pathfinder_archive_catalog_pgsslmode="disable"
RC
for pair in pfarchivewriter:completion pfarchiveverify:proof pfarchivecat:ack; do
 u=${pair%%:*}; own=${pair#*:}
 jexec -U "$u" "$arch" test -r /mnt/ready || fail "$u READY read denied"
 jexec -U "$u" "$arch" test ! -w /mnt/ready || fail "$u READY writable"
 for d in completion proof ack; do
  jexec -U "$u" "$arch" test -r "/mnt/fast/$d" || fail "$u feed read denied"
  if [ "$d" = "$own" ]; then jexec -U "$u" "$arch" test -w "/mnt/fast/$d" || fail "own feed denied"
  else jexec -U "$u" "$arch" test ! -w "/mnt/fast/$d" || fail "cross-role feed writable"; fi
 done
done
jexec -U pfarchivewriter "$arch" test -w /mnt/cold/originals || fail "cold writer denied"
for u in pfarchiveverify pfarchivecat; do
 jexec -U "$u" "$arch" test -r /mnt/cold/originals && jexec -U "$u" "$arch" test ! -w /mnt/cold/originals || fail "cold read isolation"
done
# Mount proof inputs read-only to receiver; preserve existing B mount.
for d in completion proof ack; do
 mkdir "$rr/mnt/pathfinder-archive-$d"
 mount -t nullfs -o ro "$fast/$d" "$rr/mnt/pathfinder-archive-$d"
 jexec -U "$ruser" "$recv" test -r "/mnt/pathfinder-archive-$d" || fail "receiver proof read denied"
 jexec -U "$ruser" "$recv" test ! -w "/mnt/pathfinder-archive-$d" || fail "receiver proof writable"
done
# Stage binary separately, then short ingress stop. No A/B stop/reset.
install -o root -g wheel -m 0555 "$pkg/bin/sensor-receiver" "$rr$runtime/sensor-receiver.archive-new"
[ "$(sha256 -q "$rr$runtime/sensor-receiver.archive-new")" = "$(sha256 -q "$pkg/bin/sensor-receiver")" ] || fail "receiver staging mismatch"
echo "===== RECEIVER IN-PLACE CUTOVER ====="
if jexec "$recv" service "$rsvc" onestatus; then jexec "$recv" service "$rsvc" onestop; fi
if jexec "$recv" service "$rsvc" onestatus; then fail "receiver still running"; fi
# An interrupted legacy retirement is not safe to silently reclassify.
for f in "$ready"/*.ready.json "$ready"/*.receipt.json "$ready"/*.ndjson; do
 [ -f "$f" ] || continue
 k=${f##*/}; k=${k%%.*}
 [ ! -e "$ready/retired/$k.receipt.json" ] || fail "legacy interrupted retirement $k; receiver stopped, evidence retained"
done
# Keep existing binary out of the active pathname. Do not restart it
# once the tiered policy is active. Only new code understands the marker.
[ ! -e "$rr$runtime/sensor-receiver.pre-archive" ] || fail "previous receiver backup exists"
mv "$rr$runtime/sensor-receiver" "$rr$runtime/sensor-receiver.pre-archive"
mv "$rr$runtime/sensor-receiver.archive-new" "$rr$runtime/sensor-receiver"
for d in completion proof ack; do
 printf '%s %s nullfs ro 0 0\n' "$fast/$d" "$rr/mnt/pathfinder-archive-$d" >> "$rfstab"
done
mkdir -p "$rr/etc/rc.conf.d"
rconf="$rr/etc/rc.conf.d/$rsvc"
[ ! -L "$rconf" ] && { [ ! -e "$rconf" ] || [ -f "$rconf" ]; } || fail "unexpected receiver service config"
printf '\n%s_flags="%s -archive-completion-dir /mnt/pathfinder-archive-completion -archive-proof-dir /mnt/pathfinder-archive-proof -archive-catalog-ack-dir /mnt/pathfinder-archive-ack"\n' "$rsvc" "$flags" >> "$rconf"
newflags=$(jexec "$recv" /bin/sh -c '. /etc/rc.subr; load_rc_config pathfinder_v6_receiver; printf "%s" "$pathfinder_v6_receiver_flags"')
case "$newflags" in *"-archive-catalog-ack-dir /mnt/pathfinder-archive-ack") ;; *) fail "effective receiver flags did not update";; esac
# Start services after old B-only receiver is stopped. All current
# READY originals can now be archived before the new receiver retires.
for role in writer verifier catalog; do jexec "$arch" service "pathfinder_archive_$role" onestart; done
jexec "$recv" service "$rsvc" onestart
i=0
while [ "$i" -lt 20 ] && [ ! -f "$ready/.retirement-policy" ]; do sleep 1; i=$((i+1)); done
jexec "$recv" service "$rsvc" onestatus
[ -f "$ready/.retirement-policy" ] || fail "tiered policy not established"
for role in writer verifier catalog; do jexec "$arch" service "pathfinder_archive_$role" onestatus; done
echo "ARCHIVE_LIVE_CUTOVER_PASS source=$sha receiver=$recv archive=$arch"
echo "===== LIVE STATUS ====="
jexec "$recv" tail -n 12 /var/log/pathfinder_v6_receiver.log
for role in writer verifier catalog; do jexec "$arch" tail -n 12 "/var/log/pathfinder_archive_$role.log"; done
psql_archive -d "$db" -c "SELECT count(*) AS originals,coalesce(sum(record_count),0) AS records,coalesce(sum(encoded_bytes),0) AS compressed_bytes FROM archive_catalog.archive_original;"
echo "Archive processes live; persistent mount/config prepared. Boot enablement remains unchanged pending live acceptance. No SoR reset or migration."
