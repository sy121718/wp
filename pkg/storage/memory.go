package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// Memory 是进程内磁盘，用于测试与本地演示；它支持伪签名直链能力开关。
type Memory struct {
	mu        sync.RWMutex
	objects   map[string]memoryObject
	signedURL bool
}

type memoryObject struct {
	data    []byte
	modTime time.Time
}

// NewMemory 构造内存磁盘。
func NewMemory() *Memory {
	return &Memory{objects: map[string]memoryObject{}, signedURL: true}
}

// WithSignedURL 声明是否支持伪签名直链（默认支持，便于覆盖两条能力分支）。
func (d *Memory) WithSignedURL(supported bool) *Memory {
	d.signedURL = supported
	return d
}

// Capabilities 实现 Disk。
func (d *Memory) Capabilities() Capabilities {
	return Capabilities{SupportsSignedURL: d.signedURL, SupportsStreaming: true, Persistent: false}
}

// Put 实现 Disk。
func (d *Memory) Put(ctx context.Context, key string, r io.Reader, size int64) (Object, error) {
	clean, err := ValidateKey(key)
	if err != nil {
		return Object{}, err
	}
	if err := ctx.Err(); err != nil {
		return Object{}, err
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return Object{}, fmt.Errorf("storage: 读取写入流失败: %w", err)
	}
	if size >= 0 && int64(len(data)) != size {
		return Object{}, fmt.Errorf("storage: 写入字节数与声明不一致: 期望 %d 实际 %d", size, len(data))
	}
	now := time.Now()
	d.mu.Lock()
	d.objects[clean] = memoryObject{data: data, modTime: now}
	d.mu.Unlock()
	return Object{Key: clean, Size: int64(len(data)), ModTime: now}, nil
}

// Get 实现 Disk。
func (d *Memory) Get(_ context.Context, key string) (io.ReadCloser, error) {
	clean, err := ValidateKey(key)
	if err != nil {
		return nil, err
	}
	d.mu.RLock()
	obj, ok := d.objects[clean]
	d.mu.RUnlock()
	if !ok {
		return nil, ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(obj.data)), nil
}

// Exists 实现 Disk。
func (d *Memory) Exists(_ context.Context, key string) (bool, error) {
	clean, err := ValidateKey(key)
	if err != nil {
		return false, err
	}
	d.mu.RLock()
	_, ok := d.objects[clean]
	d.mu.RUnlock()
	return ok, nil
}

// Delete 实现 Disk：删除不存在的对象视为成功。
func (d *Memory) Delete(_ context.Context, key string) error {
	clean, err := ValidateKey(key)
	if err != nil {
		return err
	}
	d.mu.Lock()
	delete(d.objects, clean)
	d.mu.Unlock()
	return nil
}

// Stat 实现 Disk。
func (d *Memory) Stat(_ context.Context, key string) (Object, error) {
	clean, err := ValidateKey(key)
	if err != nil {
		return Object{}, err
	}
	d.mu.RLock()
	obj, ok := d.objects[clean]
	d.mu.RUnlock()
	if !ok {
		return Object{}, ErrNotFound
	}
	return Object{Key: clean, Size: int64(len(obj.data)), ModTime: obj.modTime}, nil
}

// SignedURL 实现 Disk：能力关闭时返回 ErrUnsupported。
func (d *Memory) SignedURL(_ context.Context, key string, ttl time.Duration) (string, error) {
	if !d.signedURL {
		return "", ErrUnsupported
	}
	clean, err := ValidateKey(key)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("memory://%s?expires=%d", clean, time.Now().Add(ttl).Unix()), nil
}

// Len 返回对象数量（测试用）。
func (d *Memory) Len() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.objects)
}
