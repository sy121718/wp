package publish

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"testing"
)

func TestContentVerifierBoundaries(t *testing.T) {
	var v contentVerifier
	for _, size := range []int{0, 1, 1 << 15, 1<<16 + 37} {
		plain := bytes.Repeat([]byte{'x'}, size)
		longer := append(bytes.Clone(plain), 'y', 'z')
		for _, suffix := range []string{"", PrecompressedSuffix, ".br"} {
			encoded := plain
			var err error
			switch suffix {
			case PrecompressedSuffix:
				encoded, err = GzipDeterministic(plain)
			case ".br":
				encoded, err = BrotliDeterministic(plain)
			}
			if err != nil {
				t.Fatal(err)
			}
			check := func(data, want []byte, match bool) {
				t.Helper()
				got, err := v.matches(bytes.NewReader(data), suffix, want)
				if err != nil || got != match {
					t.Fatalf("编码 %q 原文长度 %d，期望匹配 %t，得到 %t, %v", suffix, size, match, got, err)
				}
			}
			check(encoded, plain, true)
			check(encoded, longer, false)
			if size > 0 {
				check(encoded, plain[:size-1], false)
				different := bytes.Clone(plain)
				different[size-1] = 'y'
				check(encoded, different, false)
			}
			if suffix != "" {
				if _, err := v.matches(bytes.NewReader(encoded[:len(encoded)-1]), suffix, plain); err == nil {
					t.Fatalf("未检出 %q 尾部截断，原文长度 %d", suffix, size)
				}
			}
			if suffix == PrecompressedSuffix {
				damaged := bytes.Clone(encoded)
				damaged[len(damaged)-1] ^= 1
				if _, err := v.matches(bytes.NewReader(damaged), suffix, bytes.Repeat([]byte{'z'}, size)); !errors.Is(err, gzip.ErrChecksum) {
					t.Fatalf("应检查 gzip 尾部校验值，得到 %v", err)
				}
			}
		}
		src := bytes.NewReader(longer)
		if ok, err := v.matches(src, "", plain); ok || err != nil || src.Len() != 1 {
			t.Fatalf("超过原文一个字节应停止，剩余 %d，匹配 %t，错误 %v", src.Len(), ok, err)
		}
	}
}

func TestContentVerifierPropagatesReadError(t *testing.T) {
	var v contentVerifier
	plain := []byte("abc")
	r := io.MultiReader(bytes.NewReader(plain), brokenVerificationReader{})
	if ok, err := v.matches(r, "", plain); ok || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("应返回读尾失败，得到 %t, %v", ok, err)
	}
}

type brokenVerificationReader struct{}

func (brokenVerificationReader) Read([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestArtifactPayloadHashOrder(t *testing.T) {
	for _, html := range [][]byte{nil, []byte("\n"), bytes.Repeat([]byte("内容\x00"), 60000)} {
		manifest := []byte("{\"signature\":\"样本\"}")
		want := SHA256(bytes.Join([][]byte{manifest, html}, []byte{'\n'}))
		if got := artifactPayloadHash(manifest, html); got != want {
			t.Fatalf("内容摘要为 %s，期望 %s", got, want)
		}
	}
}
