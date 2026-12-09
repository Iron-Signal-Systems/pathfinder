package sensorc1

import (
 "context"
 "os"
 "path/filepath"
 "testing"
 "time"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
 v5 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observation"
 v6 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/observationv6"
 "github.com/jackc/pgx/v5"
)
func TestRelationalCV6Postgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background();conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 // Separate fixture schema partitions, all native PG. Use default leaves
 // only for disposable acceptance; explicit daily cohort DDL is pending.
 for _,table:=range []string{"v6_summary","v6_event","v6_dns_question","v6_dns_record","v6_enrichment_name"}{
  if _,e=conn.Exec(ctx,"CREATE TABLE pathfinder_c_retained."+table+"_fixture PARTITION OF pathfinder_c_retained."+table+" DEFAULT");e!=nil{t.Fatal(e)}
 }
 // Earlier wireless fixture drops old batch constraints and disables its
 // floor only in disposable CI. New fixture uses registered wired sensor.
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 bc,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer bc.Close(ctx)
 if _,e=bc.Exec(ctx,"SET ROLE pf_stage_test_b; SET default_transaction_read_only=on");e!=nil{t.Fatal(e)}
 v,e:=prepareRelationalBStage(ctx,bc);if e!=nil{t.Fatal(e)}
 c,e:=prepareRelationalCStage(ctx,conn);if e!=nil{t.Fatal(e)}
 dir,root:=filepath.Join(t.TempDir(),"ready"),filepath.Join(t.TempDir(),"proof")
 for _,p:=range []string{dir,root}{if e=os.Mkdir(p,0750);e!=nil{t.Fatal(e)}}
 custody,e:=sensoringest.OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 // Repeated UDP tuple plus distinct captured length and a DNS event.
 o:=v5.New();o.SensorID=sensorID;o.Observed.Network.Protocol="udp";o.Observed.Network.Family="ipv4"
 o.Observed.Network.SourceIP="192.0.2.1";o.Observed.Network.DestinationIP="192.0.2.2";o.Observed.Transport.SourcePort=12345;o.Observed.Transport.DestinationPort=12346
 var payload []byte
 for i:=0;i<4;i++{
  o.ObservedAt=time.Unix(1796515200+int64(i),123).UTC()
  if i==2{o.Observed.CapturedLength=100}
  if i==3{o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}}}
  raw,x:=v6.Encode(o);if x!=nil{t.Fatal(x)};payload=append(payload,raw...);payload=append(payload,'\n')
 }
 batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"c-stage-v6",Payload:payload}
 if _,e=custody.Preserve(batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 if _,e=a.commit(ctx,dir,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 if _,e=c.commitV6(ctx,dir,root,key,sensor);e==nil{t.Fatal("C accepted without B")}
 if e=v.verifyAndPublish(ctx,dir,root,key,sensor,2,liveProjectionSourceBytes);e!=nil{t.Fatal(e)}
 got,e:=c.commitV6(ctx,dir,root,key,sensor);if e!=nil||got.Summarized!=3||got.Individual!=1||got.Replay{t.Fatal(got,e)}
 again,e:=c.commitV6(ctx,dir,root,key,sensor);if e!=nil||!again.Replay||again.Summarized!=3||again.Individual!=1{t.Fatal(again,e)}
 var facts,groups,total,events,children int
 if e=conn.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_c_retained.v6_fact),(SELECT count(*) FROM pathfinder_c_retained.v6_summary),(SELECT sum(occurrence_count) FROM pathfinder_c_retained.v6_summary),(SELECT count(*) FROM pathfinder_c_retained.v6_event),(SELECT count(*) FROM pathfinder_c_retained.v6_dns_question)").Scan(&facts,&groups,&total,&events,&children);e!=nil||facts!=2||groups!=2||total!=3||events!=1||children!=1{t.Fatal(facts,groups,total,events,children,e)}
}
