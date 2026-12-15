// Package publisher is the SoR-side projection adapter. Deploy it only in
// an independently authorized exporter process, never in the OPTIC jail
// or C1 acceptance transaction. It reads retained verified observations.
package publisher

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "regexp"
 "time"

 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/projection"
)
var digestRE=regexp.MustCompile("^[0-9a-f]{64}$")
var sourceID=regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$")

// RetiredReceipt mirrors the receiver's immutable retired READY receipt.
// The receiver writes that namespace only after its independent B proof.
// This value is not acceptance authority by itself.
type RetiredReceipt struct{
 Format string
 SensorID string `json:"sensor_id"`
 Stream string
 BatchID string `json:"batch_id"`
 SHA256 string
 RecordCount int64 `json:"record_count"`
 AlreadyPreserved bool `json:"already_preserved"`
 SchemaVersion string `json:"schema_version"`
 PayloadBytes int64 `json:"payload_bytes"`
 PreservedAt time.Time `json:"preserved_at"`
 FirstObservedAt time.Time `json:"first_observed_at"`
 LastObservedAt time.Time `json:"last_observed_at"`
}
func keyFor(r RetiredReceipt)string{
 h:=sha256.Sum256([]byte("pathfinder-receiver-ready-v1\x00"+r.SensorID+"\x00"+r.Stream+"\x00"+r.BatchID))
 return hex.EncodeToString(h[:])
}
func supportedSchema(s string)bool{return s=="6"||s=="7"}
func validReceipt(r RetiredReceipt)bool{
 return r.Format=="pathfinder-receiver-ready-v1"&&sourceID.MatchString(r.SensorID)&&sourceID.MatchString(r.BatchID)&&r.Stream=="observations"&&supportedSchema(r.SchemaVersion)&&digestRE.MatchString(r.SHA256)&&r.RecordCount>0&&r.PayloadBytes>0&&!r.AlreadyPreserved&&!r.PreservedAt.IsZero()&&((r.FirstObservedAt.IsZero()&&r.LastObservedAt.IsZero())||(!r.FirstObservedAt.IsZero()&&!r.LastObservedAt.IsZero()&&!r.LastObservedAt.Before(r.FirstObservedAt)))
}
// Proof is constructed exclusively by ReadRetired from the independently
// provisioned receiver-owned read-only retired directory. The operator
// must enforce mount provenance; a filesystem path is not a trust root.
type Proof struct{ receipt RetiredReceipt; valid bool }
func ReadRetired(root,key string)(Proof,error){
 var z Proof
 if !filepath.IsAbs(root)||filepath.Clean(root)!=root||filepath.Base(root)!="retired"||!digestRE.MatchString(key){return z,errors.New("invalid retired receipt path")}
 resolved,e:=filepath.EvalSymlinks(root);if e!=nil||resolved!=root{return z,errors.New("untrusted retired receipt directory")}
 d,e:=os.Lstat(root);if e!=nil||!d.IsDir()||d.Mode().Perm()&0022!=0{return z,errors.New("unsafe retired receipt directory")}
 path:=filepath.Join(root,key+".receipt.json")
 before,e:=os.Lstat(path);if e!=nil{return z,e}
 if !before.Mode().IsRegular()||before.Mode().Perm()!=0440||before.Size()<1||before.Size()>64<<10{return z,errors.New("unsafe retired receipt")}
 f,e:=os.Open(path);if e!=nil{return z,e};defer f.Close()
 info,e:=f.Stat();if e!=nil||!os.SameFile(before,info){return z,errors.New("retired receipt replaced")}
 raw,e:=io.ReadAll(io.LimitReader(f,(64<<10)+1));if e!=nil{return z,e}
 after,e:=f.Stat();if e!=nil||int64(len(raw))!=before.Size()||after.Size()!=before.Size()||!after.ModTime().Equal(before.ModTime()){return z,errors.New("retired receipt changed")}
 var r RetiredReceipt
 dec:=json.NewDecoder(bytes.NewReader(raw));dec.DisallowUnknownFields()
 if e=dec.Decode(&r);e!=nil{return z,e}
 var extra any
 if e=dec.Decode(&extra);e!=io.EOF||!validReceipt(r)||keyFor(r)!=key{return z,errors.New("invalid retired observation receipt")}
 return Proof{r,true},nil
}

