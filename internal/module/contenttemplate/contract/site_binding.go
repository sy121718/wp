package contenttemplatecontract

import "context"

// SiteTemplateBindingReader 定义站点级默认内容模板的只读解析契约。
// 解析顺序：实例显式指定 → 当前站点默认 → 工程默认。
type SiteTemplateBindingReader interface {
	ResolveTemplateForSite(
		ctx context.Context,
		projectID, siteID, entityType, role string,
		explicitTemplateID, projectDefaultID string,
	) (string, error)
}
