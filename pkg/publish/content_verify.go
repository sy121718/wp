package publish

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"

	"github.com/andybalholm/brotli"
)

// 一次产物或脚本校验复用同一块临时缓冲，不跨请求保留解压后的内容。
type contentVerifier struct {
	scratch []byte
}

func (v *contentVerifier) matches(src io.Reader, suffix string, plain []byte) (bool, error) {
	var gz *gzip.Reader
	switch suffix {
	case PrecompressedSuffix:
		var err error
		gz, err = gzip.NewReader(src)
		if err != nil {
			return false, err
		}
		src = gz
	case ".br":
		src = brotli.NewReader(src)
	}
	if v.scratch == nil {
		v.scratch = make([]byte, 32<<10)
	}
	// 即使前缀已不匹配也读到压缩尾部，最多解压原文长度加一字节。
	cmp := plainComparison{remaining: plain}
	_, err := io.CopyBuffer(&cmp, io.LimitReader(src, int64(len(plain))+1), v.scratch)
	if gz != nil {
		err = errors.Join(err, gz.Close())
	}
	return err == nil && !cmp.different && len(cmp.remaining) == 0, err
}

type plainComparison struct {
	remaining []byte
	different bool
}

func (c *plainComparison) Write(chunk []byte) (int, error) {
	if !c.different {
		if !bytes.HasPrefix(c.remaining, chunk) {
			c.different = true
		} else {
			c.remaining = c.remaining[len(chunk):]
		}
	}
	return len(chunk), nil
}
