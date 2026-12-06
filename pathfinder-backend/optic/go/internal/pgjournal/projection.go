package pgjournal

import (
 "context"
 "bytes"
 "os"
 "crypto/ed25519"
 "database/sql"
 "encoding/json"
 "errors"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/publisher"
)

type ProjectionJournal struct{ DB *sql.DB }
type ProjectionBinding struct{ Authority,Scope,Epoch string }
type ProjectionReceipt struct{ Sequence int64; RecordCount int; Replayed bool; Acknowledgment projection.Acknowledgment }

// Accept verifies a signed window against an owner-enrolled public key before
// invoking the narrow SQL intake capability. The selected identity must come
// from trusted runtime configuration, never an untrusted envelope. SQL rechecks
// enrollment and serializes the receipt, typed rows and both coverage cursors.
func(j ProjectionJournal)Accept(ctx context.Context,b ProjectionBinding,data []byte)(ProjectionReceipt,error){
 var receipt ProjectionReceipt
 if j.DB==nil||len(data)==0||len(data)>projection.MaxBytes{return receipt,errors.New("invalid projection intake bounds")}
 var key []byte
 if e:=j.DB.QueryRowContext(ctx,"SELECT optic_runtime.projection_key($1,$2,$3::uuid)",b.Authority,b.Scope,b.Epoch).Scan(&key);e!=nil{return receipt,e}
 if len(key)!=ed25519.PublicKeySize{return receipt,errors.New("projection authority is not enrolled")}
 verified,e:=projection.Verify(data,projection.Binding{Authority:b.Authority,Scope:b.Scope,Epoch:b.Epoch,PublicKey:ed25519.PublicKey(key)})
 if e!=nil{return receipt,e}
 // Verify above checks canonical envelope and exact signed message bytes.
 // Retain those bytes here rather than reserializing the signed fields.
 var env struct{Message json.RawMessage; Signature []byte}
 if e=json.Unmarshal(data,&env);e!=nil{return receipt,e}
 if e=j.DB.QueryRowContext(ctx,"SELECT sequence,record_count,replayed FROM optic_runtime.accept_verified_projection($1,$2,$3)",[]byte(env.Message),env.Signature,key).Scan(&receipt.Sequence,&receipt.RecordCount,&receipt.Replayed);e!=nil{return receipt,e}
 if receipt.Sequence!=verified.Window.Sequence||receipt.RecordCount!=len(verified.Window.Records){return ProjectionReceipt{},errors.New("projection receipt mismatch")}
 receipt.Acknowledgment,e=projection.AckFor(verified);if e!=nil{return ProjectionReceipt{},e}
 return receipt,nil
}

// AcceptPending reads the single immutable handoff through an independently
// provisioned read-only mount. It cannot delete or modify publisher files.
func(j ProjectionJournal)AcceptPending(ctx context.Context,b ProjectionBinding,dir string)(ProjectionReceipt,error){
 data,e:=publisher.ReadPending(dir);if e!=nil{return ProjectionReceipt{},e}
 return j.Accept(ctx,b,data)
}

 // AcceptAndAcknowledge issues a signed receipt only after the SQL intake
 // returned a committed exact acceptance or exact historical replay.
 // A lost acknowledgment is recoverable by re-reading the pending file.
func(j ProjectionJournal)AcceptAndAcknowledge(ctx context.Context,b ProjectionBinding,pendingDir,ackDir string,key ed25519.PrivateKey)(ProjectionReceipt,error){
 if len(key)!=ed25519.PrivateKeySize{return ProjectionReceipt{},errors.New("invalid acknowledgment key")}
 r,e:=j.AcceptPending(ctx,b,pendingDir);if e!=nil{return r,e}
 raw,e:=projection.SignAck(r.Acknowledgment,key);if e!=nil{return r,e}
 if e=publisher.PublishAck(ackDir,raw);e!=nil{return r,e}
 return r,nil
}

// StepPending is bounded and does not rewrite an already published exact
// acknowledgment. Missing publisher input is normal idle, not an error.
func(j ProjectionJournal)StepPending(ctx context.Context,b ProjectionBinding,pendingDir,ackDir string,key ed25519.PrivateKey)(ProjectionReceipt,bool,error){
 var zero ProjectionReceipt
 if len(key)!=ed25519.PrivateKeySize{return zero,false,errors.New("invalid acknowledgment key")}
 data,e:=publisher.ReadPending(pendingDir)
 if errors.Is(e,os.ErrNotExist){return zero,false,nil};if e!=nil{return zero,false,e}
 r,e:=j.Accept(ctx,b,data);if e!=nil{return r,false,e}
 raw,e:=projection.SignAck(r.Acknowledgment,key);if e!=nil{return r,false,e}
 prior,e:=publisher.ReadAck(ackDir)
 if e==nil&&bytes.Equal(prior,raw){return r,false,nil}
 if e!=nil&&!errors.Is(e,os.ErrNotExist){return r,false,e}
 if e=publisher.PublishAck(ackDir,raw);e!=nil{return r,false,e}
 return r,true,nil
}
