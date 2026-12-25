package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Local 是基于本地目录的磁盘驱动。
//
// 根目录约束有两层：os.Root（内核级，符号链接不得指向根外）+ 落盘前 EvalSymlinks 复核。
type Local struct {
	dir  string
	root *os.Root
}

// NewLocal 打开（必要时创建）根目录，并建立 os.Root 句柄。
func NewLocal(rootDir string) (*Local, error) {
	dir := strings.TrimSpace(rootDir)
	if dir == "" {
		return nil, errors.New("storage: 本地磁盘根目录不能为空")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("storage: 解析根目录失败: %w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("storage: 创建根目录失败: %w", err)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("storage: 打开根目录失败: %w", err)
	}
	return &Local{dir: abs, root: root}, nil
}

// Dir 返回根目录绝对路径。
func (d *Local) Dir() string { return d.dir }

// Close 释放根目录句柄。
func (d *Local) Close() error {
	if d == nil || d.root == nil {
		return nil
	}
	return d.root.Close()
}

// Capabilities 实现 Disk：本地磁盘不提供签名直链。
func (d *Local) Capabilities() Capabilities {
	return Capabilities{SupportsSignedURL: false, SupportsStreaming: true, Persistent: true}
}

// Put 实现 Disk。
func (d *Local) Put(ctx context.Context, key string, r io.Reader, size int64) (Object, error) {
	clean, err := d.resolve(key)
	if err != nil {
		return Object{}, err
	}
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	if dir := filepath.Dir(clean); dir != "." {
		if err := d.root.MkdirAll(dir, 0o755); err != nil {
			return Object{}, fmt.Errorf("storage: 创建目录失败: %w", err)
		}
	}
	file, err := d.root.Create(clean)
	if err != nil {
		return Object{}, fmt.Errorf("storage: 创建对象失败: %w", err)
	}
	written, copyErr := io.Copy(file, r)
	closeErr := file.Close()
	cleanup := func(cause error) error {
		if rmErr := d.root.Remove(clean); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			return errors.Join(cause, fmt.Errorf("storage: 清理失败对象失败: %w", rmErr))
		}
		return cause
	}
	if copyErr != nil {
		return Object{}, cleanup(fmt.Errorf("storage: 写入对象失败: %w", copyErr))
	}
	if closeErr != nil {
		return Object{}, cleanup(fmt.Errorf("storage: 关闭对象失败: %w", closeErr))
	}
	if size >= 0 && written != size {
		return Object{}, cleanup(fmt.Errorf("storage: 写入字节数与声明不一致: 期望 %d 实际 %d", size, written))
	}
	info, err := d.root.Stat(clean)
	if err != nil {
		return Object{}, err
	}
	return Object{Key: clean, Size: info.Size(), ModTime: info.ModTime()}, nil
}

// Get 实现 Disk。
func (d *Local) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	clean, err := d.resolve(key)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := d.root.Open(clean)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return file, nil
}

// Exists 实现 Disk。
func (d *Local) Exists(ctx context.Context, key string) (bool, error) {
	clean, err := d.resolve(key)
	if err != nil {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if _, err := d.root.Stat(clean); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Delete 实现 Disk：删除不存在的对象视为成功（幂等）。
func (d *Local) Delete(ctx context.Context, key string) error {
	clean, err := d.resolve(key)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := d.root.Remove(clean); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Stat 实现 Disk。
func (d *Local) Stat(ctx context.Context, key string) (Object, error) {
	clean, err := d.resolve(key)
	if err != nil {
		return Object{}, err
	}
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	info, err := d.root.Stat(clean)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Object{}, ErrNotFound
		}
		return Object{}, err
	}
	return Object{Key: clean, Size: info.Size(), ModTime: info.ModTime()}, nil
}

// SignedURL 实现 Disk：本地磁盘不支持。
func (d *Local) SignedURL(context.Context, string, time.Duration) (string, error) {
	return "", ErrUnsupported
}

// resolve 校验 key 并确认解析后的真实路径仍在根目录内。
func (d *Local) resolve(key string) (string, error) {
	clean, err := ValidateKey(key)
	if err != nil {
		return "", err
	}
	full := filepath.Join(d.dir, filepath.FromSlash(clean))

	// 只有目标已存在（或其父目录已存在）时才能解析符号链接。
	if resolved, err := filepath.EvalSymlinks(full); err == nil {
		rootReal, rootErr := filepath.EvalSymlinks(d.dir)
		if rootErr != nil {
			rootReal = d.dir
		}
		rel, relErr := filepath.Rel(rootReal, resolved)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return "", fmt.Errorf("%w: %s", ErrEscape, key)
		}
	}
	return clean, nil
}
