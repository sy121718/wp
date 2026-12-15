package contentservice

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contentmodel "go_wp/internal/module/content/model"
)

const (
	defaultArticlePageSize = 20
	maxArticlePageSize     = 100
)

// GetContentSettings 读文章设置；无行或无工程时给默认值（20/页）。
func (s *Service) GetContentSettings(ctx context.Context, projectID string) (*contentdto.ContentSettingsResp, error) {
	if projectID == "" {
		return &contentdto.ContentSettingsResp{ArticlePageSize: defaultArticlePageSize}, nil
	}
	row, err := s.m.GetSettings(ctx, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &contentdto.ContentSettingsResp{ArticlePageSize: defaultArticlePageSize}, nil
		}
		return nil, err
	}
	size := row.ArticlePageSize
	if size < 1 || size > maxArticlePageSize {
		size = defaultArticlePageSize
	}
	return &contentdto.ContentSettingsResp{ArticlePageSize: size}, nil
}

// SaveContentSettings 保存文章设置并写设置审计。
func (s *Service) SaveContentSettings(ctx context.Context, projectID string, in *contentdto.ContentSettingsResp,
	operatorID, operatorName string) error {
	if in == nil || in.ArticlePageSize < 1 || in.ArticlePageSize > maxArticlePageSize {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	now := time.Now().UTC()
	row := &contentmodel.SettingsEntity{
		ID: uuid.NewString(), ProjectID: projectID, ArticlePageSize: in.ArticlePageSize,
		CreateTime: now, UpdateTime: now,
	}
	return s.m.Transaction(ctx, projectID, func(tx *gorm.DB) error {
		if err := s.m.UpsertSettingsTx(ctx, tx, row); err != nil {
			return err
		}
		return s.m.InsertContentSettingAuditTx(ctx, tx, projectID, "article_page_size", operatorID, operatorName, now)
	})
}
