package pageservice

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"go_wp/pkg/lighthouse"
)

func passingReport() lighthouse.Report {
	return lighthouse.Report{Scores: map[string]int{"performance": 85, "accessibility": 90, "best-practices": 90, "seo": 95}}
}

func TestMobileGateChecksExactBuildOnce(t *testing.T) {
	ctx := t.Context()
	html := []byte("<main>测试</main>")
	key := performanceTarget{project: "project", site: "site", page: "page", lang: "zh-CN", path: "/shop", hash: "hash", draft: 1, input: 2}
	calls := 0
	current := passingReport()
	var failure error
	gate := performanceGate{audit: func(context.Context, string, []byte) (lighthouse.Report, error) { calls++; return current, failure }}
	report, err := gate.checkBuild(ctx, key, html)
	if err != nil || report == nil || !report.Passed || report.Thresholds["performance"] != 85 || len(report.Scores) != 5 || report.Issues == nil || !slices.Equal(report.PerformanceSamples, []int{85, 85}) {
		t.Fatalf("85 分边界 %v %v", report, err)
	}
	current.Scores["performance"] = 84
	if err = gate.require(ctx, key, html); err != nil || calls != 2 {
		t.Fatalf("同一产物应复用一次，%v %d", err, calls)
	}
	if err = gate.require(ctx, key, html); !errors.Is(err, ErrMobileScore) || calls != 3 {
		t.Fatalf("再次发布应重新测量 %v %d", err, calls)
	}
	for _, field := range []string{"project", "site", "page", "lang", "path", "hash", "draft", "input", "expiry"} {
		k := key
		current.Scores["performance"] = 100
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
		current.Scores["performance"] = 50
		if err = gate.require(ctx, k, html); !errors.Is(err, ErrMobileScore) {
			t.Fatalf("%s 变化后错误复用 %v", field, err)
		}
	}
	current = passingReport()
	current.Incomplete = true
	if err = gate.require(ctx, key, html); !errors.Is(err, ErrMobileAssets) {
		t.Fatal("必要资源缺失未拒绝", err)
	}
	current = passingReport()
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

func TestMobileGateSecondSampleFailureIsNotCached(t *testing.T) {
	key := performanceTarget{path: "/"}
	calls := 0
	gate := performanceGate{audit: func(context.Context, string, []byte) (lighthouse.Report, error) {
		calls++
		if calls == 2 {
			return lighthouse.Report{}, lighthouse.ErrBusy
		}
		return passingReport(), nil
	}}
	if _, err := gate.checkBuild(t.Context(), key, []byte("<main>demo</main>")); !errors.Is(err, ErrMobileBusy) {
		t.Fatal("复检错误未传播", err)
	}
	if _, ok := gate.take(key); ok {
		t.Fatal("复检失败仍签发发布资格")
	}
}

func TestMobileGateCachesOnlyOriginalDecision(t *testing.T) {
	key := performanceTarget{path: "/product", hash: "built"}
	html := []byte("<main>商品</main>")
	for _, incomplete := range []bool{false, true} {
		calls := 0
		gate := performanceGate{audit: func(context.Context, string, []byte) (lighthouse.Report, error) {
			calls++
			r := passingReport()
			r.Scores["performance"] = 99
			if calls == 1 {
				r.Scores["seo"] = 94
				r.Incomplete = incomplete
			}
			return r, nil
		}}
		report, err := gate.checkBuild(t.Context(), key, html)
		if err != nil || report == nil || report.Passed || report.Incomplete != incomplete {
			t.Fatalf("正式构建应返回未通过的完整报告 %+v %v", report, err)
		}
		want := ErrMobileScore
		if incomplete {
			want = ErrMobileAssets
		}
		// 调用方操作响应对象不得改变服务端已缓存的结论。
		report.Passed, report.Incomplete, report.Scores["seo"] = true, false, 100
		if err = gate.require(t.Context(), key, html); !errors.Is(err, want) || calls != 1 {
			t.Fatalf("未保留原判定 %v（共 %d 次）", err, calls)
		}
		if err = gate.require(t.Context(), key, html); err != nil || calls != 2 {
			t.Fatalf("拒绝结论只允许复用一次 %v（共 %d 次）", err, calls)
		}
	}
}
