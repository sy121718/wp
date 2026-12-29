package pipeline

import (
	"context"

	"go_wp/internal/templates"
	"go_wp/pkg/lighthouse"
	"go_wp/pkg/publish"
	"go_wp/pkg/storage/upload"
)

// MeasureMobile 在隔离环境装载编译后的 HTML 与发布面资源，不向外部站点提交草稿。
func MeasureMobile(ctx context.Context, path string, html []byte) (lighthouse.Report, error) {
	assets, err := templates.EmbeddedStaticFS()
	if err != nil {
		return lighthouse.Report{}, err
	}
	return lighthouse.Audit(ctx, lighthouse.Input{
		HTML: html, Path: path, Static: assets, StorageRoot: upload.LocalDir(),
		AssetRoot: publish.SharedAssetRoot(), MediaBase: upload.BaseURL(),
	})
}
