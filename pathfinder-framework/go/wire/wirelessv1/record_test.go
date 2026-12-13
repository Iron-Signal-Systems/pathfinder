package wirelessv1

import (
	"bytes"
	"errors"
	"math"
	"testing"
)
func ptr[T any](v T)*T{return &v}
func fixture() WiFiRecord{
	return WiFiRecord{SchemaVersion:1,SensorID:"sensor-a",CaptureInstance:"boot-a/radio-1",InterfaceName:"wlan1",
		CaptureMethod:"passive_frame",TimestampSource:"driver_clock",Kind:"beacon",DecodeState:"complete",
		WindowStartNS:0,WindowSeconds:300,FirstNS:12,LastNS:299_000_000_000,Count:3000,
		RSSI:&Measurement{3000,-72,-66,-207000},
		Facts:WiFiFacts{BSSID:ptr("02:11:22:33:44:55"),SSIDHex:ptr("576f6f64734e6574"),PairwiseCiphers:[]string{"000fac04","000fac04"}}}
}
func TestStrictCanonical(t *testing.T){
	r:=fixture();raw,e:=Encode(r);if e!=nil{t.Fatal(e)}
	d,e:=Decode[WiFiFacts](raw,"sensor-a");if e!=nil{t.Fatal(e)}
	round,e:=Encode(d);if e!=nil||!bytes.Equal(raw,round){t.Fatal("roundtrip")}
	cases:=[][]byte{
		append(append([]byte{},raw...), '\n'),
		bytes.Replace(raw,[]byte(`"count":3000`),[]byte(`"count":3000,"count":3000`),1),
		bytes.Replace(raw,[]byte(`"count":3000`),[]byte(`"unknown":0,"count":3000`),1),
		bytes.Replace(raw,[]byte(`"radio_id":null,`),nil,1),
		bytes.Replace(raw,[]byte(`"facts":{`),[]byte(`"facts":{"unknown":1,`),1),
		bytes.Replace(raw,[]byte(`"schema_version":1`),[]byte(`"schema_version":1.0`),1),
	}
	for i,x:=range cases{if _,e:=Decode[WiFiFacts](x,"sensor-a");e==nil{t.Fatalf("accepted bad %d",i)}}
	if _,e:=Decode[WiFiFacts](raw,"sensor-b");e==nil{t.Fatal("wrong sensor")}
	if _,e:=Decode[LEFacts](raw,"sensor-a");e==nil{t.Fatal("wrong stream")}
}
func TestValidation(t *testing.T){
	tests:=[]func(*WiFiRecord){
		func(r *WiFiRecord){r.WindowSeconds=301},
		func(r *WiFiRecord){r.LastNS=300_000_000_000},
		func(r *WiFiRecord){r.FirstNS=-1},
		func(r *WiFiRecord){r.Count=0},
		func(r *WiFiRecord){r.RSSI.Count=3001},
		func(r *WiFiRecord){r.RSSI.SumDBM=-216000}, // impossible max
		func(r *WiFiRecord){r.Facts.SSIDHex=ptr("AA")},
		func(r *WiFiRecord){r.Facts.Station=ptr("02:11:22:33:44:55")},
		func(r *WiFiRecord){r.Kind="scan_result"},
		func(r *WiFiRecord){r.Facts.PairwiseCiphers=make([]string,MaxChildren+1)},
	}
	for i,f:=range tests{r:=fixture();f(&r);if Validate(r,"sensor-a")==nil{t.Fatalf("accepted invalid %d",i)}}
	if !validMeasurement(&Measurement{math.MaxInt64,-1,1,0},math.MaxInt64){t.Fatal("wide exact bounds")}
	if validMeasurement(&Measurement{2,math.MinInt32,math.MaxInt32,0},2){t.Fatal("extrema not conserved")}
	if validMeasurement(&Measurement{math.MaxInt64,2,2,math.MaxInt64},math.MaxInt64){t.Fatal("overflow bound accepted")}
}
func TestExactAggregationAndRetry(t *testing.T){
	a,_:=NewAggregator[WiFiFacts](Limits{3,1<<20})
	x:=fixture();x.Count=1000;x.RSSI=&Measurement{1000,-72,-66,-69000}
	y:=fixture();y.Count=2000;y.RSSI=&Measurement{2000,-71,-65,-138000}
	if e:=a.Add(x);e!=nil{t.Fatal(e)};if e:=a.Add(y);e!=nil{t.Fatal(e)}
	// Caller mutation after Add must not change the retained key.
	*x.Facts.SSIDHex="00"
	z:=fixture();z.Facts.SSIDHex=ptr("");if e:=a.Add(z);e!=nil{t.Fatal(e)}
	z.Facts.SSIDHex=nil;if e:=a.Add(z);e!=nil{t.Fatal(e)}
	z.Facts.SSIDHex=ptr("00");if e:=a.Add(z);!errors.Is(e,ErrCapacity){t.Fatal("capacity",e)}
	if a.Len()!=3{t.Fatal(a.Len())}
	stop:=errors.New("durability failed")
	n:=0
	err:=a.Drain(func(r WiFiRecord)error{
		n++;if n==2{return stop}
		if r.Count!=3000||r.RSSI.SumDBM!=-207000||r.RSSI.MinimumDBM!=-72||r.RSSI.MaximumDBM!=-65||*r.Facts.SSIDHex!="576f6f64734e6574"{t.Fatal(r)}
		return nil
	})
	if !errors.Is(err,stop)||a.Len()!=2{t.Fatal(err,a.Len())}
	if e:=a.Drain(func(r WiFiRecord)error{return Validate(r,"sensor-a")});e!=nil||a.Len()!=0||a.KeyBytes()!=0{t.Fatal(e)}
}
func TestEventsAndScopes(t *testing.T){
	a,_:=NewAggregator[WiFiFacts](Limits{10,1<<20})
	r:=fixture();r.Kind="association_response";r.Count=1;r.LastNS=r.FirstNS;r.RSSI=nil;r.Facts.StatusCode=ptr(uint16(0))
	if e:=a.Add(r);e!=nil{t.Fatal(e)};if e:=a.Add(r);e!=nil{t.Fatal(e)}
	if a.Len()!=2{t.Fatal("events merged")}
	r=fixture();if e:=a.Add(r);e!=nil{t.Fatal(e)}
	r.InterfaceName="wlan2";if e:=a.Add(r);e!=nil{t.Fatal(e)}
	r.Facts.PairwiseCiphers=[]string{"000fac04"};if e:=a.Add(r);e!=nil{t.Fatal(e)}
	if a.Len()!=5{t.Fatal("scope or multiplicity collapsed")}
}
func TestBluetoothNamespaces(t *testing.T){
	w:=fixture()
	le:=LERecord{SchemaVersion:1,SensorID:w.SensorID,CaptureInstance:w.CaptureInstance,InterfaceName:"hci0",CaptureMethod:"passive_report",TimestampSource:"api_report",Kind:"advertisement",DecodeState:"complete",WindowSeconds:300,FirstNS:1,LastNS:2,Count:2,
		Facts:LEFacts{Address:&Address{Kind:"public",ValueHex:ptr("001122334455")},Services:[]ServiceUUID{{16,"180f"},{16,"180f"}}}}
	a,_:=NewAggregator[LEFacts](Limits{10,1<<20})
	if e:=a.Add(le);e!=nil{t.Fatal(e)}
	le.Facts.Address.Kind="random";if e:=a.Add(le);e!=nil{t.Fatal(e)}
	le.Facts.Address=&Address{Kind:"platform_id",ValueHex:ptr("001122334455"),Namespace:ptr("os/instance")};if e:=a.Add(le);e!=nil{t.Fatal(e)}
	le.Facts.Address=&Address{Kind:"anonymous"};if e:=a.Add(le);e!=nil{t.Fatal(e)}
	if a.Len()!=4{t.Fatal("namespace collision")}
	if e:=a.Drain(func(r LERecord)error{raw,e:=Encode(r);if e!=nil{return e};_,e=Decode[LEFacts](raw,w.SensorID);return e});e!=nil{t.Fatal(e)}
	c:=ClassicRecord{SchemaVersion:1,SensorID:w.SensorID,CaptureInstance:w.CaptureInstance,InterfaceName:"hci0",CaptureMethod:"active_discovery",TimestampSource:"api_report",Kind:"inquiry_result",DecodeState:"complete",WindowSeconds:300,Count:1,Facts:ClassicFacts{Address:&Address{Kind:"classic_bdaddr",ValueHex:ptr("001122334455")},ClassOfDevice:ptr(uint32(0xffffff))}}
	raw,e:=Encode(c);if e!=nil{t.Fatal(e)};if _,e=Decode[ClassicFacts](raw,w.SensorID);e!=nil{t.Fatal(e)}
	c.Facts.ClassOfDevice=ptr(uint32(0x1000000));if Validate(c,"")==nil{t.Fatal("invalid class")}
}
func TestOverflowAtomic(t *testing.T){
	a,_:=NewAggregator[WiFiFacts](Limits{2,1<<20})
	r:=fixture();r.Count=math.MaxInt64;r.RSSI=nil
	if e:=a.Add(r);e!=nil{t.Fatal(e)}
	r.Count=1;if e:=a.Add(r);!errors.Is(e,ErrOverflow){t.Fatal(e)}
	if e:=a.Drain(func(r WiFiRecord)error{if r.Count!=math.MaxInt64{t.Fatal("mutated on overflow")};return nil});e!=nil{t.Fatal(e)}
}

