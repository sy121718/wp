package projectcontract

import (
	"context"

	projectdto "go_wp/internal/module/project/dto"
	json "go_wp/pkg/jsonx"
	"gorm.io/gorm"
)

type ThemeTemplateDraft = projectdto.ThemeTemplateDraft
type ThemePageDraft = projectdto.ThemePageDraft

// 写口仅在工程内使用，必须与目标站点锁和主题创建共用事务。
type ThemeTemplatesWriter interface {
	CreateThemeTemplatesTx(ctx context.Context, tx *gorm.DB, projectID string, drafts []ThemeTemplateDraft) error
}

type ThemePagesWriter interface {
	CreateThemePagesTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, appearance json.RawMessage, drafts []ThemePageDraft) error
}
