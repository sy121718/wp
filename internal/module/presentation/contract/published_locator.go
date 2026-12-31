package presentationcontract

import (
	"context"
	presentationdto "go_wp/internal/module/presentation/dto"
)

// MaxPublicationTargets 限制单次文件核验量，超限请求整体拒绝。
const MaxPublicationTargets = 128

type PublicationTarget struct {
	SiteID, Lang string
}

const (
	PublicationActive   = "active"
	PublicationGuarded  = "guarded"
	PublicationStale    = "stale"
	PublicationMissing  = "missing"
	PublicationMismatch = "mismatch"
	PublicationUnknown  = "unknown"
)

type PublicationCheck struct {
	SiteID, Lang string
	// Path 仅在发布记录与实际激活产物核验一致时给出。
	Path, State string
}

type PublishedInstanceLocator interface {
	PublishedInstancePath(ctx context.Context, projectID, instanceID, lang string) (string, error)
}

type PublishedEntityLocator interface {
	// PublishedSiteEntityPaths 面向站点构建，仅返回指定语言的有效详情地址。
	PublishedSiteEntityPaths(ctx context.Context, projectID, siteID, entityType, lang string, entityIDs []string) (map[string]string, error)
	PublishedEntityPaths(ctx context.Context, projectID, entityType, lang string, entityIDs []string) (map[string]string, error)
}

type PublishedEntityIndex interface {
	// PublishedEntityIndex 的 siteID 为空时供后台按工程汇总，访客必须传可信站点。
	PublishedEntityIndex(ctx context.Context, projectID, siteID, entityType, lang string) (map[string]string, error)
}

type ArchiveStateReader interface {
	ArchiveStates(ctx context.Context, projectID, siteID, entityType string, entityIDs []string) (map[string]presentationdto.ArchiveState, error)
}
