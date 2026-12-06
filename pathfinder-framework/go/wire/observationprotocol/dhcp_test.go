package observationprotocol
import("encoding/binary";"testing")
func dhcp4Fixture()[]byte{
 b:=make([]byte,240);b[0]=2;b[1]=1;b[2]=6;binary.BigEndian.PutUint32(b[4:8],123)
 copy(b[16:20],[]byte{192,0,2,20});copy(b[28:34],[]byte{0,1,2,3,4,5});copy(b[236:],[]byte{99,130,83,99})
 copy(b[108:],[]byte{12,4,'h','o','s','t',255})
 return append(b,53,1,5,54,4,192,0,2,1,51,4,0,0,0x0e,0x10,52,1,1,255)
}
func TestDHCPv4Evidence(t *testing.T){
 b:=dhcp4Fixture();r:=DecodeDHCPv4(b)
 if r.State!=Complete||r.Header.TransactionID!=123||r.Header.YourIP!="192.0.2.20"||r.Header.HardwareAddressHex!="000102030405"||len(r.Options)!=5{t.Fatal(r)}
 if *r.Options[0].Number!=5||r.Options[1].Addresses[0]!="192.0.2.1"||*r.Options[2].Number!=3600||r.Options[4].Area!="file"||*r.Options[4].Text!="host"{t.Fatal(r.Options)}
 for i:=0;i<len(b);i++{if DecodeDHCPv4(b[:i]).State==Complete{t.Fatal(i)}}
 b[2]=17;if DecodeDHCPv4(b).State!=Malformed{t.Fatal("invalid hlen")}
}
func d6opt(c uint16,v []byte)[]byte{b:=make([]byte,4);binary.BigEndian.PutUint16(b,c);binary.BigEndian.PutUint16(b[2:],uint16(len(v)));return append(b,v...)}
func TestDHCPv6Evidence(t *testing.T){
 addr:=make([]byte,24);addr[0]=0x20;addr[1]=1;addr[2]=0x0d;addr[3]=0xb8;addr[15]=5;binary.BigEndian.PutUint32(addr[16:20],1800);binary.BigEndian.PutUint32(addr[20:],3600)
 ia:=make([]byte,12);binary.BigEndian.PutUint32(ia,42);ia=append(ia,d6opt(5,addr)...)
 msg:=append([]byte{7,0x12,0x34,0x56},d6opt(1,[]byte{0,3,0,1,1,2,3,4,5,6})...)
 msg=append(msg,d6opt(3,ia)...)
 r:=DecodeDHCPv6(msg)
 if r.State!=Complete||*r.TransactionID!=0x123456||*r.Options[1].IAID!=42||r.Options[1].Children[0].Addresses[0]!="2001:db8::5"||*r.Options[1].Children[0].ValidLifetime!=3600{t.Fatal(r)}
 relay:=make([]byte,34);relay[0]=12;relay=append(relay,d6opt(9,msg)...)
 rr:=DecodeDHCPv6(relay);if rr.State!=Complete||rr.TransactionID!=nil||*rr.Options[0].RelayMessage.TransactionID!=0x123456{t.Fatal(rr)}
 if DecodeDHCPv6(msg[:len(msg)-1]).State!=Truncated{t.Fatal("truncation")}
 bad:=append([]byte{7,0,0,0},d6opt(5,[]byte{0})...);if DecodeDHCPv6(bad).State!=Malformed{t.Fatal("invalid address")}
 for i:=0;i<20;i++{relay=append(append([]byte{12},make([]byte,33)...),d6opt(9,relay)...)}
 if DecodeDHCPv6(relay).State!=Unsupported{t.Fatal("depth limit")}
}
func FuzzDHCP(f *testing.F){f.Add(dhcp4Fixture());f.Add([]byte{1,0,0,0});f.Fuzz(func(t *testing.T,b []byte){DecodeDHCPv4(b);DecodeDHCPv6(b)})}
