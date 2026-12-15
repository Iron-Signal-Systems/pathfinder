package source

import (
 "bytes"
 "crypto/sha256"
 "io"
 "net/http"
 "net/netip"
 "strings"
 "testing"
)

func TestCopyEntity(t *testing.T) {
 for _, tc := range []struct{ name, body, encoding string; status int; length, limit int64; ok bool }{
  {"exact", "abc", "", 200, 3, 3, true},
  {"empty", "", "identity", 200, 0, 3, true},
  {"unknown length", "abc", "", 200, -1, 3, true},
  {"oversize known", "abcd", "", 200, 4, 3, false},
  {"oversize stream", "abcd", "", 200, -1, 3, false},
  {"short", "ab", "", 200, 3, 3, false},
  {"redirect", "abc", "", 302, 3, 3, false},
  {"partial", "abc", "", 206, 3, 3, false},
  {"gzip", "abc", "gzip", 200, 3, 3, false},
 } {
  t.Run(tc.name, func(t *testing.T) {
   r := &http.Response{StatusCode:tc.status, ContentLength:tc.length, Body:io.NopCloser(strings.NewReader(tc.body)), Header:make(http.Header)}
   r.Header.Set("Content-Encoding",tc.encoding)
   var dst bytes.Buffer
   got, err := copyEntity(r,tc.limit,&dst)
   if (err == nil) != tc.ok { t.Fatalf("unexpected result: %v",err) }
   if int64(dst.Len()) > tc.limit { t.Fatal("wrote beyond limit") }
   if tc.ok && (got.Bytes != int64(len(tc.body)) || got.SHA256 != sha256.Sum256([]byte(tc.body)) || dst.String()!=tc.body) { t.Fatal("incorrect receipt") }
  })
 }
}
func TestPublicIP(t *testing.T) {
 for _, s := range []string{"127.0.0.1","10.0.0.1","169.254.169.254","100.64.0.1","192.0.2.1","::1","fc00::1","fe80::1","::ffff:127.0.0.1","64:ff9b::a00:1","2001:db8::1"} { if publicIP(netip.MustParseAddr(s)) { t.Errorf("accepted %s",s) } }
 for _, s := range []string{"8.8.8.8","2606:4700:4700::1111"} { if !publicIP(netip.MustParseAddr(s)) { t.Errorf("rejected %s",s) } }
}