type Request struct{
 Authority,Scope,Epoch string
 Sequence int64
 PreviousSHA256 string
 FirstOrdinal int64
 MaxRecords int
}
// Exporter.DB belongs to the independently deployed SoR-side publisher.
// It must use a separately provisioned, SELECT-only login. DatabaseName
// and Role are trusted deployment pins, not message fields.
type Exporter struct{DB *sql.DB; DatabaseName,Role string; Key ed25519.PrivateKey}
func(e Exporter)Window(ctx context.Context,proof Proof,q Request)([]byte,error){
 if e.DB==nil||e.DatabaseName==""||e.Role==""||len(e.Key)!=ed25519.PrivateKeySize||!proof.valid||!validReceipt(proof.receipt)||q.MaxRecords<1||q.MaxRecords>projection.MaxRecords||q.FirstOrdinal<1||q.FirstOrdinal>proof.receipt.RecordCount{return nil,errors.New("invalid publisher request")}
 r:=proof.receipt
 tx,err:=e.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true})
 if err!=nil{return nil,err};defer tx.Rollback()
 var db,role,session string;var safe bool
 err=tx.QueryRowContext(ctx,"SELECT current_database(),current_user,session_user,current_setting('transaction_read_only')='on' AND NOT (rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls) AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_auth_members m WHERE m.member=r.oid) FROM pg_catalog.pg_roles r WHERE r.rolname=current_user").Scan(&db,&role,&session,&safe)
 if err!=nil||db!=e.DatabaseName||role!=e.Role||session!=e.Role||!safe{return nil,errors.New("publisher database identity or role rejected")}
 var w projection.Window
 var count,payloadBytes int64;var preservedMatch bool
 // SQL completion is necessary but not sufficient; compare it with the
 // independent retired receipt before projecting any rows.
 err=tx.QueryRowContext(ctx,`SELECT b.batch_id::text,b.sensor_id::text,b.payload_sha256::text,b.record_count,b.payload_bytes,b.preserved_at=$4::text::timestamptz
 FROM pathfinder.sensor_batch b JOIN pathfinder.sensor s ON s.sensor_id=b.sensor_id
 JOIN pathfinder.sensor_batch_index_completion c ON c.batch_id=b.batch_id AND c.indexed_record_count=b.record_count
 WHERE s.sensor_key=$1 AND b.stream='observations' AND b.schema_version=$3 AND b.wire_batch_id=$2`,r.SensorID,r.BatchID,r.SchemaVersion,r.PreservedAt.UTC().Format(time.RFC3339Nano)).Scan(&w.BatchID,&w.SensorID,&w.PayloadSHA256,&count,&payloadBytes,&preservedMatch)
 if err!=nil{return nil,err}
 // Compare using the same PostgreSQL text-to-timestamptz conversion as
 // the native source. A text parameter preserves all receipt nanoseconds
 // until PostgreSQL rounds to microseconds; pgx binary timestamps truncate.
 // Original observation nanoseconds remain exact in the integer column.
 if w.PayloadSHA256!=r.SHA256||count!=r.RecordCount||payloadBytes!=r.PayloadBytes||!preservedMatch{return nil,errors.New("retired receipt and committed SQL metadata differ")}
 n:=int64(q.MaxRecords);if remain:=count-q.FirstOrdinal+1;remain<n{n=remain}
 last:=q.FirstOrdinal+n-1
 rows,err:=tx.QueryContext(ctx,`SELECT observation_id::text,record_ordinal,observed_at_ns,interface_name,vlan_id,protocol,host(source_ip),host(destination_ip),source_port,destination_port,dns_query_name,tls_sni
 FROM pathfinder.sensor_observation WHERE batch_id=$1::uuid AND sensor_id=$2::uuid AND record_ordinal BETWEEN $3 AND $4
 ORDER BY record_ordinal LIMIT $5`,w.BatchID,w.SensorID,q.FirstOrdinal,last,n+1)
 if err!=nil{return nil,err};defer rows.Close()
 w.Records=make([]projection.Observation,0,n)
 for rows.Next(){
  if int64(len(w.Records))>=n{return nil,errors.New("duplicate projected ordinal")}
  var o projection.Observation
  var vlan,src,dst sql.NullInt32
  var protocol,sip,dip,dns,sni sql.NullString
  if err=rows.Scan(&o.ID,&o.Ordinal,&o.ObservedNS,&o.Interface,&vlan,&protocol,&sip,&dip,&src,&dst,&dns,&sni);err!=nil{return nil,err}
  if vlan.Valid{o.VLAN=&vlan.Int32}
  if src.Valid{if src.Int32<0||src.Int32>65535{return nil,errors.New("invalid source port")};v:=uint16(src.Int32);o.SourcePort=&v}
  if dst.Valid{if dst.Int32<0||dst.Int32>65535{return nil,errors.New("invalid destination port")};v:=uint16(dst.Int32);o.DestinationPort=&v}
  nullable:=func(v sql.NullString)*string{if !v.Valid{return nil};return &v.String}
  o.Protocol=nullable(protocol);o.SourceIP=nullable(sip);o.DestinationIP=nullable(dip);o.DNSQuery=nullable(dns);o.TLSName=nullable(sni)
  w.Records=append(w.Records,o)
 }
 if err=rows.Err();err!=nil{return nil,err}
 rows.Close()
 if int64(len(w.Records))!=n{return nil,errors.New("retained observation coverage gap")}
 w.Version=projection.Version;w.Profile=projection.Profile;w.Authority=q.Authority;w.Scope=q.Scope;w.Epoch=q.Epoch;w.Sequence=q.Sequence;w.PreviousSHA256=q.PreviousSHA256;w.BatchRecords=count;w.FirstOrdinal=q.FirstOrdinal
 raw,err:=projection.Sign(w,e.Key);if err!=nil{return nil,err}
 if err=tx.Commit();err!=nil{return nil,err}
 return raw,nil
}
