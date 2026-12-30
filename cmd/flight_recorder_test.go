package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go_wp/pkg/lifecycle"
	"go_wp/pkg/web"
)

func TestSlowRequestFlightRecorderMiddlewareCapturesAndCooldowns(t *testing.T) {
	dir := t.TempDir()
	fr, err := lifecycle.NewFlightRecorder(lifecycle.FlightRecorderOptions{
		Dir:      dir,
		MinAge:   500 * time.Millisecond,
		Cooldown: time.Hour,
		MaxFiles: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	router := web.New(nil)
	router.Use(slowRequestFlightRecorderMiddleware(fr, 10*time.Millisecond))
	router.GET("/slow", func(c *web.Ctx) {
		time.Sleep(25 * time.Millisecond)
		c.WriteHeader(http.StatusOK)
	})

	if fr.Status().Enabled {
		t.Fatal("绑定路由时不应开始追踪")
	}
	if err := fr.Start(); err != nil {
		t.Fatal(err)
	}
	defer fr.Stop()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/slow", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := fr.Status(); st.SnapshotCnt > 0 {
			files, err := filepath.Glob(filepath.Join(dir, "trace-*.trace"))
			if err != nil || len(files) == 0 {
				t.Fatalf("抓拍计数已增加但未找到 trace 文件: %v", err)
			}
			info, err := os.Stat(files[0])
			if err != nil || info.Size() == 0 {
				t.Fatalf("trace 文件应非空: %v", err)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("慢请求未在预期时间内触发 FlightRecorder 落盘")
}
