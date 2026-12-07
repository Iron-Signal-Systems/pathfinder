package observationprotocol

import (
 "encoding/binary"
 "testing"
)

func cdpFrame(tlvs ...[]byte)[]byte{
 b:=[]byte{0xaa,0xaa,3,0,0,0x0c,0x20,0,2,180,0x12,0x34}
 for _,v:=range tlvs{b=append(b,v...)};return b
}
func cdpTLV(typ uint16,v []byte)[]byte{
 b:=make([]byte,4);binary.BigEndian.PutUint16(b,typ);binary.BigEndian.PutUint16(b[2:],uint16(len(v)+4));return append(b,v...)
}
func TestCDPAdvertisedEvidence(t *testing.T){
 addr:=[]byte{0,0,0,2,1,1,0xcc,0,4,192,0,2,1,2,8,0xaa,0xaa,3,0,0,0,0x86,0xdd,0,16}
 addr=append(addr,[]byte{0x20,1,0x0d,0xb8,0,0,0,0,0,0,0,0,0,0,0,1}...)
 f:=cdpFrame(cdpTLV(1,[]byte("switch-a")),cdpTLV(3,[]byte("Gi1/0/7")),cdpTLV(4,[]byte{0,0,0,9}),cdpTLV(0x0a,[]byte{0,20}),cdpTLV(0x16,addr),cdpTLV(1,[]byte("second-claim")))
 r,ok:=DecodeCDP(f)
 if !ok||r.State!=Complete||r.Header.TTLSeconds!=180||r.Header.Checksum!=0x1234||len(r.TLVs)!=6{t.Fatalf("%+v",r)}
 if *r.TLVs[0].Text!="switch-a"||*r.TLVs[1].Text!="Gi1/0/7"||*r.TLVs[2].Capabilities!=9||*r.TLVs[3].NativeVLAN!=20||*r.TLVs[5].Text!="second-claim"{t.Fatal(r.TLVs)}
 a:=r.TLVs[4].Addresses
 if len(a)!=2||*a[0].IP!="192.0.2.1"||*a[1].IP!="2001:db8::1"{t.Fatal(a)}
 for i:=8;i<len(f);i++{DecodeCDP(f[:i])}
}
func TestCDPUnsupportedAndMalformed(t *testing.T){
 r,ok:=DecodeCDP(cdpFrame(cdpTLV(0xbeef,[]byte{1,2,3}),cdpTLV(1,[]byte{0xff}),cdpTLV(0x0a,[]byte{0})))
 if !ok||r.State!=Malformed||r.TLVs[0].State!=Unsupported||r.TLVs[0].Length!=7||*r.TLVs[1].TextHex!="ff"||r.TLVs[2].NativeVLAN!=nil{t.Fatal(r)}
 r,_=DecodeCDP(cdpFrame([]byte{0,1,0,3}))
 if r.State!=Malformed{t.Fatal(r)}
 r,_=DecodeCDP(cdpFrame([]byte{0,1,0,8,1}))
 if r.State!=Truncated{t.Fatal(r)}
 r,_=DecodeCDP(cdpFrame(cdpTLV(2,[]byte{255,255,255,255})))
 if r.State!=Malformed{t.Fatal(r)}
 r,_=DecodeCDP(cdpFrame(cdpTLV(2,[]byte{0,0,0,1,9,1,0x99,0,1,0x42})))
 if r.State!=Unsupported||len(r.TLVs[0].Addresses)!=1||r.TLVs[0].Addresses[0].IP!=nil{t.Fatal(r)}
 if _,ok:=DecodeCDP([]byte{0xaa,0xaa,3,0,0,0x0c,1,0x0b});ok{t.Fatal("PVST recognized as CDP")}
}
func FuzzCDP(f *testing.F){
 f.Add(cdpFrame(cdpTLV(1,[]byte("switch"))));f.Add(cdpFrame(cdpTLV(2,[]byte{0,0,0,0})))
 f.Fuzz(func(t *testing.T,b []byte){DecodeCDP(b)})
}
