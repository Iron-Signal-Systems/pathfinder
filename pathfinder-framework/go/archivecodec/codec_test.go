package archivecodec

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os/exec"
	"testing"
	"time"
)

func proof(b []byte) RawProof {
	return RawProof{Bytes:int64(len(b)), Records:int64(bytes.Count(b, []byte{'\n'})), SHA256:fmt.Sprintf("%x",sha256.Sum256(b))}
}

func TestZstdRoundTrip(t *testing.T) {
	zstd, err := exec.LookPath("zstd")
	if err != nil { t.Skip("system zstd unavailable") }
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	raw := bytes.Repeat([]byte("{\"sensor\":\"test\",\"value\":123}\n"), 4096)
	p := proof(raw)
	for _, level := range []int{1,3,5,8,19,22} {
		t.Run(fmt.Sprint(level),func(t *testing.T){
			var encoded, restored bytes.Buffer
			e, err := Encode(ctx,zstd,level,bytes.NewReader(raw),&encoded,p)
			if err != nil { t.Fatal(err) }
			if err = Verify(ctx,zstd,bytes.NewReader(encoded.Bytes()),&restored,p,e);err != nil { t.Fatal(err) }
			if !bytes.Equal(raw, restored.Bytes()) { t.Fatal("restored bytes differ") }
			t.Logf("raw=%d encoded=%d",p.Bytes,e.Bytes)
			bad := append([]byte(nil),encoded.Bytes()...)
			bad[len(bad)/2] ^= 0xff
			for name, b := range map[string][]byte{"modified":bad,"truncated":encoded.Bytes()[:encoded.Len()-1],"extra":append(append([]byte(nil),encoded.Bytes()...),0)} {
				if Verify(ctx,zstd,bytes.NewReader(b),io.Discard,p,e)==nil { t.Fatalf("accepted %s",name) }
			}
			wrong := p;wrong.Records--
			if Verify(ctx,zstd,bytes.NewReader(encoded.Bytes()),io.Discard,wrong,e)==nil { t.Fatal("accepted wrong count") }
			wrong = p;wrong.Bytes--
			if Verify(ctx,zstd,bytes.NewReader(encoded.Bytes()),io.Discard,wrong,e)==nil { t.Fatal("accepted excess decoded output") }
			for _, b := range [][]byte{raw[:len(raw)-1],append(append([]byte(nil),raw...),1)} {
				if _,err := Encode(ctx,zstd,level,bytes.NewReader(b),io.Discard,p);err==nil { t.Fatal("accepted incorrect original length") }
			}
		})
	}
}

func TestRejectInvalidParameters(t *testing.T) {
	ctx:=context.Background()
	p:=proof([]byte("{}\n"))
	for _,level:=range []int{0,23} {
		if _,err:=Encode(ctx,"/nonexistent",level,bytes.NewReader(nil),io.Discard,p);err==nil {t.Fatal("invalid level accepted")}
	}
	p.Bytes=MaxRawBytes+1
	if _,err:=Encode(ctx,"/nonexistent",3,bytes.NewReader(nil),io.Discard,p);err==nil {t.Fatal("oversized proof accepted")}
}
