package observationprotocol
import("encoding/binary";"encoding/hex";"testing")
func TestLocalNameResponses(t *testing.T){
 p:=make([]byte,12);binary.BigEndian.PutUint16(p[4:6],1);binary.BigEndian.PutUint16(p[6:8],1)
 p=append(p,4,'h','o','s','t',0,0,1,0,1,0xc0,12,0,1,0,1,0,0,0,60,0,4,192,0,2,5)
 r:=DecodeLLMNR(p);if r.State!=Complete||r.Questions[0].Name!="host"||r.Records[0].Addresses[0]!="192.0.2.5"{t.Fatal(r)}
 if DecodeLLMNR(p[:len(p)-1]).State!=Truncated{t.Fatal("truncation")}
 b:=make([]byte,12);binary.BigEndian.PutUint16(b[4:6],1)
 raw:=[]byte("HOST           ");raw=append(raw,0x20);b=append(b,32)
 for _,x:=range raw{b=append(b,'A'+(x>>4),'A'+(x&15))} // explicit nibbles below in independent comparison
 b=append(b,0,0,0x20,0,1)
 n:=DecodeNBNS(b);if n.State!=Complete||n.Questions[0].Name!=hex.EncodeToString(raw){t.Fatal(n)}
 bad:=append(make([]byte,12),0xc0,12);bad[5]=1;if DecodeLLMNR(bad).State!=Malformed{t.Fatal("pointer loop")}
}
func TestMSTPInstances(t *testing.T){
 b:=bpduFixture(true);b[2]=3
 x:=make([]byte,82);binary.BigEndian.PutUint16(x[:2],80);copy(x[3:35],[]byte("region-a"));binary.BigEndian.PutUint16(x[35:37],42);x[65]=20;x[66]=0x3c;x[81]=19
 b=append(b,x...)
 r,ok:=DecodeSpanningTree(ieee(b))
 if !ok||r.State!=Complete||r.MSTP==nil||r.MSTP.Revision!=42||len(r.MSTP.Instances)!=1||r.MSTP.Instances[0].RemainingHops!=19{t.Fatal(r)}
 if r,_:=DecodeSpanningTree(ieee(b[:len(b)-1]));r.State!=Truncated{t.Fatal(r)}
}
func FuzzLocalNames(f *testing.F){f.Add([]byte{});f.Add(make([]byte,12));f.Fuzz(func(t *testing.T,b []byte){DecodeLLMNR(b);DecodeNBNS(b)})}
