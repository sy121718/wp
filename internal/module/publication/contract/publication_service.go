package pubcontract

import (
	"context"
	"time"

	pubdto "go_wp/internal/module/publication/dto"
	pubmodel "go_wp/internal/module/publication/model"

	"gorm.io/gorm"
)

const (
	ReceiptActionSwitchActive = pubdto.ReceiptActionSwitchActive
	ReceiptActionUpdateURL    = pubdto.ReceiptActionUpdateURL
	ReceiptActionRollback     = pubdto.ReceiptActionRollback

	ReceiptActionDeactivate     = pubdto.ReceiptActionDeactivate
	ReceiptActionWithdrawTarget = pubdto.ReceiptActionWithdrawTarget
	ReceiptActionRetireLocales  = pubdto.ReceiptActionRetireLocales

	ReceiptSourcePage         = pubdto.ReceiptSourcePage
	ReceiptSourcePresentation = pubdto.ReceiptSourcePresentation

	ReceiptSourceProject = pubdto.ReceiptSourceProject
)

type (
	ActivateReq                      = pubdto.ActivateReq
	DeactivateReq                    = pubdto.DeactivateReq
	RedirectReq                      = pubdto.RedirectReq
	RenameReservedReq                = pubdto.RenameReservedReq
	ReserveReq                       = pubdto.ReserveReq
	DeleteRoutesReq                  = pubdto.DeleteRoutesReq
	DeleteRoutesByPresentationReq    = pubdto.DeleteRoutesByPresentationReq
	ListActivePathsByPresentationReq = pubdto.ListActivePathsByPresentationReq
	ListActivePathsReq               = pubdto.ListActivePathsReq
	ListRedirectPathsReq             = pubdto.ListRedirectPathsReq
	IsOccupiedReq                    = pubdto.IsOccupiedReq
	RouteResp                        = pubdto.RouteResp

	// ActiveRoute 是激活路由行的只读视图事实，供构建期冻结路由快照。
	ActiveRoute = pubdto.ActiveRoute

	BeginPublishReceiptReq = pubdto.BeginPublishReceiptReq
	ReceiptPathIdentity    = pubdto.ReceiptPathIdentity

	ReceiptOwner       = pubdto.ReceiptOwner
	PendingReceiptResp = pubdto.PendingReceiptResp
	ReceiptsQueryReq   = pubdto.ReceiptsQueryReq

	RouteOwnerResp = pubdto.RouteOwnerResp
)

type ReceiptAttemptVerdict = pubdto.ReceiptAttemptVerdict

const (
	ReceiptAttemptNoEvidence ReceiptAttemptVerdict = pubdto.ReceiptAttemptNoEvidence
	ReceiptAttemptInProgress ReceiptAttemptVerdict = pubdto.ReceiptAttemptInProgress
	ReceiptAttemptSucceeded  ReceiptAttemptVerdict = pubdto.ReceiptAttemptSucceeded
	ReceiptAttemptFailed     ReceiptAttemptVerdict = pubdto.ReceiptAttemptFailed
)

