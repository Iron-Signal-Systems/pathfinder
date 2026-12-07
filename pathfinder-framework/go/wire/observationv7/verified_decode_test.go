package observationv7
import("bytes";"testing")
func TestIndependentCandidateOracle(t *testing.T){
 raw:=candidateLLDP(t)
 r,err:=DecodeVerifiedResolved(raw,"sensor");if err!=nil||r.Control==nil||r.Control.LLDP==nil{t.Fatal(r,err)}
 bad:=bytes.Replace(raw,[]byte("\"tlvs\":[]"),[]byte("\"tlvs\":[],\"tlvs\":[]"),1)
 if _,err=DecodeVerifiedResolved(bad,"sensor");err==nil{t.Fatal("duplicate evidence accepted")}
}
