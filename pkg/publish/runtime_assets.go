package publish

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/andybalholm/brotli"
	"golang.org/x/sync/singleflight"

	"go_wp/pkg/logger"
)

const (
	// RuntimeAssetURLDir 是运行时脚本在访客面暴露的 URL 目录。
	RuntimeAssetURLDir = "/_assets/js"

	runtimeScriptPrefix = "runtime-"
)

// SharedAssetRoot 返回共享静态资产池根目录（与 active 同级的发布根 public/）。
// `/_assets/js/runtime-<hash>.js` 落在这里的 `_assets/js/` 下，内容寻址、永不覆盖，
// 因此重建/切换 active 或升级二进制后，旧页面引用的旧哈希文件仍然存在。
func SharedAssetRoot() string {
	return filepath.Dir(ActiveRoot())
}

// 文件名沿用 16 位摘要，并发合并使用完整摘要。
func runtimeScriptName(data []byte) (string, string) {
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	return runtimeScriptPrefix + digest[:16] + ".js", digest
}

// RuntimeScriptURL 返回内容寻址运行时脚本的访客 URL；空脚本返回空串。
func RuntimeScriptURL(script string) string {
	if script == "" {
		return ""
	}
	name, _ := runtimeScriptName([]byte(script))
	return RuntimeAssetURLDir + "/" + name
}

// 只合并同一资产池中正在写入的相同内容。完成后不缓存结果，下次仍校验磁盘文件。
var runtimeWrites singleflight.Group

// EnsureRuntimeAsset 复用通过校验的文件，只为缺失的编码执行压缩。旧哈希文件永不覆盖。
func EnsureRuntimeAsset(script string) (string, error) {
	if script == "" {
		return "", nil
	}
	data := []byte(script)
	name, digest := runtimeScriptName(data)
	base := filepath.Join(SharedAssetRoot(), "_assets", "js", name)
	_, err, _ := runtimeWrites.Do(base+digest, func() (any, error) {
		if err := os.MkdirAll(filepath.Dir(base), 0755); err != nil {
			return nil, fmt.Errorf("创建运行时资产目录失败: %w", err)
		}
		var decoded bytes.Buffer
		for _, suffix := range []string{"", PrecompressedSuffix, ".br"} {
			if err := ensureRuntimeFile(base+suffix, suffix, data, &decoded); err != nil {
				return nil, fmt.Errorf("运行时资产 %s%s: %w", name, suffix, err)
			}
		}
		return nil, nil
	})
	if err != nil {
		return "", err
	}
	return RuntimeAssetURLDir + "/" + name, nil
}

func ensureRuntimeFile(path, suffix string, data []byte, decoded *bytes.Buffer) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		encoded := data
		err = nil
		switch suffix {
		case PrecompressedSuffix:
			encoded, err = GzipDeterministic(data)
		case ".br":
			encoded, err = BrotliDeterministic(data)
		}
		if err != nil {
			return err
		}
		if err := writeContentAddressed(path, encoded); !os.IsExist(err) {
			return err
		}
		// 另一个进程先创建目标时同样核验，不能直接信任同名文件。
		info, err = os.Lstat(path)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("资产必须是普通文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var src io.Reader = f
	switch suffix {
	case PrecompressedSuffix:
		zr, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer zr.Close()
		src = zr
	case ".br":
		src = brotli.NewReader(f)
	}
	// 读到 EOF 才能发现损坏的压缩尾部；最多允许比原文多一个字节。
	decoded.Reset()
	decoded.Grow(len(data) + bytes.MinRead + 1)
	if _, err := decoded.ReadFrom(io.LimitReader(src, int64(len(data))+1)); err != nil {
		return err
	}
	if !bytes.Equal(decoded.Bytes(), data) {
		return fmt.Errorf("已有文件与脚本内容不一致")
	}
	return nil
}

// writeContentAddressed 通过同目录临时文件原子发布，目标已存在时由调用方校验。
func writeContentAddressed(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".asset-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if rmErr := os.Remove(tmpName); rmErr != nil && !os.IsNotExist(rmErr) {
			logger.Scene("publish").With("path", tmpName).Warn("清理运行时资产临时文件失败: " + rmErr.Error())
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Link(tmpName, path)
}
