package contentservice

import (
	"context"
	"strings"
	"time"

	commentcontract "go_wp/internal/module/comment/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	json "go_wp/pkg/jsonx"
)

const (
	defaultArticlePageSize   = 20
	maxArticlePageSize       = 100
	contentSettingsNamespace = "content"
	articleCommentEntityType = "article"
)

type contentModuleSettingsPayload struct {
	ArticlePageSize int   `json:"article_page_size"`
	AllowComments   *bool `json:"allow_comments,omitempty"`
}

func defaultContentSettings() *contentdto.ContentSettingsResp {
	return &contentdto.ContentSettingsResp{
		ArticlePageSize: defaultArticlePageSize,
		AllowComments:   true,
	}
}

// GetContentSettings 从 projects.settings.modules.content 读文章设置；未配置或无工程时给默认值（20/页、允许评论）。
func (s *Service) GetContentSettings(ctx context.Context, projectID string) (*contentdto.ContentSettingsResp, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || s == nil || s.moduleSettings == nil {
		return defaultContentSettings(), nil
	}
	raw, err := s.moduleSettings.GetModuleSettings(ctx, projectID, contentSettingsNamespace)
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return defaultContentSettings(), nil
	}
	var p contentModuleSettingsPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return defaultContentSettings(), nil
	}
	size := p.ArticlePageSize
	if size < 1 || size > maxArticlePageSize {
		size = defaultArticlePageSize
	}
	allowComments := true
	if p.AllowComments != nil {
		allowComments = *p.AllowComments
	}
	return &contentdto.ContentSettingsResp{
		ArticlePageSize: size,
		AllowComments:   allowComments,
	}, nil
}

// SaveContentSettings 保存文章设置到 projects.settings.modules.content 并写设置审计。
func (s *Service) SaveContentSettings(ctx context.Context, projectID string, in *contentdto.ContentSettingsResp,
	operatorID, operatorName string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" || s == nil || s.moduleSettings == nil || in == nil || in.ArticlePageSize < 1 || in.ArticlePageSize > maxArticlePageSize {
		return contentenums.Err(contentenums.ErrInvalidParam)
	}
	allow := in.AllowComments
	raw, err := json.Marshal(contentModuleSettingsPayload{
		ArticlePageSize: in.ArticlePageSize,
		AllowComments:   &allow,
	})
	if err != nil {
		return err
	}
	if err := s.moduleSettings.SaveModuleSettings(ctx, projectID, contentSettingsNamespace, raw); err != nil {
		return err
	}
	if s.m != nil {
		return s.m.InsertContentSettingAudit(ctx, projectID, "content_settings", operatorID, operatorName, time.Now().UTC())
	}
	return nil
}

var (
	_ commentcontract.EntityPolicy       = (*Service)(nil)
	_ commentcontract.EntitySwitchPolicy = (*Service)(nil)
)

// CommentsEnabled 返回文章评论总开关；非文章类型或未配置时放行。
func (s *Service) CommentsEnabled(ctx context.Context, projectID, entityType string) bool {
	if strings.TrimSpace(entityType) != articleCommentEntityType {
		return true
	}
	st, err := s.GetContentSettings(ctx, projectID)
	if err != nil || st == nil {
		return true
	}
	return st.AllowComments
}

// AllowComment 校验文章评论是否开启；关闭时拒绝提交。
func (s *Service) AllowComment(ctx context.Context, req *commentcontract.PolicyReq) (*commentcontract.PolicyDenial, error) {
	if req == nil || strings.TrimSpace(req.EntityType) != articleCommentEntityType {
		return nil, nil
	}
	if !s.CommentsEnabled(ctx, req.ProjectID, req.EntityType) {
		return &commentcontract.PolicyDenial{
			Message:  "ErrCmtClosed",
			Fallback: "当前未开启文章评论",
		}, nil
	}
	return nil, nil
}

// ArticleTemplateBinding 按角色拆分文章类模板并标出默认项。
func ArticleTemplateBinding(list []*contenttemplatedto.TemplateResp) *contentdto.ArticleTemplateBindingResp {
	out := &contentdto.ArticleTemplateBindingResp{
		DetailOptions:  []*contenttemplatedto.TemplateResp{},
		ArchiveOptions: []*contenttemplatedto.TemplateResp{},
	}
	for _, tpl := range list {
		if tpl == nil {
			continue
		}
		switch tpl.TemplateRole {
		case contenttemplatecontract.TemplateRoleDetail:
			out.DetailOptions = append(out.DetailOptions, tpl)
			if tpl.IsDefault {
				out.DetailDefault = tpl
			}
		case contenttemplatecontract.TemplateRoleArchive:
			out.ArchiveOptions = append(out.ArchiveOptions, tpl)
			if tpl.IsDefault {
				out.ArchiveDefault = tpl
			}
		}
	}
	return out
}
