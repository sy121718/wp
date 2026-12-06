package lifecycle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime/trace"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	// ErrFlightRecorderDisabled 表示飞行记录仪未启动，无法抓拍。
	ErrFlightRecorderDisabled = errors.New("lifecycle: flight recorder 未启用")
	// ErrFlightRecorderCooldown 表示处于冷却窗口内，跳过重复抓拍防刷盘。
	ErrFlightRecorderCooldown = errors.New("lifecycle: flight recorder 冷却中")
)

// FlightRecorderOptions 配置 Go 1.25+ runtime/trace.FlightRecorder 生产黑匣子。
type FlightRecorderOptions struct {
	// Dir 是抓拍 .trace 文件的落盘目录（必填）。
	Dir string
	// MinAge 是环形窗口的最短保留时间，默认 5 秒。
	MinAge time.Duration
	// MaxBytes 是环形窗口的内存上限提示，默认 4 MiB。
	MaxBytes uint64
	// Cooldown 限制相邻两次抓拍的最小间隔，默认 5 分钟（防异常风暴打满磁盘）。
	Cooldown time.Duration
	// MaxFiles 是目录内最多保留的 .trace 文件份数，默认 10（超出按时间删除最旧文件）。
	MaxFiles int
	// Now 可选注入时钟（测试用），为空时使用 time.Now。
	Now func() time.Time
}

// FlightRecorderStatus 供诊断页展示的只读状态快照。
type FlightRecorderStatus struct {
	Enabled      bool
	Dir          string
	SnapshotCnt  int
	LastSnapshot string
	LastCapture  time.Time
}

// FlightRecorder 封装 Go 1.25+ runtime/trace.FlightRecorder 的启停、冷却防刷与落盘淘汰。
type FlightRecorder struct {
	opts FlightRecorderOptions
	now  func() time.Time

	mu           sync.Mutex
	rec          *trace.FlightRecorder
	lastCapture  time.Time
	lastSnapshot string
	snapshotCnt  int
}

// NewFlightRecorder 构造一个受控的飞行记录仪管理器（尚未启动，需调用 Start）。
func NewFlightRecorder(opts FlightRecorderOptions) (*FlightRecorder, error) {
	if strings.TrimSpace(opts.Dir) == "" {
		return nil, errors.New("lifecycle: flight recorder 必须指定落盘目录")
	}
	if opts.MinAge <= 0 {
		opts.MinAge = 5 * time.Second
	}
	if opts.MaxBytes == 0 {
		opts.MaxBytes = 4 << 20
	}
	if opts.Cooldown <= 0 {
		opts.Cooldown = 5 * time.Minute
	}
	if opts.MaxFiles <= 0 {
		opts.MaxFiles = 10
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &FlightRecorder{opts: opts, now: nowFn}, nil
}

// Start 启动环形内存追踪窗口；重复调用幂等。
func (f *FlightRecorder) Start() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.rec != nil && f.rec.Enabled() {
		return nil
	}
	if err := os.MkdirAll(f.opts.Dir, 0o750); err != nil {
		return fmt.Errorf("lifecycle: 创建 trace 目录失败: %w", err)
	}
	rec := trace.NewFlightRecorder(trace.FlightRecorderConfig{
		MinAge:   f.opts.MinAge,
		MaxBytes: f.opts.MaxBytes,
	})
	if err := rec.Start(); err != nil {
		return err
	}
	f.rec = rec
	return nil
}

// Stop 停机时停止记录并等待在途 WriteTo 结束；幂等。
func (f *FlightRecorder) Stop() {
	f.mu.Lock()
	rec := f.rec
	f.rec = nil
	f.mu.Unlock()
	if rec != nil {
		rec.Stop()
	}
}

// Capture 将最近窗口内的执行追踪落盘到新文件，返回文件路径。
//
// reason 仅用于文件名标识（仅保留 ASCII 字母数字与连字符）；受冷却窗口保护。
func (f *FlightRecorder) Capture(reason string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.rec == nil || !f.rec.Enabled() {
		return "", ErrFlightRecorderDisabled
	}
	now := f.now()
	if !f.lastCapture.IsZero() && now.Sub(f.lastCapture) < f.opts.Cooldown {
		return "", ErrFlightRecorderCooldown
	}

	tag := sanitizeTraceTag(reason)
	name := fmt.Sprintf("trace-%s-%s.trace", now.UTC().Format("20060102T150405.000Z"), tag)
	fullPath := filepath.Join(f.opts.Dir, name)

	file, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.rec.WriteTo(file); err != nil {
		_ = file.Close()
		_ = os.Remove(fullPath)
		return "", err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(fullPath)
		return "", err
	}

	f.lastCapture = now
	f.lastSnapshot = name
	f.snapshotCnt++
	f.pruneOldLocked()
	return fullPath, nil
}

// Status 返回只读运行状态快照。
func (f *FlightRecorder) Status() FlightRecorderStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return FlightRecorderStatus{
		Enabled:      f.rec != nil && f.rec.Enabled(),
		Dir:          f.opts.Dir,
		SnapshotCnt:  f.snapshotCnt,
		LastSnapshot: f.lastSnapshot,
		LastCapture:  f.lastCapture,
	}
}

func (f *FlightRecorder) pruneOldLocked() {
	entries, err := os.ReadDir(f.opts.Dir)
	if err != nil {
		return
	}
	var traces []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "trace-") && strings.HasSuffix(e.Name(), ".trace") {
			traces = append(traces, e.Name())
		}
	}
	if len(traces) <= f.opts.MaxFiles {
		return
	}
	sort.Strings(traces)
	for _, old := range traces[:len(traces)-f.opts.MaxFiles] {
		_ = os.Remove(filepath.Join(f.opts.Dir, old))
	}
}

func sanitizeTraceTag(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		}
		if b.Len() >= 24 {
			break
		}
	}
	if b.Len() == 0 {
		return "manual"
	}
	return b.String()
}
