package lifecycle

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFlightRecorderCaptureCooldownAndPrune(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	fr, err := NewFlightRecorder(FlightRecorderOptions{
		Dir:      dir,
		MinAge:   time.Second,
		MaxBytes: 1 << 20,
		Cooldown: time.Minute,
		MaxFiles: 2,
		Now:      func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}

	if _, err := fr.Capture("before-start"); !errors.Is(err, ErrFlightRecorderDisabled) {
		t.Fatalf("未启动时期望 ErrFlightRecorderDisabled，实际 %v", err)
	}

	if err := fr.Start(); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	defer fr.Stop()

	// 第 1 次抓拍成功且落盘文件非空
	p1, err := fr.Capture("slow-req")
	if err != nil {
		t.Fatalf("首次抓拍失败: %v", err)
	}
	info, err := os.Stat(p1)
	if err != nil || info.Size() == 0 {
		t.Fatalf("trace 文件应非空: err=%v info=%v", err, info)
	}

	// 冷却窗口内重复抓拍被拒
	now = now.Add(30 * time.Second)
	if _, err := fr.Capture("burst"); !errors.Is(err, ErrFlightRecorderCooldown) {
		t.Fatalf("冷却期内期望 ErrFlightRecorderCooldown，实际 %v", err)
	}

	// 推进时钟连续抓拍 2 次，验证 MaxFiles=2 自动淘汰最旧的 p1
	now = now.Add(time.Minute)
	p2, err := fr.Capture("second")
	if err != nil {
		t.Fatalf("第 2 次抓拍失败: %v", err)
	}
	now = now.Add(2 * time.Minute)
	p3, err := fr.Capture("third")
	if err != nil {
		t.Fatalf("第 3 次抓拍失败: %v", err)
	}

	if _, err := os.Stat(p1); !os.IsNotExist(err) {
		t.Fatalf("超出 MaxFiles 后最旧文件 %s 应被淘汰", filepath.Base(p1))
	}
	for _, keep := range []string{p2, p3} {
		if _, err := os.Stat(keep); err != nil {
			t.Fatalf("较新文件 %s 不应被删: %v", filepath.Base(keep), err)
		}
	}

	st := fr.Status()
	if !st.Enabled || st.SnapshotCnt != 3 {
		t.Fatalf("状态快照异常: %+v", st)
	}

	fr.Stop()
	if fr.Status().Enabled {
		t.Fatal("Stop 后 Enabled 应为 false")
	}
}
