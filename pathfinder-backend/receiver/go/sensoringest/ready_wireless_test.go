package sensoringest

import(
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
)
func TestReadyWirelessBulkGate(t *testing.T){
 dir:=t.TempDir();if err:=os.Chmod(dir,0750);err!=nil{t.Fatal(err)}
 at:=time.Unix(1796500000,123).UTC()
 r:=wireless.BluetoothRecord{SchemaVersion:"1",RecordType:"bluetooth_discovery",SensorID:"sensor",BootID:"boot-1",AcquisitionID:"event-1",Evidence:wireless.BluetoothDiscovery{Controller:0,ObservedAt:at,TimestampSource:"userspace_receive",Source:"linux_mgmt_device_found",Address:"02:00:00:00:00:02",AddressType:2,Transport:"le",RSSIRaw:127,EIRHex:"020106",Elements:[]wireless.BluetoothElement{{Type:1,ValueHex:"06"}},ElementState:"complete"}}
 body,err:=wireless.AppendBluetooth(nil,r);if err!=nil{t.Fatal(err)};body=append(body,'\n')
 plan:=func(sensor,batch string,data []byte)bulk.Plan{
  h:=sha256.Sum256(data);sum:=hex.EncodeToString(h[:])
  p,e:=bulk.BuildPlan(bulk.Manifest{Members:[]bulk.Descriptor{{SensorID:sensor,Stream:"bluetooth",SchemaVersion:"1",BatchID:batch,PayloadSHA256:sum,PayloadBytes:len(data),RecordCount:1,Encoding:"identity",EncodedSHA256:sum,EncodedBytes:len(data)}}},bulk.MaxWireBytes);if e!=nil{t.Fatal(e)};return p
 }
 ctx:=context.Background()
 s,err:=OpenReadyCustodyV7(dir);if err!=nil{t.Fatal(err)}
 if _,err=s.PreserveBulk(ctx,bytes.NewReader(body),plan("sensor","radio-1",body));err==nil{t.Fatal("ungated radio accepted")}
 s,err=OpenReadyCustodyWireless(dir);if err!=nil{t.Fatal(err)}
 if _,err=s.Preserve(Batch{SensorID:"sensor",Stream:Bluetooth,SchemaVersion:"1",BatchID:"legacy",Payload:body});err==nil{t.Fatal("single-batch wireless admitted")}
 if _,err=s.PreserveBulk(ctx,bytes.NewReader(body),plan("wrong","mismatch",body));err==nil{t.Fatal("wrong sensor admitted")}
 broken:=bytes.Replace(body,[]byte(`"transport":"le"`),[]byte(`"transport":"bredr"`),1)
 if _,err=s.PreserveBulk(ctx,bytes.NewReader(broken),plan("sensor","bad",broken));err==nil{t.Fatal("mismatched native evidence admitted")}
 for i:=0;i<2;i++{
  receipts,e:=s.PreserveBulk(ctx,bytes.NewReader(body),plan("sensor","radio-1",body));if e!=nil||len(receipts)!=1||receipts[0].AlreadyPreserved!=(i==1){t.Fatal(receipts,e)}
 }
 key,err:=ReadyKey("sensor",Bluetooth,"radio-1");if err!=nil{t.Fatal(err)}
 meta,raw,err:=ReadReady(dir,key);if err!=nil||!bytes.Equal(raw,body)||!meta.FirstObservedAt.Equal(at)||!meta.LastObservedAt.Equal(at){t.Fatal(meta,err)}
 proof:=filepath.Join(t.TempDir(),"proof");if err=os.Mkdir(proof,0750);err!=nil{t.Fatal(err)};if err=os.Chmod(proof,0750);err!=nil{t.Fatal(err)}
 if err=s.EnableSoRRetirement(proof);err!=nil{t.Fatal(err)}
 if err=PublishVerificationProof(proof,key,meta);err!=nil{t.Fatal(err)}
 if n,e:=s.ReapVerified(proof);e!=nil||n!=0{t.Fatal("premature wireless retirement",n,e)}
 if _,e:=os.Stat(filepath.Join(dir,key+".ndjson"));e!=nil{t.Fatal("wireless original lost",e)}
 if err=s.EnableWirelessRetirement();err!=nil{t.Fatal(err)}
 exact,err:=VerificationProof(meta);if err!=nil{t.Fatal(err)}
 wrong:=bytes.Clone(exact);wrong[0]^=1
 if ok,e:=s.RetireVerified(key,wrong);ok||e==nil{t.Fatal("bad B proof accepted",ok,e)}
 if n,e:=s.ReapVerified(proof);e!=nil||n!=1{t.Fatal("verified wireless reclamation",n,e)}
 if _,e:=os.Stat(filepath.Join(dir,key+".ndjson"));!os.IsNotExist(e){t.Fatal("verified original not reclaimed",e)}
 if ok,e:=RetiredComplete(dir,key);e!=nil||!ok{t.Fatal("missing durable retired identity",ok,e)}
 receipts,e:=s.PreserveBulk(ctx,bytes.NewReader(body),plan("sensor","radio-1",body))
 if e!=nil||len(receipts)!=1||!receipts[0].AlreadyPreserved{t.Fatal("retired replay",receipts,e)}
 if _,e=os.Stat(filepath.Join(dir,key+".ndjson"));!os.IsNotExist(e){t.Fatal("replay recreated retired payload",e)}
}
