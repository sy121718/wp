package pipeline

import (
	"context"
	"errors"

	"go_wp/internal/templates"
	"go_wp/pkg/pageaudit"
	"go_wp/pkg/publish"
	"go_wp/pkg/storage/upload"
)

type ArtifactAudit func(context.Context, string, []byte) (pageaudit.Report, error)

// CheckArtifact 使用与访问面一致的资源根，在当前进程内检查编译成品。
func CheckArtifact(ctx context.Context, path string, html []byte) (pageaudit.Report, error) {
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		return pageaudit.Report{}, err
	}
	return pageaudit.Inspect(ctx, pageaudit.Input{
		HTML: html, Path: path, Static: assets, StorageRoot: upload.LocalDir(),
		AssetRoot: publish.SharedAssetRoot(), MediaBase: upload.BaseURL(),
	})
}

// Inspect 拒绝取消、空报告及与当前产物或阻断项不一致的检查结果。
func (audit ArtifactAudit) Inspect(ctx context.Context, path string, html []byte) (*pageaudit.Report, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if audit == nil || path == "" || len(html) == 0 {
		return nil, errors.New("缺少发布成品或检查器")
	}
	report, err := audit(ctx, path, html)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if report.Checks <= 0 || report.HTMLBytes != len(html) || report.Resources < 0 || report.ResourceBytes < 0 ||
		report.GEO < 0 || report.GEO > 100 || report.Issues == nil {
		return nil, errors.New("成品检查报告无效")
	}
	blocked := false
	for _, issue := range report.Issues {
		if issue.Blocking {
			blocked = true
			break
		}
	}
	if report.Passed == blocked {
		return nil, errors.New("成品检查结论与阻断项不一致")
	}
	return &report, nil
}
