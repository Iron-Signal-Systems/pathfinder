package observationprotocol

import (
	"encoding/binary"
	"testing"
)

func bpduFixture(rapid bool) []byte {
	b:=make([]byte,35)
	if rapid {b=append(b,0);b[2]=2;b[3]=2}
	b[4]=0x3c
	copy(b[5:13],[]byte{0x80,20,0,0x1d,0x71,0xf3,0xa2,0x80})
	binary.BigEndian.PutUint32(b[13:17],20000)
	copy(b[17:25],[]byte{0x90,20,0,0x1d,0x71,0xf3,0xa2,0x87})
	binary.BigEndian.PutUint16(b[25:27],0x8007)
	binary.BigEndian.PutUint16(b[29:31],20*256)
	binary.BigEndian.PutUint16(b[31:33],2*256)
	binary.BigEndian.PutUint16(b[33:35],15*256)
	return b
}
func ieee(b []byte)[]byte{return append([]byte{0x42,0x42,3},b...)}
func cisco(b []byte)[]byte{return append([]byte{0xaa,0xaa,3,0,0,0x0c,1,0x0b},b...)}

func TestSpanningTreeEvidence(t *testing.T) {
	for _,rapid:=range []bool{false,true}{
		r,ok:=DecodeSpanningTree(ieee(bpduFixture(rapid)))
		if !ok||r.State!=Complete||r.Header==nil||r.Configuration==nil{t.Fatal(r)}
		c:=r.Configuration
		if c.Root.PrioritySystemID!=0x8014||c.Root.MAC!="00:1d:71:f3:a2:80"||c.Bridge.PrioritySystemID!=0x9014||c.PortID!=0x8007||c.RootPathCost!=20000||c.HelloTime!=512||c.Flags!=0x3c{t.Fatal(c)}
		if (r.Version1Length!=nil)!=rapid{t.Fatal(r)}
		if r.OriginatingVLAN!=nil{t.Fatal("fabricated PVID")}
	}
	r,ok:=DecodeSpanningTree(ieee([]byte{0,0,0,0x80}))
	if !ok||r.State!=Complete||r.Header.Type!=0x80||r.Configuration!=nil{t.Fatal(r)}
}
func TestPVSTOriginatingVLAN(t *testing.T){
	for _,rapid:=range []bool{false,true}{
		b:=bpduFixture(rapid);if !rapid{b=append(b,0)}
		b=append(b,0,0,0,2,0,20)
		r,ok:=DecodeSpanningTree(cisco(b))
		if !ok||r.State!=Complete||r.OriginatingVLAN==nil||*r.OriginatingVLAN!=20{t.Fatal(r)}
		for i:=8;i<len(cisco(b));i++{
			x,ok:=DecodeSpanningTree(cisco(b)[:i]);if !ok||x.State==Complete{t.Fatalf("truncated prefix %d: %+v",i,x)}
		}
		dup:=append(append([]byte(nil),b...),0,0,0,2,0,21)
		if r,_:=DecodeSpanningTree(cisco(dup));r.State!=Malformed{t.Fatal(r)}
		unknown:=append(append([]byte(nil),b...),0,1,0,0)
		if r,_:=DecodeSpanningTree(cisco(unknown));r.State!=Unsupported||r.OriginatingVLAN==nil{t.Fatal(r)}
	}
}
func TestUnsupportedAndMalformed(t *testing.T){
	if _,ok:=DecodeSpanningTree([]byte{0xaa,0xaa,3,0,0,0x0c,0x20,0});ok{t.Fatal("CDP mistaken for PVST")}
	if r,ok:=DecodeSpanningTree(ieee([]byte{0,0,3,2}));!ok||r.State!=Unsupported||r.Header.Version!=3{t.Fatal(r)}
	if r,ok:=DecodeSpanningTree(ieee([]byte{0,0,0}));!ok||r.State!=Truncated||r.Header!=nil{t.Fatal(r)}
}
func FuzzSpanningTree(f *testing.F){
	f.Add(ieee(bpduFixture(true)));f.Add(cisco(bpduFixture(false)));f.Add([]byte{})
	f.Fuzz(func(t *testing.T,b []byte){DecodeSpanningTree(b)})
}
