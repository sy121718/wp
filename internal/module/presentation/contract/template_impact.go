package presentationcontract

import (
	"context"

	json "go_wp/pkg/jsonx"
)

// TemplateImpactInstance 是「哪些实例还绑定着这个模板」需要的实例行事实（只读投影）。
//
// 只带反查用得上的字段：模板 id、实体身份、访问路径与实例文档；
// 发布状态、产物与快照指针不在这里，模板模块不判断是否已发布。
type TemplateImpactInstance struct {
	ID         string
	TemplateID string
	EntityType string
	EntityID   string
	URLPath    string
	RenderMode string
	Document   json.RawMessage
}

// TemplateImpactReader 按工程列出实例行，供模板模块汇总影响面。
type TemplateImpactReader interface {
	ListTemplateImpactInstances(ctx context.Context, projectID string) ([]TemplateImpactInstance, error)
}
