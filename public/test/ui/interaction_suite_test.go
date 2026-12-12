//go:build uitest

package ui_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"go_wp/pkg/test/browser"
)

// envDuration 读取时长环境变量，缺省用 fallback。
func envDuration(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

// envFloat 读取浮点环境变量，缺省用 fallback。
func envFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

// TestAdminInteractionSuite 跑全站套餐并执行门禁：
// 换页必须走 View Transition、单次换页/交互偏移不超阈、交互目标必须打开、页面零故障。
//
// 环境变量：
//
//	GOWP_TEST_BASE            服务地址（默认 http://127.0.0.1:8080）
//	GOWP_TEST_SETTLE          每次操作后的稳定时长（默认 1s）
//	GOWP_TEST_MAX_SWITCH_CLS  换页 CLS 阈值（默认 0.02）
//	GOWP_TEST_MAX_INTERACT_CLS 交互 CLS 阈值（默认 0.02）
//	GOWP_TEST_ALLOW_VT_SKIP   允许换页未走过渡（默认 false）
func TestAdminInteractionSuite(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	s, err := browser.Open(ctx, browser.Options{Base: baseURL(), Headless: true})
	if err != nil {
		t.Fatalf("浏览器不可用：%v", err)
	}
	defer s.Close()
	if err := loginAdmin(s, "/admin/coupons"); err != nil {
		t.Fatalf("服务不可用或非 debug 模式（需要 /admin/dev-login）：%v", err)
	}

	gate := browser.GateConfig{
		RequiredKinds:     []string{"页面切换", "页签", "抽屉", "视图", "浮层", "外壳"},
		MaxSwitchCLS:      envFloat("GOWP_TEST_MAX_SWITCH_CLS", 0.02),
		MaxInteractionCLS: envFloat("GOWP_TEST_MAX_INTERACT_CLS", 0.02),
		AllowVTSkip:       os.Getenv("GOWP_TEST_ALLOW_VT_SKIP") == "1",
	}
	settle := envDuration("GOWP_TEST_SETTLE", time.Second)

	results, runErr := runPages(s, settle)
	printSuite(results, settle.String())
	printIssues(s.Issues())
	if runErr != nil {
		t.Fatalf("套餐执行中断：%v", runErr)
	}
	if err := browser.CheckGate(results, s.Issues(), gate); err != nil {
		t.Fatal(err)
	}
}
