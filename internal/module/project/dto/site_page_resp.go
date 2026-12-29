package projectdto

// SiteManagePageResp 是后台站点管理页模板数据（不含取词/HTML）。
type SiteManagePageResp struct {
	Projects                                               []ProjectResp
	SelectedProjectID                                      string
	Sites                                                  []SiteResp
	Themes                                                 []ThemeResp
	NoProjectEmpty                                         bool
	CanActivate, CanDisable, CanSetDefault, CanDeleteDraft bool
}

type SiteThemeView struct {
	Site   *SiteResp
	Themes []ThemeResp
}
