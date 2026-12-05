package sensoringest

import(
 "bufio"
 "bytes"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "fmt"
 "io"
 "os"
 "path/filepath"
)

// VisitReadyRecords verifies exact original custody with bounded read
// buffers. The record is borrowed until visit returns; it excludes LF
// but otherwise preserves every byte (including CR). Consumers MUST
// treat all callbacks as provisional until this function succeeds.
// In particular, no SQL transaction may commit on a callback alone.
func VisitReadyRecords(ctx context.Context,directory,key string,visit func(ReadyReceipt,int,[]byte)error)(ReadyReceipt,error){
 var zero ReadyReceipt
 if ctx==nil||visit==nil{return zero,ErrInvalidBatch}
 if err:=ctx.Err();err!=nil{return zero,err}
 meta,err:=ReadReadyReceipt(directory,key);if err!=nil{return zero,err}
 path:=filepath.Join(directory,key+".ndjson")
 before,err:=os.Lstat(path);if err!=nil{return zero,err}
 if !before.Mode().IsRegular()||before.Mode().Perm()!=0440||before.Size()!=int64(meta.PayloadBytes){return zero,ErrCustodyCorrupt}
 f,err:=os.Open(path);if err!=nil{return zero,err};defer f.Close()
 opened,err:=f.Stat();if err!=nil{return zero,err}
 if !os.SameFile(before,opened)||opened.Size()!=before.Size()||!opened.ModTime().Equal(before.ModTime()){return zero,ErrCustodyCorrupt}
 h:=sha256.New()
 limited:=&io.LimitedReader{R:f,N:int64(meta.PayloadBytes)}
 scan:=bufio.NewScanner(io.TeeReader(limited,h))
 scan.Buffer(make([]byte,64<<10),MaxRecordBytes+2)
 scan.Split(func(data []byte,atEOF bool)(int,[]byte,error){
  if i:=bytes.IndexByte(data,'\n');i>=0{return i+1,data[:i],nil}
  if atEOF&&len(data)>0{return 0,nil,ErrCustodyCorrupt}
  return 0,nil,nil
 })
 count,size:=0,int64(0)
 for scan.Scan(){
  if err=ctx.Err();err!=nil{return zero,err}
  raw:=scan.Bytes()
  if len(raw)==0||len(raw)>MaxRecordBytes||count>=meta.RecordCount{return zero,ErrCustodyCorrupt}
  count++;size+=int64(len(raw))+1
  if err=visit(meta,count,raw);err!=nil{return zero,err}
 }
 if err=scan.Err();err!=nil{return zero,fmt.Errorf("%w: READY stream: %v",ErrCustodyCorrupt,err)}
 if err=ctx.Err();err!=nil{return zero,err}
 if limited.N!=0||size!=int64(meta.PayloadBytes)||count!=meta.RecordCount||hex.EncodeToString(h.Sum(nil))!=meta.SHA256{return zero,ErrCustodyCorrupt}
 var extra [1]byte
 if n,e:=io.ReadFull(f,extra[:]);n!=0||e!=io.EOF{return zero,ErrCustodyCorrupt}
 after,err:=f.Stat();if err!=nil{return zero,err}
 current,err:=os.Lstat(path);if err!=nil{return zero,err}
 if !os.SameFile(before,after)||!os.SameFile(before,current)||after.Size()!=before.Size()||current.Size()!=before.Size()||!after.ModTime().Equal(before.ModTime())||!current.ModTime().Equal(before.ModTime()){return zero,ErrCustodyCorrupt}
 return meta,nil
}
