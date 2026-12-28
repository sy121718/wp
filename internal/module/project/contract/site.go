package projectcontract

import (
	"context"

	projectdto "go_wp/internal/module/project/dto"
)

type (
	ActiveSiteName         = projectdto.ActiveSiteName
	HostBinding            = projectdto.HostBinding
	SiteResp               = projectdto.SiteResp
	SiteDomainResp         = projectdto.SiteDomainResp
	SiteCreateReq          = projectdto.SiteCreateReq
	SiteUpdateReq          = projectdto.SiteUpdateReq
	SiteAppearanceApplyReq = projectdto.SiteAppearanceApplyReq
	SiteDomainBindReq      = projectdto.SiteDomainBindReq
)

// NormalizeDomain 暴露统一的域名规范化入口给其他模块与入口层。
var NormalizeDomain = projectdto.NormalizeDomain

// SiteReader 是工程作用域内的站点精简读口（不提供全实例枚举）。
type SiteReader interface {
	GetSite(ctx context.Context, projectID, siteID string) (*SiteResp, error)
	GetDefaultSite(ctx context.Context, projectID string) (*SiteResp, error)
	ListSites(ctx context.Context, projectID string) ([]SiteResp, error)
	ListSiteDomains(ctx context.Context, projectID, siteID string) ([]SiteDomainResp, error)
}

type ActiveSiteDirectory interface {
	ActiveSiteNames(projectIDs []string) []ActiveSiteName
}

// HostResolver 是访客入口无锁域名解析端口（仅解析已启用、已验证且未被撤销屏障封禁的域名）。
type HostResolver interface {
	ResolveHost(rawHost string) (HostBinding, bool)
}
