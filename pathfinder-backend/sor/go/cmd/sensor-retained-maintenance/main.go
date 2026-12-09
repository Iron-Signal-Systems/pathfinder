package main
import(
 "context"
 "encoding/json"
 "errors"
 "flag"
 "fmt"
 "io"
 "os"
 "os/signal"
 "path/filepath"
 "syscall"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/retention"
)
func configBytes(path string)([]byte,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path{return nil,errors.New("absolute canonical config path required")}
 resolved,e:=filepath.EvalSymlinks(path);if e!=nil||resolved!=path{return nil,errors.New("config path must not contain symlinks")}
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 i,e:=f.Stat();if e!=nil{return nil,e}
 st,ok:=i.Sys().(*syscall.Stat_t)
 if !ok||st.Uid!=0||!i.Mode().IsRegular()||i.Mode().Perm()&0022!=0||i.Size()<1||i.Size()>16384{return nil,errors.New("root-controlled regular configuration required")}
 b,e:=io.ReadAll(io.LimitReader(f,16385));if e!=nil{return nil,e}
 if len(b)>16384{return nil,errors.New("oversize maintenance config")}
 return b,nil
}

func run()error{
 file:=flag.String("config","","absolute root-controlled retained maintenance JSON")
 auth:=flag.String("authorization","","explicit isolated retained clone authorization")
 flag.Parse()
 if flag.NArg()!=0||*auth!=retention.RetainedMaintenanceAuthorization{return errors.New("explicit retained authorization required")}
 raw,e:=configBytes(*file);if e!=nil{return e}
 socket,o,e:=retention.ParseRetainedRuntime(raw);if e!=nil{return e}
 ctx,cancel:=signal.NotifyContext(context.Background(),os.Interrupt,syscall.SIGTERM);defer cancel()
 conn,e:=retention.OpenRetainedMaintenance(ctx,socket,*auth,o);if e!=nil{return e};defer conn.Close(context.Background())
 return retention.RunRetainedSchedule(ctx,conn,o,func(p retention.RetainedScheduleProgress){
  b,_:=json.Marshal(p);fmt.Printf("PATHFINDER_RETAINED_MAINTENANCE %s\n",b)
 })
}
func main(){if e:=run();e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
