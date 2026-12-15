// Package bluetooth decodes Linux Bluetooth management discovery evidence.
// This is a diagnostic acquisition contract, not an admitted wire stream.
package bluetooth

import (
 "encoding/binary"
 "encoding/hex"
 "errors"
 "net"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wireless"
)

const DeviceFound uint16 = 0x0012
const MaxDatagram = 6 + 65535

var ErrMalformed = errors.New("malformed Bluetooth management event")

type Element = wireless.BluetoothElement
type Discovery = wireless.BluetoothDiscovery

// Decode returns nil,nil for unrelated, structurally valid management events.
// Device Found can contain merged advertising/scan response data. It is not
// a one-to-one representation of over-the-air packets.
func Decode(packet []byte, observedAt time.Time) (*Discovery,error) {
 if len(packet)<6 || len(packet)>MaxDatagram || int(binary.LittleEndian.Uint16(packet[4:6]))!=len(packet)-6 {return nil,ErrMalformed}
 if binary.LittleEndian.Uint16(packet[:2])!=DeviceFound {return nil,nil}
 p:=packet[6:]
 if len(p)<14 || int(binary.LittleEndian.Uint16(p[12:14]))!=len(p)-14 || observedAt.IsZero(){return nil,ErrMalformed}
 var addr [6]byte
 for i:=range addr {addr[i]=p[5-i]}
 d:= &Discovery{Controller:binary.LittleEndian.Uint16(packet[2:4]),ObservedAt:observedAt.UTC(),TimestampSource:"userspace_receive",Source:"linux_mgmt_device_found",Address:net.HardwareAddr(addr[:]).String(),AddressType:p[6],Transport:"unknown",RSSIRaw:int8(p[7]),Flags:binary.LittleEndian.Uint32(p[8:12]),EIRHex:hex.EncodeToString(p[14:]),Elements:[]Element{},ElementState:"complete"}
 switch d.AddressType {case 0:d.Transport="bredr";case 1,2:d.Transport="le"}
 if d.RSSIRaw!=127 {v:=d.RSSIRaw; d.RSSIDBm=&v}
 for data:=p[14:];len(data)>0; {
  n:=int(data[0]);data=data[1:]
  if n==0 {
   for _,v:=range data {if v!=0{d.ElementState="malformed";break}}
   break
  }
  if n>len(data){d.ElementState="malformed";break}
  d.Elements=append(d.Elements,Element{Type:data[0],ValueHex:hex.EncodeToString(data[1:n])})
  data=data[n:]
 }
 return d,nil
}
