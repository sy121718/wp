package pageservice

import (
	"context"
	"errors"
	"testing"
	"time"

	"go_wp/pkg/lighthouse"
)

func passingReport() lighthouse.Report {
	return lighthouse.Report{Scores: map[string]int{"performance": 85, "accessibility": 90, "best-practices": 90, "seo": 95}}
}

func TestMobileGateRequiresEveryCategory(t *testing.T) {
	ctx := t.Context()
	html := []byte("<main></main>")
	current := passingReport()
	gate := performanceGate{audit: func(context.Context, string, []byte) (lighthouse.Report, error) { return current, nil }}
	for key, minScore := range passingReport().Scores {
		current = passingReport()
		report, err := gate.inspect(ctx, "/", html)
		if err != nil || report == nil || !report.Passed || report.Thresholds[key] != minScore || len(report.Thresholds) != 4 || len(report.Scores) != 5 || report.Scores["geo"] >= 85 || len(report.Issues) == 0 || report.Issues[0].Category != "geo" {
			t.Fatalf("四项均达线，GEO 缺项不能阻断 %+v %v", report, err)
		}
		if len(current.Scores) != 4 {
			t.Fatal("不应修改检测器的原始分数")
		}
		current.Scores[key] = minScore - 1
		report, err = gate.inspect(ctx, "/", html)
		if err != nil || report == nil || report.Passed || !errors.Is(performanceRejection(report), ErrMobileScore) {
			t.Fatalf("%s 低于门槛未拦截 %+v %v", key, report, err)
		}
		for _, bad := range []int{-1, 101} {
			current.Scores[key] = bad
			if _, err = gate.inspect(ctx, "/", html); !errors.Is(err, ErrMobileAudit) {
				t.Fatalf("%s 无效分数被接受", key)
			}
		}
		delete(current.Scores, key)
		if _, err = gate.inspect(ctx, "/", html); !errors.Is(err, ErrMobileAudit) {
			t.Fatalf("%s 缺失未拒绝", key)
		}
	}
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
	if err != nil || report == nil || !report.Passed || report.Thresholds["performance"] != 85 || report.Issues == nil {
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

func TestMobileGateConfirmsBorderline(t *testing.T) {
	for _, tc := range []struct {
		first, second, chosen, calls int
		breakSEO, missing            bool
		reject                       error
	}{
		{84, 100, 84, 1, false, false, ErrMobileScore},
		{85, 84, 84, 2, false, false, ErrMobileScore},
		{85, 95, 85, 2, false, false, nil},
		{87, 86, 86, 2, false, false, nil},
		{88, 84, 88, 1, false, false, nil},
		{86, 97, 97, 2, true, false, ErrMobileScore},
		{85, 98, 98, 2, false, true, ErrMobileAssets},
	} {
		calls := 0
		gate := performanceGate{audit: func(context.Context, string, []byte) (lighthouse.Report, error) {
			calls++
			r := passingReport()
			r.Scores["performance"] = tc.first
			if calls == 2 {
				r.Scores["performance"] = tc.second
				if tc.breakSEO {
					r.Scores["seo"] = 80
				}
				r.Incomplete = tc.missing
			}
			return r, nil
		}}
		r, err := gate.inspect(t.Context(), "/", []byte("<main>demo</main>"))
		if err != nil || calls != tc.calls || r.Scores["performance"] != tc.chosen || !errors.Is(performanceRejection(r), tc.reject) {
			t.Fatalf("%+v 检查%d次 %v %v", tc, calls, r, err)
		}
		v := r.PerformanceSamples
		if calls == 1 && len(v) != 0 || calls == 2 && (len(v) != 2 || v[0] != tc.first || v[1] != tc.second) {
			t.Fatal("检测读数顺序错误", v)
		}
	}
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
