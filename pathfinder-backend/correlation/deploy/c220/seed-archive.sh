#!/bin/sh
# Explicitly isolated test. No live service, schema, dataset or mount changes.
# Invoke as root in a dedicated test jail (Linux CI also supported).
set -eu
umask 022
fail(){ echo "ARCHIVE_ACCEPTANCE_FAIL: $*" >&2; exit 1; }
[ "$#" -eq 4 ] || fail "usage: acceptance.sh BIN_DIR NEW_FAST_TEST_ROOT NEW_COLD_TEST_ROOT DATABASE"
bin=$1; fast=$2; cold=$3; db=$4
[ "$(id -u)" = 0 ] || fail "root required for isolated role separation"
case "$db" in pathfinder_archive_test_*) ;; *) fail "dedicated test database name required";; esac
[ "${PGDATABASE:-}" = "$db" ] || fail "PGDATABASE mismatch"
[ "${PGUSER:-}" = pathfinder_archive_ingester ] || fail "least privilege ingester required"
for p in "$bin" "$fast" "$cold"; do
 case "$p" in /*) ;; *) fail "absolute path required";; esac
 case "$p" in *[!a-zA-Z0-9_./-]*|*/../*|*/..|*/./*|*/.|*//*) fail "unsafe path";; esac
done
case "$fast" in */pathfinder-archive-test-*) ;; *) fail "isolated fast root required";; esac
case "$cold" in */pathfinder-archive-test-*) ;; *) fail "isolated cold root required";; esac
[ "$fast" != "$cold" ] || fail "fast and cold roots overlap"
case "$fast/" in "$cold/"*) fail "nested roots";; esac
case "$cold/" in "$fast/"*) fail "nested roots";; esac
for p in "$fast" "$cold"; do [ ! -e "$p" ] && [ ! -L "$p" ] || fail "test root exists: $p"; done
for name in pathfinder-archive pathfinder-correlation-fixture; do [ -x "$bin/$name" ] || fail "missing $name"; done
# Five distinct pre-provisioned identities in one shared read group.
# Never create or modify accounts automatically.
receiver=pfarchtestrecv
writer=pfarchtestwrite
verifier=pfarchtestverify
catalog=pfarchtestcat
buser=pfarchtestb
group=pfarchtestread
ids=""
for user in "$receiver" "$writer" "$verifier" "$catalog" "$buser"; do
 uid=$(id -u "$user") || fail "missing identity $user"
 [ "$uid" -gt 0 ] || fail "root role"
 case " $ids " in *" $uid "*) fail "duplicate UID";; esac
 ids="$ids $uid"
 [ "$(id -gn "$user")" = "$group" ] || fail "wrong primary group: $user"
