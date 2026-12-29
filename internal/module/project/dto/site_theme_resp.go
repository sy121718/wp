package projectdto

type SiteThemeInstallResp struct {
	ID        string            `json:"id"`
	Templates map[string]string `json:"templates"`
	Pages     map[string]string `json:"pages"`
}
