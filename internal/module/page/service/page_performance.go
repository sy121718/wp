package pageservice

import (
	"context"
	"errors"
	"sync"
	"time"

	pipeline "go_wp/internal/builder/publish"
	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/publish"
)

type Option func(*Service)

func WithPerformanceAudit(audit pipeline.MobileAudit) Option {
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
	audit  pipeline.MobileAudit
	mu     sync.Mutex
	recent map[performanceTarget]performanceDecision
}

func performanceKey(page *pagemodel.PageEntity, lang string, artifact *publish.Artifact) performanceTarget {
	return performanceTarget{
		project: page.ProjectID, site: page.SiteID, page: page.ID, lang: lang, path: artifact.CanonicalPath,
		hash: artifact.Hash, draft: page.DraftVersion, input: page.InputVersion,
	}
}

func pageMobileError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pipeline.ErrMobileBusy):
		return ErrMobileBusy
	case errors.Is(err, pipeline.ErrMobileAssets):
		return ErrMobileAssets
	case errors.Is(err, pipeline.ErrMobileScore):
		return ErrMobileScore
	default:
		return ErrMobileAudit
	}
}

func (g *performanceGate) inspect(ctx context.Context, path string, html []byte) (*pipeline.MobileReport, error) {
	report, err := pipeline.InspectMobile(ctx, g.audit, path, html)
	return report, pageMobileError(err)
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
		g.recent[key] = performanceDecision{expires: now.Add(time.Minute), rejection: pageMobileError(report.Rejection())}
	}
	return (*pagedto.PerformanceResp)(report), nil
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
	return pageMobileError(report.Rejection())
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
	return &pagedto.PublishResp{PageID: page.ID, Status: "inspected", DraftPath: page.DraftPath, Performance: (*pagedto.PerformanceResp)(report)}, nil
}
