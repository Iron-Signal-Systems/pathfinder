//go:build linux

package interfaces

import (
 "fmt"
 "path/filepath"
 "strconv"
)

// DiscoverCaptureLinks uses native interface discovery and Linux sysfs
// ARPHRD types. A disappearing/replaced interface must not inherit a
// previous interface's hardware type.
func DiscoverCaptureLinks()([]CaptureLink,error){
 list,err:=Discover()
 if err!=nil{return nil,err}
 return captureLinksAt("/sys/class/net",list),nil
}

func captureLinksAt(root string,list []Interface)[]CaptureLink{
 out:=make([]CaptureLink,0,len(list))
 for _,i:=range list{
  l:=CaptureLink{Interface:i}
  if typ,err:=readHardwareType(root,i);err==nil{
   l.HardwareType=typ;l.HardwareTypeKnown=true
  }
  out=append(out,l)
 }
 return out
}

func readHardwareType(root string,i Interface)(uint16,error){
 if i.Name==""||i.Name=="."||i.Name==".."||filepath.Base(i.Name)!=i.Name||i.Index<=0{return 0,fmt.Errorf("invalid interface identity")}
 base:=filepath.Join(root,i.Name)
 checkIndex:=func()error{
  text,err:=readTrimmed(filepath.Join(base,"ifindex"))
  if err!=nil{return err}
  index,err:=strconv.Atoi(text)
  if err!=nil||index!=i.Index{return fmt.Errorf("interface index changed")}
  return nil
 }
 if err:=checkIndex();err!=nil{return 0,err}
 text,err:=readTrimmed(filepath.Join(base,"type"))
 if err!=nil{return 0,err}
 typ,err:=strconv.ParseUint(text,10,16)
 if err!=nil{return 0,err}
 if err=checkIndex();err!=nil{return 0,err}
 return uint16(typ),nil
}
