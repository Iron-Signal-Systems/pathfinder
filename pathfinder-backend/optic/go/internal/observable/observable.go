// Package observable supplies deterministic typed normalization. It never
// resolves DNS, contacts URLs, infers relationships, or assigns maliciousness.
package observable

import (
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "net/netip"
 "net/url"
 "regexp"
 "strconv"
 "strings"
)

// Profile versions the canonical identity rules. Changing equivalence rules
// requires a new profile, not a rewrite of stored historical values.
const Profile = "optic-native-v1"
type Kind string
const (
 IP Kind="IP_ADDRESS"
 Network Kind="NETWORK_RANGE"
 Endpoint Kind="ENDPOINT"
 Domain Kind="DOMAIN"
 URL Kind="URL"
 FileHash Kind="FILE_HASH"
 Certificate Kind="CERTIFICATE_SHA256"
 CVE Kind="CVE"
 ASN Kind="ASN"
 Email Kind="EMAIL"
)
const UnknownProtocol int16=-1
var invalid=errors.New("invalid or unsupported observable")
var labelRE=regexp.MustCompile("^[a-z0-9]([a-z0-9-]*[a-z0-9])?$")
var cveRE=regexp.MustCompile("^CVE-[0-9]{4}-[0-9]{4,}$")
var decimalRE=regexp.MustCompile("^[0-9]+$")
var uriChars=regexp.MustCompile(`^[A-Za-z0-9:/?#\[\]@!var uriChars=regexp.MustCompile("^[A-Za-z0-9:/?#\\[\\]@!var localRE='()*+,;=._~%\\-]+$")'()*+,;=._~%\-]+// Package observable supplies deterministic typed normalization. It never
// resolves DNS, contacts URLs, infers relationships, or assigns maliciousness.
package observable

import (
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "net/netip"
 "net/url"
 "regexp"
 "strconv"
 "strings"
)

// Profile versions the canonical identity rules. Changing equivalence rules
// requires a new profile, not a rewrite of stored historical values.
const Profile = "optic-native-v1"
type Kind string
const (
 IP Kind="IP_ADDRESS"
 Network Kind="NETWORK_RANGE"
 Endpoint Kind="ENDPOINT"
 Domain Kind="DOMAIN"
 URL Kind="URL"
 FileHash Kind="FILE_HASH"
 Certificate Kind="CERTIFICATE_SHA256"
 CVE Kind="CVE"
 ASN Kind="ASN"
 Email Kind="EMAIL"
)
const UnknownProtocol int16=-1
var invalid=errors.New("invalid or unsupported observable")
var labelRE=regexp.MustCompile("^[a-z0-9]([a-z0-9-]*[a-z0-9])?$")
var cveRE=regexp.MustCompile("^CVE-[0-9]{4}-[0-9]{4,}$")
var decimalRE=regexp.MustCompile("^[0-9]+$")
)
var localRE=regexp.MustCompile("^[A-Za-z0-9!#$%&'*+/=?^_\x60{|}~.-]+$")

// Value is immutable and comparable. Only normalization constructors can
// establish nonzero values. The family is part of identity; an endpoint is
// not an IP, a network is not a host, and a certificate is not a file hash.
type Value struct{
 kind Kind
 canonical string
 address netip.Addr
 prefix netip.Prefix
 port uint16
 protocol int16
 algorithm string
 digest [64]byte
 digestLen int
 asn uint32
}
type Identity struct{Kind Kind; Profile,Canonical string}
func(v Value)Kind()Kind{return v.kind}
func(v Value)Canonical()string{return v.canonical}
func(v Value)Identity()Identity{if v.kind==""{return Identity{}};return Identity{v.kind,Profile,v.canonical}}
func(v Value)Address()(netip.Addr,bool){return v.address,v.kind==IP||v.kind==Endpoint}
func(v Value)Prefix()(netip.Prefix,bool){return v.prefix,v.kind==Network}
func(v Value)EndpointParts()(netip.Addr,uint16,int16,bool){return v.address,v.port,v.protocol,v.kind==Endpoint}
func(v Value)Digest()(string,[]byte,bool){if v.kind!=FileHash&&v.kind!=Certificate{return "",nil,false};return v.algorithm,append([]byte(nil),v.digest[:v.digestLen]...),true}
func(v Value)ASNNumber()(uint32,bool){return v.asn,v.kind==ASN}
func(v Value)URLDigest()([32]byte,bool){if v.kind!=URL{return [32]byte{},false};return sha256.Sum256([]byte(v.canonical)),true}

func ascii(s string,max int)bool{
 if len(s)<1||len(s)>max{return false}
 for i:=0;i<len(s);i++{if s[i]<33||s[i]>126{return false}}
 return true
}
func parseAddress(s string)(netip.Addr,error){
 if !ascii(s,64){return netip.Addr{},invalid}
 a,e:=netip.ParseAddr(s)
 if e!=nil||a.Zone()!=""||a.Is4In6(){return netip.Addr{},invalid}
 return a,nil
}
func NormalizeIP(s string)(Value,error){
 a,e:=parseAddress(s);if e!=nil{return Value{},e}
 return Value{kind:IP,canonical:a.String(),address:a},nil
}
func NormalizeNetwork(s string)(Value,error){
 if !ascii(s,80){return Value{},invalid}
 p,e:=netip.ParsePrefix(s)
 if e!=nil||p.Addr().Zone()!=""||p.Addr().Is4In6()||p!=p.Masked(){return Value{},invalid}
 // Reject host bits instead of silently broadening provider claims.
 return Value{kind:Network,canonical:p.String(),prefix:p},nil
}
func NormalizeEndpoint(address string,port int,protocol int)(Value,error){
 a,e:=parseAddress(address);if e!=nil||port<1||port>65535||protocol< -1||protocol>255{return Value{},invalid}
 return Value{kind:Endpoint,canonical:netip.AddrPortFrom(a,uint16(port)).String()+"/"+strconv.Itoa(protocol),address:a,port:uint16(port),protocol:int16(protocol)},nil
}
func domain(s string)(string,error){
 if !ascii(s,254){return "",invalid}
 s=strings.ToLower(strings.TrimSuffix(s,"."))
 if len(s)<1||len(s)>253{return "",invalid}
 if _,e:=netip.ParseAddr(s);e==nil{return "",invalid}
 // Version 1 only accepts ASCII DNS labels. IDNA A-labels require a
 // separately validated IDNA profile; do not accept unvalidated punycode.
 for _,l:=range strings.Split(s,"."){if len(l)>63||!labelRE.MatchString(l)||strings.HasPrefix(l,"xn--"){return "",invalid}}
 // Dotted decimal strings are not DNS evidence, including invalid IPv4.
 if decimalRE.MatchString(strings.ReplaceAll(s,".","")){return "",invalid}
 return s,nil
}
func NormalizeDomain(s string)(Value,error){
 d,e:=domain(s);if e!=nil{return Value{},e};return Value{kind:Domain,canonical:d},nil
}
func NormalizeURL(s string)(Value,error){
 if !ascii(s,16384)||!uriChars.MatchString(s)||strings.Contains(s,"\\"){return Value{},invalid}
 // Keep original escaped path, query order, fragment, explicit port,
 // empty delimiters, and trailing slash. Only scheme/host case and native
 // IP spelling are normalized. No URL decoding or default-port collapse.
 i:=strings.Index(s,"://");if i<1{return Value{},invalid}
 scheme:=strings.ToLower(s[:i]);if scheme!="http"&&scheme!="https"{return Value{},invalid}
 u,e:=url.Parse(s);if e!=nil||u.User!=nil||u.Opaque!=""||u.Host==""||u.Hostname()==""{return Value{},invalid}
 rest:=s[i+3:];end:=strings.IndexAny(rest,"/?#");if end<0{end=len(rest)}
 authority:=rest[:end];if authority!=u.Host{return Value{},invalid}
 host:=u.Hostname();var canonicalHost string
 if a,e:=parseAddress(host);e==nil{
  canonicalHost=a.String()
  if a.Is6(){if !strings.HasPrefix(authority,"["){return Value{},invalid};canonicalHost="["+canonicalHost+"]"}else if strings.HasPrefix(authority,"["){return Value{},invalid}
 }else{
  // Preserve an explicit DNS root dot in a URL's authority. It may affect
  // HTTP Host or certificate behavior; standalone DNS identity strips it.
  d,e:=domain(host);if e!=nil||strings.HasPrefix(authority,"["){return Value{},invalid};canonicalHost=d;if strings.HasSuffix(host,"."){canonicalHost+="."}
 }
 port:=u.Port();if port!=""{n,e:=strconv.ParseUint(port,10,16);if e!=nil||n==0||!decimalRE.MatchString(port){return Value{},invalid};canonicalHost+=":"+port}else if strings.HasSuffix(authority,":"){return Value{},invalid}
 // net/url validates path escapes but not all query/fragment escapes.
 for j:=0;j<len(s);j++{if s[j]=='%'{if j+2>=len(s){return Value{},invalid};if _,e:=hex.DecodeString(s[j+1:j+3]);e!=nil{return Value{},invalid};j+=2}}
 return Value{kind:URL,canonical:scheme+"://"+canonicalHost+rest[end:]},nil
}
func normalizeDigest(kind Kind,algorithm,s string)(Value,error){
 if !ascii(algorithm,6)||!ascii(s,128){return Value{},invalid}
 algorithm=strings.ToUpper(algorithm)
 sizes:=map[string]int{"MD5":16,"SHA1":20,"SHA256":32,"SHA512":64}
 n,ok:=sizes[algorithm];if !ok||len(s)!=2*n||kind==Certificate&&algorithm!="SHA256"{return Value{},invalid}
 d,e:=hex.DecodeString(s);if e!=nil{return Value{},invalid}
 v:=Value{kind:kind,algorithm:algorithm,digestLen:n,canonical:algorithm+":"+hex.EncodeToString(d)};copy(v.digest[:],d);return v,nil
}
func NormalizeFileHash(algorithm,s string)(Value,error){return normalizeDigest(FileHash,algorithm,s)}
func NormalizeCertificate(s string)(Value,error){return normalizeDigest(Certificate,"SHA256",s)}
func NormalizeCVE(s string)(Value,error){
 if !ascii(s,64){return Value{},invalid};s=strings.ToUpper(s);if !cveRE.MatchString(s){return Value{},invalid};return Value{kind:CVE,canonical:s},nil
}
func NormalizeASN(s string)(Value,error){
 if !ascii(s,12){return Value{},invalid};s=strings.TrimPrefix(strings.ToUpper(s),"AS")
 if !decimalRE.MatchString(s){return Value{},invalid}
 n,e:=strconv.ParseUint(s,10,32);if e!=nil{return Value{},invalid}
 return Value{kind:ASN,canonical:strconv.FormatUint(n,10),asn:uint32(n)},nil
}
func NormalizeEmail(s string)(Value,error){
 if !ascii(s,320)||strings.Count(s,"@")!=1{return Value{},invalid}
 local,host,_:=strings.Cut(s,"@")
 if len(local)<1||len(local)>64||!localRE.MatchString(local)||strings.HasPrefix(local,".")||strings.HasSuffix(local,".")||strings.Contains(local,".."){return Value{},invalid}
 d,e:=domain(host);if e!=nil{return Value{},e}
 // Preserve mailbox case. No alias, plus-tag or provider-specific folding.
 return Value{kind:Email,canonical:local+"@"+d},nil
}
