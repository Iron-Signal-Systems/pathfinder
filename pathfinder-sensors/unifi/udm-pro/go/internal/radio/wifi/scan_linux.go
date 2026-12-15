//go:build linux && (amd64 || arm64)

package wifi

import(
 "context"
 "encoding/binary"
 "errors"
 "fmt"
 "syscall"
 "time"
)

const (
 cmdTriggerScan=33
 cmdScanAborted=35
 ctrlMulticastGroups=7
 solNetlink=270
 netlinkAddMembership=1
)

type ScanResult struct{
 RequestedAt time.Time `json:"requested_at"`
 Accepted bool `json:"accepted"`
 NotificationAt *time.Time `json:"notification_at"`
 Notification string `json:"notification"`
 // nl80211 normal scans do not provide a request cookie. Matching
 // interface notifications are not definitive per-request attribution.
 Attribution string `json:"attribution"`
}

func openNetlink()(fd int,pid uint32,err error){
 fd,err=syscall.Socket(syscall.AF_NETLINK,syscall.SOCK_RAW|syscall.SOCK_CLOEXEC,syscall.NETLINK_GENERIC)
 if err!=nil{return -1,0,err}
 fail:=func(e error)(int,uint32,error){syscall.Close(fd);return -1,0,e}
 if err=syscall.Bind(fd,&syscall.SockaddrNetlink{Family:syscall.AF_NETLINK});err!=nil{return fail(err)}
 local,err:=syscall.Getsockname(fd);if err!=nil{return fail(err)}
 a,ok:=local.(*syscall.SockaddrNetlink);if !ok||a.Pid==0{return fail(ErrMalformed)}
 tv:=syscall.NsecToTimeval(int64(200*time.Millisecond))
 for _,opt:=range []int{syscall.SO_RCVTIMEO,syscall.SO_SNDTIMEO}{
  if err=syscall.SetsockoptTimeval(fd,syscall.SOL_SOCKET,opt,&tv);err!=nil{return fail(err)}
 }
 return fd,a.Pid,nil
}

func scanGroup(raw []byte)(uint32,error){
 groups,err:=attributes(raw);if err!=nil{return 0,err}
 var id uint32
 for _,g:=range groups{
  fields,e:=attributes(g.value);if e!=nil{return 0,e}
  var name string
  var number *uint32
  for _,f:=range fields{
   switch f.rawType&attrMask{
   case 1:
    if name!=""||len(f.value)<2||f.value[len(f.value)-1]!=0{return 0,ErrMalformed}
    name=string(f.value[:len(f.value)-1])
   case 2:
    if number!=nil{return 0,ErrMalformed}
    number,e=u32(f.value);if e!=nil{return 0,e}
   }
  }
  if name=="scan"{
   if id!=0||number==nil||*number==0{return 0,ErrMalformed};id=*number
  }
 }
 if id==0{return 0,errors.New("nl80211 scan multicast group unavailable")}
 return id,nil
}

func scanFamily(ctx context.Context,fd int,pid uint32)(family uint16,group uint32,err error){
 err=exchange(ctx,fd,pid,genlControl,1,false,request(genlControl,ctrlGetFamily,2,0,1,pid,encodeAttr(2,[]byte("nl80211\x00"))),func(data []byte)error{
  if data[0]!=ctrlNewFamily{return ErrMalformed}
  fields,e:=attributes(data[4:]);if e!=nil{return e}
  for _,a:=range fields{
   switch a.rawType&attrMask{
   case 1:if family!=0{return ErrMalformed};v,e:=u16(a.value);if e!=nil{return e};family=*v
   case ctrlMulticastGroups:if group!=0{return ErrMalformed};group,e=scanGroup(a.value);if e!=nil{return e}
   }
  }
  if family<=genlControl||group==0{return ErrMalformed}
  return nil
 })
 return
}

