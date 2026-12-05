package sensorc1

// Development-only source pinning. Unlike the accepted-roster exporter,
// this constructs an inventory directly from an operator-controlled archive.
// It grants no custody ACK, SQL acceptance or production authorization.
import (
    "bufio"
    "compress/gzip"
    "context"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "strings"
    "sync"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go/sensorsor"
)

func BuildDevelopmentFrozenRoster(parent context.Context,root,sensorID,sensorUUID string,workers int,progress func(LocalFrozenSegment))(LocalFrozenRoster,error){
    var zero LocalFrozenRoster
    if parent==nil||!filepath.IsAbs(root)||filepath.Clean(root)!=root||!safeID.MatchString(sensorID)||!uuidPattern.MatchString(sensorUUID)||workers<1||workers>8{
        return zero,errors.New("C1 development roster: invalid source, identity or worker ceiling")
    }
    info,err:=os.Lstat(root);if err!=nil{return zero,err}
    if !info.IsDir()||info.Mode()&os.ModeSymlink!=0{return zero,errors.New("C1 development roster: invalid root")}
    var paths []string
    err=filepath.WalkDir(root,func(path string,d os.DirEntry,e error)error{
        if e!=nil{return e};if e=parent.Err();e!=nil{return e}
        if d.IsDir(){return nil}
        if !d.Type().IsRegular(){return fmt.Errorf("C1 development roster: nonregular entry %s",path)}
        base:=filepath.Base(path)
        if strings.HasSuffix(base,".jsonl.gz"){
            if _,e=frozenStream(root,path);e!=nil{return e}
            paths=append(paths,path)
            if len(paths)>4096{return errors.New("C1 development roster: file limit exceeded")}
        }else if strings.Contains(base,".jsonl")||strings.HasPrefix(base,"observations-")||strings.HasPrefix(base,"conntrack-")||strings.HasPrefix(base,"endpoint-identity-")||strings.HasPrefix(base,"health-"){
            return fmt.Errorf("C1 development roster: unsealed or unsupported evidence %s",path)
        }
        return nil
    })
    if err!=nil{return zero,err}
    if len(paths)==0{return zero,errors.New("C1 development roster: no sealed evidence")}
    ctx,cancel:=context.WithCancel(parent);defer cancel()
    result:=LocalFrozenRoster{SensorID:sensorID,SensorUUID:sensorUUID,Files:len(paths),Segments:make([]LocalFrozenSegment,len(paths))}
    jobs:=make(chan int)
    var mu sync.Mutex
    var wg sync.WaitGroup
    var firstErr error
    summary:=FrozenSummary{StoredSHA256:map[string]string{}}
    for i:=0;i<min(workers,len(paths));i++{
        wg.Add(1)
        go func(){
            defer wg.Done()
            for index:=range jobs{
                seg,e:=pinDevelopmentSegment(ctx,root,paths[index],sensorUUID)
                mu.Lock()
                if e==nil&&len(seg.Batches)>100000-result.Batches{e=errors.New("C1 development roster: original count limit exceeded")}
                if e!=nil{
                    if firstErr==nil{firstErr=e;cancel()}
                    mu.Unlock();return
                }
                result.Segments[index]=seg
                result.Batches+=len(seg.Batches);result.Records+=seg.Records
                summary.StoredSHA256[seg.RelativePath]=seg.SHA256
                if progress!=nil{progress(seg)}
                mu.Unlock()
            }
        }()
    }
    send:
    for i:=range paths{select{case <-ctx.Done():break send;case jobs<-i:}}
    close(jobs);wg.Wait()
    if firstErr!=nil{return zero,firstErr}
    if err=ctx.Err();err!=nil{return zero,err}
    if len(summary.StoredSHA256)!=len(paths){return zero,errors.New("C1 development roster: incomplete inventory")}
    result.ManifestSHA256,err=FrozenArchiveFingerprint(summary)
    if err!=nil{return zero,err}
    return result,nil
}

func pinDevelopmentSegment(ctx context.Context,root,path,sensorUUID string)(LocalFrozenSegment,error){
    var s LocalFrozenSegment
    rel,err:=filepath.Rel(root,path);if err!=nil{return s,err}
    stream,err:=frozenStream(root,path);if err!=nil{return s,err}
    before,err:=os.Lstat(path);if err!=nil{return s,err}
    if !before.Mode().IsRegular(){return s,errors.New("C1 development roster: nonregular source")}
    f,err:=os.Open(path);if err!=nil{return s,err};defer f.Close()
    info,err:=f.Stat();if err!=nil{return s,err}
    if !os.SameFile(before,info)||before.Size()!=info.Size()||!before.ModTime().Equal(info.ModTime()){return s,errors.New("C1 development roster: source changed on open")}
    stored:=sha256.New()
    gz,err:=gzip.NewReader(io.TeeReader(f,stored));if err!=nil{return s,err};defer gz.Close()
    reader:=bufio.NewReaderSize(gz,64<<10)
    batchHash:=sha256.New()
    rows,size:=0,0
    flush:=func(){
        if rows==0{return}
        s.Batches=append(s.Batches,LocalFrozenBatch{SHA256:hex.EncodeToString(batchHash.Sum(nil)),Bytes:size,Records:rows})
        rows,size=0,0;batchHash.Reset()
    }
    // Only one bounded record buffer and incremental digests; no source
    // payload cache, typed projection, or second full decompression pass.
    line:=make([]byte,0,64<<10)
    for{
        if err=ctx.Err();err!=nil{return LocalFrozenSegment{},err}
        part,e:=reader.ReadSlice('\n')
        if len(part)>FrozenChunkBytes-len(line){return LocalFrozenSegment{},errors.New("C1 development roster: oversized source record")}
        line=append(line,part...)
        if e==bufio.ErrBufferFull{continue}
        if e==io.EOF&&len(line)==0{break}
        if e!=nil{return LocalFrozenSegment{},fmt.Errorf("C1 development roster: incomplete or invalid gzip record %s: %w",path,e)}
        // Pin the declared observation profile at the first source record.
        // Full record validation and mixed-version rejection remain at admission.
        if s.Records==0&&stream==sensoringest.Observations{
            var header struct{SchemaVersion string `json:"schema_version"`}
            if json.Unmarshal(line,&header)==nil&&header.SchemaVersion=="6"{s.SchemaVersion="6"}
        }
        if rows>0&&(size+len(line)>FrozenChunkBytes||rows>=FrozenChunkRecords){flush()}
        if len(s.Batches)>=100000{return LocalFrozenSegment{},errors.New("C1 development roster: segment original count limit")}
        batchHash.Write(line);size+=len(line);rows++;s.Records++
        line=line[:0]
    }
    flush()
    if s.Records==0{return LocalFrozenSegment{},errors.New("C1 development roster: empty segment")}
    after,err:=os.Lstat(path);if err!=nil{return LocalFrozenSegment{},err}
    if !os.SameFile(info,after)||info.Size()!=after.Size()||!info.ModTime().Equal(after.ModTime()){return LocalFrozenSegment{},errors.New("C1 development roster: source changed during read")}
    s.RelativePath=filepath.ToSlash(rel);s.StoredBytes=info.Size();s.SHA256=hex.EncodeToString(stored.Sum(nil))
    for i:=range s.Batches{
        b:=&s.Batches[i]
        b.WireID=fmt.Sprintf("frozen-v1-%s-%04d",s.SHA256[:32],i+1)
        b.UUID=sensorsor.ID("frozen-import-batch-v1",sensorUUID,string(stream),b.WireID)
    }
    return s,nil
}
