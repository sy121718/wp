package pageservice

import (
	"context"
	"errors"
	"testing"
	"time"

	"go_wp/pkg/lighthouse"
)

func TestMobileGateChecksExactBuildOnce(t *testing.T) {
	ctx := t.Context()
	html := []byte("<main>测试</main>")
	key := performanceTarget{project: "project", site: "site", page: "page", lang: "zh-CN", path: "/shop", hash: "hash", draft: 1, input: 2}
	calls := 0
	current := lighthouse.Report{Score: 85}
	var failure error
	gate := performanceGate{audit: func(context.Context, string, []byte) (lighthouse.Report, error) { calls++; return current, failure }}
	report, err := gate.checkBuild(ctx, key, html)
	if err != nil || report == nil || !report.Passed || report.Threshold != 85 || report.Issues == nil {
		t.Fatalf("85 分边界 %v %v", report, err)
	}
	current.Score = 84
	if err = gate.require(ctx, key, html); err != nil || calls != 1 {
		t.Fatalf("同一产物应复用一次，%v %d", err, calls)
	}
	if err = gate.require(ctx, key, html); !errors.Is(err, ErrMobileScore) || calls != 2 {
		t.Fatalf("再次发布应重新测量 %v %d", err, calls)
	}
	for _, field := range []string{"project", "site", "page", "lang", "path", "hash", "draft", "input", "expiry"} {
		k := key
		current.Score = 100
		if _, err = gate.checkBuild(ctx, key, html); err != nil {
			t.Fatal(err)
		}
		switch field {
		case "project":
			k.project += "x"
		case "site":
			k.site += "x"
		case "page":
			k.page += "x"
		case "lang":
			k.lang = "en-US"
		case "path":
			k.path = "/x"
		case "hash":
			k.hash = "new"
		case "draft":
			k.draft++
		case "input":
			k.input++
		case "expiry":
			gate.recent[key] = performanceDecision{expires: time.Now().Add(-time.Second)}
		}
		current.Score = 50
		if err = gate.require(ctx, k, html); !errors.Is(err, ErrMobileScore) {
			t.Fatalf("%s 变化后错误复用 %v", field, err)
		}
	}
	current = lighthouse.Report{Score: 100, Incomplete: true}
	if err = gate.require(ctx, key, html); !errors.Is(err, ErrMobileAssets) {
		t.Fatal("必要资源缺失未拒绝", err)
	}
	current = lighthouse.Report{Score: 100}
	if _, err = gate.checkBuild(ctx, key, html); err != nil {
		t.Fatal(err)
	}
	failure = errors.New("测试检测器失败")
	if _, err = gate.checkBuild(ctx, key, html); !errors.Is(err, ErrMobileAudit) {
		t.Fatal("检测器失败未传播", err)
	}
	if err = gate.require(ctx, key, html); !errors.Is(err, ErrMobileAudit) {
		t.Fatal("检测器失败沿用了旧的通过结果", err)
	}
	failure = lighthouse.ErrBusy
	if err = gate.require(ctx, key, html); !errors.Is(err, ErrMobileBusy) {
		t.Fatal("检测器忙应提示稍后重试", err)
	}
}
