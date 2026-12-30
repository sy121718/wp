package waf

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/corazawaf/coraza/v3/debuglog"
)

func TestQuietLoggerSkipsContextOnlyWhileSilent(t *testing.T) {
	logger := &quietLogger{debuglog.Noop()}
	calls := 0
	field := func(event debuglog.Event) debuglog.Event {
		calls++
		return event.Str("tx_id", "example")
	}
	child := logger.With(field).With(field)
	if calls != 0 || child.Error().IsEnabled() {
		t.Fatal("静默日志不应构造上下文或启用输出")
	}
	active := child.WithLevel(debuglog.LevelDebug).With(field)
	if calls != 1 || !active.Debug().IsEnabled() || logger.Debug().IsEnabled() {
		t.Fatal("显式调整日志级别应只影响新的子日志")
	}
}

func BenchmarkInspectLogin(b *testing.B) {
	engine, err := New(DefaultConfig())
	if err != nil {
		b.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://localhost/admin/login", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "text/html")
	req.Header.Set("Accept-Language", "zh-CN")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Cookie", "lang=zh-CN")
	meta := Metadata{Route: "/admin/login", ClientIP: "127.0.0.1", CountryCode: "CN"}
	b.ReportAllocs()
	for b.Loop() {
		result := engine.Inspect(req, meta)
		if result.Error || result.BodyInspection != BodyInspectionNone || len(result.Matches) != 0 {
			b.Fatalf("正常登录页请求观察异常: %+v", result)
		}
	}
}

func TestEngineVersionReportsPinnedRelease(t *testing.T) {
	if got := new(Engine).Snapshot().EngineVersion; got != "v3.9.0" {
		t.Fatalf("本地副本应报告锁定的上游版本，实际为 %q", got)
	}
}
