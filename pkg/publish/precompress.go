package publish

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"mime"
	"path/filepath"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
)

const htmlBrotliName = "index.html.br"

const PrecompressedSuffix = ".gz"

const PrecompressMinSize = 1024

const gzipOSUnknown = 255

var precompressibleExts = map[string]struct{}{
	".html":        {},
	".htm":         {},
	".css":         {},
	".js":          {},
	".mjs":         {},
	".json":        {},
	".xml":         {},
	".svg":         {},
	".txt":         {},
	".webmanifest": {},
	".map":         {},
}

func IsPrecompressible(name string, size int) bool {
	if size < PrecompressMinSize {
		return false
	}
	_, ok := precompressibleExts[strings.ToLower(filepath.Ext(name))]
	return ok
}

func GzipDeterministic(data []byte) ([]byte, error) {
	var batch gzipBatch
	return batch.encode(data)
}

// gzipBatch 在同一批文件内复用压缩器的工作区，不跨发布持有缓冲区。
// 每个文件独占输出，Reset 后重新设置确定性文件头。
type gzipBatch struct {
	writer *gzip.Writer
}

func (b *gzipBatch) encode(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	if b.writer == nil {
		zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		if err != nil {
			return nil, fmt.Errorf("gzip 压缩器初始化失败: %w", err)
		}
		b.writer = zw
	} else {
		b.writer.Reset(&buf)
	}
	zw := b.writer
	zw.ModTime = time.Unix(0, 0)
	zw.OS = gzipOSUnknown
	if _, err := zw.Write(data); err != nil {
		return nil, fmt.Errorf("gzip 压缩写入失败: %w", err)
	}
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("gzip 压缩收尾失败: %w", err)
	}
	return buf.Bytes(), nil
}

func PrecompressEntries(entries map[string][]byte) error {
	var batch gzipBatch
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	for _, name := range names {
		data := entries[name]
		if !IsPrecompressible(name, len(data)) {
			continue
		}
		gz, err := batch.encode(data)
		if err != nil {

			return fmt.Errorf("预压缩 %s 失败: %w", name, err)
		}
		entries[name+PrecompressedSuffix] = gz
		if name == "index.html" {
			br, err := BrotliHTML(data)
			if err != nil {
				return fmt.Errorf("预压缩页面失败: %w", err)
			}
			entries[htmlBrotliName] = br
		}
	}
	return nil
}

func AssetContentType(path string) string {
	name := strings.ToLower(path)
	ctype := mime.TypeByExtension(filepath.Ext(name))
	if strings.HasSuffix(name, ".html") {

		ctype = "text/html; charset=utf-8"
	}
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	return ctype
}

// GzipOSUnknown 是确定性 gzip 使用的 OS 字节（255）。
const GzipOSUnknown = gzipOSUnknown

// BrotliDeterministic 为共享运行时脚本生成确定性 br 文件。
// 中等压缩级别避免为几十 KiB 的脚本分配最高级别的匹配表。
func BrotliDeterministic(data []byte) ([]byte, error) {
	return encodeBrotli(data, 5)
}

// BrotliHTML 在每页构建和隔离检测中使用相同的中等压缩级别，控制批量发布耗时。
func BrotliHTML(data []byte) ([]byte, error) {
	return encodeBrotli(data, 5)
}

func encodeBrotli(data []byte, quality int) ([]byte, error) {
	var buf bytes.Buffer
	w := brotli.NewWriterLevel(&buf, quality)
	if _, err := w.Write(data); err != nil {
		return nil, fmt.Errorf("brotli 压缩写入失败: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("brotli 压缩收尾失败: %w", err)
	}
	return buf.Bytes(), nil
}
