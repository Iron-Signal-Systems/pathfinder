package observable

import(
 "crypto/sha256"
 "strings"
 "testing"
)
func TestNativeCanonicalIdentity(t *testing.T){
 for _,tc:=range []struct{name string;fn func(string)(Value,error);raw,want string;kind Kind}{
 {"ipv4",NormalizeIP,"192.0.2.1","192.0.2.1",IP},
 {"ipv6",NormalizeIP,"2001:0DB8:0:0:0:0:0:1","2001:db8::1",IP},
 {"cidr",NormalizeNetwork,"2001:0DB8::/32","2001:db8::/32",Network},
 {"dns",NormalizeDomain,"EXample.COM.","example.com",Domain},
 {"url",NormalizeURL,"HTTPS://EXAMPLE.COM.:443/a%2fb?z=2&x=1#A","https://example.com.:443/a%2fb?z=2&x=1#A",URL},
 {"url-v6",NormalizeURL,"http://[2001:0DB8::1]:80/?","http://[2001:db8::1]:80/?",URL},
 {"cve",NormalizeCVE,"cve-2026-12345","CVE-2026-12345",CVE},
 {"asn",NormalizeASN,"as4294967295","4294967295",ASN},
 {"asn-leading-zero",NormalizeASN,"AS00042","42",ASN},
 {"email",NormalizeEmail,"Case+tag@EXAMPLE.COM","Case+tag@example.com",Email},
 }{t.Run(tc.name,func(t *testing.T){v,e:=tc.fn(tc.raw);if e!=nil||v.Identity()!=(Identity{tc.kind,Profile,tc.want}){t.Fatal(v,e)};again,e:=tc.fn(tc.want);if e!=nil||v!=again{t.Fatal("not idempotent",again,e)}})}
 a,e:=NormalizeEndpoint("2001:db8::1",443,6);if e!=nil||a.Canonical()!="[2001:db8::1]:443/6"{t.Fatal(a,e)}
 ip,port,protocol,ok:=a.EndpointParts();if !ok||ip.String()!="2001:db8::1"||port!=443||protocol!=6{t.Fatal("invalid typed endpoint")}
 b,e:=NormalizeEndpoint("2001:db8::1",443,-1);if e!=nil||a.Identity()==b.Identity(){t.Fatal("protocol identity collapsed")}
}
func TestRejectAmbiguousObservables(t *testing.T){
 for _,tc:=range []struct{fn func(string)(Value,error);values []string}{
 {NormalizeIP,[]string{"192.168.001.1"," 192.0.2.1","fe80::1%em0","::ffff:192.0.2.1","192.0.2.1/32"}},
 {NormalizeNetwork,[]string{"192.0.2.1/24","2001:db8::1/64","::ffff:192.0.2.0/120","192.0.2.0/33"}},
 {NormalizeDomain,[]string{"*.example.com","a..example","-a.com","a_.com","é.com","xn--x.com","192.0.2.1","999.0.0.1","a.com..",strings.Repeat("a",64)+".com"}},
 {NormalizeURL,[]string{"ftp://example.com","https://u:p@example.com","https://example.com:0","https://example.com:","https://example.com/?x=%zz","https://[::ffff:192.0.2.1]/","https://example.com/a b","https://example.com\\a"}},
 {NormalizeCVE,[]string{"CVE-26-1234","CVE-2026-123","CVE-2026-1 234"}},
 {NormalizeASN,[]string{"AS4294967296","-1","AS1.2","AS"}},
 {NormalizeEmail,[]string{"a..b@example.org","a@example.org@other.org","a@[192.0.2.1]","a b@example.org"}},
 }{for _,v:=range tc.values{if x,e:=tc.fn(v);e==nil||x.Kind()!=""{t.Errorf("accepted unsupported value %q",v)}}}
 for _,p:=range []int{-2,256}{if _,e:=NormalizeEndpoint("192.0.2.1",443,p);e==nil{t.Fatal("invalid protocol")}}
 if _,e:=NormalizeEndpoint("192.0.2.1",0,6);e==nil{t.Fatal("invalid port")}
}
func TestDigestAndFamilySeparation(t *testing.T){
 raw:=strings.Repeat("AB",32)
 f,e:=NormalizeFileHash("sha256",raw);if e!=nil{t.Fatal(e)}
 c,e:=NormalizeCertificate(raw);if e!=nil||c.Identity()==f.Identity(){t.Fatal("certificate and file hash collapsed")}
 alg,d,ok:=f.Digest();if alg!="SHA256"||!ok||len(d)!=32||d[0]!=0xab{t.Fatal(alg,d,ok)};d[0]=0;if _,d,_=f.Digest();d[0]!=0xab{t.Fatal("mutable digest")}
 for _,a:=range []string{"SHA-256","SHA1","SHA512","UNKNOWN"}{if _,e=NormalizeFileHash(a,raw);e==nil{t.Fatal("accepted incompatible algorithm",a)}}
 u,e:=NormalizeURL("https://example.com/A");if e!=nil{t.Fatal(e)}
 h,ok:=u.URLDigest();if !ok||h!=sha256.Sum256([]byte(u.Canonical())){t.Fatal("URL digest mismatch")}
 for _,raw:=range []string{"https://example.com/a","https://example.com:443/A","https://example.com/%41","https://example.com/A?","https://example.com/A#"}{v,e:=NormalizeURL(raw);if e!=nil||v==u{t.Fatal("URL semantics collapsed",raw,e)}}
}
