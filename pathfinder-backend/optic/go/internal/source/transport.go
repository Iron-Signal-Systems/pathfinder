package source

import (
 "context"
 "crypto/sha256"
 "crypto/tls"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/netip"
 "time"
)

// Receipt describes a complete HTTP entity, not durable custody or acceptance.
type Receipt struct { Bytes int64; SHA256 [32]byte }

// Approval must independently verify the collection's effective approved policy.
type Approval func(context.Context, Collection) error

// Acquire writes to caller-owned disposable staging. On any error the caller
// must discard the partial output. It never publishes an artifact or checkpoint.
// Initial transport supports unauthenticated, identity-encoded HTTPS only.
func Acquire(ctx context.Context, c Collection, a Adapter, approve Approval, dst io.Writer) (Receipt, error) {
 if !c.Enabled || c.CredentialRef != "" || approve == nil || dst == nil { return Receipt{}, errors.New("acquisition not authorized or unsupported") }
 if err := Validate([]Collection{c}, []Adapter{a}); err != nil { return Receipt{}, err }
 if err := approve(ctx, c); err != nil { return Receipt{}, errors.New("source policy approval failed") }
 tr := &http.Transport{DialContext: publicDial, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableCompression: true, MaxResponseHeaderBytes: 64 << 10, MaxIdleConns: 1}
 defer tr.CloseIdleConnections()
 client := &http.Client{Transport: tr, Timeout: time.Duration(c.TimeoutSeconds)*time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
 req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint, nil)
 if err != nil { return Receipt{}, errors.New("invalid request") }
 req.Header.Set("Accept-Encoding", "identity")
 resp, err := client.Do(req)
 if err != nil { return Receipt{}, errors.New("HTTPS acquisition failed") }
 defer resp.Body.Close()
 return copyEntity(resp, c.MaxBytes, dst)
}

func copyEntity(resp *http.Response, limit int64, dst io.Writer) (Receipt, error) {
 if limit < 1 || limit > 1<<30 || resp.StatusCode != http.StatusOK { return Receipt{}, fmt.Errorf("unsupported response or limit: HTTP %d", resp.StatusCode) }
 if v := resp.Header.Get("Content-Encoding"); v != "" && v != "identity" { return Receipt{}, errors.New("unsupported HTTP content encoding") }
 if resp.ContentLength > limit { return Receipt{}, errors.New("entity exceeds byte limit") }
 h := sha256.New()
 n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(resp.Body, limit))
 if err != nil { return Receipt{}, errors.New("entity copy failed") }
 var extra [1]byte
 k, err := io.ReadFull(resp.Body, extra[:])
 if k != 0 || err != io.EOF || (resp.ContentLength >= 0 && n != resp.ContentLength) { return Receipt{}, errors.New("entity exceeds limit or is incomplete") }
 var receipt Receipt
 receipt.Bytes = n
 copy(receipt.SHA256[:], h.Sum(nil))
 return receipt, nil
}

var blocked = []netip.Prefix{
 netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}
var globalV6 = netip.MustParsePrefix("2000::/3")
func publicIP(ip netip.Addr) bool {
 ip = ip.Unmap()
 if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || (ip.Is6() && !globalV6.Contains(ip)) { return false }
 for _, p := range blocked { if p.Contains(ip) { return false } }
 return true
}

// Resolve once, reject mixed private/public answers, then dial the validated
// numeric IP. TLS still authenticates the original HTTPS hostname.
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
 host, port, err := net.SplitHostPort(address)
 if err != nil || port != "443" { return nil, errors.New("invalid HTTPS dial target") }
 ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
 if err != nil || len(ips) == 0 { return nil, errors.New("source DNS lookup failed") }
 for _, ip := range ips { if !publicIP(ip) { return nil, errors.New("source DNS returned prohibited address") } }
 d := net.Dialer{Timeout: 10*time.Second}
 for _, ip := range ips { conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port)); if err == nil { return conn, nil }; if ctx.Err() != nil { break } }
 return nil, errors.New("source connection failed")
}
