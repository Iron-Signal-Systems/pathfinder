#!/bin/sh
# Canonical SHA-256 manifest, identical on FreeBSD and GNU/Linux.
# Run from the verified package directory. No optional GNU utilities on FreeBSD.
set -eu
export LC_ALL=C
for dir in bin rc.d sql examples; do
 [ -d "$dir" ] && [ ! -L "$dir" ] || exit 1
done
if [ -x /sbin/sha256 ]; then
 digest(){ /sbin/sha256 -q "$1"; }
elif [ -x /usr/bin/sha256 ]; then
 digest(){ /usr/bin/sha256 -q "$1"; }
elif command -v sha256 >/dev/null 2>&1; then
 digest(){ sha256 -q "$1"; }
elif command -v sha256sum >/dev/null 2>&1; then
 digest(){ out=$(sha256sum "$1") || return 1; printf '%s\n' "${out%% *}"; }
else
 echo "No SHA-256 utility available" >&2; exit 1
fi
for file in BUILD-INFO INSTALL.md *.sh bin/* rc.d/* sql/* examples/*; do
 [ -f "$file" ] && [ ! -L "$file" ] || exit 1
 case "$file" in *[!A-Za-z0-9_./-]*) exit 1;; esac
 sum=$(digest "$file") || exit 1
 case "$sum" in *[!0-9a-f]*|'') exit 1;; esac
 [ "${#sum}" = 64 ] || exit 1
 printf '%s  %s\n' "$sum" "$file"
done
