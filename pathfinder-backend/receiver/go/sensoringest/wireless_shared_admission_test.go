package sensoringest
import("bytes";"context";"io";"os";"testing";"github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/bulk")
func TestWirelessSharedAdmissionExplicit(t *testing.T){
 root:=t.TempDir();if e:=os.Chmod(root,0750);e!=nil{t.Fatal(e)}
 d,raw:=wirelessDescriptor(t,"wifi",wirelessRaw(t,wirelessWiFi()),true)
 var wire bytes.Buffer
 plan,e:=bulk.Write(&wire,bulk.Manifest{Members:[]bulk.Descriptor{d}},bulk.MaxWireBytes,func(bulk.Descriptor)(io.ReadCloser,error){return io.NopCloser(bytes.NewReader(raw)),nil});if e!=nil{t.Fatal(e)}
 body:=append([]byte(nil),wire.Bytes()...)
 run:=func(s *ReadyCustody)([]CustodyReceipt,error){r:=bytes.NewReader(body);p,e:=bulk.ReadManifest(r,bulk.MaxWireBytes);if e!=nil{return nil,e};if p.ID!=plan.ID{t.Fatal("manifest mismatch")};return s.PreserveBulk(context.Background(),r,p)}
 normal,e:=OpenReadyCustodyV7(root);if e!=nil{t.Fatal(e)}
 if _,e=run(normal);e==nil{t.Fatal("ordinary admission enabled")}
 shared,e:=OpenReadyCustodyV7Wireless(root);if e!=nil{t.Fatal(e)}
 if _,e=run(shared);e==nil{t.Fatal("admission before retirement configuration")}
 if e=shared.EnableRetirement();e!=nil{t.Fatal(e)}
 got,e:=run(shared);if e!=nil||len(got)!=1{t.Fatal(got,e)}
}
