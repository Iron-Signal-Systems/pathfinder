package pgjournal

import(
 "context"
 "database/sql"
 "errors"
 "io"
 "os"
 "path/filepath"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/custody"
)
type ArtifactRetirement struct{ArtifactID int64;Receipt custody.Receipt;State string}
// No pending local terminal receipt may refer to an artifact being retired.
// An unclassified receipt-directory entry conservatively blocks retirement.
func emptyReceiptDir(dir string)(bool,error){
 if !filepath.IsAbs(dir){return false,errors.New("invalid receipt directory")}
 st,e:=os.Lstat(dir);if e!=nil{return false,e};if !st.IsDir()||st.Mode().Perm()&0077!=0{return false,errors.New("unsafe receipt directory")}
 f,e:=os.Open(dir);if e!=nil{return false,e};defer f.Close()
 entries,e:=f.ReadDir(1);if errors.Is(e,io.EOF)&&len(entries)==0{return true,nil};if e!=nil{return false,e};return false,nil
}
func(j MaintenanceJournal)RetireArtifact(ctx context.Context,store custody.Store,receiptDir string,days int)(ArtifactRetirement,bool,error){
 var r ArtifactRetirement
 if j.DB==nil||days<1||days>36500{return r,false,errors.New("invalid artifact retirement bounds")}
 empty,e:=emptyReceiptDir(receiptDir);if e!=nil||!empty{return r,false,e}
 var digest []byte
 e=j.DB.QueryRowContext(ctx,"SELECT artifact_id,digest,original_bytes,stored_bytes,state FROM optic_runtime.claim_artifact_retirement($1)",days).Scan(&r.ArtifactID,&digest,&r.Receipt.OriginalBytes,&r.Receipt.StoredBytes,&r.State)
 if errors.Is(e,sql.ErrNoRows){return r,false,nil};if e!=nil{return r,false,e}
 if r.ArtifactID<1||len(digest)!=32||r.Receipt.OriginalBytes<0||r.Receipt.OriginalBytes>1<<30||r.Receipt.StoredBytes<1||r.Receipt.StoredBytes>2<<30{return r,false,errors.New("invalid artifact retirement claim")}
 copy(r.Receipt.SHA256[:],digest)
 var state string
 switch r.State{
 case "MOVE":
  if e=store.MoveRetired(ctx,r.ArtifactID,r.Receipt);e!=nil{return r,false,e};state="MOVED"
 case "PURGE":
  if e=store.PurgeRetired(ctx,r.ArtifactID,r.Receipt);e!=nil{return r,false,e};state="PURGED"
 default:return r,false,errors.New("invalid artifact retirement state")
 }
 var ok bool
 e=j.DB.QueryRowContext(ctx,"SELECT optic_runtime.advance_artifact_retirement($1,$2,$3)",r.ArtifactID,digest,state).Scan(&ok)
 if e!=nil{return r,false,e};if !ok{return r,false,errors.New("artifact retirement not acknowledged")}
 r.State=state;return r,true,nil
}
