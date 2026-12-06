package processing

import (
 "bufio"
 "context"
 "crypto/sha256"
 "encoding/json"
 "errors"
 "fmt"
 "io"
)

// Job binds the exact acquired payload and parser contract. Line framing is
// the first supported format; JSON documents and nested compressed provider
// payloads require their own bounded framing adapters.
type Job struct {
 JobID, RetrievalID, CollectionID, ArtifactID int64
 ArtifactSHA256 [32]byte
 OriginalBytes int64
 ParserProfile string
}
type Limits struct {
 MaxRecordBytes, MaxBatchRecords, MaxBatchBytes int
 MaxRecords, MaxArtifactBytes int64
}
type Disposition string
const (
 ClaimRecord Disposition="CLAIM"
 Metadata Disposition="METADATA"
)
type Parsed struct{ Disposition Disposition; Claim *Claim }
type Parser func([]byte)(Parsed,error)
type Record struct {
 Line, Offset int64
 RawBytes int
 RawSHA256 [32]byte
 Disposition Disposition
 Assertion *Assertion
}
type Batch struct{
 Job Job
 Ordinal int64
 Records []Record
 SHA256 [32]byte
 PayloadBytes int
}
type Proof struct {
 Job Job
 Batches, Records, Claims, MetadataRecords, Bytes int64
 StreamSHA256 [32]byte
}
// Sink stores only private, unaccepted staging. Stage must be idempotent for
// job/ordinal and compare exact content on replay. Seal proves parser EOF and
// contiguous staging receipts, not snapshot acceptance or withdrawal authority.
// Failed processing never seals. Partial stage rows remain for reconciliation.
type Sink interface {
 Stage(context.Context,Batch)error
 Seal(context.Context,Proof)error
}
func(l Limits)valid()bool{
 return l.MaxRecordBytes>=1&&l.MaxRecordBytes<=1<<20&&l.MaxBatchRecords>=1&&l.MaxBatchRecords<=1000000&&l.MaxBatchBytes>=1024&&l.MaxBatchBytes<=1<<30&&l.MaxRecords>=1&&l.MaxRecords<=100000000&&l.MaxArtifactBytes>=1&&l.MaxArtifactBytes<=1<<30
}
func validJob(j Job,l Limits)bool{return j.JobID>0&&j.RetrievalID>0&&j.CollectionID>0&&j.ArtifactID>0&&token.MatchString(j.ParserProfile)&&j.OriginalBytes>=0&&j.OriginalBytes<=l.MaxArtifactBytes}
type batchBody struct {Job Job; Ordinal int64; Records []Record}
func body(b Batch)([]byte,error){return json.Marshal(batchBody{b.Job,b.Ordinal,b.Records})}

// ProcessLines consumes exactly the original acquired artifact bytes. The
// parser receives a disposable line without CRLF/LF; the record digest includes
// the original delimiter. No arbitrary skip on parser error is allowed.
// A sink must not publish claims before a separate acceptance transaction.
func ProcessLines(ctx context.Context,j Job,l Limits,r io.Reader,parse Parser,sink Sink)(Proof,error){
 return ProcessRecords(ctx,j,l,r,LineFrame,parse,sink)
}

// Framer returns one complete original logical record including its delimiter.
// It must enforce the supplied byte limit and return EOF only after final bytes.
type Framer func(*bufio.Reader,int)([]byte,error)
func LineFrame(r *bufio.Reader,max int)([]byte,error){
 b,e:=r.ReadSlice('\n');if len(b)>max{return nil,errors.New("record exceeds byte bound")};return b,e
}

