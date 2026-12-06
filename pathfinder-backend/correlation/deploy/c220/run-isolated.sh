#!/bin/sh
# C220 host only. Create an isolated finite test jail and three new datasets.
# Nothing is destroyed, no network/rc configuration is changed, no existing
# jail is stopped, and no live database connection is made.
set -eu
umask 022
fail(){ echo "CORRELATION_C220_TEST_FAIL: $*" >&2; exit 1; }
[ "$#" = 4 ] || [ "$#" = 5 ] || fail "usage: run-isolated.sh PACKAGE SOURCE_SHA MANIFEST_SHA RUN_ID [TEMPLATE_SNAPSHOT]"
pkg=$1; commit=$2; manifest=$3; id=$4
template=${5:-fast/jails/templates/15.1-RELEASE@p6-20261114}
profile=${CORRELATION_PROFILE:-rp1}
fixture_profile=$profile
instrument=none
trial_timeout=300
fast_quota=8G
work_quota=8G
headroom=12884901888
case "$profile" in
 rp1) originals=16; records=5000; trials="1 2"; mixed=false;;
 rp2) originals=200; records=5000; trials="1 2 4 6 8"; mixed=true;;
 rp4) fixture_profile=rp2; originals=200; records=5000; trials="4_on 4_off 6_off 6_on 8_on 8_off"; mixed=true; instrument=auto;;
 rp5) fixture_profile=rp2; originals=200; records=5000; trials="1_off 2_off 4_off 6_off 8_off"; mixed=true;;
 rp6) fixture_profile=rp2; originals=200; records=5000; trials="4_full 6_full 8_full 6_off 8_off 4_off"; mixed=true;;
 rp7) fixture_profile=rp2; originals=200; records=5000; trials="6_full 4_report 6_report 8_report"; mixed=true;;
 rp8) fixture_profile=rp2; originals=200; records=5000; trials="6_report 6_ff70 8_ff70 8_report"; mixed=true;;
 rp9) fixture_profile=rp2; originals=3200; records=5000; trials="6_ff70"; mixed=true; trial_timeout=1200; fast_quota=24G; work_quota=24G; headroom=34359738368;;
 *) fail "unknown benchmark profile";;
