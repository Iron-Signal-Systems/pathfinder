#!/bin/sh
# Fresh dedicated OPTIC host provisioning. Plan is read-only. No shared PF,
# jail.conf, loader.conf, existing dataset, or Pathfinder service changes.
set -eu
umask 077
fail(){ echo "OPTIC_HOST_PROVISION_FAILED: $*" >&2; exit 1; }
[ "$#" = 10 ] || fail "usage: provision-host.sh plan|apply EXPECTED_SHA PREP_DIR BASE_TXZ BASE_SHA256 BRIDGE EPAIR_ID RESERVED_IPV4/CIDR GATEWAY RESOLV_CONF"
action=$1; sha=$2; prep=$3; base=$4; basehash=$5; bridge=$6; epair=$7; cidr=$8; gateway=$9; shift 9; resolver=$1
ip=${cidr%/*}
case "$action" in plan|apply) ;; *) fail "plan or apply required";; esac
[ "$(uname -s)" = FreeBSD ] && [ "$(uname -m)" = amd64 ] && [ "$(sysctl -n security.jail.jailed)" = 0 ] || fail "FreeBSD amd64 host required"
[ "$(id -u)" = 0 ] || fail "root required"
pkg=$(cd "$(dirname "$0")" && pwd -P)
sh "$pkg/verify-package.sh" "$sha"
case "$prep" in /*) ;; *) fail "absolute preparation path required";; esac
[ -d "$prep" ] && [ ! -L "$prep" ] && [ "$(stat -f '%u:%Lp' "$prep")" = 0:700 ] || fail "private root preparation required"
for n in storage.env foundation.json runtime.json resource.seed; do
 [ -f "$prep/$n" ] && [ ! -L "$prep/$n" ] && [ "$(stat -f '%u:%Lp' "$prep/$n")" = 0:600 ] || fail "invalid preparation file $n"
done
value(){ v=$(sed -n "s/^$1=//p" "$prep/storage.env"); [ -n "$v" ] || fail "missing $1"; printf '%s' "$v"; }
num(){ v=$(value "$1"); case "$v" in *[!0-9]*|'') fail "invalid numeric $1";; esac; [ "$v" -ge 1 ] && [ "$v" -le 1048576 ] || fail "numeric range $1"; printf '%s' "$v"; }
pool=$(value POOL); scope=$(value SCOPE)
case "$pool" in [A-Za-z]*) ;; *) fail "invalid pool";; esac
case "$pool:$scope:$bridge" in *[!A-Za-z0-9_.:-]*) fail "invalid identifier";; esac
case "$pool" in *:*) fail "invalid pool";; esac
case "$scope" in *:*) fail "invalid scope";; esac
sh "$pkg/vnet-address.sh" "$bridge" "$epair" "$cidr" "$gateway" || fail "invalid VNET configuration"
quota=$(num PARENT_GIB); db=$(num DATABASE_GIB); art=$(num ARTIFACTS_GIB); stage=$(num STAGING_GIB); jailg=$(num JAIL_GIB); run=$(num RUNTIME_GIB); reserve=$(num RECOVERY_GIB); cpu=$(num CPU_PERCENT); mem=$(num MEMORY_MIB)
[ "$((db+art+stage+jailg+run+reserve))" -le "$quota" ] && [ "$cpu" -le 100 ] || fail "resource bounds"
bridge_info=$(ifconfig "$bridge") || fail "bridge missing"
printf '%s\n' "$bridge_info" | grep -q 'groups: bridge' || fail "not a bridge interface"
mtu=$(printf '%s\n' "$bridge_info" | awk 'NR==1{for(i=1;i<NF;i++)if($i=="mtu")print $(i+1)}')
case "$mtu" in ''|*[!0-9]*) fail "invalid bridge MTU";; esac
[ "$mtu" -ge 1500 ] && [ "$mtu" -le 9216 ] || fail "unsupported bridge MTU"
for side in a b; do if ifconfig "epair$epair$side" >/dev/null 2>&1; then fail "epair already exists"; fi; done
if ifconfig -a | awk -v ip="$ip" '$1=="inet"&&$2==ip{found=1}END{exit !found}'; then fail "address already assigned"; fi
require=$(value REQUIRE_RACCT)
case "$require" in
 true) [ "$(sysctl -n kern.racct.enable)" = 1 ] || fail "enforced mode requires active RACCT";;
 false) ;;
 *) fail "invalid REQUIRE_RACCT";;
esac
[ "$(zpool list -H -o health "$pool")" = ONLINE ] || fail "warm pool not ONLINE"
avail=$(zfs get -Hp -o value available "$pool")
[ "$avail" -ge "$(((quota+reserve)*1073741824))" ] || fail "insufficient warm pool capacity"
[ -f "$base" ] && [ ! -L "$base" ] && [ -f "$resolver" ] && [ ! -L "$resolver" ] || fail "base and resolver files required"
[ "$(sha256 -q "$base")" = "$basehash" ] || fail "trusted base digest mismatch"
parent="$pool/pathfinder-optic"; root=/var/opt/pathfinder-optic; jr="$root/jail"; conf=/usr/local/etc/pathfinder-optic
for n in "$root" "$conf" /usr/local/bin/pathfinder-optic-hostsample /usr/local/etc/rc.d/pathfinder_optic_hostsample /etc/rc.conf.d/pathfinder_optic_hostsample; do
 [ ! -e "$n" ] && [ ! -L "$n" ] || fail "destination exists: $n"
done
if zfs list -H "$parent" >/dev/null 2>&1; then fail "dataset exists"; fi
if jls -j pathfinder-optic jid >/dev/null 2>&1; then fail "jail exists"; fi
[ ! -e /etc/jail.conf.d/pathfinder-optic.conf ] || fail "existing jail configuration"
if [ -f /etc/jail.conf ] && grep -q 'pathfinder-optic' /etc/jail.conf; then fail "existing jail configuration"; fi
ncpu=$(sysctl -n hw.ncpu); cpulimit=$((ncpu*cpu))
echo "OPTIC_PLAN parent=$parent root=$jr cidr=$cidr bridge=$bridge epair=$epair gateway=$gateway mtu=$mtu quota_gib=$quota memory_budget_mib=$mem cpu_budget_pcpu=$cpulimit require_racct=$require"
echo "No PF/NAT changes; operator must reserve IP/epair and verify existing net-core routing, DNS and outbound HTTPS."
[ "$action" = apply ] || exit 0
# No destructive rollback: retain partial dedicated resources for inspection.
trap 'echo "OPTIC_PROVISION_INTERRUPTED: inspect dedicated resources; no automatic deletion" >&2' 1 2 15
zfs create -o mountpoint="$root" -o quota="${quota}G" -o compression=lz4 -o atime=off "$parent"
zfs create -o mountpoint="$jr" -o quota="${jailg}G" "$parent/jail"
tar -xpf "$base" -C "$jr"
[ -x "$jr/bin/sh" ] && [ -f "$jr/etc/master.passwd" ] || fail "base extraction incomplete"
install -d -m 0755 "$jr/var/db/optic" "$jr/var/db/optic/resource" "$root/samples"
chmod 0755 "$root/samples"
zfs create -o mountpoint="$jr/var/db/optic/database" -o quota="${db}G" "$parent/database"
zfs create -o mountpoint="$jr/var/db/optic/artifacts" -o quota="${art}G" "$parent/artifacts"
zfs create -o mountpoint="$jr/var/db/optic/staging" -o quota="${stage}G" "$parent/staging"
zfs create -o mountpoint="$jr/var/db/optic/runtime" -o quota="${run}G" "$parent/runtime"
# Lock/receipt data live on the runtime dataset; nullfs mounts created by jail.
mkdir -p "$jr/var/db/optic/runtime/lock" "$jr/var/db/optic/runtime/receipts" "$jr/var/db/optic/lock" "$jr/var/db/optic/receipts"
chmod 0700 "$jr/var/db/optic/runtime/lock" "$jr/var/db/optic/runtime/receipts"
install -d -m 0700 "$conf"
install -m 0600 "$prep/resource.seed" "$conf/resource.seed"
install -m 0644 "$prep/foundation.json" "$conf/foundation.json"
for dir in usr/local usr/local/etc usr/local/etc/pathfinder-optic; do
 install -d -o root -g wheel -m 0755 "$jr/$dir"
done
install -m 0644 "$prep/foundation.json" "$jr/usr/local/etc/pathfinder-optic/foundation.json"
install -m 0644 "$prep/runtime.json" "$jr/usr/local/etc/pathfinder-optic/runtime.json"
install -m 0644 "$resolver" "$jr/etc/resolv.conf"
install -m 0555 "$pkg/vnet-link.sh" "$conf/vnet-link.sh"
cat > "$jr/etc/rc.conf" <<EOF
hostname="pathfinder-optic"
ifconfig_epair${epair}b="inet $cidr mtu $mtu up"
defaultrouter="$gateway"
ipv6_activate_all_interfaces="NO"
sshd_enable="NO"
sendmail_enable="NONE"
EOF
cat > "$conf/jail.conf" <<EOF
pathfinder-optic {
 path = "$jr";
 host.hostname = "pathfinder-optic";
 vnet;
 sysvshm = new;
 sysvsem = new;
 sysvmsg = new;
 vnet.interface = "epair${epair}b";
 exec.prestart = "/bin/sh $conf/vnet-link.sh attach $bridge $epair $mtu";
 exec.poststop = "/bin/sh $conf/vnet-link.sh detach $bridge $epair $mtu";
 persist;
 mount.devfs;
 mount.fstab = "$conf/jail.fstab";
 exec.clean;
 exec.start = "/bin/sh /etc/rc";
 exec.stop = "/bin/sh /etc/rc.shutdown";
}
EOF
cat > "$conf/jail.fstab" <<EOF
$root/samples $jr/var/db/optic/resource nullfs ro 0 0
$jr/var/db/optic/runtime/lock $jr/var/db/optic/lock nullfs rw 0 0
$jr/var/db/optic/runtime/receipts $jr/var/db/optic/receipts nullfs rw 0 0
EOF
# Persistent read-only resource mount is outside volatile /var/run.
printf '%s\n' "$require" > "$conf/require-racct"
if [ "$require" = true ]; then
cat > "$conf/limits" <<EOF
jail:pathfinder-optic:pcpu:deny=$cpulimit/jail
jail:pathfinder-optic:memoryuse:deny=$((mem*1048576))/jail
EOF
else
 : > "$conf/limits"
fi
sh "$pkg/install-files.sh" host "$sha"
# Dedicated rc.conf.d fragment; refuse overwrite.
install -d -m 0755 /etc/rc.conf.d
[ ! -e /etc/rc.conf.d/pathfinder_optic_hostsample ] || fail "existing host sampler rc configuration"
cat > /etc/rc.conf.d/pathfinder_optic_hostsample <<EOF
pathfinder_optic_hostsample_enable="NO"
pathfinder_optic_hostsample_parent="$parent"
pathfinder_optic_hostsample_scope="$scope"
pathfinder_optic_hostsample_dir="$root/samples"
pathfinder_optic_hostsample_require_racct="$require"
EOF
echo "OPTIC_HOST_PROVISIONED jail_started=false provider_activation=false"
echo "Use start-jail.sh $sha to start the isolated jail with the selected resource policy."
