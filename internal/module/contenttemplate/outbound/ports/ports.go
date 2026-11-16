// Package ports 是 contenttemplate 对外部端口的适配：
// 结构模板文档解析（页面构建用）、结构模板候选（工程主题设置用）、
// 模板变更的依赖失效（发布扇出用）。
//
// 适配放在内容模板模块内：只有本模块知道 header / footer 模板怎么解析成文档、
// 怎么列成候选，装配层与消费方都只认端口接口。
package ports

import (
	"context"
	"errors"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
)

// StructureTemplate 把内容模板服务适配成构建期的结构模板文档端口。
type StructureTemplate struct {
	svc contenttemplatecontract.ContentTemplateService
}

func NewStructureTemplate(svc contenttemplatecontract.ContentTemplateService) StructureTemplate {
	return StructureTemplate{svc: svc}
}

func (p StructureTemplate) ResolveStructureDocument(ctx context.Context, projectID, templateID string) ([]byte, error) {
	if p.svc == nil {
		return nil, errors.New("contenttemplate 契约未装配")
	}
	tpl, err := p.svc.ResolveTemplateByIDScoped(ctx, projectID, templateID)
	if err != nil {
		return nil, err
	}
	if tpl == nil || len(tpl.Document) == 0 {
		return nil, errors.New("结构模板无可用文档")
	}
	return tpl.Document, nil
}

// StructureTemplateOptions 把 header / footer 模板列成工程主题设置页的下拉候选。
type StructureTemplateOptions struct {
	templates contenttemplatecontract.ContentTemplateService
}

func NewStructureTemplateOptions(templates contenttemplatecontract.ContentTemplateService) *StructureTemplateOptions {
	return &StructureTemplateOptions{templates: templates}
}

func (p *StructureTemplateOptions) ListStructureTemplateOptions(ctx context.Context, projectID string) (
	opts []projectcontract.StructureTemplateOption, err error) {
	if p == nil || p.templates == nil || strings.TrimSpace(projectID) == "" {
		return nil, nil
	}
	list, lerr := p.templates.List(ctx, &contenttemplatecontract.ListReq{ProjectID: projectID})
	if lerr != nil {
		return nil, lerr
	}
	for _, t := range list {
		if t == nil || !contenttemplatecontract.IsStructureTemplateType(t.EntityType) {
			continue
		}
		opts = append(opts, projectcontract.StructureTemplateOption{
			ID: t.ID, Name: t.Name, EntityType: t.EntityType, IsDefault: t.IsDefault,
		})
	}
	return opts, nil
}

// DependencyInvalidator 把模板变更交给发布扇出，标记引用该模板的产物待重建。
type DependencyInvalidator struct {
	fanout *publish.Fanout
}

func NewDependencyInvalidator(fanout *publish.Fanout) DependencyInvalidator {
	return DependencyInvalidator{fanout: fanout}
}

const invalidatorSampleLimit = 5

func (d DependencyInvalidator) Invalidate(ctx context.Context, kind, key string) {
	if d.fanout == nil {
		return
	}
	affected := d.fanout.InvalidateKeys(ctx, publish.DepKey{Kind: kind, Key: key})
	if len(affected) == 0 {
		logger.Scene("contenttemplate").With("kind", kind).With("key", key).
			Info("模板变更未命中任何产物（可能尚无页面 / 实例引用它）")
		return
	}
	entry := logger.Scene("contenttemplate").With("kind", kind).With("key", key)
	for _, st := range []string{publish.SourceTypePage, publish.SourceTypePresentation} {
		ids := affected[st]
		if len(ids) == 0 {
			continue
		}
		entry = entry.With(st+"_count", len(ids)).With(st+"_sample", sampleIDs(ids))
	}
	entry.Info("模板变更的失效影响面（已标记待重建）")
}

func sampleIDs(ids []string) string {
	if len(ids) <= invalidatorSampleLimit {
		return strings.Join(ids, ",")
	}
	return strings.Join(ids[:invalidatorSampleLimit], ",") + ",…"
}
