package pageservice

import (
	"context"
	"errors"
	"sync"
	"time"

	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/lighthouse"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
	"go_wp/pkg/seo/compliance"
)

// 各项分别判定，不能用总分或其他项抵消未达标项。GEO 是站内建议，不参与发布资格判定。
func auditThresholds() map[string]int {
	return map[string]int{"performance": 85, "accessibility": 90, "best-practices": 90, "seo": 95}
}

// PerformanceAudit 接收服务端选定的页面路径和本次编译出的 HTML。
type PerformanceAudit func(context.Context, string, []byte) (lighthouse.Report, error)
type Option func(*Service)

func WithPerformanceAudit(audit PerformanceAudit) Option {
	return func(s *Service) { s.performance.audit = audit }
}

// 只复用一次刚完成的正式构建检测。跨实例、过期、草稿或依赖变化一律现场重测。
// 缓存不持有页面内容、诊断信息，也不接受客户端提供的分数或凭证。
type performanceTarget struct {
	project, site, page, lang, path, hash string
	draft, input                          int64
}
type performanceDecision struct {
	expires   time.Time
	rejection error
}
type performanceGate struct {
	audit  PerformanceAudit
	mu     sync.Mutex
	recent map[performanceTarget]performanceDecision
}

func performanceKey(page *pagemodel.PageEntity, lang string, artifact *publish.Artifact) performanceTarget {
	return performanceTarget{
		project: page.ProjectID, site: page.SiteID, page: page.ID, lang: lang, path: artifact.CanonicalPath,
		hash: artifact.Hash, draft: page.DraftVersion, input: page.InputVersion,
	}
}

func (g *performanceGate) sample(ctx context.Context, path string, html []byte) (*pagedto.PerformanceResp, error) {
	if g.audit == nil || len(html) == 0 || ctx.Err() != nil {
		return nil, ErrMobileAudit
	}
	report, err := g.audit(ctx, path, html)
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
	return &pagedto.PerformanceResp{Report: report, Thresholds: thresholds, Passed: passed}, nil
}

func (g *performanceGate) inspect(ctx context.Context, path string, html []byte) (*pagedto.PerformanceResp, error) {
	report, err := g.sample(ctx, path, html)
	if err != nil {
		return nil, err
	}
	// 达标后仅在性能分距门槛不足三分时再测一次。失败不重抽，诊断与所选的整份报告保持一致。
	first := report.Scores["performance"]
	if report.Passed && first < report.Thresholds["performance"]+3 {
		next, err := g.sample(ctx, path, html)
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
	report.Issues = issues
	return report, nil
}

func performanceRejection(report *pagedto.PerformanceResp) error {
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

func (g *performanceGate) take(key performanceTarget) (error, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	decision, ok := g.recent[key]
	delete(g.recent, key)
	return decision.rejection, ok && time.Now().Before(decision.expires)
}

func (g *performanceGate) checkBuild(ctx context.Context, key performanceTarget, html []byte) (*pagedto.PerformanceResp, error) {
	g.take(key)
	report, err := g.inspect(ctx, key.path, html)
	if err != nil {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	if g.recent == nil {
		g.recent = make(map[performanceTarget]performanceDecision)
	}
	for k, v := range g.recent {
		if !now.Before(v.expires) {
			delete(g.recent, k)
		}
	}
	if len(g.recent) < 128 {
		g.recent[key] = performanceDecision{expires: now.Add(time.Minute), rejection: performanceRejection(report)}
	}
	return report, nil
}

func (g *performanceGate) require(ctx context.Context, key performanceTarget, html []byte) error {
	if ctx.Err() != nil || len(html) == 0 || key.hash == "" {
		return ErrMobileAudit
	}
	if refusal, ok := g.take(key); ok {
		return refusal
	}
	report, err := g.inspect(ctx, key.path, html)
	if err != nil {
		return err
	}
	return performanceRejection(report)
}

func (s *Service) inspectDraftPerformance(ctx context.Context, page *pagemodel.PageEntity, path, lang string, plan *publish.PublicationPlan) (*pagedto.PublishResp, error) {
	// 使用正式编译上下文和表单标识，跳过产物归档、媒体引用同步、暂存及激活。
	manifest := publish.Manifest{SourceID: page.ID, SourceType: publish.SourceTypePage, CanonicalPath: path, Lang: lang}
	in := publish.BuildInput{
		PageID: page.ID, Lang: lang, Path: path, DocJSON: page.DraftDocument, Plan: plan,
		Usage: publish.NewCompileUsage(), Diagnostics: publish.NewDiagnosticSink(), Forms: manifest.FormRecorder(),
	}
	html, err := s.renderPublishInput(publish.WithCompileUsage(ctx, in.Usage), in, false)
	if err != nil {
		return nil, mapPublishError(err)
	}
	report, err := s.performance.inspect(ctx, path, html)
	if err != nil {
		return nil, err
	}
	return &pagedto.PublishResp{PageID: page.ID, Status: "inspected", DraftPath: page.DraftPath, Performance: report}, nil
}
