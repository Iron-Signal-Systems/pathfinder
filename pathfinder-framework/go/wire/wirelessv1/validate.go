package wirelessv1

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"strings"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid wireless v1 record")

func oneOf(v string, choices ...string) bool {
	for _, x := range choices { if v == x { return true } }
	return false
}
func scope(v string) bool {
	return len(v)>0 && len(v)<=MaxScopeBytes && utf8.ValidString(v) && !strings.ContainsRune(v,0)
}
func decodeState(v string) bool { return oneOf(v,"complete","partial","truncated","malformed","unsupported") }
func hexOK(v string,min,max int) bool {
	if len(v)%2!=0 || len(v)/2<min || len(v)/2>max {return false}
	for i:=range len(v) { c:=v[i]; if !(c>='0'&&c<='9'||c>='a'&&c<='f'){return false} }
	return true
}
func optHex(v *string,min,max int)bool {return v==nil||hexOK(*v,min,max)}
func mac(v *string)bool {
	if v==nil{return true}
	s:=*v;if len(s)!=17{return false}
	for i:=0;i<6;i++ {if !hexOK(s[i*3:i*3+2],1,1)||i<5&&s[i*3+2]!=':'{return false}}
	return true
}

// Checked signed arithmetic. Comparison with an overflowing mathematical
// product can be decided by its sign without allocating big integers.
func add(a,b int64)(int64,bool){
	if b>0&&a>math.MaxInt64-b||b<0&&a<math.MinInt64-b{return 0,false}
	return a+b,true
}
func validMeasurement(m *Measurement,n int64)bool{
	if m==nil{return true}
	if m.Count<1||m.Count>n||m.MinimumDBM>m.MaximumDBM{return false}
	if m.Count==1{return m.MinimumDBM==m.MaximumDBM&&m.SumDBM==int64(m.MinimumDBM)}
	// At least one reading at each actual extremum must exist.
	return extremeBound(m.Count-1,m.MinimumDBM,m.MaximumDBM,m.SumDBM,true)&&
		extremeBound(m.Count-1,m.MaximumDBM,m.MinimumDBM,m.SumDBM,false)
}
func extremeBound(n int64,x,y int32,sum int64,lower bool)bool{
	v:=int64(x)
	if v==0||v>0&&n<=math.MaxInt64/v||v==-1||v < -1&&n<=math.MinInt64/v{
		if bound,ok:=add(n*v,int64(y));ok{
			if lower{return sum>=bound};return sum<=bound
		}
	}
	// Rare mathematical overflow: compare exactly, not with saturation.
	var bound,term,target big.Int
	bound.Mul(bound.SetInt64(n),term.SetInt64(v))
	bound.Add(&bound,term.SetInt64(int64(y)))
	cmp:=target.SetInt64(sum).Cmp(&bound)
	if lower{return cmp>=0};return cmp<=0
}

func individual(kind string)bool {
	return oneOf(kind,"association_request","association_response","reassociation_request","reassociation_response","connection_event")
}

func Validate[T Facts](r Record[T],expectedSensor string)error{
	if r.SchemaVersion!=Version||!scope(r.SensorID)||expectedSensor!=""&&r.SensorID!=expectedSensor||
		!scope(r.CaptureInstance)||!scope(r.InterfaceName)||r.InterfaceIndex!=nil&&*r.InterfaceIndex<0||
		r.RadioID!=nil&&!scope(*r.RadioID)||!decodeState(r.DecodeState)||
		!oneOf(r.TimestampSource,"rf_clock","driver_clock","host_receive","api_report")||
		!oneOf(r.CaptureMethod,"passive_frame","passive_report","active_discovery","local_stack_event","cached_report"){
		return ErrInvalid
	}
	// Cache reads are their own Wi-Fi source family, not RF observations.
	// Legacy scan_result continues to require an actual source observation time.
	if r.Kind=="cache_read"{
		if Stream[T]()!="wifi"||r.CaptureMethod!="cached_report"||r.TimestampSource!="api_report"{return ErrInvalid}
	}else if r.CaptureMethod=="cached_report"&&oneOf(r.TimestampSource,"host_receive","api_report"){return ErrInvalid}
	w:=int64(r.WindowSeconds)
	if w<1||w>3600||3600%w!=0{return ErrInvalid}
	w*=1_000_000_000
	if r.WindowStartNS%w!=0||r.WindowStartNS>math.MaxInt64-w||
		r.FirstNS<r.WindowStartNS||r.LastNS<r.FirstNS||r.LastNS>=r.WindowStartNS+w||
		r.Count<1||individual(r.Kind)&&(r.Count!=1||r.FirstNS!=r.LastNS)||
		!validMeasurement(r.RSSI,r.Count)||!validMeasurement(r.TxPower,r.Count){return ErrInvalid}
	switch f:=any(r.Facts).(type){
	case WiFiFacts: if !validWiFi(f,r.Kind,r.CaptureMethod){return ErrInvalid}
	case ClassicFacts: if !validClassic(f,r.Kind,r.CaptureMethod){return ErrInvalid}
	case LEFacts: if !validLE(f,r.Kind,r.CaptureMethod){return ErrInvalid}
	default:return ErrInvalid
	}
	return nil
}

