package publish

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// RuntimeScriptDigest 返回脚本内容 SHA-256 前 16 个十六进制字符。
func RuntimeScriptDigest(script string) string {
	sum := sha256.Sum256([]byte(script))
	return hex.EncodeToString(sum[:8])
}

// RuntimeScriptURL 返回内容寻址运行时脚本的访客 URL；空脚本返回空串。
func RuntimeScriptURL(script string) string {
	if script == "" {
		return ""
	}
	return RuntimeAssetURLDir + "/" + runtimeScriptPrefix + RuntimeScriptDigest(script) + ".js"
}

// EnsureRuntimeAsset 把发布期运行时脚本幂等写入共享资产池，并落盘确定性 .gz 与 .br。
// 文件按内容寻址，已存在即直接复用，不覆盖。
func EnsureRuntimeAsset(script string) (string, error) {
	if script == "" {
		return "", nil
	}
	name := runtimeScriptPrefix + RuntimeScriptDigest(script) + ".js"
	dir := filepath.Join(SharedAssetRoot(), "_assets", "js")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("创建运行时资产目录失败: %w", err)
	}
	data := []byte(script)
	base := filepath.Join(dir, name)
	if err := writeContentAddressed(base, data); err != nil {
		return "", fmt.Errorf("写入运行时脚本 %s 失败: %w", name, err)
	}
	gz, err := GzipDeterministic(data)
	if err != nil {
		return "", err
	}
	if err := writeContentAddressed(base+PrecompressedSuffix, gz); err != nil {
		return "", fmt.Errorf("写入运行时脚本 %s.gz 失败: %w", name, err)
	}
	br, err := BrotliDeterministic(data)
	if err != nil {
		return "", err
	}
	if err := writeContentAddressed(base+".br", br); err != nil {
		return "", fmt.Errorf("写入运行时脚本 %s.br 失败: %w", name, err)
	}
	return RuntimeAssetURLDir + "/" + name, nil
}

// writeContentAddressed 原子写入内容寻址文件：已存在则不覆盖。
func writeContentAddressed(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".asset-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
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
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}

// IsRuntimeAssetURL 判断路径是否属于 /_assets/ 共享资产池路径。
func IsRuntimeAssetURL(urlPath string) bool {
	return strings.HasPrefix(urlPath, "/_assets/")
}
