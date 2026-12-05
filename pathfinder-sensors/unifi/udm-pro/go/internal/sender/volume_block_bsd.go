//go:build freebsd || darwin

package sender

import "syscall"

func allocationBlockSize(st *syscall.Statfs_t)uint64{
 if st.Bsize>0{return uint64(st.Bsize)}
 return 0
}
