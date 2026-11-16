package presentationservice

import (
	"context"
	"strings"

	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
)

// ListTemplateImpactInstances 列出工程内全部实例行，供模板模块反查影响面。
//
// 走 List 而不是直接读实例表：影响面里的「实例文档」是渲染用的合并文档
// （模板快照在 apply 语义下合并 override），与真正出页的内容一致。
func (s *Service) ListTemplateImpactInstances(ctx context.Context, projectID string) ([]presentationcontract.TemplateImpactInstance, error) {
	if s == nil || strings.TrimSpace(projectID) == "" {
		return nil, nil
	}
	list, err := s.List(ctx, &presentationdto.ListReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	out := make([]presentationcontract.TemplateImpactInstance, 0, len(list))
	for _, inst := range list {
		if inst == nil {
			continue
		}
		out = append(out, presentationcontract.TemplateImpactInstance{
			ID: inst.ID, TemplateID: inst.TemplateID, EntityType: inst.EntityType,
			EntityID: inst.EntityID, URLPath: inst.URLPath, RenderMode: inst.RenderMode,
			Document: inst.Document,
		})
	}
	return out, nil
}
