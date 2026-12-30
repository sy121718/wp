package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sort"
)

// Version 计算一个只读 FS 全部文件的内容哈希（按逻辑键排序后依次写入
// 键名与内容字节），返回 16 位十六进制串。
//
// 它只依赖 fs.FS，供应用对**最终实际复合 FS**求版本：既覆盖工具资产，也覆盖
// 应用宿主适配资产；不读磁盘 mtime，也不假定私有目录。
func Version(fsys fs.FS) (string, error) {
	keys := make([]string, 0, 64)
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		keys = append(keys, p)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(keys)
	h := sha256.New()
	// 复合资产含大文件，所有文件复用同一缓冲区，避免为每份资产分配完整副本。
	buf := make([]byte, 32*1024)
	separator := []byte{0}
	for _, key := range keys {
		file, err := fsys.Open(key)
		if err != nil {
			return "", fmt.Errorf("打开编辑器资产 %s: %w", key, err)
		}
		// hash.Hash.Write 总是完整写入且不返回错误。
		h.Write([]byte(key))
		h.Write(separator)
		_, readErr := io.CopyBuffer(h, file, buf)
		closeErr := file.Close()
		if readErr != nil {
			readErr = fmt.Errorf("读取编辑器资产 %s: %w", key, readErr)
		}
		if closeErr != nil {
			closeErr = fmt.Errorf("关闭编辑器资产 %s: %w", key, closeErr)
		}
		if err := errors.Join(readErr, closeErr); err != nil {
			return "", err
		}
		h.Write(separator)
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}
