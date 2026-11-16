package routers

import (
	"context"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"

	pagecontract "go_wp/internal/module/page/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/logger"
)

func (a *assembly) wireContentTemplateImpact() {
	setter, ok := a.contentTemplateSvc.(interface {
		SetImpactSources(pagecontract.PageService, presentationcontract.TemplateImpactReader)
	})
	if !ok {
		logger.Scene("init").Warn("contenttemplate 未提供影响面注入点（SetImpactSources）：" +
			"模板影响面与删除保护退化为仅查本模块表与实例外键")
		return
	}
	var impactInstances presentationcontract.TemplateImpactReader
	if reader, rok := a.presentationSvc.(presentationcontract.TemplateImpactReader); rok {
		impactInstances = reader
	} else if a.presentationSvc != nil {
		logger.Scene("init").Warn("presentation 未实现模板影响面读口（TemplateImpactReader）：实例侧引用不参与影响面")
	}
	setter.SetImpactSources(a.pageService, impactInstances)
	a.marks.mark(portContentTemplateImpactSources)

	if optSetter, ok := a.projectService.(interface {
		SetStructureTemplateOptionsPort(projectcontract.StructureTemplateOptionsPort)
	}); ok {
		optSetter.SetStructureTemplateOptionsPort(&structureTemplateOptionsPort{templates: a.contentTemplateSvc})
		a.marks.mark(portProjectStructureTemplates)
	} else {
		logger.Scene("init").Warn("project 模块未提供结构模板候选注入点（SetStructureTemplateOptionsPort）：" +
			"主题设置页的「选结构模板」下拉将只有「不绑定」")
	}
}

type structureTemplateOptionsPort struct {
	templates contenttemplatecontract.ContentTemplateService
}

func (p *structureTemplateOptionsPort) ListStructureTemplateOptions(ctx context.Context, projectID string) (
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
