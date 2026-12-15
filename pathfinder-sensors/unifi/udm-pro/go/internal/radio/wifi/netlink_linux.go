//go:build linux && (amd64 || arm64)

package wifi

import (
 "context"
 "encoding/binary"
 "errors"
 "fmt"
 "syscall"
 "time"
)

const (
 genlControl=16
 ctrlGetFamily=3
 ctrlNewFamily=1
 cmdGetScan=32
 cmdNewScanResults=34
 maxDumpEntries=4096
 maxDumpBytes=16<<20
)

func encodeAttr(kind uint16,value []byte)[]byte{
 n:=4+len(value)
 b:=make([]byte,(n+3)&^3)
 binary.LittleEndian.PutUint16(b,uint16(n))
 binary.LittleEndian.PutUint16(b[2:],kind)
 copy(b[4:],value)
 return b
}
func request(family uint16,cmd,version byte,flags uint16,seq,pid uint32,attrs []byte)[]byte{
 b:=make([]byte,20+len(attrs))
 binary.LittleEndian.PutUint32(b,uint32(len(b)))
 binary.LittleEndian.PutUint16(b[4:],family)
 binary.LittleEndian.PutUint16(b[6:],flags|syscall.NLM_F_REQUEST)
 binary.LittleEndian.PutUint32(b[8:],seq)
 binary.LittleEndian.PutUint32(b[12:],pid)
 b[16],b[17]=cmd,version
 copy(b[20:],attrs)
 return b
}

func kernelStatus(data []byte)error{
 if len(data)<4{return errors.New("short netlink status")}
 n:=int32(binary.LittleEndian.Uint32(data))
 if n<0{return syscall.Errno(-int64(n))}
 if n>0{return errors.New("unexpected positive netlink status")}
 return nil
}

// exchange is synchronous and uses a private unicast netlink socket.
// Incomplete dumps, unexpected messages and kernel errors fail closed.
func exchange(ctx context.Context,fd int,pid uint32,family uint16,seq uint32,dump bool,req []byte,visit func([]byte)error)error{
 if err:=ctx.Err();err!=nil{return err}
 if err:=syscall.Sendto(fd,req,0,&syscall.SockaddrNetlink{Family:syscall.AF_NETLINK});err!=nil{return err}
 buf:=make([]byte,128<<10)
 total:=0
 for{
  if err:=ctx.Err();err!=nil{return err}
  n,_,flags,from,err:=syscall.Recvmsg(fd,buf,nil,0)
  if err==syscall.EAGAIN||err==syscall.EINTR{continue}
  if err!=nil{return err}
  sender,ok:=from.(*syscall.SockaddrNetlink)
  if !ok||sender.Pid!=0||sender.Groups!=0||flags&syscall.MSG_TRUNC!=0||n<=0||n>len(buf){return errors.New("invalid or truncated kernel netlink datagram")}
  total+=n
  if total>maxDumpBytes{return errors.New("netlink exchange exceeds byte limit")}
  messages,err:=syscall.ParseNetlinkMessage(buf[:n])
  if err!=nil||len(messages)==0{return errors.New("invalid netlink message framing")}
  for i,m:=range messages{
   if m.Header.Seq!=seq||(m.Header.Pid!=pid&&m.Header.Pid!=0){return errors.New("unexpected netlink response identity")}
   if m.Header.Flags&0x10!=0{return errors.New("kernel interrupted netlink dump")}
   switch m.Header.Type{
   case syscall.NLMSG_ERROR:
    if err=kernelStatus(m.Data);err!=nil{return err}
    continue
   case syscall.NLMSG_DONE:
    if !dump||i!=len(messages)-1{return errors.New("unexpected netlink completion")}
    if len(m.Data)>0{return kernelStatus(m.Data)}
    return nil
   case syscall.NLMSG_OVERRUN:return errors.New("netlink overrun")
   default:
    if m.Header.Type!=family||len(m.Data)<4{return errors.New("unexpected generic netlink response")}
    if err=visit(m.Data);err!=nil{return err}
    if !dump{
     if i!=len(messages)-1{return errors.New("unexpected extra family response")}
     return nil
    }
   }
  }
 }
}

type DumpStats struct{
 Entries uint64 `json:"entries"`
 Complete bool `json:"complete"`
}

// ReadCache retrieves BSS records without triggering a scan or changing
// association. The callback receives partial data if an exchange fails;
// only a completed dump may be treated as a complete cache snapshot.
func ReadCache(ctx context.Context,index uint32,emit func(BSS)error)(stats DumpStats,err error){
 if index==0||emit==nil{return stats,errors.New("invalid cache request")}
 if _,ok:=ctx.Deadline();!ok{return stats,errors.New("cache request requires deadline")}
 fd,err:=syscall.Socket(syscall.AF_NETLINK,syscall.SOCK_RAW|syscall.SOCK_CLOEXEC,syscall.NETLINK_GENERIC)
 if err!=nil{return stats,err}
 defer syscall.Close(fd)
 if err=syscall.Bind(fd,&syscall.SockaddrNetlink{Family:syscall.AF_NETLINK});err!=nil{return stats,err}
 local,err:=syscall.Getsockname(fd)
 if err!=nil{return stats,err}
 addr,ok:=local.(*syscall.SockaddrNetlink)
 if !ok||addr.Pid==0{return stats,errors.New("invalid local netlink address")}
 tv:=syscall.NsecToTimeval(int64(200*time.Millisecond))
 if err=syscall.SetsockoptTimeval(fd,syscall.SOL_SOCKET,syscall.SO_RCVTIMEO,&tv);err!=nil{return stats,err}
 if err=syscall.SetsockoptTimeval(fd,syscall.SOL_SOCKET,syscall.SO_SNDTIMEO,&tv);err!=nil{return stats,err}
 var family uint16
 err=exchange(ctx,fd,addr.Pid,genlControl,1,false,request(genlControl,ctrlGetFamily,2,0,1,addr.Pid,encodeAttr(2,[]byte("nl80211\x00"))),func(data []byte)error{
  if data[0]!=ctrlNewFamily{return errors.New("unexpected controller command")}
  attrs,e:=attributes(data[4:]);if e!=nil{return e}
  for _,a:=range attrs{if a.rawType&attrMask==1{
   if family!=0{return ErrMalformed}
   v,e:=u16(a.value);if e!=nil{return e};family=*v
  }}
  if family<=genlControl{return errors.New("invalid nl80211 family ID")}
  return nil
 })
 if err!=nil{return stats,fmt.Errorf("resolve nl80211: %w",err)}
 var ifindex [4]byte
 binary.LittleEndian.PutUint32(ifindex[:],index)
 err=exchange(ctx,fd,addr.Pid,family,2,true,request(family,cmdGetScan,1,syscall.NLM_F_DUMP,2,addr.Pid,encodeAttr(attrIfindex,ifindex[:])),func(data []byte)error{
  if data[0]!=cmdNewScanResults{return errors.New("unexpected scan result command")}
  if stats.Entries>=maxDumpEntries{return errors.New("BSS entry limit exceeded")}
  d,e:=DecodeBSS(data[4:],index,time.Now())
  if e!=nil{return e}
  if e=emit(*d);e!=nil{return e}
  stats.Entries++
  return nil
 })
 stats.Complete=err==nil
 if err!=nil{return stats,fmt.Errorf("read nl80211 cache: %w",err)}
 return stats,nil
}
