package main

import("crypto/ed25519";"encoding/hex";"encoding/json";"os";"path/filepath";"strings";"testing")
func TestPrepare(t *testing.T){
 base:=filepath.Join("..","..","..","docs","examples")
 out:=filepath.Join(t.TempDir(),"prepared")
 if e:=prepare(filepath.Join(base,"optic-foundation.json"),filepath.Join(base,"optic-runtime.json"),out,"test-optic");e!=nil{t.Fatal(e)}
 read:=func(n string)[]byte{b,e:=os.ReadFile(filepath.Join(out,n));if e!=nil{t.Fatal(e)};st,e:=os.Stat(filepath.Join(out,n));if e!=nil||st.Mode().Perm()!=0600{t.Fatal("invalid permissions",e)};return b}
 seed,e:=hex.DecodeString(strings.TrimSpace(string(read("resource.seed"))));if e!=nil||len(seed)!=32{t.Fatal("invalid seed",e)}
 var v struct{PublicKey string `json:"public_key_hex"`;Scope string `json:"scope"`}
 if e=json.Unmarshal(read("runtime.json"),&v);e!=nil||v.PublicKey!=hex.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))||v.Scope!="test-optic"{t.Fatal("key binding",e)}
 if e=prepare(filepath.Join(base,"optic-foundation.json"),filepath.Join(base,"optic-runtime.json"),out,"test-optic");e==nil{t.Fatal("overwrote existing destination")}
}
