//go:build linux || freebsd || darwin

package sender

import(
 "path/filepath"
 "testing"
 "time"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
)
func TestManagedV6TransportAndPoolFence(t *testing.T){
 o:=v5.New();o.SensorID="Gateway";o.ObservedAt=time.Unix(1796390400,123456789).UTC()
 o.Observed.Network.Protocol="tcp"
 raw,err:=v6.Encode(o);if err!=nil{t.Fatal(err)}
 raw=append(raw,'\n')
 d,encoded,err:=Seal(o.SensorID,"observations",ManagedObservationVersion,"v6-test",raw);if err!=nil{t.Fatal(err)}
 if d.SchemaVersion!="6"{t.Fatal(d)}
 pool,err:=OpenPool(filepath.Join(t.TempDir(),"pool"),4<<20);if err!=nil{t.Fatal(err)}
 defer pool.Close()
 if _,err=pool.Stage(d,encoded);err!=nil{t.Fatal(err)}
 if err=pool.VerifyManagedPoolSensor(o.SensorID);err!=nil{t.Fatal(err)}
 old,oldBytes,err:=Seal(o.SensorID,"observations","5","old-test",[]byte("{}\n"));if err!=nil{t.Fatal(err)}
 if _,err=pool.Stage(old,oldBytes);err!=nil{t.Fatal(err)}
 if err=pool.VerifyManagedPoolSensor(o.SensorID);err==nil{t.Fatal("historical observation custody adopted")}
 if err=pool.VerifyPoolSensor(o.SensorID);err!=nil{t.Fatal(err)}
}
