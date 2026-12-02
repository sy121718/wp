package contenttemplatecontract

import (
	"context"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
)

const (
	ReferenceKindPage     = contenttemplatedto.ReferenceKindPage
	ReferenceKindInstance = contenttemplatedto.ReferenceKindInstance
)

type TemplateReference = contenttemplatedto.TemplateReference

// ImpactProvider 是「哪些页面 / 自动发布实例仍引用着这些模板」的只读影响面提供方（AGENTS.md 不变量 9）。
// 上层模块（page / presentation 等）各自实现本接口并在 internal/routers 组合根登记，
// contenttemplate.service 只负责汇总、去重与排序，不依赖上层模块包。
type ImpactProvider interface {
	ListTemplateImpactRefs(ctx context.Context, projectID string, templateIDs []string) (refs []TemplateReference, unparsable int, err error)
}
