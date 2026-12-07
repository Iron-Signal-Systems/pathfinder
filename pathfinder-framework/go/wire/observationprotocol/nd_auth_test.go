package observationprotocol
import("encoding/binary";"encoding/json";"strings";"testing")
func TestNDRouterAndNeighbor(t *testing.T){
 p:=make([]byte,16);p[0]=134;p[4]=64;p[5]=0xc0;binary.BigEndian.PutUint16(p[6:8],1800)
 prefix:=make([]byte,32);prefix[0]=3;prefix[1]=4;prefix[2]=64;prefix[3]=0xc0;binary.BigEndian.PutUint32(prefix[4:8],3600);binary.BigEndian.PutUint32(prefix[8:12],1800);copy(prefix[16:],[]byte{0x20,1,0x0d,0xb8})
 p=append(p,prefix...);p=append(p,1,1,0,1,2,3,4,5)
 r,ok:=DecodeNeighborDiscovery(p)
 if !ok||r.State!=Complete||r.Router.RouterLifetimeSeconds!=1800||*r.Options[0].Prefix!="2001:db8::"||*r.Options[0].PrefixLength!=64||*r.Options[1].LinkAddressHex!="000102030405"{t.Fatal(r)}
 q:=make([]byte,24);q[0]=136;q[4]=0x60;q[23]=1
 n,_:=DecodeNeighborDiscovery(q);if n.State!=Complete||*n.Target!="::1"||*n.AdvertisementFlags!=0x60000000{t.Fatal(n)}
 q=append(q,1,0);n,_=DecodeNeighborDiscovery(q);if n.State!=Malformed{t.Fatal(n)}
 for i:=1;i<len(p);i++{DecodeNeighborDiscovery(p[:i])}
}
func TestEAPOLMetadataOnly(t *testing.T){
 p:=[]byte{2,0,0,11,2,9,0,11,1,'s','e','c','r','e','t'}
 r:=DecodeEAPOL(p);if r.State!=Complete||*r.EAP.Method!=1||*r.EAP.IdentityLength!=6{t.Fatal(r)}
 b,_:=json.Marshal(r);if strings.Contains(string(b),"secret"){t.Fatal("method data leaked")}
 if DecodeEAPOL(p[:len(p)-1]).State!=Truncated{t.Fatal("truncation")}
 if DecodeEAPOL([]byte{2,0,0,4,3,9,0,4}).State!=Complete{t.Fatal("success")}
 if DecodeEAPOL([]byte{2,3,0,2,2,99}).State!=Unsupported{t.Fatal("key")}
}
func TestRADIUSAllowlist(t *testing.T){
 p:=make([]byte,20);p[0]=1;p[1]=7;copy(p[4:20],[]byte("authenticatorxxx"))
 p=append(p,4,6,192,0,2,1,5,6,0,0,0,7,2,8,'s','e','c','r','e','t')
 binary.BigEndian.PutUint16(p[2:4],uint16(len(p)))
 r:=DecodeRADIUS(p);if r.State!=Unsupported||*r.Attributes[0].Address!="192.0.2.1"||*r.Attributes[1].Number!=7||r.Attributes[2].Text!=nil{t.Fatal(r)}
 b,_:=json.Marshal(r);if strings.Contains(string(b),"secret")||strings.Contains(string(b),"authenticatorxxx"){t.Fatal("secret leaked")}
 if DecodeRADIUS(p[:len(p)-1]).State!=Truncated{t.Fatal("truncation")}
 p[21]=1;if DecodeRADIUS(p).State!=Malformed{t.Fatal("invalid length")}
}
func FuzzControlAuthentication(f *testing.F){f.Add([]byte{134});f.Add([]byte{2,0,0,4,3,9,0,4});f.Fuzz(func(t *testing.T,p []byte){DecodeNeighborDiscovery(p);DecodeEAPOL(p);DecodeRADIUS(p)})}
