#!/bin/sh
# Disposable CI only: run actual backend connection checks and empty
# READY loops under separate OS accounts with PostgreSQL local peer auth.
set -eu
[ "$#" = 1 ] && [ "$1" = pf-a-stage ] || { echo "disposable CI container required" >&2; exit 1; }
container=$1
root=/tmp/pf-peer-fixture
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go test -c -o "$tmp/stages" ./sensorc1
go test -c -o "$tmp/maintenance" ./retention
pg(){ docker exec -u postgres -i "$container" psql -X -v ON_ERROR_STOP=1 -U postgres -d pathfinder_c1_clone "$@"; }
[ "$(pg -Atc 'SELECT current_database()')" = pathfinder_c1_clone ]
[ "$(pg -Atc 'SELECT count(*) FROM pathfinder.sensor_batch')" = 0 ]
socket=$(pg -Atc 'SHOW unix_socket_directories')
case "$socket" in /*) ;; *) exit 1;; esac
case "$socket" in *[!A-Za-z0-9_./-]*) exit 1;; esac
contract=$(pg -Atc 'SELECT pathfinder_c_retained.retained_contract()')
hba=$(pg -Atc 'SHOW hba_file')
# All setup is confined to the disposable container. The outer CI
# workflow destroys it even when any check fails.
docker exec -u 0 -i "$container" sh -s -- "$root" "$hba" <<'SH'
set -eu
root=$1; hba=$2
groupadd pf_peer_read
mkdir -p "$root"
chmod 755 "$root"
for side in a b c reclaim maintenance; do
 user=pf_retained_$side
 useradd -M -s /usr/sbin/nologin -G pf_peer_read "$user"
 mkdir "$root/state-$side"
 chown "$user" "$root/state-$side"
 chmod 700 "$root/state-$side"
done
for name in ready b c; do
 mkdir "$root/$name"
 chown root:pf_peer_read "$root/$name"
 chmod 750 "$root/$name"
done
chown pf_retained_b:pf_peer_read "$root/b"
chown pf_retained_c:pf_peer_read "$root/c"
cp "$hba" "$hba.peer-fixture-original"
# The first applicable local rule requires an exact OS/database user.
sed -i '1i local pathfinder_c1_clone all peer' "$hba"
SH
pg -c "ALTER ROLE pf_retained_a LOGIN; ALTER ROLE pf_retained_b LOGIN; ALTER ROLE pf_retained_c LOGIN; ALTER ROLE pf_retained_reclaim LOGIN; ALTER ROLE pf_retained_maintenance LOGIN; INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES('00000000-0000-0000-0000-000000000298','peer-runtime-fixture','fixture','Peer fixture'); SELECT pg_reload_conf();"
docker cp "$tmp/stages" "$container:$root/stages"
docker cp "$tmp/maintenance" "$container:$root/maintenance"
docker exec -u 0 "$container" chmod 755 "$root/stages" "$root/maintenance"
for side in a b c reclaim; do
 docker exec -u "pf_retained_$side" -e PF_RETAINED_PEER_SLOT_MODE=1 -e PF_RETAINED_PEER_SIDE="$side" -e PF_RETAINED_PEER_ROOT="$root" -e PF_RETAINED_PEER_SOCKET="$socket" -e PF_RETAINED_PEER_CONTRACT="$contract" "$container" "$root/stages" -test.v -test.run '^TestRetainedPeerRuntime$'
done
docker exec -u pf_retained_a -e PF_RETAINED_PEER_SIDE=b -e PF_RETAINED_PEER_DENY=1 -e PF_RETAINED_PEER_ROOT="$root" -e PF_RETAINED_PEER_SOCKET="$socket" -e PF_RETAINED_PEER_CONTRACT="$contract" "$container" "$root/stages" -test.v -test.run '^TestRetainedPeerRuntime$'
docker exec -u pf_retained_maintenance -e PF_RETAINED_PEER_SOCKET="$socket" "$container" "$root/maintenance" -test.v -test.run '^TestRetainedMaintenancePeer$'
# Restore original database admission for the remaining SET ROLE tests.
pg -c "DELETE FROM pathfinder.sensor WHERE sensor_key='peer-runtime-fixture'; ALTER ROLE pf_retained_a NOLOGIN; ALTER ROLE pf_retained_b NOLOGIN; ALTER ROLE pf_retained_c NOLOGIN; ALTER ROLE pf_retained_reclaim NOLOGIN; ALTER ROLE pf_retained_maintenance NOLOGIN;"
docker exec -u 0 "$container" sh -c 'cat "$1.peer-fixture-original" > "$1"; rm "$1.peer-fixture-original"' sh "$hba"
pg -c 'SELECT pg_reload_conf()'
echo RETAINED_PEER_RUNTIME_PASS
