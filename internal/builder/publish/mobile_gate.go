package pipeline

import (
	"context"
	"errors"

	"go_wp/pkg/lighthouse"
	"go_wp/pkg/lighthouse/result"
	"go_wp/pkg/logger"
	"go_wp/pkg/seo/compliance"
)

// 业务端分别映射到本模块的错误枚举，检测器内部信息只进入日志。
var (
	ErrMobileAudit  = errors.New("移动端体检未完成")
	ErrMobileBusy   = errors.New("移动端检测器繁忙")
	ErrMobileAssets = errors.New("移动端体检缺少必要资源")
	ErrMobileScore  = errors.New("移动端体检分类分数未达标")
)

// MobileAudit 接收服务端选定的访问路径和本次编译的 HTML。
type MobileAudit func(context.Context, string, []byte) (lighthouse.Report, error)

// MobileReport 只描述本次检查，不包含发布授权或跨请求缓存。
type MobileReport struct {
	result.Report
	PerformanceSamples []int
	Thresholds         map[string]int
	Passed             bool
}

// 各项分别判定，不能用总分或其他项抵消未达标项。GEO 是站内建议，不参与发布资格判定。
func auditThresholds() map[string]int {
	return map[string]int{"performance": 85, "accessibility": 90, "best-practices": 90, "seo": 95}
}

func sampleMobile(ctx context.Context, audit MobileAudit, path string, html []byte) (*MobileReport, error) {
	if audit == nil || len(html) == 0 || ctx.Err() != nil {
		return nil, ErrMobileAudit
	}
	report, err := audit(ctx, path, html)
	if errors.Is(err, lighthouse.ErrBusy) {
		return nil, ErrMobileBusy
	}
	if err != nil {
		logger.Scene("publication").Error(err, "移动端 Lighthouse 检测失败")
		return nil, ErrMobileAudit
	}
	thresholds := auditThresholds()
	if ctx.Err() != nil || len(report.Scores) != len(thresholds) {
		return nil, ErrMobileAudit
	}
	passed := !report.Incomplete
	scores := make(map[string]int, len(thresholds)+1)
	for key, minScore := range thresholds {
		score, ok := report.Scores[key]
		if !ok || score < 0 || score > 100 {
			return nil, ErrMobileAudit
		}
		scores[key] = score
		passed = passed && score >= minScore
	}
	report.Scores = scores
	return &MobileReport{Report: report, Thresholds: thresholds, Passed: passed}, nil
}

// InspectMobile 检测同一份正式编译结果。检测失败返回错误，完成的报告由 Rejection 给出准入结论。
func InspectMobile(ctx context.Context, audit MobileAudit, path string, html []byte) (*MobileReport, error) {
	report, err := sampleMobile(ctx, audit, path, html)
	if err != nil {
		return nil, err
	}
	// 达标后仅在性能分距门槛不足三分时再测一次。失败不重抽，诊断与所选的整份报告保持一致。
	first := report.Scores["performance"]
	if report.Passed && first < report.Thresholds["performance"]+3 {
		next, err := sampleMobile(ctx, audit, path, html)
		if err != nil {
			return nil, err
		}
		second := next.Scores["performance"]
		if !next.Passed || second < first {
			report = next
		}
		report.PerformanceSamples = []int{first, second}
		logger.Scene("publication").With("first", first).With("second", second).With("passed", report.Passed).Info("Lighthouse 临界分数复检完成")
	}
	geo, findings, geoErr := compliance.InspectGEO(html)
	if geoErr != nil {
		logger.Scene("publication").Error(geoErr, "页面内容自评不可用")
	}
	issues := make([]lighthouse.Issue, 0, len(report.Issues)+len(findings))
	issues = append(issues, report.Issues...)
	if geoErr == nil {
		report.Scores["geo"] = geo
		for _, finding := range findings {
			issues = append(issues, lighthouse.Issue{Category: "geo", Kind: finding.Kind, NodeID: finding.NodeID})
		}
	}
	if ctx.Err() != nil {
		return nil, ErrMobileAudit
	}
	report.Issues = issues
	return report, nil
}

// Rejection 区分测量缺失、必要资源未加载与分类分数未达标。
func (report *MobileReport) Rejection() error {
	if report == nil {
		return ErrMobileAudit
	}
	if report.Incomplete {
		return ErrMobileAssets
	}
	if !report.Passed {
		return ErrMobileScore
	}
	return nil
}