func TestExplicitWiFiCacheReadIsNotScanObservation(t *testing.T){
 r:=fixture()
 r.Kind="cache_read";r.CaptureMethod="cached_report";r.TimestampSource="api_report"
 if raw,e:=Encode(r);e!=nil{t.Fatal(e)}else if _,e=Decode[WiFiFacts](raw,r.SensorID);e!=nil{t.Fatal(e)}
 r.Kind="scan_result";if Validate(r,r.SensorID)==nil{t.Fatal("cache read accepted as historical scan")}
 r.Kind="cache_read";r.TimestampSource="driver_clock";if Validate(r,r.SensorID)==nil{t.Fatal("wrong cache time source")}
 r.TimestampSource="api_report";r.CaptureMethod="passive_report";if Validate(r,r.SensorID)==nil{t.Fatal("wrong cache source")}
 r.CaptureMethod="cached_report";r.Facts.BSSID=nil;if Validate(r,r.SensorID)==nil{t.Fatal("missing BSSID")}
 r=fixture();r.Kind="cache_read";r.CaptureMethod="cached_report";r.TimestampSource="api_report";r.Facts.Transmitter=ptr("02:11:22:33:44:55")
 if Validate(r,r.SensorID)==nil{t.Fatal("invented cache frame role accepted")}
}
