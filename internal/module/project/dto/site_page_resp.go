package projectdto

import "go_wp/pkg/facing"

// SiteManagePageResp 是后台站点管理页模板数据（不含取词/HTML）。
type SiteManagePageResp struct {
	Projects          []ProjectResp
	SelectedProjectID string
	Sites             []SiteResp
	Themes            []ThemeResp
	NoProjectEmpty    bool
	CaddyBuiltIn      bool
	Err               facing.Msg
}
