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

func TestRelationalAStagePostgres(t *testing.T){
 dsn:=os.Getenv("PF_A_STAGE_DSN");if dsn==""{t.Skip("disposable fixture required")}
 ctx:=context.Background()
 conn,e:=pgx.Connect(ctx,dsn);if e!=nil{t.Fatal(e)};defer conn.Close(ctx)
 if _,e=conn.Exec(ctx,"INSERT INTO pathfinder.sensor(sensor_id,sensor_key,sensor_type,display_name) VALUES($1::text::uuid,$2,'fixture','A stage')",sensorUUID,sensorID);e!=nil{t.Fatal(e)}
 a,e:=prepareRelationalAStage(ctx,conn);if e!=nil{t.Fatal(e)}
 dir:=filepath.Join(t.TempDir(),"ready");if e=os.Mkdir(dir,0750);e!=nil{t.Fatal(e)}
 custody,e:=sensoringest.OpenReadyCustodyV6(dir);if e!=nil{t.Fatal(e)}
 o:=v5.New();o.SensorID=sensorID;o.Observed.Network.Protocol="tcp"
 var payload []byte
 for i:=0;i<5;i++{o.ObservedAt=time.Unix(1796390400+int64(i),123).UTC();o.Observed.DNS.Questions=[]v5.DNSQuestion{{Name:"example.org",Type:"A"}};raw,x:=v6.Encode(o);if x!=nil{t.Fatal(x)};payload=append(payload,raw...);payload=append(payload,'\n')}
 batch:=sensoringest.Batch{SensorID:sensorID,Stream:sensoringest.Observations,SchemaVersion:"6",BatchID:"a-stage-go",Payload:payload}
 if _,e=custody.Preserve(batch);e!=nil{t.Fatal(e)}
 key,e:=sensoringest.ReadyKey(sensorID,batch.Stream,batch.BatchID);if e!=nil{t.Fatal(e)}
 sensor:=LiveSensor{SensorID:sensorID,SensorUUID:sensorUUID}
 result,e:=a.commit(ctx,dir,key,sensor,2,liveProjectionSourceBytes);if e!=nil||result.NewRecords!=5||result.ProjectionWindows!=3{t.Fatal(result,e)}
 result,e=a.commit(ctx,dir,key,sensor,2,liveProjectionSourceBytes);if e!=nil||result.ReplayedRecords!=5||result.CopyCalls!=0{t.Fatal(result,e)}
 var rows,children,legacy,done int
 if e=conn.QueryRow(ctx,"SELECT (SELECT count(*) FROM pathfinder_a_stage.sensor_observation),(SELECT count(*) FROM pathfinder_a_stage.sensor_dns_question),(SELECT count(*) FROM pathfinder.sensor_batch_index_completion),(SELECT count(*) FROM pathfinder_a_stage.batch_completion)").Scan(&rows,&children,&legacy,&done);e!=nil||rows!=5||children!=5||legacy!=0||done!=1{t.Fatal(rows,children,legacy,done,e)}
}
