package productcontract

import (
	productdto "go_wp/internal/module/product/dto"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/pagination"
)

// ProductSites 区分尚未投放与无法确认投放。读取失败不交出可编辑的站点，
// 避免表单用空选择覆盖现有投放。
type ProductSites struct {
	Sites     []projectcontract.SiteResp
	TargetIDs []string
	Targets   map[string]bool
	Known     bool
}

type LaunchPublication struct {
	OnSale bool
	Scope  string
	Rows   []LaunchPublicationRow
}

type LaunchPublicationRow struct {
	SiteName, SiteCode, Lang, State, Path string
}

type DetailPublication struct {
	Sites             []projectcontract.SiteResp
	SiteID            string
	Available         bool
	Templates         []DetailTemplateCandidateView
	DefaultTemplateID string
	Bound             BoundTemplateView
	TemplateName      string
	Online            bool
}

type PublishRecordList struct {
	Pagination pagination.Page `json:"-"`
	Records    []productdto.PublishRecordRowResp
	Total      int64
	Page       int
	Limit      int
}
