package contenttemplateservice

import (
	"context"
	"net/http"
	"strings"
	"time"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplatemodel "go_wp/internal/module/contenttemplate/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/rls"

	"gorm.io/gorm"
)

var _ contenttemplatecontract.SiteTemplateBindingReader = (*SiteTemplateBindingService)(nil)

// SiteTemplateBindingService 管理站点级默认内容模板绑定与解析顺序。
type SiteTemplateBindingService struct {
	db       *gorm.DB
	bindings *contenttemplatemodel.SiteTemplateBindingModel
}

func NewSiteTemplateBindingService(db *gorm.DB) *SiteTemplateBindingService {
	return &SiteTemplateBindingService{
		db:       db,
		bindings: contenttemplatemodel.NewSiteTemplateBindingModel(db),
	}
}

func (s *SiteTemplateBindingService) BindSiteDefault(ctx context.Context, projectID, siteID, entityType, role, templateID string) error {
	projectID = strings.TrimSpace(projectID)
	siteID = strings.TrimSpace(siteID)
	entityType = strings.TrimSpace(entityType)
	role = strings.TrimSpace(role)
	templateID = strings.TrimSpace(templateID)
	if projectID == "" || siteID == "" || entityType == "" || role == "" || templateID == "" {
		return facing.WithStatus(contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam), http.StatusBadRequest)
	}
	now := time.Now().UTC()
	return rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
		txCtx := tx.Statement.Context
		if err := rls.LockProjectContentWrite(txCtx, tx, projectID); err != nil {
			return err
		}
		// 校验目标模板属于当前工程且实体类型、角色一致，防止跨工程引用越权。
		tpl, err := s.bindings.FindTemplateMetaTx(txCtx, tx, projectID, templateID)
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				return contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
			}
			return err
		}
		if tpl.EntityType != entityType || tpl.TemplateRole != role {
			return facing.WithStatus(contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam), http.StatusBadRequest)
		}
		return s.bindings.UpsertTx(txCtx, tx, &contenttemplatemodel.SiteTemplateBindingEntity{
			ProjectID:    projectID,
			SiteID:       siteID,
			EntityType:   entityType,
			TemplateRole: role,
			TemplateID:   templateID,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	})
}

func (s *SiteTemplateBindingService) ListBySite(ctx context.Context, projectID, siteID string) ([]contenttemplatemodel.SiteTemplateBindingEntity, error) {
	return s.bindings.ListBySite(ctx, strings.TrimSpace(projectID), strings.TrimSpace(siteID))
}

func (s *SiteTemplateBindingService) ResolveTemplateForSite(
	ctx context.Context,
	projectID, siteID, entityType, role string,
	explicitTemplateID, projectDefaultID string,
) (string, error) {
	return s.bindings.ResolveTemplateID(
		ctx,
		strings.TrimSpace(projectID),
		strings.TrimSpace(siteID),
		strings.TrimSpace(entityType),
		strings.TrimSpace(role),
		strings.TrimSpace(explicitTemplateID),
		strings.TrimSpace(projectDefaultID),
	)
}
