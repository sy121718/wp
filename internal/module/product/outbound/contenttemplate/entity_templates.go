package contenttemplate

import (
	"context"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
)

type Options struct {
	svc contenttemplatecontract.ContentTemplateService
}

func New(svc contenttemplatecontract.ContentTemplateService) *Options {
	return &Options{svc: svc}
}

var _ productcontract.EntityTemplatePort = (*Options)(nil)

func (o *Options) EntityTemplates(ctx context.Context, projectID, entityType string) (out []productdto.EntityTemplateOptionResp, err error) {
	items, _, err := o.EntityTemplateCatalog(ctx, projectID, entityType)
	return items, err
}

func (o *Options) DefaultEntityTemplate(ctx context.Context, projectID, entityType string) (templateID string, err error) {
	_, defaultID, err := o.EntityTemplateCatalog(ctx, projectID, entityType)
	return defaultID, err
}

// EntityTemplateCatalog 1 次 List 调用同时拿出列表与 IsDefault 默认模板 ID，不再二次调 ResolveTemplateScoped。
func (o *Options) EntityTemplateCatalog(ctx context.Context, projectID, entityType string) (out []productdto.EntityTemplateOptionResp, defaultID string, err error) {
	out = []productdto.EntityTemplateOptionResp{}
	if o.svc == nil {
		return out, "", nil
	}
	rows, lerr := o.svc.List(ctx, &contenttemplatecontract.ListReq{EntityType: entityType, ProjectID: projectID})
	if lerr != nil {
		return nil, "", lerr
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		out = append(out, productdto.EntityTemplateOptionResp{ID: row.ID, Name: row.Name})
		if defaultID == "" && row.IsDefault {
			defaultID = row.ID
		}
	}
	return out, defaultID, nil
}
