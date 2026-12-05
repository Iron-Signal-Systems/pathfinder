package sensorc1
import (
 "compress/gzip"
 "context"
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
)
func TestRP2ArchiveConversion(t *testing.T){
 base:=t.TempDir()
 source:=filepath.Join(base,"rp1")
 if err:=os.Mkdir(source,0700);err!=nil{t.Fatal(err)}
 write:=func(rel string,raw []byte){
  t.Helper()
  p:=filepath.Join(source,rel)
  if err:=os.MkdirAll(filepath.Dir(p),0700);err!=nil{t.Fatal(err)}
  f,err:=os.Create(p);if err!=nil{t.Fatal(err)}
  z:=gzip.NewWriter(f)
  if _,err=z.Write(raw);err!=nil{t.Fatal(err)}
  if err=z.Close();err!=nil{t.Fatal(err)}
  if err=f.Close();err!=nil{t.Fatal(err)}
 }
 o:=v5.New();o.SensorID="Gateway";o.ObservedAt=time.Unix(1796390400,123456789).UTC()
 o.TimestampSource=v5.TimestampSourceKernelSoftwareNS;o.Observed.Interface="eth0";o.Observed.InterfaceIndex=2;o.Observed.CapturedLength=64
 o.Observed.Ethernet.SourceMAC="aa:bb:cc:dd:ee:ff";o.Observed.Ethernet.DestinationMAC="00:11:22:33:44:55"
 o.Observed.Network.Family="ipv4";o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Network.DestinationIP="192.0.2.2";o.Observed.Network.Protocol="tcp"
 raw,err:=json.Marshal(o);if err!=nil{t.Fatal(err)}
 write("observations-fixture.jsonl.gz",append(raw,'\n'))
 write("conntrack/conntrack-fixture.jsonl.gz",[]byte("{}\n"))
 r,err:=BuildDevelopmentFrozenRoster(context.Background(),source,"Gateway","01a20308-5a77-7af7-8d07-79c7b1b34f6b",1,nil);if err!=nil{t.Fatal(err)}
 dest:=filepath.Join(base,"rp2")
 // The converter seals directories read-only; restore test-only directory
 // permissions before TempDir cleanup (LIFO cleanup order).
 t.Cleanup(func(){_ = filepath.WalkDir(dest,func(p string,d os.DirEntry,e error)error{if e==nil&&d.IsDir(){return os.Chmod(p,0700)};return nil})})
 report,err:=ConvertRP2Archive(context.Background(),source,dest,r,2,nil);if err!=nil{t.Fatal(err)}
 if report.Records!=2||report.Files!=2||report.Batches!=2||report.TargetManifest==report.SourceManifest{t.Fatal(report)}
 data,err:=os.ReadFile(filepath.Join(dest,"roster.json"));if err!=nil{t.Fatal(err)}
 var got LocalFrozenRoster;if err=json.Unmarshal(data,&got);err!=nil{t.Fatal(err)}
 for i,s:=range got.Segments{
  orig:=r.Segments[i]
  if s.Records!=orig.Records||len(s.Batches)!=len(orig.Batches){t.Fatal("batch membership changed")}
  if s.RelativePath=="observations-fixture.jsonl.gz"&&s.SchemaVersion!="6"{t.Fatal("not V6")}
  if s.RelativePath=="conntrack/conntrack-fixture.jsonl.gz"&&s.SHA256!=orig.SHA256{t.Fatal("conntrack changed")}
 }
 if _,err=os.Stat(filepath.Join(dest,"CONVERSION_COMPLETE"));err!=nil{t.Fatal(err)}
 if _,err=ConvertRP2Archive(context.Background(),source,dest,r,1,nil);err==nil{t.Fatal("overwrote destination")}
}
