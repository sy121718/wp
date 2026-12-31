package projectdto

import json "go_wp/pkg/jsonx"

// SiteThemeInstallReq 只携带模板和页面草稿。媒体先上传到本机媒体库，包内标识不能指定落库主键。
type SiteThemeInstallReq struct {
	ProjectID    string               `json:"projectId" binding:"required,uuid"`
	SiteID       string               `json:"siteId" binding:"required,uuid"`
	Format       string               `json:"format" binding:"required"`
	Name         string               `json:"name" binding:"required,max=100"`
	DesignMode   string               `json:"designMode" binding:"omitempty,oneof=source motion theme structure custom"`
	DesignGroups []string             `json:"designGroups" binding:"max=11,dive,required"`
	Settings     json.RawMessage      `json:"settings" binding:"required"`
	Templates    []ThemeTemplateDraft `json:"templates" binding:"dive"`
	Pages        []ThemePageDraft     `json:"pages" binding:"required,min=1,dive"`
}

type ThemeTemplateDraft struct {
	Key           string          `json:"key" binding:"required"`
	Name          string          `json:"name" binding:"required,max=100"`
	EntityType    string          `json:"entityType" binding:"required"`
	TemplateRole  string          `json:"templateRole"`
	DraftDocument json.RawMessage `json:"draftDocument" binding:"required"`
}

type ThemePageDraft struct {
	Key           string          `json:"key" binding:"required"`
	Kind          string          `json:"kind" binding:"required"`
	DraftPath     string          `json:"draftPath" binding:"required"`
	DraftDocument json.RawMessage `json:"draftDocument" binding:"required"`
}
