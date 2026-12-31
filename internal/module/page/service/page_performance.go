package pageservice

import (
	"context"

	pipeline "go_wp/internal/builder/publish"
	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/publish"
)

type Option func(*Service)

func WithPerformanceAudit(audit pipeline.ArtifactAudit) Option {
	return func(s *Service) { s.performance = audit }
}

func (s *Service) inspectArtifact(ctx context.Context, path string, html []byte) (*pagedto.PerformanceResp, error) {
	report, err := s.performance.Inspect(ctx, path, html)
	if err != nil {
		return nil, ErrPageAudit
	}
	return (*pagedto.PerformanceResp)(report), nil
}

// 本地资源可能在构建后被移走。即使 HTML 哈希相同，激活前也重新检查。
func (s *Service) requireArtifact(ctx context.Context, artifact *publish.Artifact) error {
	if artifact == nil || artifact.Hash == "" {
		return ErrPageAudit
	}
	report, err := s.inspectArtifact(ctx, artifact.CanonicalPath, artifact.Entries["index.html"])
	if err != nil {
		return err
	}
	if !report.Passed {
		return ErrAuditAssets
	}
	return nil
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
	report, err := s.inspectArtifact(ctx, path, html)
	if err != nil {
		return nil, err
	}
	return &pagedto.PublishResp{PageID: page.ID, Status: "inspected", DraftPath: page.DraftPath, Performance: report}, nil
}