esac
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] || fail "FreeBSD host root required"
case "$id" in ''|*[!a-z0-9_]*) fail "run ID must be lowercase letters, digits or underscore";; esac
[ "${#id}" -le 16 ] || fail "run ID too long"
case "$pkg" in /*) ;; *) fail "absolute package path required";; esac
case "$pkg" in *[!a-zA-Z0-9_./-]*) fail "unsafe package path";; esac
[ "$(realpath "$pkg")" = "$pkg" ] || fail "canonical package directory required"
# This script itself must be obtained from a trusted source pin. Verify the
# verifier before executing it. Pin is supplied independently by operator.
[ "$(sha256 -q "$pkg/SHA256SUMS")" = "$manifest" ] || fail "manifest hash mismatch"
vd=$(awk '$2=="verify-test-package.sh"{print $1}' "$pkg/SHA256SUMS")
[ "${#vd}" -eq 64 ] && [ "$(sha256 -q "$pkg/verify-test-package.sh")" = "$vd" ] || fail "verifier hash mismatch"
[ ! -L "$pkg/verify-test-package.sh" ] || fail "unsafe verifier"
/bin/sh "$pkg/verify-test-package.sh" "$pkg" "$commit" "$manifest"
jname="pathfinder-archive-test-corr-$id"
db="pathfinder_archive_test_corr_$id"
jds="fast/jails/roots/$jname"; jr="/fast/jails/roots/$jname"
fast="/fast/$jname"; warm="/work/$jname"; cold="/cold/$jname"
pgsrc="/fast/jails/roots/pathfinder-sor/usr/local"
case "$template" in fast/jails/templates/15.1-RELEASE@*) ;; *) fail "unexpected template";; esac
zfs list -H -t snapshot "$template" >/dev/null || fail "template snapshot missing"
for p in fast work cold; do
 [ "$(zpool list -H -o health "$p")" = ONLINE ] || fail "pool $p not ONLINE"
 [ "$(zfs get -Hp -o value available "$p")" -ge "$headroom" ] || fail "pool $p lacks test headroom"
 [ "$(zfs get -H -o value mountpoint "$p")" = "/$p" ] || fail "unexpected pool mountpoint $p"
done
for p in "$jr" "$fast" "$warm" "$cold"; do [ ! -e "$p" ] && [ ! -L "$p" ] || fail "test path exists $p"; done
for ds in "$jds" "fast/$jname" "work/$jname" "cold/$jname"; do
 if zfs list -H "$ds" >/dev/null 2>&1; then fail "dataset exists $ds"; fi
done
if jls -j "$jname" jid >/dev/null 2>&1; then fail "test jail exists"; fi
[ -x "$pgsrc/bin/initdb" ] && [ -x "$pgsrc/bin/pg_ctl" ] && [ -x "$pgsrc/bin/psql" ] || fail "existing PostgreSQL runtime missing"
for p in bin lib share libexec; do [ -d "$pgsrc/$p" ] || fail "PG runtime directory missing $p"; done
if [ "$instrument" = auto ]; then
 if [ -f "$pgsrc/lib/postgresql/pg_stat_statements.so" ] && [ -f "$pgsrc/share/postgresql/extension/pg_stat_statements.control" ]; then
  instrument=pgss
 else
  instrument=logs
 fi
fi
echo "CORRELATION_C220_PREFLIGHT_PASS source=$commit jail=$jname instrumentation=$instrument"
# Dedicated quota-bounded test datasets. No global property changes.
zfs clone -o mountpoint="$jr" -o readonly=off -o sync=standard -o quota=2G "$template" "$jds"
zfs create -o mountpoint="$fast" -o sync=standard -o quota="$fast_quota" -o atime=off -o compression=lz4 "fast/$jname"
zfs create -o mountpoint="$warm" -o sync=standard -o quota="$work_quota" -o atime=off -o compression=lz4 "work/$jname"
zfs create -o mountpoint="$cold" -o sync=standard -o quota=8G -o atime=off -o compression=off "cold/$jname"
mkdir -p "$jr/mnt/archive-fast" "$jr/mnt/archive-warm" "$jr/mnt/archive-cold" "$jr/opt/archive-test-package" "$jr/usr/local"
for p in bin lib share libexec; do mkdir -p "$jr/usr/local/$p"; done
# Mount package runtime directories only; never mount live pgdata, pgwal,
# PostgreSQL config, service secrets, or live receiver custody.
for p in bin lib share libexec; do mount -t nullfs -o ro "$pgsrc/$p" "$jr/usr/local/$p"; done
mount -t nullfs "$fast" "$jr/mnt/archive-fast"
mount -t nullfs "$warm" "$jr/mnt/archive-warm"
mount -t nullfs "$cold" "$jr/mnt/archive-cold"
dest="$jr/opt/archive-test-package"
mkdir "$dest/bin" "$dest/sql" "$dest/rc.d"
# Copy only the manifest-listed files; root-owned fresh destination.
for f in SHA256SUMS $(awk '{print $2}' "$pkg/SHA256SUMS"); do install -o root -g wheel -m 0444 "$pkg/$f" "$dest/$f"; done
chmod 0555 "$dest/bin/"* "$dest/rc.d/"* "$dest/"*.sh
/bin/sh "$dest/verify-test-package.sh" "$dest" "$commit" "$manifest"
jail -c name="$jname" path="$jr" host.hostname="$jname" persist ip4=disable ip6=disable sysvshm=new sysvsem=new sysvmsg=new mount.devfs devfs_ruleset=4
# Deliberately no /etc/rc, no PF/epair changes, no boot enablement.
jexec "$jname" /sbin/ldconfig -m /usr/local/lib
jexec "$jname" /usr/local/bin/initdb --version | grep -Eq 'PostgreSQL\) 18\.' || fail "expected PostgreSQL 18"
jexec "$jname" /usr/bin/zstd --version
jexec "$jname" /usr/sbin/pw usermod root -s /bin/sh
jexec "$jname" /usr/sbin/pw groupadd pfarchtestread
for u in pfarchtestrecv pfarchtestwrite pfarchtestverify pfarchtestcat pfarchtestb pfcorrelation; do
 jexec "$jname" /usr/sbin/pw useradd "$u" -g pfarchtestread -d /nonexistent -s /bin/sh -w no
done
if ! jexec "$jname" id postgres >/dev/null 2>&1; then
 jexec "$jname" /usr/sbin/pw groupadd postgres
 jexec "$jname" /usr/sbin/pw useradd postgres -g postgres -d /nonexistent -s /bin/sh -w no
fi
jexec "$jname" /usr/bin/install -d -o postgres -g postgres -m 0700 /mnt/archive-warm/pgdata
jexec "$jname" /usr/bin/install -d -o postgres -g postgres -m 0755 /mnt/archive-warm/socket
jexec "$jname" /usr/bin/install -o postgres -g postgres -m 0600 /dev/null /mnt/archive-warm/postgres.log
jexec -U postgres "$jname" /usr/local/bin/initdb --no-locale --encoding=UTF8 --auth-local=peer --auth-host=scram-sha-256 -D /mnt/archive-warm/pgdata
cat >> "$warm/pgdata/postgresql.conf" <<'PGCONF'
listen_addresses = ''
port = 55432
unix_socket_directories = '/mnt/archive-warm/socket'
fsync = on
synchronous_commit = on
full_page_writes = on
shared_buffers = '128MB'
max_connections = 20
PGCONF
if [ "$instrument" = pgss ]; then
 cat >> "$warm/pgdata/postgresql.conf" <<'PGSTAT'
shared_preload_libraries = 'pg_stat_statements'
pg_stat_statements.track = 'all'
pg_stat_statements.track_utility = on
PGSTAT
elif [ "$instrument" = logs ]; then
 cat >> "$warm/pgdata/postgresql.conf" <<'PGLOG'
log_destination = 'stderr'
logging_collector = off
log_line_prefix = '%m [%p] %d %u '
PGLOG
fi
cat > "$warm/pgdata/pg_hba.conf" <<PGHBA
local all postgres peer
local $db pathfinder_archive_ingester peer map=archive_fixture
PGHBA
printf 'archive_fixture pfarchtestcat pathfinder_archive_ingester\n' > "$warm/pgdata/pg_ident.conf"
jexec -U postgres "$jname" /usr/local/bin/pg_ctl -D /mnt/archive-warm/pgdata -l /mnt/archive-warm/postgres.log -w -t 60 start
psql_test(){
 jexec -U postgres "$jname" /usr/local/bin/psql -X -v ON_ERROR_STOP=1 -h /mnt/archive-warm/socket -p 55432 -U postgres "$@"
}
if [ "$instrument" = pgss ]; then
 psql_test -d postgres -c 'CREATE EXTENSION pg_stat_statements'
 psql_test -d postgres -c 'SELECT count(*) FROM pg_stat_statements'
fi
psql_test -d postgres <<SQL
CREATE ROLE pathfinder_archive_catalog_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_archive_ingester LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE DATABASE $db OWNER pathfinder_archive_catalog_owner;
REVOKE CONNECT ON DATABASE $db FROM PUBLIC;
GRANT CONNECT ON DATABASE $db TO pathfinder_archive_ingester;
SQL
psql_test -d "$db" -1 -c 'SET ROLE pathfinder_archive_catalog_owner' -f /opt/archive-test-package/sql/archive-0001-catalog.sql
psql_test -d "$db" -1 -c 'SET ROLE pathfinder_archive_catalog_owner' -f /opt/archive-test-package/sql/archive-0002-ingester-role.sql
# Use fixed-size bounded inputs in this first baseline. No live receiver.
expected=$((originals+1)); total=$((originals*records+1))
jexec "$jname" env PGHOST=/mnt/archive-warm/socket PGPORT=55432 PGDATABASE="$db" PGUSER=pathfinder_archive_ingester PGSSLMODE=disable FIXTURE_PROFILE="$fixture_profile" FIXTURE_ORIGINALS="$originals" FIXTURE_RECORDS="$records" /bin/sh /opt/archive-test-package/seed-archive.sh /opt/archive-test-package/bin "/mnt/archive-fast/$jname" "/mnt/archive-cold/$jname" "$db"
psql_test -d "$db" -Atqc "SELECT count(*)||':'||sum(record_count) FROM archive_catalog.archive_original" | grep -qx "$expected:$total" || fail "catalog fixture count"
psql_test -d postgres <<SQL
CREATE ROLE pathfinder_archive_correlation_reader LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
GRANT CONNECT ON DATABASE $db TO pathfinder_archive_correlation_reader;
CREATE ROLE pathfinder_correlation_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_correlation_runtime LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE ROLE pathfinder_correlation_reader LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE;
SQL
psql_test -d "$db" -1 -c 'SET ROLE pathfinder_archive_catalog_owner' -f /opt/archive-test-package/sql/archive-0003-correlation-discovery.sql
psql_test -d "$db" -1 -c 'SET ROLE pathfinder_archive_catalog_owner' -f /opt/archive-test-package/sql/archive-0004-correlation-reader.sql
# Separate test databases on the same disposable PG instance, never live.
for trial in $trials; do
 workers=${trial%%_*}
 target="pathfinder_correlation_test_${id}_w$trial"
 psql_test -d postgres -c "CREATE DATABASE $target OWNER pathfinder_correlation_owner"
 psql_test -d postgres -c "REVOKE ALL ON DATABASE $target FROM PUBLIC; GRANT CONNECT,TEMP ON DATABASE $target TO pathfinder_correlation_runtime; GRANT CONNECT ON DATABASE $target TO pathfinder_correlation_reader"
 for sql in correlation-0001-discovery.sql correlation-0002-relationships.sql correlation-0003-runtime-boundaries.sql correlation-0004-runtime-roles.sql; do
  psql_test -d "$target" -1 -c 'SET ROLE pathfinder_correlation_owner' -f "/opt/archive-test-package/sql/$sql"
 done
 case "$trial" in
  *_full)
   psql_test -d "$target" -1 -c 'SET ROLE pathfinder_correlation_owner; DROP INDEX correlation.relationship_name_lookup, correlation.relationship_ip_lookup'
   ;;
  *_report)
   # Fresh fixture database only. Preserve full identity uniqueness, with
   # IP-leading identity and name-leading full-key reporting access paths.
   psql_test -d "$target" -1 -c 'SET ROLE pathfinder_correlation_owner' -c '
    DROP INDEX correlation.relationship_name_lookup, correlation.relationship_ip_lookup;
    ALTER TABLE correlation.relationship DROP CONSTRAINT relationship_sensor_id_interface_name_interface_index_vlan__key,
      ADD CONSTRAINT relationship_identity_key UNIQUE(ip,kind,name,sensor_id,interface_name,interface_index,vlan);
    CREATE INDEX relationship_name_full_lookup ON correlation.relationship(name,kind,ip,sensor_id,interface_name,interface_index,vlan);
   '
   ;;
 esac
 case "$trial" in
  *_ff70)
   psql_test -d "$target" -1 -c 'SET ROLE pathfinder_correlation_owner' -f /opt/archive-test-package/sql/correlation-0005-performance-layout.sql
   ;;
 esac
 if [ "$profile" = rp8 ]; then
  psql_test -d "$target" -c "SELECT relname,reloptions FROM pg_class WHERE oid='correlation.hourly_activity'::regclass"
 fi
 if [ "$instrument" = logs ]; then
  psql_test -d postgres -c "ALTER ROLE pathfinder_correlation_runtime IN DATABASE $target SET log_min_duration_statement=0; ALTER ROLE pathfinder_correlation_runtime IN DATABASE $target SET log_temp_files=0; ALTER ROLE pathfinder_correlation_runtime IN DATABASE $target SET log_parameter_max_length=0;"
 fi
 printf 'local %s pathfinder_correlation_runtime peer map=correlation_runtime\n' "$target" >> "$warm/pgdata/pg_hba.conf"
done
printf 'local %s pathfinder_archive_correlation_reader peer map=correlation_catalog\n' "$db" >> "$warm/pgdata/pg_hba.conf"
printf 'correlation_runtime pfcorrelation pathfinder_correlation_runtime\ncorrelation_catalog pfcorrelation pathfinder_archive_correlation_reader\n' >> "$warm/pgdata/pg_ident.conf"
jexec -U postgres "$jname" /usr/local/bin/pg_ctl -D /mnt/archive-warm/pgdata reload
mkdir "$jr/mnt/correlation-ready" "$jr/mnt/correlation-cold"
mount -t nullfs -o ro "$fast/$jname/archive-test-ready" "$jr/mnt/correlation-ready"
mount -t nullfs -o ro "$cold/$jname" "$jr/mnt/correlation-cold"
jexec "$jname" /usr/bin/install -d -o pfcorrelation -g pfarchtestread -m 0700 /mnt/archive-warm/correlation-run
for path in /mnt/correlation-ready /mnt/correlation-ready/retired /mnt/correlation-cold; do
 jexec -U pfcorrelation "$jname" /bin/test -r "$path" || fail "custody read denied"
 jexec -U pfcorrelation "$jname" /bin/test ! -w "$path" || fail "custody write allowed"
done
# Only the known synthetic fixture roots are mounted. Each trial starts
# with an empty projection DB; the second trial may benefit from ARC cache.
app=/opt/archive-test-package/bin/pathfinder-correlation
config=/etc/pathfinder-correlation-fixture.json
runpid="$warm/correlation-run/active.pid"
supervisor=''
vm_pid=''
io_pid=''
stop_monitors(){
 for mon in "$vm_pid" "$io_pid"; do
  if [ -n "$mon" ]; then kill "$mon" 2>/dev/null || true; wait "$mon" 2>/dev/null || true; fi
 done
 vm_pid=''; io_pid=''
}
stop_trial(){
 stop_monitors
 if [ -n "$supervisor" ]; then
  if [ -f "$runpid" ]; then
   pid=$(cat "$runpid")
   case "$pid" in ''|*[!0-9]*) ;; *) jexec "$jname" /bin/kill -TERM "$pid" 2>/dev/null || true;; esac
  fi
  wait "$supervisor" || true
  supervisor=''
 fi
}
trap 'stop_trial' EXIT
trap 'exit 1' INT TERM
for trial in $trials; do
 workers=${trial%%_*}
 target="pathfinder_correlation_test_${id}_w$trial"
 disable=false
 case "$trial" in *_off|*_full|*_report|*_ff70) disable=true;; esac
 cat > "$jr$config" <<JSON
{"catalog_dsn":"host=/mnt/archive-warm/socket port=55432 dbname=$db user=pathfinder_archive_correlation_reader sslmode=disable","target_dsn":"host=/mnt/archive-warm/socket port=55432 dbname=$target user=pathfinder_correlation_runtime sslmode=disable","archive_root":"/mnt/correlation-cold","ready_root":"/mnt/correlation-ready","zstd":"/usr/bin/zstd","workers":$workers,"disable_stage_analysis":$disable}
JSON
 jexec "$jname" chown root:pfarchtestread "$config"
 chmod 0440 "$jr$config"
 jexec -U pfcorrelation "$jname" "$app" --config "$config" --preflight
 before=$(psql_test -d "$target" -Atqc 'SELECT pg_database_size(current_database())')
 wal_before=$(psql_test -d "$target" -Atqc 'SELECT wal_bytes::bigint FROM pg_stat_wal')
 echo "===== TRIAL $trial WORKERS=$workers DISABLE_STAGE_ANALYSIS=$disable INSTRUMENT=$instrument ====="
 rm -f "$runpid"
 if [ "$profile" = rp9 ]; then
  echo "===== HOST BASELINE $trial ====="
  sysctl hw.ncpu hw.physmem
  swapinfo -k
  zpool list
  vmstat -w 1 -c 11
  iostat -x -w 1 -c 11
  vmstat -w 1 > "$warm/correlation-w$trial.host-vmstat" 2>&1 &
  vm_pid=$!
  iostat -x -w 1 > "$warm/correlation-w$trial.host-iostat" 2>&1 &
  io_pid=$!
 fi
 start=$(date +%s)
 last_sample=$start
 last_records=0
 /usr/bin/time -l jexec -U pfcorrelation "$jname" /bin/sh -c "echo \$\$ > /mnt/archive-warm/correlation-run/active.pid; exec $app --config $config" > "$warm/correlation-w$trial.log" 2>&1 &
 supervisor=$!
 while :; do
  kill -0 "$supervisor" 2>/dev/null || fail "correlation exited before completion"
  if [ "$profile" = rp9 ]; then
   progress=$(psql_test -d "$target" -Atqc "SELECT count(*)||':'||coalesce(sum(source_records),0) FROM correlation.projected_original")
   count=${progress%%:*}; committed=${progress#*:}
   now=$(date +%s)
   if [ "$((now-last_sample))" -ge 10 ] || [ "$count" -eq "$expected" ]; then
    if [ "$now" -gt "$last_sample" ]; then
     awk -v t="$((now-start))" -v n="$committed" -v d="$((committed-last_records))" -v s="$((now-last_sample))" 'BEGIN{printf "CORRELATION_WINDOW elapsed_seconds=%d committed_records=%d window_seconds=%d window_records_per_second=%.2f\n",t,n,s,d/s}'
    fi
    last_sample=$now; last_records=$committed
   fi
  else
   count=$(psql_test -d "$target" -Atqc 'SELECT count(*) FROM correlation.projected_original')
  fi
  # Completion is committed before the dispatcher reports its final event.
  # Wait for both to avoid canceling away the last timing observation.
  reported=$(awk '/outcome=projected changed=true error=false elapsed_ns=/{n++} END{print n+0}' "$warm/correlation-w$trial.log")
  if [ "$count" -eq "$expected" ] && [ "$reported" -eq "$expected" ]; then break; fi
  [ "$count" -le "$expected" ] && [ "$reported" -le "$expected" ] || fail "unexpected projection cardinality"
  now=$(date +%s)
  [ "$((now-start))" -lt "$trial_timeout" ] || fail "correlation trial timed out"
  if [ -f "$runpid" ]; then
   pid=$(cat "$runpid")
   case "$pid" in ''|*[!0-9]*) fail "invalid running identity";; esac
   ps -p "$pid" -o pid,pcpu,rss,time,comm >> "$warm/correlation-w$trial.samples" 2>/dev/null || true
  fi
  jexec "$jname" /bin/ps -ax -o pid,pcpu,rss,time,comm | awk 'NR==1 || $NF ~ /postgres/' >> "$warm/correlation-w$trial.postgres.samples" || true
  sleep 1
 done
 elapsed=$(($(date +%s)-start))
 [ -f "$runpid" ] || fail "missing process identity"
 pid=$(cat "$runpid"); case "$pid" in ''|*[!0-9]*) fail "invalid process identity";; esac
 jexec "$jname" /bin/kill -TERM "$pid"
 wait "$supervisor" || fail "correlation did not stop cleanly"
 supervisor=''
 if [ "$profile" = rp9 ]; then
  kill -0 "$vm_pid" 2>/dev/null && kill -0 "$io_pid" 2>/dev/null || fail "host monitor exited"
  stop_monitors
  echo "===== HOST CPU MEMORY AND SWAP $trial ====="
  cat "$warm/correlation-w$trial.host-vmstat"
  echo "===== HOST CPU SUMMARY (intervals after boot sample) ====="
  awk 'NF>=3 && $(NF-2)~/^[0-9]+$/ && $(NF-1)~/^[0-9]+$/ && $NF~/^[0-9]+$/ {if(++n==1)next; busy=100-$NF; sum+=busy; if(busy>max)max=busy; if(busy>60)over++} END{if(n>1)printf "HOST_CPU samples=%d mean_busy_pct=%.2f peak_busy_pct=%d intervals_over_60pct=%d\n",n-1,sum/(n-1),max,over+0;else exit 1}' "$warm/correlation-w$trial.host-vmstat" || fail "missing host CPU samples"
  swapinfo -k
  echo "===== HOST DEVICE I/O $trial ====="
  cat "$warm/correlation-w$trial.host-iostat"
 fi
 after=$(psql_test -d "$target" -Atqc 'SELECT pg_database_size(current_database())')
 wal_after=$(psql_test -d "$target" -Atqc 'SELECT wal_bytes::bigint FROM pg_stat_wal')
 echo "CORRELATION_WAL cluster_wal_bytes_delta=$((wal_after-wal_before))"
 psql_test -d "$target" -c 'SELECT blks_read,blks_hit,temp_files,temp_bytes,deadlocks FROM pg_stat_database WHERE datname=current_database()'
 echo "CORRELATION_TRIAL trial=$trial workers=$workers records=$total elapsed_seconds=$elapsed database_growth_bytes=$((after-before))"
 awk -v n="$total" -v s="$elapsed" 'BEGIN{if(s>0)printf "CORRELATION_RATE records_per_second=%.2f (1s completion sampling)\n",n/s;else print "CORRELATION_RATE below_timer_resolution"}'
 ns=$(awk '/outcome=projected changed=true error=false elapsed_ns=/{for(i=1;i<=NF;i++)if($i~/^elapsed_ns=/){split($i,a,"=");if(a[2]+0>m)m=a[2]+0}} END{printf "%.0f",m}' "$warm/correlation-w$trial.log")
 [ "$ns" -gt 0 ] || fail "missing monotonic completion time"
 awk -v n="$total" -v ns="$ns" 'BEGIN{printf "CORRELATION_MONOTONIC records=%d elapsed_ns=%.0f records_per_second=%.2f\n",n,ns,n*1e9/ns}'
 tail -n 25 "$warm/correlation-w$trial.log"
 if [ "$instrument" = pgss ]; then
  echo "===== STATEMENT ATTRIBUTION $trial ====="
  psql_test -d postgres -P pager=off -c "SELECT toplevel,calls,round(total_exec_time::numeric,2) AS exec_ms,shared_blks_hit,shared_blks_read,local_blks_hit,temp_blks_read,temp_blks_written,wal_bytes,left(regexp_replace(query,'[[:space:]]+',' ','g'),180) AS statement FROM pg_stat_statements WHERE dbid=(SELECT oid FROM pg_database WHERE datname='$target') AND userid IN (SELECT oid FROM pg_roles WHERE rolname IN ('pathfinder_correlation_runtime','pathfinder_correlation_owner')) ORDER BY total_exec_time DESC;" > "$warm/correlation-w$trial.statements"
  cat "$warm/correlation-w$trial.statements"
 elif [ "$instrument" = logs ]; then
  echo "===== STATEMENT LOG FALLBACK $trial ====="
  grep -F " $target pathfinder_correlation_runtime " "$warm/postgres.log" > "$warm/correlation-w$trial.statements" || fail "missing statement logs"
  echo "CORRELATION_STATEMENT_LOG lines=$(wc -l < "$warm/correlation-w$trial.statements") path=$warm/correlation-w$trial.statements"
  echo "===== STATEMENT DURATION TOTALS (execute/simple only; ms) ====="
  awk '
   /duration: [0-9.]+ ms/ {
    s=$0; sub(/^.*duration: /,"",s); split(s,a," "); ms=a[1]+0
    if(s ~ / ms[[:space:]]+execute[[:space:]]+[^:]*:[[:space:]]+/) sub(/^.* ms[[:space:]]+execute[[:space:]]+[^:]*:[[:space:]]+/,"",s)
    else if(s ~ / ms[[:space:]]+statement:[[:space:]]+/) sub(/^.* ms[[:space:]]+statement:[[:space:]]+/,"",s)
    else next
    split(s,w," "); key=w[1] " " w[2] " " w[3]
    count[key]++; duration[key]+=ms
   }
   END{for(k in count)printf "%.3f\t%d\t%s\n",duration[k],count[k],k}
  ' "$warm/correlation-w$trial.statements" | sort -nr | head -n 20
  echo "===== TEMPORARY FILE COUNT (logged) ====="
  awk '/temporary file:/{n++} END{print n+0}' "$warm/correlation-w$trial.statements"
 fi
 if [ "$profile" = rp6 ] || [ "$profile" = rp7 ] || [ "$profile" = rp8 ] || [ "$profile" = rp9 ]; then
  echo "===== PRE-ORACLE RELATION AND INDEX COUNTERS $trial ====="
  psql_test -d "$target" -P pager=off -c "SELECT relname,heap_blks_hit,heap_blks_read,idx_blks_hit,idx_blks_read FROM pg_statio_user_tables WHERE schemaname='correlation' ORDER BY heap_blks_hit DESC; SELECT relname,indexrelname,idx_scan,idx_tup_read,idx_tup_fetch FROM pg_stat_user_indexes WHERE schemaname='correlation' ORDER BY idx_tup_fetch DESC; SELECT relname,seq_scan,seq_tup_read,idx_scan,idx_tup_fetch,n_tup_upd,n_tup_hot_upd FROM pg_stat_user_tables WHERE schemaname='correlation' ORDER BY idx_tup_fetch DESC;"
 fi
 # Oracle runs outside the measured projection interval.
 psql_test -d "$target" -v mixed="$mixed" -v originals="$originals" -v records="$records" -f /opt/archive-test-package/reference.sql
 if [ "$profile" = rp8 ] || [ "$profile" = rp9 ]; then
  echo "===== HOURLY STORAGE AND UPDATE COUNTERS $trial ====="
  psql_test -d "$target" -c "SELECT n_tup_upd,n_tup_hot_upd,n_tup_newpage_upd,n_dead_tup,pg_relation_size(relid) AS heap_bytes,pg_indexes_size(relid) AS index_bytes FROM pg_stat_user_tables WHERE schemaname='correlation' AND relname='hourly_activity'"
 fi
 if [ "$profile" = rp7 ]; then
  echo "===== REPORTING QUERY PLANS $trial ====="
  psql_test -d "$target" -P pager=off -c "SET jit=off; ANALYZE correlation.relationship; EXPLAIN (ANALYZE, BUFFERS, TIMING OFF) SELECT relationship_id FROM correlation.relationship WHERE ip='192.0.2.1'::inet AND kind='sni_destination'; EXPLAIN (ANALYZE, BUFFERS, TIMING OFF) SELECT relationship_id FROM correlation.relationship WHERE name='s00.fixture.example' AND kind='sni_destination';"
 fi
 # A second startup against the already projected DB must not change counts.
 rm -f "$runpid"
 jexec -U pfcorrelation "$jname" /bin/sh -c "echo \$\$ > /mnt/archive-warm/correlation-run/active.pid; exec $app --config $config" > "$warm/correlation-restart-w$trial.log" 2>&1 &
 supervisor=$!
 sleep 7
 kill -0 "$supervisor" 2>/dev/null || fail "restart exited"
 pid=$(cat "$runpid"); case "$pid" in ''|*[!0-9]*) fail "invalid restart identity";; esac
 jexec "$jname" /bin/kill -TERM "$pid"
 wait "$supervisor" || fail "restart stop failed"
 supervisor=''
 psql_test -d "$target" -v mixed="$mixed" -v originals="$originals" -v records="$records" -f /opt/archive-test-package/reference.sql
done
zfs list -o name,used,avail,mountpoint "$jds" "fast/$jname" "work/$jname" "cold/$jname"
echo "CORRELATION_C220_FUNCTIONAL_PASS source=$commit jail=$jname profile=$profile records=$total instrumentation=$instrument"
echo "Synthetic evidence, simulated B, warm-cache order bias; not live or sustained capacity acceptance."
echo "Test jail, cluster, and quota-bounded datasets retained; no boot or live configuration changed."
