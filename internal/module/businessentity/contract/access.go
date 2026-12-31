package businessentitycontract

import (
	"context"
	d "go_wp/internal/module/businessentity/dto"
	"gorm.io/gorm"
)

type ResourceRef = d.ResourceRef
type SiteRef = d.SiteRef
type Capability = d.Capability
type AccessRequest = d.AccessRequest
type ResourceGrantChange = d.ResourceGrantChange

// AccessPort 仅证明明确资源键的授权，不证明资源存在或所有权。
type AccessPort interface {
	Require(context.Context, AccessRequest) error
}
type ScopePort interface {
	WithinSubjectTx(context.Context, string, func(*gorm.DB) error) error
	WithinBusinessTx(context.Context, string, SiteRef, func(*gorm.DB) error) error
}

// GrantWriter 只供已在本域核验真实所有权的治理操作使用。
type GrantWriter interface {
	SetResourceGrantsTx(context.Context, *gorm.DB, ResourceGrantChange) error
}
