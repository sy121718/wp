package productcontract

import (
	"context"

	productdto "go_wp/internal/module/product/dto"
)

type EntityTemplateOptionResp = productdto.EntityTemplateOptionResp

type EntityTemplatePort interface {
	EntityTemplates(ctx context.Context, projectID, entityType string) (out []EntityTemplateOptionResp, err error)

	DefaultEntityTemplate(ctx context.Context, projectID, entityType string) (templateID string, err error)

	// EntityTemplateCatalog 一次调用返回候选列表与默认模板 ID，消除两次请求往返。
	EntityTemplateCatalog(ctx context.Context, projectID, entityType string) (out []EntityTemplateOptionResp, defaultID string, err error)
}
