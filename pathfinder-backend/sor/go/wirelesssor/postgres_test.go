package wirelesssor
import (
 "context"
 "errors"
 "os"
 "testing"
 "time"
 w "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/wirelessv1"
 "github.com/jackc/pgx/v5"
)
func TestPostgresCandidate(t *testing.T){
 dsn:=os.Getenv("PATHFINDER_WIRELESS_TEST_DSN");if dsn==""{t.Skip("isolated PostgreSQL fixture required")}
 ctx,cancel:=context.WithTimeout(context.Background(),30*time.Second);defer cancel()
 c,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer c.Close(context.Background())
 tx,e:=c.Begin(ctx);if e!=nil{t.Fatal(e)};defer tx.Rollback(context.Background())
 run:=func(q string){t.Helper();if _,e:=tx.Exec(ctx,q);e!=nil{t.Fatal(e)}}
 run("INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES('"+sensor+"','wireless-test','fixture','Wireless fixture')")
 // Disposable test transaction only. No live admission.
 run("ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_stream_check")
 run("ALTER TABLE pathfinder.sensor_batch DROP CONSTRAINT sensor_batch_wire_schema_v6_check")
 run("INSERT INTO pathfinder.sensor_batch(batch_id,sensor_id,stream,wire_batch_id,schema_version,payload_sha256,payload_bytes,record_count,preserved_at,custody_reference,first_observed_at,last_observed_at) VALUES('"+batch+"','"+sensor+"','wifi','test','1',repeat('a',64),1,3,now(),'fixture','1970-01-01','1970-01-01')")
 run("CREATE TABLE pathfinder.wifi_fixture PARTITION OF pathfinder.sensor_wifi_observation FOR VALUES FROM ('1970-01-01') TO ('1970-01-02')")
 a,_:=NewWindow[w.WiFiFacts](sensor,batch,"wireless-test",1)
 r:=wifi();r.Facts.BSSID=ptr("02:11:22:33:44:55")
 appendRecord(t,a,1,r);appendRecord(t,a,2,r)
 if e=a.WriteCandidate(ctx,tx);e!=nil{t.Fatal(e)}
 a,_=NewWindow[w.WiFiFacts](sensor,batch,"wireless-test",3);appendRecord(t,a,3,r)
 if e=a.WriteCandidate(ctx,tx);e!=nil{t.Fatal(e)}
 var nf,nc,no int;var sum int64
 e=tx.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder.sensor_wifi_fact),(SELECT count(*) FROM pathfinder.sensor_wifi_suite),count(*),sum(report_count)::bigint FROM pathfinder.sensor_wifi_observation").Scan(&nf,&nc,&no,&sum)
 if e!=nil||nf!=1||nc!=2||no!=3||sum!=9000{t.Fatal(nf,nc,no,sum,e)}
 run("UPDATE pathfinder.sensor_wifi_suite SET selector=decode('000fac02','hex') WHERE ordinal=1")
 a,_=NewWindow[w.WiFiFacts](sensor,batch,"wireless-test",4);appendRecord(t,a,4,r)
 if e=a.WriteCandidate(ctx,tx);!errors.Is(e,ErrConflict){t.Fatal("tampered child accepted",e)}
}
