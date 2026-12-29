package pipeline

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"go_wp/pkg/lighthouse"
)

func passingMobileSample() lighthouse.Report {
	return lighthouse.Report{Scores: map[string]int{"performance": 85, "accessibility": 90, "best-practices": 90, "seo": 95}}
}

func TestMobileGateRequiresEveryCategory(t *testing.T) {
	ctx := t.Context()
	html := []byte("<main></main>")
	current := passingMobileSample()
	audit := func(context.Context, string, []byte) (lighthouse.Report, error) { return current, nil }
	for key, minScore := range passingMobileSample().Scores {
		current = passingMobileSample()
		report, err := InspectMobile(ctx, audit, "/", html)
		if err != nil || report == nil || !report.Passed || report.Thresholds[key] != minScore || len(report.Thresholds) != 4 || len(report.Scores) != 5 || report.Scores["geo"] >= 85 || len(report.Issues) == 0 || report.Issues[0].Category != "geo" {
			t.Fatalf("四项均达线，GEO 缺项不能阻断 %+v %v", report, err)
		}
		if len(current.Scores) != 4 {
			t.Fatal("不应修改检测器的原始分数")
		}
		current.Scores[key] = minScore - 1
		report, err = InspectMobile(ctx, audit, "/", html)
		if err != nil || report == nil || report.Passed || !errors.Is(report.Rejection(), ErrMobileScore) {
			t.Fatalf("%s 低于门槛未拦截 %+v %v", key, report, err)
		}
		for _, bad := range []int{-1, 101} {
			current.Scores[key] = bad
			if _, err = InspectMobile(ctx, audit, "/", html); !errors.Is(err, ErrMobileAudit) {
				t.Fatalf("%s 无效分数被接受", key)
			}
		}
		delete(current.Scores, key)
		if _, err = InspectMobile(ctx, audit, "/", html); !errors.Is(err, ErrMobileAudit) {
			t.Fatalf("%s 缺失未拒绝", key)
		}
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
		audit := func(context.Context, string, []byte) (lighthouse.Report, error) {
			calls++
			r := passingMobileSample()
			r.Scores["performance"] = tc.first
			r.Metrics.LCP = float64(calls)
			r.Issues = []lighthouse.Issue{{Category: "performance", Kind: "lcp", Value: r.Metrics.LCP}}
			if calls == 2 {
				r.Scores["performance"] = tc.second
				if tc.breakSEO {
					r.Scores["seo"] = 80
				}
				r.Incomplete = tc.missing
			}
			return r, nil
		}
		r, err := InspectMobile(t.Context(), audit, "/", []byte("<main>demo</main>"))
		if err != nil || calls != tc.calls || r.Scores["performance"] != tc.chosen || !errors.Is(r.Rejection(), tc.reject) {
			t.Fatalf("%+v 检查%d次 %v %v", tc, calls, r, err)
		}
		if r.Metrics.LCP == 0 || r.Issues[0].Value != r.Metrics.LCP || (tc.chosen == tc.first) != (r.Metrics.LCP == 1) {
			t.Fatalf("分数与诊断不来自同一轮 %+v", r)
		}
		v := r.PerformanceSamples
		if calls == 1 && len(v) != 0 || calls == 2 && (len(v) != 2 || v[0] != tc.first || v[1] != tc.second) {
			t.Fatal("检测读数顺序错误", v)
		}
	}
}

func TestInspectMobileRequiresValidMeasurement(t *testing.T) {
	body := []byte("<main>同一产物</main>")
	for _, tc := range []struct {
		name string
		want error
	}{
		{"unavailable", ErrMobileAudit},
		{"empty", ErrMobileAudit},
		{"cancelled", ErrMobileAudit},
		{"late", ErrMobileAudit},
		{"failed", ErrMobileAudit},
		{"busy", ErrMobileBusy},
		{"extra", ErrMobileAudit},
		{"substitute", ErrMobileAudit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			audit := func(got context.Context, path string, html []byte) (lighthouse.Report, error) {
				calls++
				if got != ctx || path != "/en/product" || string(html) != string(body) {
					t.Fatal("检测对象与编译产物不一致")
				}
				r := passingMobileSample()
				switch tc.name {
				case "late":
					cancel()
				case "failed":
					return r, errors.New("检测器内部错误")
				case "busy":
					return r, fmt.Errorf("排队失败: %w", lighthouse.ErrBusy)
				case "extra":
					r.Scores["geo"] = 100
				case "substitute":
					delete(r.Scores, "seo")
					r.Scores["geo"] = 100
				}
				return r, nil
			}
			html := body
			wantCalls := 1
			switch tc.name {
			case "unavailable":
				audit, wantCalls = nil, 0
			case "empty":
				html, wantCalls = nil, 0
			case "cancelled":
				cancel()
				wantCalls = 0
			}
			report, err := InspectMobile(ctx, audit, "/en/product", html)
			if report != nil || !errors.Is(err, tc.want) || calls != wantCalls || !errors.Is(report.Rejection(), ErrMobileAudit) {
				t.Fatalf("非法检测结果 %+v %v，执行 %d 次", report, err, calls)
			}
		})
	}
}
