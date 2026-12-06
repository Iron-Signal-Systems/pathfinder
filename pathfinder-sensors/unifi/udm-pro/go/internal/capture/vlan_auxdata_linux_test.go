//go:build linux

package capture

import (
	"bytes"
	"encoding/binary"
	"syscall"
	"testing"

	"github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/decode"
)

func vlanAuxMessage(status uint32, tci, tpid uint16) syscall.SocketControlMessage {
	data := make([]byte, packetAuxdataSize)
	binary.NativeEndian.PutUint32(data[:4], status)
	binary.NativeEndian.PutUint16(data[16:18], tci)
	binary.NativeEndian.PutUint16(data[18:20], tpid)
	return syscall.SocketControlMessage{
		Header: syscall.Cmsghdr{Level: solPacket, Type: packetAuxdata},
		Data: data,
	}
}

func TestRestorePacketVLAN(t *testing.T) {
	plain := []byte{0,1,2,3,4,5,6,7,8,9,10,11,0x08,0x06,1,2,3,4}
	for _, tc := range []struct{
		name string
		messages []syscall.SocketControlMessage
		tag []byte
	}{
		{"absent", nil, nil},
		{"invalid status", []syscall.SocketControlMessage{vlanAuxMessage(0, 20, 0x8100)}, nil},
		{"vlan 20", []syscall.SocketControlMessage{vlanAuxMessage(packetVLANValid, 20, 0)}, []byte{0x81,0,0,20}},
		{"priority tag zero", []syscall.SocketControlMessage{vlanAuxMessage(packetVLANValid, 0, 0)}, []byte{0x81,0,0,0}},
		{"explicit TPID and priority", []syscall.SocketControlMessage{vlanAuxMessage(packetVLANValid|packetVLANTPIDValid, 0xc014, 0x88a8)}, []byte{0x88,0xa8,0xc0,20}},
	}{
		t.Run(tc.name,func(t *testing.T){
			buf:=make([]byte,len(plain),len(plain)+4)
			copy(buf,plain)
			expected:=append([]byte{},plain[:12]...)
			expected=append(expected,tc.tag...)
			expected=append(expected,plain[12:]...)
			got,err:=restorePacketVLAN(buf,tc.messages)
			if err!=nil || !bytes.Equal(got,expected){t.Fatalf("got %x, %v; want %x",got,err,expected)}
			if len(tc.tag)>0{
				tci:=binary.BigEndian.Uint16(tc.tag[2:])
				v5,ok5:=decode.Frame(got)
				v6,ok6:=decode.FrameV6(got)
				if !ok5||!ok6||v5.Ethernet.VLANID!=int(tci&0xfff)||v6.Ethernet.VLANID!=int(tci&0xfff)||v5.Ethernet.VLANPriority!=uint8(tci>>13)||v6.Ethernet.VLANPriority!=uint8(tci>>13){
					t.Fatalf("decoder VLAN metadata mismatch: V5=%+v V6=%+v",v5.Ethernet,v6.Ethernet)
				}
			}
		})
	}
}

func TestRestorePacketVLANPreservesInlineInnerTag(t *testing.T) {
	inner:=[]byte{0,1,2,3,4,5,6,7,8,9,10,11,0x81,0,0,10,0x08,0x06}
	buf:=make([]byte,len(inner),len(inner)+4)
	copy(buf,inner)
	got,err:=restorePacketVLAN(buf,[]syscall.SocketControlMessage{vlanAuxMessage(packetVLANValid|packetVLANTPIDValid,20,0x88a8)})
	want:=append(append(append([]byte{},inner[:12]...),0x88,0xa8,0,20),inner[12:]...)
	if err!=nil||!bytes.Equal(got,want){t.Fatalf("got %x, %v; want %x",got,err,want)}
}

func TestRestorePacketVLANRejectsMalformedMetadata(t *testing.T) {
	msg:=vlanAuxMessage(packetVLANValid,20,0)
	short:=msg
	short.Data=short.Data[:19]
	for _, tc:=range []struct{
		name string
		frame []byte
		message syscall.SocketControlMessage
	}{
		{"short metadata",make([]byte,14,18),short},
		{"short frame",make([]byte,13,17),msg},
		{"no spare capacity",make([]byte,14),msg},
	}{
		t.Run(tc.name,func(t *testing.T){
			if _,err:=restorePacketVLAN(tc.frame,[]syscall.SocketControlMessage{tc.message});err==nil{t.Fatal("expected error")}
		})
	}
}