func validWiFi(f WiFiFacts,k,m string)bool{
	if k=="scan_result"||k=="cache_read"{
		if k=="cache_read"&&(m!="cached_report"||f.BSSID==nil||f.Transmitter!=nil||f.Receiver!=nil||f.Source!=nil||f.Destination!=nil){return false}
		if !oneOf(m,"passive_report","active_discovery","cached_report")||f.Station!=nil||f.CurrentAP!=nil||f.StatusCode!=nil||f.ListenInterval!=nil||f.FrameType!=nil||f.Subtype!=nil{return false}
	}else{
		if m!="passive_frame"||!oneOf(k,"beacon","probe_response","association_request","association_response","reassociation_request","reassociation_response"){return false}
		sub:=map[string]uint8{"beacon":8,"probe_response":5,"association_request":0,"association_response":1,"reassociation_request":2,"reassociation_response":3}
		if f.FrameType!=nil&&*f.FrameType!=0||f.Subtype!=nil&&*f.Subtype!=sub[k]{return false}
		if !individual(k)&&f.Station!=nil||k!="reassociation_request"&&f.CurrentAP!=nil||
			!oneOf(k,"association_response","reassociation_response")&&f.StatusCode!=nil||
			!oneOf(k,"association_request","reassociation_request")&&f.ListenInterval!=nil{return false}
	}
	for _,v:=range []*string{f.BSSID,f.Transmitter,f.Receiver,f.Source,f.Destination,f.Station,f.CurrentAP}{if !mac(v){return false}}
	if !optHex(f.SSIDHex,0,32)||!optHex(f.GroupCipherHex,4,4)||!optHex(f.GroupManagementCipherHex,4,4)||
		f.ObservedFrequencyMHz!=nil&&*f.ObservedFrequencyMHz<=0||f.ObservedChannelWidthMHz!=nil&&*f.ObservedChannelWidthMHz<=0{return false}
	for _,l:=range [][]string{f.PairwiseCiphers,f.AKMSuites}{if len(l)>MaxChildren{return false};for _,v:=range l{if !hexOK(v,4,4){return false}}}
	if len(f.IEDescriptors)>MaxChildren{return false}
	for _,v:=range f.IEDescriptors{if !decodeState(v.DecodeState)||v.ExtensionID!=nil&&(v.ElementID!=255||v.DeclaredLength==0){return false}}
	return true
}
func address(a *Address,classic bool)bool{
	if a==nil{return true}
	if a.Kind=="platform_id"{return a.Namespace!=nil&&scope(*a.Namespace)&&a.ValueHex!=nil&&hexOK(*a.ValueHex,1,MaxScopeBytes)}
	if a.Namespace!=nil{return false}
	if classic{return a.Kind=="classic_bdaddr"&&a.ValueHex!=nil&&hexOK(*a.ValueHex,6,6)}
	if a.Kind=="anonymous"{return a.ValueHex==nil}
	if a.Kind=="unspecified"{return a.ValueHex==nil||hexOK(*a.ValueHex,6,6)}
	return oneOf(a.Kind,"public","random","public_identity","random_identity")&&a.ValueHex!=nil&&hexOK(*a.ValueHex,6,6)
}
func services(s []ServiceUUID)bool{
	if len(s)>MaxChildren{return false}
	for _,v:=range s{if !oneOfWidth(v.Width)||!hexOK(v.BytesHex,int(v.Width)/8,int(v.Width)/8){return false}}
	return true
}
func oneOfWidth(v uint8)bool{return v==16||v==32||v==128}
func ad(l []ADDescriptor)bool{
	if len(l)>MaxChildren{return false}
	for _,v:=range l{if !decodeState(v.DecodeState){return false}}
	return true
}
func connection(k,m string,event *string,status,reason *uint8)bool{
	if k=="connection_event"{return m=="local_stack_event"&&event!=nil&&oneOf(*event,"connection_complete","disconnection_complete","connection_report")}
	return event==nil&&status==nil&&reason==nil
}
func validClassic(f ClassicFacts,k,m string)bool{
	if k!="connection_event"&&(!oneOf(k,"inquiry_result","extended_inquiry_result")||!oneOf(m,"active_discovery","passive_report","cached_report")){return false}
	return connection(k,m,f.ConnectionEvent,f.StatusCode,f.ReasonCode)&&address(f.Address,true)&&optHex(f.NameHex,0,248)&&
		(f.ClassOfDevice==nil||*f.ClassOfDevice<=0xffffff)&&services(f.Services)&&ad(f.EIRDescriptors)
}
func validLE(f LEFacts,k,m string)bool{
	if k!="connection_event"&&(!oneOf(k,"advertisement","scan_response")||!oneOf(m,"passive_frame","passive_report","active_discovery","cached_report")){return false}
	return connection(k,m,f.ConnectionEvent,f.StatusCode,f.ReasonCode)&&address(f.Address,false)&&optHex(f.NameHex,0,254)&&
		services(f.Services)&&ad(f.ADDescriptors)&&len(f.ManufacturerIDs)<=MaxChildren
}

// Encode produces the only accepted canonical byte representation. It
// includes explicit nulls, preserves list order and does not append LF.
func Encode[T Facts](r Record[T])([]byte,error){
	if err:=Validate(r,"");err!=nil{return nil,err}
	out,err:=json.Marshal(r)
	if err!=nil||len(out)>MaxRecordBytes{return nil,ErrInvalid}
	return out,nil
}

// Decode rejects noncanonical input, including duplicate or unknown
// fields, missing required keys, alternate case, invalid UTF-8, numeric
// coercions, trailing bytes and whitespace. Equality is byte-for-byte,
// not a digest comparison. The caller supplies the envelope sensor ID.
func Decode[T Facts](raw []byte,expectedSensor string)(Record[T],error){
	var r Record[T]
	if len(raw)==0||len(raw)>MaxRecordBytes||!utf8.Valid(raw)||!scope(expectedSensor){return r,ErrInvalid}
	if err:=json.Unmarshal(raw,&r);err!=nil{return Record[T]{},ErrInvalid}
	if err:=Validate(r,expectedSensor);err!=nil{return Record[T]{},err}
	canonical,err:=json.Marshal(r)
	if err!=nil||!bytes.Equal(raw,canonical){return Record[T]{},ErrInvalid}
	return r,nil
}
