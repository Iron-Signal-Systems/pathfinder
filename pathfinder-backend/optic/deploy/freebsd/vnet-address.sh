#!/bin/sh
# Pure validation; no network commands.
set -eu
[ "$#" = 4 ] || exit 1
case "$1" in *[!A-Za-z0-9]*) exit 1;; esac
case "$2" in *[!0-9]*) exit 1;; esac
case "$3" in *[!0-9./]*) exit 1;; esac
case "$4" in *[!0-9.]*) exit 1;; esac
printf '%s\n' "$1" | grep -Eq '^bridge(0|[1-9][0-9]{0,3})$' || exit 1
printf '%s\n' "$2" | grep -Eq '^(0|[1-9][0-9]{0,3})$' || exit 1
printf '%s\n' "$3" "$4" | awk '
function ipv4(s, a,n,i,v) {
 n=split(s,a,"."); if(n!=4)return -1;
 v=0;for(i=1;i<=4;i++){if(a[i]!~/^(0|[1-9][0-9]*)$/||length(a[i])>3||a[i]>255)return -1;v=v*256+a[i]}
 if(a[1]==0||a[1]==127||a[1]>=224)return -1;return v
}
NR==1{
 if(split($0,c,"/")!=2||c[2]!~/^[1-9][0-9]?$/||c[2]>30||c[2]<8)exit 1
 ip=ipv4(c[1]);size=2^(32-c[2]);if(ip<0||ip%size==0||ip%size==size-1)exit 1
}
NR==2{
 gw=ipv4($0);if(gw<0||gw==ip||int(gw/size)!=int(ip/size)||gw%size==0||gw%size==size-1)exit 1
}'
