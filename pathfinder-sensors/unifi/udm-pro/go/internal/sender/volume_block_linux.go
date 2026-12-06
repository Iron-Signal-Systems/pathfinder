//go:build linux

package sender

import "syscall"

// Linux statfs reports block counts in fundamental fragment-size units.
func allocationBlockSize(st *syscall.Statfs_t)uint64{
 if st.Frsize>0{return uint64(st.Frsize)}
 if st.Bsize>0{return uint64(st.Bsize)}
 return 0
}
