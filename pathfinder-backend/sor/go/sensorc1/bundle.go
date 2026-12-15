package sensorc1

import (
    "crypto/rand"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "regexp"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

// Bundle is an isolated regression fixture containing complete projections
// of original batches from a single family. It is not a retained-runtime
// queue, transport or custody authority.
const BundleFormat = "pathfinder-c1-family-bundle-v1"
const MaxBundleBatches = 256

// Bound temporary serialized fixtures and reject arbitrary filenames.
const MaxHandoffBytes = 128 << 20
var handoffName = regexp.MustCompile(`^pf-c1-[0-9a-f]{32}\.readypackage sensorc1

import (
    "crypto/rand"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "io"
    "os"
    "path/filepath"
    "regexp"

    "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go/sensoringest"
)

// Bundle is an isolated regression fixture containing complete projections
// of original batches from a single family. It is not a retained-runtime
// queue, transport or custody authority.
const BundleFormat = "pathfinder-c1-family-bundle-v1"
)

// checkRoot accepts only a non-world-accessible real directory. Regression
// callers own the temporary directory and its ancestors.
func checkRoot(root string) error {
    if !filepath.IsAbs(root) || filepath.Clean(root)=="/" {
        return errors.New("C1 RAM: require a non-root absolute mount")
    }
    info,err:=os.Lstat(root)
    if err != nil { return fmt.Errorf("C1 RAM: mount: %w",err) }
    if !info.IsDir() || info.Mode()&os.ModeSymlink!=0 || info.Mode().Perm()&0007!=0 {
        return errors.New("C1 RAM: mount must be a real non-world-accessible directory")
    }
    return nil
}

type Bundle struct {
    Format       string                `json:"format"`
    Stream       sensoringest.Stream    `json:"stream"`
    Batches      []Prepared            `json:"batches"`
    SourceBytes  int                   `json:"source_bytes"`
    Records      int                   `json:"records"`
}

func (b Bundle) Validate() error {
    if b.Format!=BundleFormat || len(b.Batches)<1 || len(b.Batches)>MaxBundleBatches ||
       b.SourceBytes<1 || b.Records<1 || b.Records>MaxBundleBatches*sensoringest.MaxBatchRecords {
        return errors.New("C1 bundle: invalid format or bounds")
    }
    sourceBytes,records:=0,0
    seen:=make(map[string]struct{},len(b.Batches))
    for i,p:=range b.Batches {
        if p.Stream!=b.Stream { return fmt.Errorf("C1 bundle: cross-family batch at index %d",i) }
        if _,ok:=seen[p.BatchUUID];ok{return fmt.Errorf("C1 bundle: duplicate source batch at index %d",i)}
        seen[p.BatchUUID]=struct{}{}
        if err:=ValidatePrepared(p);err!=nil{return fmt.Errorf("C1 bundle: batch %d: %w",i,err)}
        sourceBytes+=p.PayloadBytes
        records+=p.Evidence.Count
    }
    if sourceBytes!=b.SourceBytes || records!=b.Records{return errors.New("C1 bundle: source byte/record totals differ")}
    return nil
}

// BundleReference identifies an exact temporary regression object.
// It does not establish SQL commit or source custody.
type BundleReference struct {
    Name    string             `json:"name"`
    SHA256  string             `json:"sha256"`
    Bytes   int                `json:"bytes"`
    Stream  sensoringest.Stream `json:"stream"`
    Batches int                `json:"batches"`
    Records int                `json:"records"`
}

func (r BundleReference) validate()error{
    if !handoffName.MatchString(r.Name) || r.Bytes<=0 || r.Bytes>MaxHandoffBytes ||
       r.Batches<=0 || r.Batches>MaxBundleBatches ||
       r.Records<=0 || r.Records>MaxBundleBatches*sensoringest.MaxBatchRecords ||
       len(r.SHA256)!=64 { return errors.New("C1 bundle: invalid reference") }
    decoded,err:=hex.DecodeString(r.SHA256)
    if err!=nil{return err}
    if hex.EncodeToString(decoded)!=r.SHA256 {
        return errors.New("C1 bundle: noncanonical checksum")
    }
    return nil
}

// PublishBundle atomically publishes an isolated temporary fixture with no
// overwrite. It never creates durable receiver custody or confirms SQL commit.
func PublishBundle(root string,b Bundle)(BundleReference,error){
    var zero BundleReference
    if err:=checkRoot(root);err!=nil{return zero,err}
    if err:=b.Validate();err!=nil{return zero,err}
    raw,err:=json.Marshal(b)
    if err!=nil{return zero,err}
    if len(raw)==0 || len(raw)>MaxHandoffBytes{return zero,errors.New("C1 bundle: 128 MiB encoded object ceiling")}
    var nonce [16]byte
    if _,err=rand.Read(nonce[:]);err!=nil{return zero,err}
    name:="pf-c1-"+hex.EncodeToString(nonce[:])+".ready"
    digest:=sha256.Sum256(raw)
    ref:=BundleReference{Name:name,SHA256:hex.EncodeToString(digest[:]),Bytes:len(raw),
        Stream:b.Stream,Batches:len(b.Batches),Records:b.Records}
    tmp,err:=os.CreateTemp(root,".pf-c1-part-")
    if err!=nil{return zero,err}
    defer os.Remove(tmp.Name())
    if err:=tmp.Chmod(0640);err!=nil{tmp.Close();return zero,err}
    n,err:=tmp.Write(raw)
    if err!=nil||n!=len(raw){tmp.Close();return zero,fmt.Errorf("C1 bundle: temporary write failed: %v",err)}
    if err:=tmp.Close();err!=nil{return zero,err}
    if err:=os.Link(tmp.Name(),filepath.Join(root,name));err!=nil{return zero,err}
    return ref,nil
}

// ReadBundle validates the temporary fixture's bytes, identity and typed
// projection before a regression processor independently reads originals.
func ReadBundle(root string,r BundleReference)(Bundle,error){
    var zero Bundle
    if err:=checkRoot(root);err!=nil{return zero,err}
    if err:=r.validate();err!=nil{return zero,err}
    path:=filepath.Join(root,r.Name)
    st,err:=os.Lstat(path);if err!=nil{return zero,err}
    if !st.Mode().IsRegular() || st.Size()!=int64(r.Bytes){
        return zero,errors.New("C1 bundle: missing or changed object")
    }
    f,err:=os.Open(path);if err!=nil{return zero,err}
    defer f.Close()
    raw,err:=io.ReadAll(io.LimitReader(f,int64(r.Bytes)+1))
    if err!=nil{return zero,err}
    if len(raw)!=r.Bytes{return zero,errors.New("C1 bundle: truncated or grown object")}
    h:=sha256.Sum256(raw)
    if hex.EncodeToString(h[:])!=r.SHA256{return zero,errors.New("C1 bundle: object hash mismatch")}
    var b Bundle
    if err:=json.Unmarshal(raw,&b);err!=nil{return zero,err}
    if b.Stream!=r.Stream || len(b.Batches)!=r.Batches || b.Records!=r.Records{
        return zero,errors.New("C1 bundle: reference and payload identity mismatch")
    }
    if err:=b.Validate();err!=nil{return zero,err}
    return b,nil
}

// ReclaimCommittedBundle removes a temporary regression fixture only after
// its caller validates the exact commit result. This is not retained
// reclamation and cannot delete receiver custody.
func ReclaimCommittedBundle(root string,ref BundleReference)error{
    if err:=checkRoot(root);err!=nil{return err}
    if err:=ref.validate();err!=nil{return err}
    return os.Remove(filepath.Join(root,ref.Name))
}
