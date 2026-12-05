//go:build linux || freebsd || darwin

package sender

import(
 "os"
 "strings"
)

func receiptLane(sensor,stream,version string)string{return sensor+"\x00"+stream+"\x00"+version}
func(p *Pool) indexReceipt(key string,d Descriptor){
 lane:=receiptLane(d.SensorID,d.Stream,d.SchemaVersion)
 if p.receipts[lane]==nil{p.receipts[lane]=make(map[string]Descriptor)}
 p.receipts[lane][key]=d
}
// Rebuilt at recovery or after uncertain settlement/compaction. Ordinary
// reclamation does not enumerate the unrelated backlog or other lanes.
func(p *Pool) rebuildReceipts()error{
 p.receiptsValid=false
 entries,err:=os.ReadDir(p.root);if err!=nil{return err}
 p.receipts=make(map[string]map[string]Descriptor)
 for _,e:=range entries{
  if !strings.HasSuffix(e.Name(),".ack"){continue}
  key:=strings.TrimSuffix(e.Name(),".ack")
  ack,err:=p.receipt(key);if err!=nil{return err}
  p.indexReceipt(key,ack.Descriptor)
 }
 p.receiptsValid=true
 return nil
}
