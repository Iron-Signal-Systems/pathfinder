package observationprotocol
import("encoding/binary";"encoding/hex";"strings";"unicode/utf8")

// LocalName preserves the DNS-style header and ordered question/resource
// records of LLMNR or NBNS. It does not treat an answer as authoritative.
type LocalName struct{
 Protocol string `json:"protocol"`
 State DecodeState `json:"state"`
 Header *LocalNameHeader `json:"header,omitempty"`
 Questions []LocalNameQuestion `json:"questions,omitempty"`
 Records []LocalNameRecord `json:"records,omitempty"`
}
type LocalNameHeader struct{
 ID uint16 `json:"id"`
 Flags uint16 `json:"flags"`
 QuestionCount uint16 `json:"question_count"`
 AnswerCount uint16 `json:"answer_count"`
 AuthorityCount uint16 `json:"authority_count"`
 AdditionalCount uint16 `json:"additional_count"`
}
type LocalNameQuestion struct{
 Name string `json:"name"`
 Type uint16 `json:"type"`
 Class uint16 `json:"class"`
}
type LocalNameRecord struct{
 Section string `json:"section"`
 Name string `json:"name"`
 Type uint16 `json:"type"`
 Class uint16 `json:"class"`
 TTL uint32 `json:"ttl"`
 Length uint16 `json:"length"`
 State DecodeState `json:"state"`
 Addresses []string `json:"addresses,omitempty"`
 Target *string `json:"target,omitempty"`
 NBAddresses []NBAddress `json:"nb_addresses,omitempty"`
}
type NBAddress struct{
 Flags uint16 `json:"flags"`
 IP string `json:"ip"`
}
func DecodeLLMNR(p []byte)LocalName{return decodeLocalName(p,"llmnr")}
func DecodeNBNS(p []byte)LocalName{return decodeLocalName(p,"nbns")}
func decodeLocalName(p []byte,protocol string)LocalName{
 r:=LocalName{Protocol:protocol,State:Truncated}
 if len(p)<12{return r}
 h:=&LocalNameHeader{ID:binary.BigEndian.Uint16(p[:2]),Flags:binary.BigEndian.Uint16(p[2:4]),QuestionCount:binary.BigEndian.Uint16(p[4:6]),AnswerCount:binary.BigEndian.Uint16(p[6:8]),AuthorityCount:binary.BigEndian.Uint16(p[8:10]),AdditionalCount:binary.BigEndian.Uint16(p[10:12])};r.Header=h;r.State=Complete
 off:=12
 for i:=0;i<int(h.QuestionCount);i++{
  name,next,state:=readLocalName(p,off,protocol);if state!=Complete{r.State=mergeState(r.State,state);return r}
  if len(p)-next<4{r.State=mergeState(r.State,Truncated);return r}
  r.Questions=append(r.Questions,LocalNameQuestion{Name:name,Type:binary.BigEndian.Uint16(p[next:next+2]),Class:binary.BigEndian.Uint16(p[next+2:next+4])});off=next+4
 }
 for _,section:=range []struct{name string;count uint16}{{"answer",h.AnswerCount},{"authority",h.AuthorityCount},{"additional",h.AdditionalCount}}{
  for i:=0;i<int(section.count);i++{
   name,next,state:=readLocalName(p,off,protocol);if state!=Complete{r.State=mergeState(r.State,state);return r}
   if len(p)-next<10{r.State=mergeState(r.State,Truncated);return r}
   a:=LocalNameRecord{Section:section.name,Name:name,Type:binary.BigEndian.Uint16(p[next:next+2]),Class:binary.BigEndian.Uint16(p[next+2:next+4]),TTL:binary.BigEndian.Uint32(p[next+4:next+8]),Length:binary.BigEndian.Uint16(p[next+8:next+10]),State:Complete}
   off=next+10;n:=int(a.Length)
   if n>len(p)-off{a.State=Truncated;r.Records=append(r.Records,a);r.State=mergeState(r.State,a.State);return r}
   v:=p[off:off+n]
   switch{
   case protocol=="llmnr"&&a.Type==1:
    if n!=4{a.State=Malformed}else{a.Addresses=[]string{ipString(v)}}
   case protocol=="llmnr"&&a.Type==28:
    if n!=16{a.State=Malformed}else{a.Addresses=[]string{ipString(v)}}
   case protocol=="llmnr"&&(a.Type==5||a.Type==12):
    s,end,state:=readLocalName(p,off,protocol);a.State=state;if state==Complete{if end!=off+n{a.State=Malformed}else{a.Target=&s}}
   case protocol=="nbns"&&a.Type==0x20:
    if n==0||n%6!=0{a.State=Malformed}else{for j:=0;j<n;j+=6{a.NBAddresses=append(a.NBAddresses,NBAddress{Flags:binary.BigEndian.Uint16(v[j:j+2]),IP:ipString(v[j+2:j+6])})}}
   default:a.State=Unsupported
   }
   r.Records=append(r.Records,a);r.State=mergeState(r.State,a.State);off+=n
  }
 }
 if off!=len(p){r.State=mergeState(r.State,Unsupported)}
 return r
}
// Backward-only pointers, bounded expanded names and pointer depth ensure
// malformed compression cannot loop or drive unbounded allocations.
func readLocalName(p []byte,start int,protocol string)(string,int,DecodeState){
 pos,end,jumps,total:=start,-1,0,0
 var labels []string
 for{
  if pos<0||pos>=len(p){return "",start,Truncated}
  n:=int(p[pos])
  if n==0{if end<0{end=pos+1};break}
  if n&0xc0==0xc0{
   if pos+1>=len(p){return "",start,Truncated}
   to:=int(binary.BigEndian.Uint16(p[pos:pos+2])&0x3fff)
   if to<12||to>=pos||jumps>=16{return "",start,Malformed}
   if end<0{end=pos+2};pos=to;jumps++;continue
  }
  if n>63{return "",start,Malformed}
  if pos+1+n>len(p){return "",start,Truncated}
  total+=n+1;if total>254{return "",start,Malformed}
  v:=p[pos+1:pos+1+n]
  if protocol=="nbns"&&len(labels)==0{
   if n!=32{return "",start,Malformed}
   name:=make([]byte,16)
   for i:=range name{a,b:=v[2*i],v[2*i+1];if a<'A'||a>'P'||b<'A'||b>'P'{return "",start,Malformed};name[i]=(a-'A')<<4|(b-'A')}
   // Preserve all 16 encoded NetBIOS name octets including suffix/padding.
   labels=append(labels,hex.EncodeToString(name))
  }else{
   if !utf8.Valid(v)||strings.ContainsAny(string(v),".\x00"){return "",start,Unsupported}
   labels=append(labels,string(v))
  }
  pos+=n+1
 }
 return strings.Join(labels,"."),end,Complete
}
