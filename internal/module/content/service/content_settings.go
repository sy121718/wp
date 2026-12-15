package contentservice

import (
	"context"
	"strings"
	"time"

	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	json "go_wp/pkg/jsonx"
)

const (
	defaultArticlePageSize   = 20
	maxArticlePageSize       = 100
	contentSettingsNamespace = "content"
)

type contentModuleSettingsPayload struct {
	ArticlePageSize int `json:"article_page_size"`
}

// GetContentSettings 从 projects.settings.modules.content 读文章设置；未配置或无工程时给默认值（20/页）。
func (s *Service) GetContentSettings(ctx context.Context, projectID string) (*contentdto.ContentSettingsResp, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || s == nil || s.moduleSettings == nil {
		return &contentdto.ContentSettingsResp{ArticlePageSize: defaultArticlePageSize}, nil
	}
	raw, err := s.moduleSettings.GetModuleSettings(ctx, projectID, contentSettingsNamespace)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return &contentdto.ContentSettingsResp{ArticlePageSize: defaultArticlePageSize}, nil
	}
	var p contentModuleSettingsPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return &contentdto.ContentSettingsResp{ArticlePageSize: defaultArticlePageSize}, nil
	}
	size := p.ArticlePageSize
	if size < 1 || size > maxArticlePageSize {
		size = defaultArticlePageSize
	}
	return &contentdto.ContentSettingsResp{ArticlePageSize: size}, nil
}

// SaveContentSettings 保存文章设置到 projects.settings.modules.content 并写设置审计。
func (s *Service) SaveContentSettings(ctx context.Context, projectID string, in *contentdto.ContentSettingsResp,
	operatorID, operatorName string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || s == nil || s.moduleSettings == nil || in == nil || in.ArticlePageSize < 1 || in.ArticlePageSize > maxArticlePageSize {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	raw, err := json.Marshal(contentModuleSettingsPayload{ArticlePageSize: in.ArticlePageSize})
	if err != nil {
		return err
	}
	if err := s.moduleSettings.SaveModuleSettings(ctx, projectID, contentSettingsNamespace, raw); err != nil {
		return err
	}
	if s.m != nil {
		return s.m.InsertContentSettingAudit(ctx, projectID, "article_page_size", operatorID, operatorName, time.Now().UTC())
	}
	return nil
}
