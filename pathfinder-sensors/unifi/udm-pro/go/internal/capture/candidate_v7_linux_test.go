//go:build linux

package capture
import(
 "encoding/binary"
 "testing"
 "syscall"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/decode"
 protocol "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationprotocol"
 v7 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv7"
)
func TestPacketPromiscuousRequest(t *testing.T){
 r,err:=packetPromiscuousRequest(7)
 if err!=nil||binary.NativeEndian.Uint32(r[:4])!=7||binary.NativeEndian.Uint16(r[4:6])!=1{t.Fatal(r,err)}
 for _,b:=range r[6:]{if b!=0{t.Fatal("unexpected membership bytes")}}
 if _,err=packetPromiscuousRequest(0);err==nil{t.Fatal("zero interface")}
}
func TestCandidateCaptureRestoredStack(t *testing.T){
 // LLDP payload with an inline VLAN; auxdata adds the outer priority tag.
 frame:=[]byte{1,0x80,0xc2,0,0,0x0e,2,0,0,0,0,1,0x81,0,0,10,0x88,0xcc,0,0}
 buf:=make([]byte,len(frame),len(frame)+4);copy(buf,frame)
 f,err:=restorePacketVLAN(buf,[]syscall.SocketControlMessage{vlanAuxMessage(packetVLANValid|packetVLANTPIDValid,0,0x88a8)})
 if err!=nil{t.Fatal(err)}
 r,x,ok:=decode.FrameWithProtocols(f);if !ok||x.LLDP==nil||len(x.VLANs)!=2{t.Fatal(x)}
 r.SensorID="sensor";r.Interface="eth0";r.InterfaceIndex=2;r.TimestampSource="kernel_software_ns"
 control:=protocol.ControlFromFrame(x)
 // Reusing the raw receive buffer must not alter queued protocol evidence.
 clear(buf[:cap(buf)])
 raw,err:=v7.AppendNativeControl(nil,&r,control,time.Unix(1796500000,123));if err!=nil{t.Fatal(err)}
 got,err:=v7.DecodeVerifiedResolved(raw,"sensor")
 if err!=nil||got.Control==nil||len(got.Control.VLANs)!=2||got.Control.VLANs[0].TPID!=0x88a8||got.Control.VLANs[0].TCI!=0||got.Control.VLANs[1].TCI!=10||got.Control.LLDP==nil{t.Fatal(got,err)}
}
