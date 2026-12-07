// Package archivecodec provides provisional, bounded lossless archive streams.
// Publication, independent verification authority and filesystem custody belong
// to the archive service; success here is not permission to retire READY.
package archivecodec

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os/exec"
	"path/filepath"
	"strconv"
)

const (
	MaxRawBytes = int64(1 << 30)
	MaxEncodedBytes = MaxRawBytes + (16 << 20)
	MaxRecords = int64(1000000)
	MinLevel = 1
	MaxLevel = 22
)

type RawProof struct {
	Bytes int64
	Records int64
	SHA256 string
}

type EncodedProof struct {
	Bytes int64
	SHA256 string
}

func validDigest(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == sha256.Size && hex.EncodeToString(b) == s
}

func (p RawProof) valid() bool {
	return p.Bytes > 0 && p.Bytes <= MaxRawBytes && p.Records > 0 &&
		p.Records <= MaxRecords && p.Records <= p.Bytes && validDigest(p.SHA256)
}

func (p EncodedProof) valid() bool {
	return p.Bytes > 0 && p.Bytes <= MaxEncodedBytes && validDigest(p.SHA256)
}

type meter struct {
	dst io.Writer
	h hash.Hash
	limit, n, records int64
	last byte
}

func newMeter(dst io.Writer, limit int64) *meter {
	return &meter{dst: dst, h: sha256.New(), limit: limit}
}

func (m *meter) Write(p []byte) (int, error) {
	if int64(len(p)) > m.limit-m.n {
		return 0, errors.New("archive: stream exceeds bound")
	}
	n, err := m.dst.Write(p)
	if n > 0 {
		m.n += int64(n)
		_, _ = m.h.Write(p[:n])
		m.records += int64(bytes.Count(p[:n], []byte{'\n'}))
		m.last = p[n-1]
	}
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

func (m *meter) rawMatches(p RawProof) bool {
	return m.n == p.Bytes && m.records == p.Records && m.last == '\n' &&
		hex.EncodeToString(m.h.Sum(nil)) == p.SHA256
}

func (m *meter) encoded() EncodedProof {
	return EncodedProof{Bytes: m.n, SHA256: hex.EncodeToString(m.h.Sum(nil))}
}

// command accepts only an administrator-provisioned absolute executable.
// No shell, user flags, filenames, dictionaries or environment options are used.
func command(ctx context.Context, executable string, args ...string) (*exec.Cmd, error) {
	if ctx == nil || !filepath.IsAbs(executable) || filepath.Clean(executable) != executable {
		return nil, errors.New("archive: canonical executable path and context required")
	}
	c := exec.CommandContext(ctx, executable, args...)
	c.Env = []string{"LC_ALL=C"}
	c.Stderr = io.Discard
	return c, nil
}

// Encode writes a provisional zstd stream. The caller must discard all output
// on failure, even if some bytes were written. RawProof must come from an
// independently pinned READY receipt, not from the input being compressed.
func Encode(ctx context.Context, executable string, level int, raw io.Reader, dst io.Writer, expected RawProof) (EncodedProof, error) {
	if raw == nil || dst == nil || !expected.valid() || level < MinLevel || level > MaxLevel {
		return EncodedProof{}, errors.New("archive: invalid encode parameters")
	}
	args := []string{"-q", "-c", "-T1", "--check"}
	if level > 19 {
		args = append(args, "--ultra")
	}
	args = append(args, "-"+strconv.Itoa(level))
	c, err := command(ctx, executable, args...)
	if err != nil { return EncodedProof{}, err }
	in := newMeter(io.Discard, expected.Bytes)
	out := newMeter(dst, MaxEncodedBytes)
	// The extra byte detects a longer source without reading it unboundedly.
	c.Stdin = io.TeeReader(io.LimitReader(raw, expected.Bytes+1), in)
	c.Stdout = out
	if err := c.Run(); err != nil {
		return EncodedProof{}, fmt.Errorf("archive: compression failed: %w", err)
	}
	if !in.rawMatches(expected) || !out.encoded().valid() {
		return EncodedProof{}, errors.New("archive: original proof mismatch or empty output")
	}
	return out.encoded(), nil
}

// Verify independently decompresses and checks both pinned byte digests,
// exact lengths and NDJSON record count/termination. A non-nil output is
// provisional restoration only, not a published original. The caller owns
// wire schema validation and must discard any partial output on failure.
func Verify(ctx context.Context, executable string, encoded io.Reader, dst io.Writer, raw RawProof, expected EncodedProof) error {
	if encoded == nil || dst == nil || !raw.valid() || !expected.valid() {
		return errors.New("archive: invalid verification parameters")
	}
	// Bound the decoder window as well as input/output length.
	c, err := command(ctx, executable, "-q", "-d", "-c", "-M128MB")
	if err != nil { return err }
	in := newMeter(io.Discard, expected.Bytes)
	out := newMeter(dst, raw.Bytes)
	c.Stdin = io.TeeReader(io.LimitReader(encoded, expected.Bytes+1), in)
	c.Stdout = out
	if err := c.Run(); err != nil {
		return fmt.Errorf("archive: decompression failed: %w", err)
	}
	if in.encoded() != expected || !out.rawMatches(raw) {
		return errors.New("archive: compressed or original proof mismatch")
	}
	return nil
}
