package pressure

import("testing";"time")
func setup(t *testing.T)*Controller{t.Helper();c,e:=New(Config{4,2,time.Minute,Threshold{70,90},Threshold{75,90},Threshold{85,90}});if e!=nil{t.Fatal(e)};return c}
func TestRampAndPressure(t *testing.T){c:=setup(t);at:=time.Now();step:=func(cpu,mem,storage,want int,pending bool){t.Helper();at=at.Add(time.Second);if d:=c.Evaluate(at,Sample{at,cpu,mem,storage,pending});d.Workers!=want{t.Fatal(d,want)}};step(10,10,10,0,true);step(10,10,10,1,true);step(10,10,10,1,true);step(10,10,10,2,true);step(75,10,10,1,true);step(10,95,10,0,true);step(10,10,10,0,true);step(10,10,10,1,true);step(10,10,10,0,false)}
func TestBadSample(t *testing.T){c:=setup(t);at:=time.Now();s:=Sample{at,0,0,0,true};c.Evaluate(at,s);if d:=c.Evaluate(at,s);d.Reason!="UNVERIFIED_PRESSURE"{t.Fatal(d)};s.At=at.Add(time.Second);if d:=c.Evaluate(at.Add(2*time.Minute),s);d.Workers!=0||d.Reason!="UNVERIFIED_PRESSURE"{t.Fatal(d)};s.At=at.Add(3*time.Minute);s.StoragePercent=-1;if d:=c.Evaluate(s.At,s);d.Reason!="UNVERIFIED_PRESSURE"{t.Fatal(d)}}
func TestMaximumAndStorage(t *testing.T){c:=setup(t);at:=time.Now();for i:=0;i<20;i++{at=at.Add(time.Second);d:=c.Evaluate(at,Sample{at,1,1,1,true});if d.Workers>4{t.Fatal(d)}};at=at.Add(time.Second);if d:=c.Evaluate(at,Sample{at,1,1,90,true});d.Workers!=0||d.Reason!="CRITICAL_PRESSURE"{t.Fatal(d)}}
func TestInvalidConfig(t *testing.T){if _,err:=New(Config{});err==nil{t.Fatal("accepted invalid configuration")}}
