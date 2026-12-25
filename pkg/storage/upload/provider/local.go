package uploadprovider

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"go_wp/pkg/logger"
)

const (
	localName       string = "local"
	defaultLocalDir string = "public/storage"
)

type localProvider struct {
	mu      sync.RWMutex
	rootDir string
	baseURL string

	maxSize int64
	inited  bool
}

func NewLocalProvider() Provider {
	return &localProvider{}
}

func (p *localProvider) Name() string {
	return localName
}

func (p *localProvider) Init(cfg Config) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.inited {
		return nil
	}
	baseURL, err := MediaBaseURL(cfg)
	if err != nil {
		return err
	}

	p.rootDir = filepath.Clean(defaultLocalDir)
	p.baseURL = baseURL
	if dir := strings.TrimSpace(cfg.LocalDir); dir != "" {
		p.rootDir = filepath.Clean(dir)
	}
	if raw := strings.TrimSpace(cfg.MaxSize); raw != "" {
		size, parseErr := ParseByteSize(raw)
		if parseErr != nil {
			return fmt.Errorf("解析上传大小限制失败: %w", parseErr)
		}
		p.maxSize = size
	}
	p.inited = true
	return nil
}

func (p *localProvider) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.inited = false
	return nil
}

func (p *localProvider) Upload(_ context.Context, _ RuntimeConfig, file File, req Request) (Result, error) {
	if file.Reader == nil {
		return Result{}, fmt.Errorf("上传文件为空")
	}
	if strings.TrimSpace(file.Filename) == "" && strings.TrimSpace(req.ObjectKey) == "" {
		return Result{}, fmt.Errorf("上传文件名缺失")
	}

	p.mu.RLock()
	if !p.inited {
		p.mu.RUnlock()
		return Result{}, fmt.Errorf("上传组件未初始化")
	}
	rootDir := p.rootDir
	baseURL := p.baseURL
	maxSize := p.maxSize
	p.mu.RUnlock()

	objectKey, err := buildObjectKey(file.Filename, req)
	if err != nil {
		return Result{}, err
	}
	relTarget, err := toRootRelPath(objectKey)
	if err != nil {
		return Result{}, err
	}

	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("创建上传根目录失败: %w", err)
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return Result{}, fmt.Errorf("打开上传根目录失败: %w", err)
	}
	defer root.Close()

	if parentDir := filepath.Dir(relTarget); parentDir != "." {
		if err := root.MkdirAll(parentDir, 0o755); err != nil {
			return Result{}, fmt.Errorf("创建上传目录失败: %w", err)
		}
	}

	fd, err := openExclusiveInRoot(root, relTarget)
	if err != nil && errors.Is(err, os.ErrExist) && strings.TrimSpace(req.ObjectKey) != "" {
		objectKey, relTarget, err = collisionKeyInRoot(root, objectKey)
		if err != nil {
			return Result{}, err
		}
		fd, err = openExclusiveInRoot(root, relTarget)
	}
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return Result{}, fmt.Errorf("目标文件已存在")
		}
		return Result{}, fmt.Errorf("创建上传文件失败: %w", err)
	}
	cleanup := func(cause error) error {
		if rmErr := root.Remove(relTarget); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
			logger.Scene("storage").With("key", objectKey).Warn("清理上传临时文件失败: " + rmErr.Error())
			return errors.Join(cause, fmt.Errorf("清理上传文件失败: %w", rmErr))
		}
		return cause
	}

	reader := io.Reader(file.Reader)
	if maxSize > 0 {
		reader = io.LimitReader(file.Reader, maxSize+1)
	}
	written, err := io.Copy(fd, reader)
	if err != nil {
		if closeErr := fd.Close(); closeErr != nil {
			logger.Scene("storage").With("key", objectKey).Warn("关闭失败上传文件失败: " + closeErr.Error())
		}
		return Result{}, cleanup(fmt.Errorf("写入上传文件失败: %w", err))
	}
	if maxSize > 0 && written > maxSize {
		if closeErr := fd.Close(); closeErr != nil {
			logger.Scene("storage").With("key", objectKey).Warn("关闭超限上传文件失败: " + closeErr.Error())
		}
		return Result{}, cleanup(fmt.Errorf("上传文件大小超限: max=%d current=%d", maxSize, written))
	}
	if err := fd.Close(); err != nil {
		return Result{}, cleanup(fmt.Errorf("关闭上传文件失败: %w", err))
	}

	return Result{
		Provider: localName,
		Key:      strings.ReplaceAll(objectKey, "\\", "/"),
		URL:      buildURL(baseURL, objectKey),
		Size:     written,
	}, nil
}

func (p *localProvider) Delete(_ context.Context, _ RuntimeConfig, objectKey string) error {
	clean := sanitizeObjectKey(strings.TrimSpace(objectKey))
	if clean == "" {
		return fmt.Errorf("上传对象键非法")
	}
	relTarget, err := toRootRelPath(clean)
	if err != nil {
		return err
	}
	p.mu.RLock()
	if !p.inited {
		p.mu.RUnlock()
		return fmt.Errorf("上传组件未初始化")
	}
	rootDir := p.rootDir
	p.mu.RUnlock()
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("打开上传根目录失败: %w", err)
	}
	defer root.Close()
	if err := root.Remove(relTarget); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除上传文件失败: %w", err)
	}
	return nil
}

