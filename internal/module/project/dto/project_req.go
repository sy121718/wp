package projectdto

import json "go_wp/pkg/jsonx"

type CreateReq struct {
	Name        string          `json:"name" form:"name" binding:"required,max=200"`
	Settings    json.RawMessage `json:"settings" form:"settings"`
	DefaultLang string          `json:"defaultLang,omitempty" form:"defaultLang"`
	ThemeName   string          `json:"themeName,omitempty" form:"themeName"`
}

type UpdateReq struct {
	ID       string          `json:"id" form:"id" binding:"required"`
	Name     string          `json:"name" form:"name" binding:"required,max=200"`
	Settings json.RawMessage `json:"settings" form:"settings"`
}

type DetailReq struct {
	ID string `form:"id" json:"id" binding:"required"`
}

// ThemeProjectQuery 是主题接口按工程过滤的查询串输入。
type ThemeProjectQuery struct {
	ProjectID string `form:"projectId" binding:"required"`
}

// ThemeManageQuery 是主题管理页的查询串输入。
type ThemeManageQuery struct {
	Project string `form:"project"`
}

// ThemeSettingsQuery 是主题设置页的查询串输入。
type ThemeSettingsQuery struct {
	ID string `form:"id"`
}

// SiteSettingsQuery 是站点设置页的查询串输入。
type SiteSettingsQuery struct {
	Project string `form:"project"`
}
