package pgjournal

import (
 "context"
 "crypto/ed25519"
 "database/sql"
 "encoding/json"
 "errors"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/publisher"
)

type ProjectionJournal struct{ DB *sql.DB }
type ProjectionBinding struct{ Authority,Scope,Epoch string }
type ProjectionReceipt struct{ Sequence int64; RecordCount int; Replayed bool }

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
 return receipt,nil
}

// AcceptPending reads the single immutable handoff through an independently
// provisioned read-only mount. It cannot delete or modify publisher files.
func(j ProjectionJournal)AcceptPending(ctx context.Context,b ProjectionBinding,dir string)(ProjectionReceipt,error){
 data,e:=publisher.ReadPending(dir);if e!=nil{return ProjectionReceipt{},e}
 return j.Accept(ctx,b,data)
}
