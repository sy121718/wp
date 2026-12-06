// Package storage 是多磁盘文件存储抽象：严格逻辑 Key 校验 + 根目录约束驱动。
//
// 安全边界与 pkg/web/safepath 不同：safepath 只校验对外返回 URL，本包校验**磁盘写入路径**。
// local 驱动用 os.Root（内核级根目录约束）兜底，并在解析符号链接后再确认仍在根内。
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"
)

// 错误。
var (
	// ErrUnsupported 表示驱动不支持该能力（例如 local 不提供签名 URL）。
	ErrUnsupported = errors.New("storage: 驱动不支持该能力")
	// ErrInvalidKey 表示逻辑 key 非法。
	ErrInvalidKey = errors.New("storage: 逻辑 key 非法")
	// ErrEscape 表示解析后的真实路径逃出了根目录。
	ErrEscape = errors.New("storage: 路径逃出根目录")
	// ErrNotFound 表示对象不存在。
	ErrNotFound = errors.New("storage: 对象不存在")
)

// ValidateKey 校验逻辑 key：仅允许相对 POSIX 风格路径。
//
// 拒绝：空串、前导 /、反斜杠、控制字符、空段、".." 段、带盘符或冒号的段。
// 返回规范化后的 key（保留内部 "/" 分隔）。
func ValidateKey(key string) (string, error) {
	raw := strings.TrimSpace(key)
	if raw == "" || len(raw) > 1024 {
		return "", fmt.Errorf("%w: 长度非法", ErrInvalidKey)
	}
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, `\`) {
		return "", fmt.Errorf("%w: 不允许绝对路径 %q", ErrInvalidKey, key)
	}
	if strings.Contains(raw, `\`) {
		return "", fmt.Errorf("%w: 不允许反斜杠 %q", ErrInvalidKey, key)
	}
	if strings.Contains(raw, "\x00") {
		return "", fmt.Errorf("%w: 不允许空字节", ErrInvalidKey)
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("%w: 不允许控制字符", ErrInvalidKey)
		}
	}

	// 原始段检查：显式拒绝 ".." 段与空段（"a//b"），不做静默归一。
	for _, segment := range strings.Split(raw, "/") {
		if segment == ".." {
			return "", fmt.Errorf("%w: 不允许 .. 段 %q", ErrInvalidKey, key)
		}
		if segment == "" {
			return "", fmt.Errorf("%w: 不允许空路径段 %q", ErrInvalidKey, key)
		}
	}

	cleaned := path.Clean(raw)
	if cleaned == "." || cleaned == ".." {
		return "", fmt.Errorf("%w: 非法路径 %q", ErrInvalidKey, key)
	}
	segments := strings.Split(cleaned, "/")
	for _, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return "", fmt.Errorf("%w: 非法路径段 %q", ErrInvalidKey, key)
		}
		if strings.Contains(segment, ":") {
			return "", fmt.Errorf("%w: 不允许盘符或冒号 %q", ErrInvalidKey, key)
		}
	}
	return cleaned, nil
}

// Capabilities 显式声明驱动能力，避免调用方假设「所有驱动都一样」。
type Capabilities struct {
	// SupportsSignedURL 表示可生成带时效的直链。
	SupportsSignedURL bool
	// SupportsStreaming 表示 Get 返回流式读取（而不是一次性读入内存）。
	SupportsStreaming bool
	// Persistent 表示数据落在进程之外（重启后仍在）。
	Persistent bool
}

// Object 是对象元数据。
type Object struct {
	Key     string
	Size    int64
	ModTime time.Time
}

// Disk 是统一存储驱动。
type Disk interface {
	// Put 写入对象，覆盖同名对象；size 为 -1 表示未知。
	Put(ctx context.Context, key string, r io.Reader, size int64) (Object, error)
	// Get 打开对象读取流，调用方负责 Close。
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Exists(ctx context.Context, key string) (bool, error)
	Delete(ctx context.Context, key string) error
	Stat(ctx context.Context, key string) (Object, error)
	// SignedURL 生成带时效的直链；不支持时返回 ErrUnsupported。
	SignedURL(ctx context.Context, key string, ttl time.Duration) (string, error)
	// Capabilities 返回驱动能力声明。
	Capabilities() Capabilities
}

// Manager 管理多个具名磁盘。
type Manager struct {
	disks       map[string]Disk
	defaultDisk string
}

// NewManager 构造磁盘管理器。
func NewManager(defaultDisk string) *Manager {
	return &Manager{disks: make(map[string]Disk), defaultDisk: strings.TrimSpace(defaultDisk)}
}

// Add 注册（或替换）一个具名磁盘。
func (m *Manager) Add(name string, disk Disk) {
	if m == nil || disk == nil {
		return
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	m.disks[name] = disk
	if m.defaultDisk == "" {
		m.defaultDisk = name
	}
}

// Disk 按名取磁盘。
func (m *Manager) Disk(name string) (Disk, error) {
	if m == nil {
		return nil, errors.New("storage: 管理器未初始化")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = m.defaultDisk
	}
	disk, ok := m.disks[name]
	if !ok {
		return nil, fmt.Errorf("storage: 未注册的磁盘 %q", name)
	}
	return disk, nil
}

// Default 返回默认磁盘。
func (m *Manager) Default() (Disk, error) { return m.Disk("") }

// Names 返回已注册磁盘名。
func (m *Manager) Names() []string {
	if m == nil {
		return nil
	}
	out := make([]string, 0, len(m.disks))
	for name := range m.disks {
		out = append(out, name)
	}
	return out
}