func openExclusiveInRoot(root *os.Root, relTarget string) (*os.File, error) {
	return root.OpenFile(relTarget, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o644)
}

func toRootRelPath(objectKey string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(objectKey))
	if clean == "." || clean == ".." || filepath.IsAbs(clean) || strings.HasPrefix(clean, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("上传路径越界")
	}
	return clean, nil
}

func collisionKeyInRoot(root *os.Root, objectKey string) (string, string, error) {
	dir := path.Dir(objectKey)
	ext := path.Ext(objectKey)
	base := strings.TrimSuffix(path.Base(objectKey), ext)
	for i := 0; i < 8; i++ {
		randPart, err := randomHex(3)
		if err != nil {
			return "", "", fmt.Errorf("生成随机文件名失败: %w", err)
		}
		key := base + "-" + randPart + ext
		if dir != "." && dir != "/" {
			key = dir + "/" + key
		}
		relTarget, err := toRootRelPath(key)
		if err != nil {
			return "", "", err
		}
		if _, err := root.Lstat(relTarget); errors.Is(err, os.ErrNotExist) {
			return key, relTarget, nil
		}
	}
	return "", "", fmt.Errorf("目标文件已存在")
}

func collisionKey(rootDir, objectKey string) (string, string, error) {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return "", "", fmt.Errorf("打开上传根目录失败: %w", err)
	}
	defer root.Close()
	key, relTarget, err := collisionKeyInRoot(root, objectKey)
	if err != nil {
		return "", "", err
	}
	target := filepath.Join(filepath.Clean(rootDir), relTarget)
	if rel, err := filepath.Rel(filepath.Clean(rootDir), target); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", "", fmt.Errorf("上传路径越界")
	}
	return key, target, nil
}

func buildObjectKey(filename string, req Request) (string, error) {
	if key := strings.TrimSpace(req.ObjectKey); key != "" {
		clean := sanitizeObjectKey(key)
		if clean == "" {
			return "", fmt.Errorf("上传对象键非法")
		}
		return clean, nil
	}

	ext := strings.ToLower(filepath.Ext(filename))
	if strings.ContainsAny(ext, "/\\\x00") || strings.Contains(ext, "..") {
		return "", fmt.Errorf("上传扩展名非法")
	}
	route := sanitizeDir(req.Route)
	dir := sanitizeDir(req.Directory)
	if route != "" {
		if dir == "" {
			dir = route
		} else {
			dir = route + "/" + dir
		}
	}

	name := ""
	if req.PreserveName {
		name = sanitizeFilename(strings.TrimSuffix(filepath.Base(filename), ext))
	}
	if name == "" {
		randPart, err := randomHex(6)
		if err != nil {
			return "", fmt.Errorf("生成随机文件名失败: %w", err)
		}
		name = fmt.Sprintf("%d_%s", time.Now().UnixNano(), randPart)
	}

	if ext == "" {
		if dir == "" {
			return name, nil
		}
		return dir + "/" + name, nil
	}

	if dir == "" {
		return name + ext, nil
	}
	return dir + "/" + name + ext, nil
}

func buildURL(baseURL string, objectKey string) string {
	key := strings.ReplaceAll(strings.TrimLeft(objectKey, "/"), "\\", "/")
	if baseURL == "" {
		return "/" + key
	}
	return strings.TrimRight(baseURL, "/") + "/" + key
}

func sanitizeDir(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	raw = strings.ReplaceAll(raw, "|", "/")
	raw = strings.ReplaceAll(raw, ",", "/")
	if raw == "" {
		return ""
	}
	raw = strings.Trim(raw, "/")
	parts := make([]string, 0)
	for _, part := range strings.Split(raw, "/") {
		part = sanitizeFilename(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

func sanitizeObjectKey(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	raw = strings.TrimLeft(raw, "/")
	if raw == "" {
		return ""
	}
	parts := make([]string, 0)
	for _, part := range strings.Split(raw, "/") {
		part = sanitizeFilename(part)
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "/")
}

func sanitizeFilename(raw string) string {
	// 先剥离 NUL 与 ASCII 控制字符，避免空字节或控制符截断/污染路径。
	cleaned := strings.Map(func(r rune) rune {
		if r == 0 || r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, raw)
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return ""
	}
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	name := replacer.Replace(cleaned)

	name = strings.TrimRight(name, ". ")
	if name == "" || name == "." || name == ".." {
		return ""
	}

	if isWindowsReservedName(name) {
		name = "_" + name
	}
	return name
}

func isWindowsReservedName(name string) bool {
	base := name
	if idx := strings.IndexByte(base, '.'); idx >= 0 {
		base = base[:idx]
	}
	upper := strings.ToUpper(strings.TrimSpace(base))
	switch upper {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(upper) != 4 {
		return false
	}
	if (strings.HasPrefix(upper, "COM") || strings.HasPrefix(upper, "LPT")) &&
		upper[3] >= '1' && upper[3] <= '9' {
		return true
	}
	return false
}

func randomHex(byteLen int) (string, error) {
	if byteLen <= 0 {
		byteLen = 6
	}
	buf := make([]byte, byteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