type PublicationService interface {
	Activate(ctx context.Context, req *pubdto.ActivateReq) (res *pubdto.RouteResp, err error)

	Deactivate(ctx context.Context, req *pubdto.DeactivateReq) (err error)

	Redirect(ctx context.Context, req *pubdto.RedirectReq) (res *pubdto.RouteResp, err error)

	RollbackReceipts(ctx context.Context) (count int64, err error)

	BeginPublishReceipt(ctx context.Context, req *pubdto.BeginPublishReceiptReq) (receiptID string, err error)

	// BeginPublishReceiptTx 与业务变更同事务登记，提交后恢复任务才能看见。
	BeginPublishReceiptTx(ctx context.Context, tx *gorm.DB, req *pubdto.BeginPublishReceiptReq) (string, error)

	LockReceiptBatchTx(ctx context.Context, tx *gorm.DB, batchID string) ([]pubdto.PendingReceiptResp, error)

	FinishReceiptBatchTx(ctx context.Context, tx *gorm.DB, batchID string, size int, replaced []string) error

	CompletePublishReceipt(ctx context.Context, receiptID string) (err error)

	AbortPublishReceipt(ctx context.Context, receiptID string) (err error)

	// 实例回滚在持有实例锁的事务内核对回执，未命中时不得切换访问面。
	LockRollbackReceiptTx(ctx context.Context, tx *gorm.DB, instanceID, receiptID string) (*pubdto.PendingReceiptResp, error)
	AbortRollbackReceiptTx(ctx context.Context, tx *gorm.DB, instanceID, receiptID string) error

	ListPendingReceipts(ctx context.Context) (list []pubdto.PendingReceiptResp, err error)

	ClaimPendingReceipts(ctx context.Context, req *pubdto.ReceiptsQueryReq) (list []pubdto.PendingReceiptResp, err error)

	CountPendingReceipts(ctx context.Context, req *pubdto.ReceiptsQueryReq) (n int64, err error)

	RenameReserved(ctx context.Context, req *pubdto.RenameReservedReq) (err error)

	ReservePath(ctx context.Context, req *pubdto.ReserveReq) (err error)

	RefreshSiteFiles(ctx context.Context, projectID, baseURL, dir string, langs []string, defaultLang, siteLangMode, sitemapMode, notFoundHTML string) (err error)

	DeleteRoutesByPage(ctx context.Context, req *pubdto.DeleteRoutesReq) (err error)

	ListActivePathsByPresentation(ctx context.Context, req *pubdto.ListActivePathsByPresentationReq) (paths []string, err error)
	ListActivePathsByPresentationTx(ctx context.Context, tx *gorm.DB, req *pubdto.ListActivePathsByPresentationReq) ([]string, error)

	DeleteRoutesByPresentation(ctx context.Context, req *pubdto.DeleteRoutesByPresentationReq) (err error)

	ListActivePaths(ctx context.Context, req *pubdto.ListActivePathsReq) (paths []string, err error)

	ListRedirectPathsTx(ctx context.Context, tx *gorm.DB, req *pubdto.ListRedirectPathsReq) (paths []string, err error)

	// ListActiveRoutes 返回本工程全部激活路由及其实体归属，供构建期冻结全站路由表。
	ListActiveRoutes(ctx context.Context, projectID string) ([]pubdto.ActiveRoute, error)

	// ListActiveRoutesBySite 按站点返回激活路由及其实体归属，避免同工程多站点同路径串站。
	ListActiveRoutesBySite(ctx context.Context, projectID, siteID string) ([]pubdto.ActiveRoute, error)

	// ListRedirectPaths 返回本工程当前处于重定向的路径集合（跨批查环用）。
	ListRedirectPaths(ctx context.Context, projectID string) ([]string, error)

	// ListActivePathsByPageTx 在调用方事务内（锁内）重读页面持有的访问路径集合。
	// 删除/下线必须用它复核登记意图时的路径事实，不能退回事务外版本。
	ListActivePathsByPageTx(ctx context.Context, tx *gorm.DB, req *pubdto.ListActivePathsReq) (paths []string, err error)

	// ListActivePathsByPagesTx 在调用方事务内一次读取多页面持有的访问路径集合（pageID -> []path）。
	ListActivePathsByPagesTx(ctx context.Context, tx *gorm.DB, projectID string, pageIDs []string) (byPage map[string][]string, err error)

	IsPathOccupied(ctx context.Context, req *pubdto.IsOccupiedReq) (occupied bool, err error)

	ListReferencedArtifactIDs(ctx context.Context, projectIDs []string) (ids []string, err error)

	ActivateTx(ctx context.Context, tx *gorm.DB, req *pubdto.ActivateReq) (res *pubdto.RouteResp, err error)
	DeactivateTx(ctx context.Context, tx *gorm.DB, req *pubdto.DeactivateReq) (err error)
	DeactivateBatchTx(ctx context.Context, tx *gorm.DB, projectID string, paths []string, pageID, presentationID string) (err error)
	RedirectTx(ctx context.Context, tx *gorm.DB, req *pubdto.RedirectReq) (res *pubdto.RouteResp, err error)
	RenameReservedTx(ctx context.Context, tx *gorm.DB, req *pubdto.RenameReservedReq) (err error)
	ReservePathTx(ctx context.Context, tx *gorm.DB, req *pubdto.ReserveReq) (err error)
	ReservePathsTx(ctx context.Context, tx *gorm.DB, projectID, siteID, pageID string, paths []string) (err error)
	DeleteRoutesByPageTx(ctx context.Context, tx *gorm.DB, req *pubdto.DeleteRoutesReq) (err error)

	DeleteRoutesByPresentationTx(ctx context.Context, tx *gorm.DB, req *pubdto.DeleteRoutesByPresentationReq) (err error)

	ReceiptAttemptVerdictTx(ctx context.Context, tx *gorm.DB, links map[string]string,
		ownedLangs map[string]string) (pubdto.ReceiptAttemptVerdict, error)

	RouteOwnerTx(ctx context.Context, tx *gorm.DB, projectID, path string) (*pubdto.RouteOwnerResp, error)
	RouteOwnerForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (*pubdto.RouteOwnerResp, error)
	RouteOwnersTx(ctx context.Context, tx *gorm.DB, projectID string, paths []string) (map[string]*pubdto.RouteOwnerResp, error)
	RouteOwnersForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, paths []string) (map[string]*pubdto.RouteOwnerResp, error)

	MarkDeactivationCommittedTx(ctx context.Context, tx *gorm.DB, owner pubdto.ReceiptOwner,
		projectID, receiptID string, pathArtifacts map[string]pubdto.ReceiptPathIdentity) error

	LoadDeactivationReceiptTx(ctx context.Context, tx *gorm.DB, owner pubdto.ReceiptOwner,
		projectID, receiptID string) (*pubmodel.ReceiptEntity, error)
}

type PageCommitReader interface {
	PageCommits(ctx context.Context, project, site string, at time.Time, id int64) ([]pubmodel.PageCommit, error)
}
