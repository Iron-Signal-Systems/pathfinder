#!/bin/sh
# Enable the already accepted live development archive. No restart/rebuild.
set -eu
fail(){ echo "ARCHIVE_BOOT_ENABLE_FAIL: $*" >&2; exit 1; }
[ "$(uname -s)" = FreeBSD ] && [ "$(id -u)" = 0 ] || fail "C220 host root required"
[ "$#" = 0 ] || fail "no arguments"
arch=pathfinder-archive; recv=pathfinder-receiver; sor=pathfinder-sor
ar=/fast/jails/roots/$arch; rr=/fast/jails/roots/$recv
ready="$rr/var/db/pathfinder-v6-ready"
fast=/fast/data/pathfinder/archive; warm=/work/pathfinder/archive; cold=/cold/pathfinder/archive
af=/etc/jail.fstab.d/pathfinder-archive.fstab
rf=/etc/jail.fstab.d/pathfinder-receiver.fstab
[ "$(cat "$ready/.retirement-policy")" = pathfinder-retirement-archive-catalog-v2 ] || fail "tiered policy missing"
[ -f /etc/jail.conf.d/pathfinder-archive.conf ] || fail "archive jail config missing"
[ "$(sysrc -n jail_enable)" = YES ] || fail "host jail startup not enabled"
conf=$(sysrc -n jail_conf 2>/dev/null || true)
conf=${conf:-/etc/jail.conf}
grep -Eq '^[[:space:]]*\.include[[:space:]]+"/etc/jail\.conf\.d/\*\.conf";' "$conf" || fail "host jail.conf does not include jail.conf.d"
old=$(sysrc -n jail_list)
case " $old " in *" $recv "*) ;; *) fail "receiver absent from jail_list";; esac
case " $old " in *" $sor "*) ;; *) fail "SoR absent from jail_list";; esac
# Verify exact mount records in both persistent fstab and running mount table.
has_mount(){
 awk -v src="$1" -v dst="$2" -v mode="$3" '
 $1==src && $2==dst && $3=="nullfs" {
 n=split($4,o,","); for(i=1;i<=n;i++)if(o[i]==mode)ok=1
 } END{exit !ok}'
}
check_mount(){
 src=$1; dst=$2; mode=$3; file=$4
 has_mount "$src" "$dst" "$mode" < "$file" || fail "persistent mount missing $dst"
 mount -p | has_mount "$src" "$dst" "$mode" || fail "active mount missing $dst"
}
check_mount "$ready" "$ar/mnt/ready" ro "$af"
check_mount "$fast" "$ar/mnt/fast" rw "$af"
check_mount "$warm" "$ar/mnt/warm" rw "$af"
check_mount "$cold" "$ar/mnt/cold" rw "$af"
for d in bin lib libexec share; do check_mount "/fast/jails/roots/$sor/usr/local/$d" "$ar/usr/local/$d" ro "$af"; done
for d in completion proof ack; do check_mount "$fast/$d" "$rr/mnt/pathfinder-archive-$d" ro "$rf"; done
for ds in fast/pathfinder-archive work/pathfinder-archive cold/pathfinder-archive; do
 case "$(zfs get -H -o value sync "$ds")" in standard|always) ;; *) fail "unsafe dataset sync $ds";; esac
done
for svc in pathfinder_archive_pg pathfinder_archive_writer pathfinder_archive_verifier pathfinder_archive_catalog; do
 jexec "$arch" service "$svc" onestatus || fail "$svc not running"
done
jexec "$recv" service pathfinder_v6_receiver onestatus
jexec "$sor" service pathfinder_v6_a onestatus
jexec "$sor" service pathfinder_v6_b onestatus
# Verify ordering in actual installed rc scripts, not assumed filenames.
jexec "$arch" /bin/sh -c 'rcorder -s nostart /etc/rc.d/* /usr/local/etc/rc.d/*' |
 awk '/\/pathfinder_archive_pg$/{pg=NR} /\/pathfinder_archive_catalog$/{cat=NR} END{exit !(pg>0&&cat>pg)}' || fail "catalog rc ordering"
jexec -U postgres "$arch" /usr/local/bin/psql -X -v ON_ERROR_STOP=1 -h /mnt/warm/socket -p 55432 -d pathfinder_archive_catalog -Atqc "SELECT count(*)>0 AND bool_and(membership_complete AND archive_availability='verified') FROM archive_catalog.original_lookup" | grep -qx t || fail "no verified live archive"
echo "ARCHIVE_BOOT_PREFLIGHT_PASS"
# Only boot flags change. Existing live processes and configured flags stay.
for svc in pathfinder_archive_pg pathfinder_archive_writer pathfinder_archive_verifier pathfinder_archive_catalog; do
 jexec "$arch" sysrc -f "/etc/rc.conf.d/$svc" "${svc}_enable=YES"
 jexec "$arch" /bin/sh -c ". /etc/rc.subr; load_rc_config $svc; test \"\$${svc}_enable\" = YES" || fail "effective enable flag $svc"
done
case " $old " in *" $arch "*) ;; *) sysrc "jail_list=$old $arch";; esac
case " $(sysrc -n jail_list) " in *" $arch "*) ;; *) fail "archive missing from effective jail_list";; esac
echo "ARCHIVE_BOOT_ENABLE_PASS reboot_test=pending"
echo "No service restarted. Existing jail order preserved. No evidence changed."