// ProcessRecords shares the exact batch and original byte proof across
// framing contracts. Record.Line is a logical record ordinal, not a physical
// line number for multiline formats.
func ProcessRecords(ctx context.Context,j Job,l Limits,r io.Reader,frame Framer,parse Parser,sink Sink)(Proof,error){
 proof:=Proof{Job:j}
 if !l.valid()||!validJob(j,l)||r==nil||frame==nil||parse==nil||sink==nil{return proof,errors.New("invalid processing configuration")}
 // LimitReader includes a one-byte probe for excess data.
 br:=bufio.NewReaderSize(io.LimitReader(r,j.OriginalBytes+1),l.MaxRecordBytes+1)
 stream:=sha256.New()
 batch:=Batch{Job:j}
 // Encode once per record for byte accounting, then once per batch for the
 // exact canonical receipt. Reserve envelope size before admitting records.
 empty,e:=body(Batch{Job:j,Ordinal:9223372036854775807,Records:[]Record{}});if e!=nil{return proof,e}
 overhead:=len(empty);used:=overhead
 flush:=func()error{
  if len(batch.Records)==0{return nil}
  data,e:=body(batch);if e!=nil{return e}
  if len(data)>l.MaxBatchBytes{return errors.New("batch payload exceeds bound")}
  batch.PayloadBytes=len(data);batch.SHA256=sha256.Sum256(data)
  if e=sink.Stage(ctx,batch);e!=nil{return e}
  proof.Batches++;batch=Batch{Job:j,Ordinal:proof.Batches};used=overhead;return nil
 }
 for{
  if e=ctx.Err();e!=nil{return proof,e}
  raw,readErr:=frame(br,l.MaxRecordBytes)
  if readErr!=nil&&readErr!=io.EOF{return proof,errors.New("record read failed or line exceeds bound")}
  if len(raw)==0&&readErr==io.EOF{break}
  if len(raw)>l.MaxRecordBytes||proof.Records>=l.MaxRecords||int64(len(raw))>j.OriginalBytes-proof.Bytes{return proof,errors.New("source record or artifact bound exceeded")}
  rec:=Record{Line:proof.Records+1,Offset:proof.Bytes,RawBytes:len(raw),RawSHA256:sha256.Sum256(raw)}
  stream.Write(raw)
  // The parser cannot mutate the bytes used for custody proof or later reads.
  line:=append([]byte(nil),raw...)
  if len(line)>0&&line[len(line)-1]=='\n'{line=line[:len(line)-1];if len(line)>0&&line[len(line)-1]=='\r'{line=line[:len(line)-1]}}
  parsed,e:=parse(line);if e!=nil{return proof,fmt.Errorf("parser rejected record %d",rec.Line)}
  rec.Disposition=parsed.Disposition
  switch parsed.Disposition{
  case Metadata:if parsed.Claim!=nil{return proof,errors.New("metadata contains claim")}
  case ClaimRecord:
   if parsed.Claim==nil{return proof,errors.New("missing claim")}
   a,e:=NewAssertion(j.CollectionID,*parsed.Claim);if e!=nil{return proof,fmt.Errorf("invalid claim at record %d",rec.Line)};rec.Assertion=&a
  default:return proof,errors.New("unsupported record disposition")
  }
  encoded,e:=json.Marshal(rec);if e!=nil{return proof,e}
  if len(encoded)+overhead+1>l.MaxBatchBytes{return proof,errors.New("single normalized record exceeds batch bound")}
  if len(batch.Records)>=l.MaxBatchRecords||used+len(encoded)+1>l.MaxBatchBytes{if e=flush();e!=nil{return proof,e}}
  batch.Records=append(batch.Records,rec);used+=len(encoded)+1
  proof.Records++;proof.Bytes+=int64(len(raw))
  if rec.Assertion!=nil{proof.Claims++}else{proof.MetadataRecords++}
  if readErr==io.EOF{break}
 }
 copy(proof.StreamSHA256[:],stream.Sum(nil))
 if proof.Bytes!=j.OriginalBytes||proof.StreamSHA256!=j.ArtifactSHA256{return proof,errors.New("original artifact identity mismatch")}
 if e=flush();e!=nil{return proof,e}
 if e=ctx.Err();e!=nil{return proof,e}
 if e=sink.Seal(ctx,proof);e!=nil{return proof,e}
 return proof,nil
}

// EncodeBatch returns the exact deterministic wire body only when the
// recorded size and digest agree. The database independently verifies
// lineage, order, framing and exact replay.
func EncodeBatch(b Batch)([]byte,error){
 if b.Ordinal<0||len(b.Records)<1||len(b.Records)>1000000||b.PayloadBytes<1||b.PayloadBytes>64<<20{return nil,errors.New("invalid staging batch bounds")}
 data,e:=body(b);if e!=nil{return nil,e}
 if len(data)!=b.PayloadBytes||sha256.Sum256(data)!=b.SHA256{return nil,errors.New("batch identity mismatch")}
 return data,nil
}