func receiveKernel(ctx context.Context,fd int,buf []byte)([]syscall.NetlinkMessage,error){
 for{
  if err:=ctx.Err();err!=nil{return nil,err}
  n,_,flags,from,err:=syscall.Recvmsg(fd,buf,nil,0)
  if err==syscall.EAGAIN||err==syscall.EINTR{continue}
  if err!=nil{return nil,err}
  a,ok:=from.(*syscall.SockaddrNetlink)
  if !ok||a.Pid!=0||flags&syscall.MSG_TRUNC!=0||n<=0||n>len(buf){return nil,ErrMalformed}
  messages,err:=syscall.ParseNetlinkMessage(buf[:n])
  if err!=nil||len(messages)==0{return nil,ErrMalformed}
  return messages,nil
 }
}

func waitACK(ctx context.Context,fd int,pid,seq uint32)error{
 b:=make([]byte,128<<10)
 messages,err:=receiveKernel(ctx,fd,b);if err!=nil{return err}
 if len(messages)!=1{return ErrMalformed}
 m:=messages[0]
 if m.Header.Seq!=seq||(m.Header.Pid!=pid&&m.Header.Pid!=0)||m.Header.Type!=syscall.NLMSG_ERROR{return ErrMalformed}
 return kernelStatus(m.Data)
}

func notification(data []byte,index uint32)(string,error){
 if len(data)<4{return "",ErrMalformed}
 if data[0]!=cmdNewScanResults&&data[0]!=cmdScanAborted{return "",nil}
 attrs,err:=attributes(data[4:]);if err!=nil{return "",err}
 var found *uint32
 for _,a:=range attrs{
  if a.rawType&attrMask==attrIfindex{
   if found!=nil{return "",ErrMalformed};found,err=u32(a.value);if err!=nil{return "",err}
  }
 }
 if found==nil||*found!=index{return "",nil}
 if data[0]==cmdScanAborted{return "aborted",nil}
 return "results",nil
}

// PassiveScan requests a passive scan (no SCAN_SSIDS attribute) on a
// selected existing interface. It never changes interface mode, channels,
// association, or regulatory state, and never aborts another client's scan.
// An accepted request plus a matching notification is not exact ownership
// proof; other clients may scan the same interface.
func PassiveScan(ctx context.Context,index uint32)(r ScanResult,err error){
 r.Notification="not_observed"
 r.Attribution="interface_only"
 if index==0{return r,ErrMalformed}
 if _,ok:=ctx.Deadline();!ok{return r,errors.New("scan requires deadline")}
 fd,pid,err:=openNetlink();if err!=nil{return r,err};defer syscall.Close(fd)
 family,group,err:=scanFamily(ctx,fd,pid);if err!=nil{return r,err}
 eventFD,_,err:=openNetlink();if err!=nil{return r,err};defer syscall.Close(eventFD)
 if err=syscall.SetsockoptInt(eventFD,solNetlink,netlinkAddMembership,int(group));err!=nil{return r,err}
 var ifindex [4]byte;binary.LittleEndian.PutUint32(ifindex[:],index)
 r.RequestedAt=time.Now().UTC()
 req:=request(family,cmdTriggerScan,1,syscall.NLM_F_ACK,2,pid,encodeAttr(attrIfindex,ifindex[:]))
 if err=syscall.Sendto(fd,req,0,&syscall.SockaddrNetlink{Family:syscall.AF_NETLINK});err!=nil{return r,err}
 if err=waitACK(ctx,fd,pid,2);err!=nil{return r,fmt.Errorf("passive scan acknowledgement: %w",err)}
 r.Accepted=true
 buf:=make([]byte,128<<10)
 for{
  msgs,e:=receiveKernel(ctx,eventFD,buf);if e!=nil{return r,e}
  for _,m:=range msgs{
   if m.Header.Type==syscall.NLMSG_OVERRUN||m.Header.Type==syscall.NLMSG_ERROR{return r,errors.New("scan notification stream error")}
   if m.Header.Type!=family{continue}
   state,e:=notification(m.Data,index);if e!=nil{return r,e}
   if state==""{continue}
   now:=time.Now().UTC();r.NotificationAt=&now;r.Notification=state
   if state=="aborted"{return r,errors.New("scan aborted on requested interface")}
   return r,nil
  }
 }
}
