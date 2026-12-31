package pagedto

type DesignResetReq struct {
	ThemeID      string   `json:"themeId" binding:"required,uuid"`
	Action       string   `json:"action" binding:"required,oneof=catalog preview apply restore"`
	Scope        string   `json:"scope" binding:"omitempty,oneof=site page kind template header footer"`
	SiteID       string   `json:"siteId" binding:"omitempty,uuid"`
	Target       string   `json:"target" binding:"omitempty,max=64"`
	Mode         string   `json:"mode" binding:"omitempty,oneof=smart full custom fill"`
	Groups       []string `json:"groups" binding:"max=11,dive,max=20"`
	Component    string   `json:"component" binding:"max=96"`
	ImportedOnly bool     `json:"importedOnly"`
	Digest       string   `json:"digest" binding:"omitempty,len=64"`
	Snapshot     string   `json:"snapshot" binding:"omitempty,uuid"`
}

type DesignTarget struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	SiteID string `json:"siteId,omitempty"`
}
type DesignHistory struct {
	TargetName string  `json:"targetName,omitempty"`
	ID         string  `json:"id"`
	Scope      string  `json:"scope"`
	SiteID     *string `json:"siteId,omitempty"`
	Affected   int     `json:"affected"`
	Created    int64   `json:"created"`
	Restored   bool    `json:"restored"`
}
type DesignCatalog struct {
	Sites     []DesignTarget  `json:"sites"`
	Pages     []DesignTarget  `json:"pages"`
	Templates []DesignTarget  `json:"templates"`
	History   []DesignHistory `json:"history"`
}
type DesignChange struct {
	Name  string   `json:"name"`
	Paths []string `json:"paths"`
}
type DesignResult struct {
	Affected    int            `json:"affected"`
	Digest      string         `json:"digest,omitempty"`
	Snapshot    string         `json:"snapshot,omitempty"`
	Changed     int            `json:"changed"`
	Protected   int            `json:"protected"`
	Unknown     int            `json:"unknown"`
	Components  int            `json:"components"`
	Documents   []DesignChange `json:"documents"`
	Preview     string         `json:"preview,omitempty"`
	PreviewName string         `json:"previewName,omitempty"`
}
