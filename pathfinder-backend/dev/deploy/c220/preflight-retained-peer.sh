#!/bin/sh
# Read-only actual FreeBSD peer authentication acceptance, after isolated
# schema preflight and explicit LOGIN provisioning. No service activation.
set -eu
fail(){ echo "PATHFINDER_RETAINED_PEER_PREFLIGHT_FAILED: $*" >&2; exit 1; }
[ "$#" = 2 ] || fail "usage: preflight-retained-peer.sh SOR_JAIL UNIX_SOCKET_DIRECTORY"
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] || fail "FreeBSD host root required"
jail=$1; socket=$2
[ "$(hostname -s)" = c220 ] && [ "$jail" = pathfinder-sor ] || fail "exact C220 Pathfinder SoR required"
case "$jail" in *[!a-zA-Z0-9_-]*) fail "invalid jail";; esac
root=$(jls -j "$jail" -h path | awk 'NR==2{print $1}')
[ "$root" = /fast/jails/roots/pathfinder-sor ] || fail "exact existing Pathfinder SoR root required"
[ "$(realpath "$root")" = "$root" ] || fail "noncanonical jail root"
case "$socket" in /*) ;; *) fail "absolute Unix socket directory required";; esac
case "$socket" in *[!a-zA-Z0-9_./-]*) fail "invalid socket path";; esac
[ "$(jexec "$jail" realpath "$socket")" = "$socket" ] || fail "noncanonical socket path"
jexec "$jail" test -S "$socket/.s.PGSQL.5432" || fail "missing local PostgreSQL socket"
# Explicit socket, port, database and user; empty environment and -w
# prevent password, TCP, PG* environment and .pgpass fallback.
query(){
 os_user=$1; db_user=$2; sql=$3
 jexec -U "$os_user" "$jail" /usr/bin/env -i PATH=/usr/local/bin:/usr/bin:/bin PGCONNECT_TIMEOUT=5 PGPASSFILE=/dev/null PGSERVICEFILE=/dev/null /usr/local/bin/psql -X -w -h "$socket" -p 5432 -U "$db_user" -d pathfinder_c1_clone -Atq -v ON_ERROR_STOP=1 -c "$sql"
}
oid=""
for side in a b c reclaim maintenance; do
 role=pf_retained_$side
 [ "$(jexec "$jail" id -u "$role")" -gt 0 ] || fail "non-root identity required: $role"
 read_only=off; [ "$side" != b ] || read_only=on
 result=$(query "$role" "$role" "SELECT session_user||':'||current_user||':'||(SELECT oid::text FROM pg_database WHERE datname=current_database()) FROM pg_roles WHERE rolname=current_user AND current_database()='pathfinder_c1_clone' AND inet_server_addr() IS NULL AND current_setting('server_version_num')::integer BETWEEN 180000 AND 189999 AND current_setting('default_transaction_read_only')='$read_only' AND current_setting('synchronous_commit')='on' AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls) AND NOT EXISTS(SELECT 1 FROM pg_database WHERE datname='pathfinder' AND has_database_privilege(current_user,oid,'CONNECT'))") || fail "peer login failed: $role"
 case "$result" in "$role:$role:"*) ;; *) fail "unsafe peer session: $role";; esac
 actual=${result##*:}
 case "$actual" in ''|*[!0-9]*) fail "invalid database OID";; esac
 [ -z "$oid" ] || [ "$oid" = "$actual" ] || fail "database identity differs"
 oid=$actual
 echo "RETAINED_PEER_IDENTITY_PASS role=$role database_oid=$oid"
done
# Test every off-diagonal pair. A misconfigured shared peer map or trust
# rule must not let one retained OS identity use another role.
for side in a b c reclaim maintenance; do
 for other in a b c reclaim maintenance; do
  [ "$side" != "$other" ] || continue
  if query "pf_retained_$side" "pf_retained_$other" "SELECT 1" >/dev/null 2>&1; then
   fail "cross-role login accepted: $side -> $other"
  fi
 done
done
echo "PATHFINDER_RETAINED_PEER_PREFLIGHT_PASS identities=5 cross_role_denials=20 writes=0 activation=false"