done
# Shell commands below contain only validated absolute paths and literal flags.
as(){
 user=$1; shift
 case "$(uname -s)" in
 FreeBSD) su -m "$user" -c "exec $*" ;;
 Linux) runuser -u "$user" -- "$@" ;;
 *) fail "unsupported platform";;
 esac
}
mkdir "$fast" "$cold"
chown "$writer:$group" "$cold"; chmod 0750 "$cold"
chmod 0755 "$fast"
ready="$fast/archive-test-ready"; feed="$fast/completion"; proof="$fast/proof"; ack="$fast/ack"; b="$fast/b"
for pair in "$receiver:$ready" "$writer:$feed" "$verifier:$proof" "$catalog:$ack" "$buser:$b"; do
 user=${pair%%:*}; p=${pair#*:}
 mkdir "$p"; chown "$user:$group" "$p"; chmod 0750 "$p"
done
for pair in "$writer:writer" "$verifier:verifier" "$catalog:catalog"; do
 user=${pair%%:*}; role=${pair#*:}
 p="$fast/state-$role"; mkdir "$p"; chown "$user:$group" "$p"; chmod 0700 "$p"
done
touch "$ready/.archive-acceptance"; chmod 0444 "$ready/.archive-acceptance"
# Verify non-owner write denial on all protected role roots.
for pair in "$receiver:$ready" "$writer:$cold" "$writer:$feed" "$verifier:$proof" "$catalog:$ack" "$buser:$b"; do
 owner=${pair%%:*}; p=${pair#*:}
 for user in "$receiver" "$writer" "$verifier" "$catalog" "$buser"; do
  as "$user" /bin/test -r "$p" || fail "read denied $user $p"
  if [ "$user" = "$owner" ]; then as "$user" /bin/test -w "$p" || fail "owner write denied"
  else as "$user" /bin/test ! -w "$p" || fail "cross-role write allowed $user $p"; fi
 done
done
fixture(){ action=$1; user=$2; as "$user" "$bin/pathfinder-correlation-fixture" --action "$action" --profile "${FIXTURE_PROFILE:-rp1}" --originals "${FIXTURE_ORIGINALS:-16}" --records "${FIXTURE_RECORDS:-5000}" --ready "$ready" --b "$b" --completion "$feed" --proof "$proof" --ack "$ack"; }
write(){ as "$writer" "$bin/pathfinder-archive" --role writer --ready "$ready" --cold "$cold" --completion "$feed" --state "$fast/state-writer" --compression-level 8 --min-free-bytes 1073741824 --zstd "${ZSTD_PATH:-/usr/bin/zstd}" --once; }
verify(){ as "$verifier" "$bin/pathfinder-archive" --role verifier --ready "$ready" --cold "$cold" --completion "$feed" --proof "$proof" --state "$fast/state-verifier" --zstd "${ZSTD_PATH:-/usr/bin/zstd}" --once; }
register(){ as "$catalog" "$bin/pathfinder-archive" --role catalog --ready "$ready" --cold "$cold" --completion "$feed" --proof "$proof" --ack "$ack" --state "$fast/state-catalog" --database "$db" --once; }
fixture seed "$receiver"
fixture b-proof "$buser"
fixture hold "$receiver"
write
fixture hold "$receiver"
verify
fixture hold "$receiver"
register
# Restart all roles and prove normal polling skips completed operations.
write
verify
register
fixture retire "$receiver"
fixture replay "$receiver"
write
verify
register
# No pending objects remain. Cold archives and retired receipts survive.
for spec in "$feed:*.archive-published.json" "$proof:*.archive-verified.json" "$proof:*.archive-membership.json" "$ack:*.catalog-registered.json" "$ready:*.ndjson"; do
 p=${spec%%:*}; pattern=${spec#*:}
 [ -z "$(find "$p" -maxdepth 1 -type f -name "$pattern" -print)" ] || fail "pending objects retained $p"
done
keys=$(fixture keys "$receiver")
for key in $keys; do
 shard=$(printf %.2s "$key")
 [ -f "$cold/$shard/$key/manifest.json" ] || fail "manifest lost"
 [ -f "$ready/retired/$key.receipt.json" ] || fail "receipt lost"
 [ -f "$ready/retired/$key.tiered-retired.json" ] || fail "completion lost"
 "${ZSTD_PATH:-/usr/bin/zstd}" -q -t "$cold/$shard/$key/original.ndjson.zst" || fail "cold object corrupt"
 # Verify exact decoded bytes against receiver receipt, after cleanup.
 expected=$(sed -n 's/.*"sha256":"\([0-9a-f]*\)".*/\1/p' "$ready/retired/$key.receipt.json")
 [ "${#expected}" = 64 ] || fail "receipt digest missing"
 case "$(uname -s)" in
 FreeBSD) actual=$("${ZSTD_PATH:-/usr/bin/zstd}" -q -d -c "$cold/$shard/$key/original.ndjson.zst" | sha256 -q);;
 Linux) actual=$("${ZSTD_PATH:-/usr/bin/zstd}" -q -d -c "$cold/$shard/$key/original.ndjson.zst" | sha256sum | cut -d ' ' -f 1);;
 esac
 [ "$actual" = "$expected" ] || fail "restored SHA mismatch"
done
echo "CORRELATION_ARCHIVE_FIXTURE_PASS B=simulated fast=$fast cold=$cold database=$db"
echo "Test roots retained for inspection. No live changes."
