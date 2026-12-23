package pubdto

import (
	pubenums "go_wp/internal/module/publication/enums"
	"go_wp/pkg/utils"
)

type RouteResp struct {
	ProjectID string  `json:"projectId"`
	Path      string  `json:"path"`
	PageID    *string `json:"pageId,omitempty"`

	PresentationID *string        `json:"presentationId,omitempty"`
	RouteKind      string         `json:"routeKind"`
	ArtifactID     *string        `json:"artifactId,omitempty"`
	UpdatedAt      utils.JSONTime `json:"updatedAt"`
}

type RouteOwnerResp struct {
	ProjectID      string
	SiteID         string
	Path           string
	RouteKind      string
	PageID         *string
	PresentationID *string
	ArtifactID     *string
}

const (
	ReceiptActionSwitchActive = pubenums.ReceiptActionSwitchActive

	ReceiptActionUpdateURL = pubenums.ReceiptActionUpdateURL

	ReceiptActionRollback = pubenums.ReceiptActionRollback

	ReceiptActionDeactivate = pubenums.ReceiptActionDeactivate

	ReceiptActionWithdrawTarget = pubenums.ReceiptActionWithdrawTarget

	ReceiptActionRetireLocales = pubenums.ReceiptActionRetireLocales
)

const (
	ReceiptSourcePage = pubenums.ReceiptSourcePage

	ReceiptSourcePresentation = pubenums.ReceiptSourcePresentation

	ReceiptSourceProject = pubenums.ReceiptSourceProject
)

type PendingReceiptResp struct {
	BatchID   string `json:"batchId,omitempty"`
	BatchSize int    `json:"batchSize,omitempty"`

	ID         string `json:"id"`
	SourceType string `json:"sourceType"`
	SourceID   string `json:"sourceId"`
	ProjectID  string `json:"projectId"`
	SiteID     string `json:"siteId,omitempty"`
	Path       string `json:"path"`
	Lang       string `json:"lang"`

	EntityType     string `json:"entityType,omitempty"`
	EntityID       string `json:"entityId,omitempty"`
	TargetRevision int64  `json:"targetRevision,omitempty"`

	FromArtifactID string `json:"fromArtifactId"`
	ToArtifactID   string `json:"toArtifactId"`
	Action         string `json:"action"`

	OldPath  string `json:"oldPath"`
	Redirect bool   `json:"redirect"`

	CapturedInputVersion int64 `json:"capturedInputVersion"`

	OldPaths []string `json:"oldPaths,omitempty"`

	SuccessfulReceipts map[string]string `json:"successfulReceipts,omitempty"`

	FromReceiptID string `json:"fromReceiptId"`

	Owner ReceiptOwner `json:"owner"`

	PathArtifacts map[string]ReceiptPathIdentity `json:"pathArtifacts,omitempty"`

	BusinessCommitted bool   `json:"businessCommitted"`
	CreatedAt         string `json:"createdAt"`
}

// ActiveRoute 是激活路由的实体归属事实。
// 构建期用它冻结全站路由表：语言切换器、菜单本地化与跨实体路径引用共用同一份事实。
type ActiveRoute struct {
	SiteID         string `json:"siteId,omitempty"`
	Path           string `json:"path"`
	PageID         string `json:"pageId,omitempty"`
	PresentationID string `json:"presentationId,omitempty"`
}
