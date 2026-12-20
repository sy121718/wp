package pageservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	publish "go_wp/pkg/publish"
	"strings"
	"time"

	"gorm.io/gorm"

	mediacontract "go_wp/internal/module/media/contract"
	pagemodel "go_wp/internal/module/page/model"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/logger"
)

// 页面下线：删除撤链、旧路径归属复核与回执数据解析。
func (s *Service) deleteWithDeactivation(ctx context.Context, page *pagemodel.PageEntity, in *deactivationIntent) error {

	if s.media != nil {
		if _, rerr := s.media.SyncReferences(ctx, &mediacontract.SyncRefsInput{
			RefKind:  "page",
			RefID:    in.PageID,
			RefTitle: page.DraftPath,
		}); rerr != nil {
			return rerr
		}
	}

	callbackCompleted := false
	txErr := s.model.TransactionScoped(ctx, in.ProjectID, func(tx *gorm.DB) error {

		if aerr := s.model.LockPageEntityAdvisoryTx(ctx, tx, in.PageID); aerr != nil {
			return aerr
		}

		if _, lerr := s.model.LockPageForActivationTx(ctx, tx, in.ProjectID, in.PageID); lerr != nil {
			return lerr
		}

		current, cerr := s.routes.ListActivePaths(ctx, &pubcontract.ListActivePathsReq{
			ProjectID: in.ProjectID, PageID: in.PageID,
		})
		if cerr != nil {
			return cerr
		}
		if uerr := deactivationPathsUnchanged(in.Paths, current); uerr != nil {
			return uerr
		}
		if rerr := s.routes.DeleteRoutesByPageTx(ctx, tx, &pubcontract.DeleteRoutesReq{
			ProjectID: in.ProjectID, PageID: in.PageID,
		}); rerr != nil {
			return rerr
		}
		if serr := s.model.SoftDeleteTx(ctx, tx, in.ProjectID, in.PageID, time.Now().UTC()); serr != nil {
			return serr
		}
		if merr := s.markDeactivationCommitted(ctx, tx, in); merr != nil {
			return merr
		}
		callbackCompleted = true
		return nil
	})
	if txErr != nil && !callbackCompleted {

		s.abortPublishReceipt(ctx, in.ReceiptID, "删除业务事务未提交，链接保持原样")
		logger.Scene("publication").With("pageId", in.PageID).Error(txErr, "页面删除失败（业务事务未提交）")
		return mapPersistenceError(txErr)
	}
	if txErr != nil {

		s.keepPublishReceiptPending(in.ReceiptID, "删除业务事务提交结果不明")
		logger.Scene("publication").With("pageId", in.PageID).Error(txErr, "页面删除提交结果不明（回执保持 pending 交收敛重判）")
		return mapPersistenceError(txErr)
	}
	if !callbackCompleted {

		s.abortPublishReceipt(ctx, in.ReceiptID, "删除业务事务未置提交标记")
		return nil
	}
	if werr := s.withdrawDeactivatedLinksForSite(ctx, in.ProjectID, page.SiteID, in.PageID, in.ReceiptID); werr != nil {
		s.keepPublishReceiptPending(in.ReceiptID, "删除已提交，撤链失败")
		logger.Scene("publication").With("pageId", in.PageID).
			Error(werr, "删除已提交但撤链失败（回执保持 pending 交收敛重放）")
		return nil
	}
	if cerr := s.completePublishReceipt(ctx, in.ReceiptID); cerr != nil {
		s.NotifyPendingReceipt()
		return nil
	}
	return nil
}

// deactivationSiteIDFromData 从回执 JSONB 中读取登记时持久化的不可变 SiteID。
func deactivationSiteIDFromData(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var probe struct {
		SiteID string `json:"siteId"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return ""
	}
	return strings.TrimSpace(probe.SiteID)
}

// routeOwnerForSite 优先按不可变 (site_id, path) 查询归属，避免同工程多站共用 path 时猜错站点。
func (s *Service) routeOwnerForSite(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (*pubcontract.RouteOwnerResp, error) {
	if s.routes == nil {
		return nil, nil
	}
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, fmt.Errorf("%w: 缺少 siteId，无法校验路径 %s 的站点归属", errOldPathTaken, path)
	}
	if rs, ok := s.routes.(interface {
		RouteOwnerForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (*pubcontract.RouteOwnerResp, error)
	}); ok && rs != nil {
		return rs.RouteOwnerForSiteTx(ctx, tx, projectID, sid, path)
	}
	return nil, fmt.Errorf("%w: 路由契约不支持按站点查询归属", errOldPathTaken)
}

// withdrawDeactivatedLinks 严格使用回执记录中持久化的 SiteID 解析站点发布空间；缺失归属时拒绝物理撤链，绝不回落统一根。
func (s *Service) withdrawDeactivatedLinks(ctx context.Context, projectID, pageID, receiptID string) error {
	return s.withdrawDeactivatedLinksForSite(ctx, projectID, "", pageID, receiptID)
}

func (s *Service) withdrawDeactivatedLinksForSite(ctx context.Context, projectID, siteID, pageID, receiptID string) error {
	if s == nil || s.routes == nil {
		return fmt.Errorf("%w: 缺少访问面或回执端口，无法复核归属", errOldPathTaken)
	}
	return s.withdrawDeactivatedLinksWithSite(ctx, projectID, pageID, receiptID, strings.TrimSpace(siteID))
}

func (s *Service) withdrawDeactivatedLinksWithSite(ctx context.Context, projectID, pageID, receiptID, hintedSiteID string) error {
	return s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {

		if aerr := s.model.LockPageEntityAdvisoryTx(ctx, tx, pageID); aerr != nil {
			return aerr
		}

		row, lerr := s.routes.LoadDeactivationReceiptTx(ctx, tx, pageReceiptOwner(pageID), projectID, receiptID)
		if lerr != nil {
			return lerr
		}
		if row.ReceiptState != "pending" {
			return nil
		}
		if !deactivationBusinessCommittedFromData(row.ReceiptData) {
			return fmt.Errorf("%w: 下线意图的业务变更尚未提交", errOldPathTaken)
		}
		siteID := deactivationSiteIDFromData(row.ReceiptData)
		if siteID == "" {
			siteID = strings.TrimSpace(hintedSiteID)
		} else if hintedSiteID != "" && siteID != hintedSiteID {
			return fmt.Errorf("%w: 回执站点 %s 与调用方站点 %s 不一致", errOldPathTaken, siteID, hintedSiteID)
		}
		if siteID == "" {
			return fmt.Errorf("%w: 下线回执 %s 缺少 siteId，拒绝操作物理访问面", errOldPathTaken, receiptID)
		}
		pub, perr := s.publicationForSite(siteID)
		if perr != nil {
			return fmt.Errorf("%w: 解析站点发布空间失败: %v", errOldPathTaken, perr)
		}
		paths := normalizeOldPaths(deactivationOldPathsFromData(row.ReceiptData))
		if len(paths) == 0 {
			return fmt.Errorf("%w: 回执缺少路径事实，无法复核归属", errOldPathTaken)
		}
		rows := deactivationPathArtifactsFromData(row.ReceiptData)
		lockPaths := make([]string, len(paths))
		for i, p := range paths {
			lockPaths[i] = siteID + ":" + p
		}
		return s.withPaths(lockPaths, func() error {
			for _, p := range paths {
				if strings.TrimSpace(p) == "" {
					continue
				}
				identity, ok := rows[p]
				if !ok || identity.Locator == "" && identity.ArtifactID == "" && identity.ReceiptID == "" {
					return fmt.Errorf("%w: 路径 %s 缺少登记时的归属身份", errOldPathTaken, p)
				}
				if oerr := s.verifyDeactivatedPathOwnerWithPub(ctx, tx, projectID, siteID, pageID, p, identity, pub); oerr != nil {
					return oerr
				}
				if derr := pub.Deactivate(p); derr != nil {
					return fmt.Errorf("撤掉访问路径 %s 失败: %w", p, derr)
				}
			}
			return nil
		})
	})
}

func (s *Service) verifyDeactivatedPathOwnerWithPub(ctx context.Context, tx *gorm.DB, projectID, siteID, pageID, path string,
	registered pubcontract.ReceiptPathIdentity, pub publish.PublicationStore) error {
	if s.routes != nil {
		owner, oerr := s.routeOwnerForSite(ctx, tx, projectID, siteID, path)
		if oerr != nil && !errors.Is(oerr, gorm.ErrRecordNotFound) {
			return oerr
		}
		if oerr == nil && owner != nil {
			if owner.ProjectID != projectID || owner.SiteID != siteID {
				return fmt.Errorf("%w: 路径 %s 已属于其它工程或站点", errOldPathTaken, path)
			}
			if owner.PageID == nil || *owner.PageID != pageID {
				return fmt.Errorf("%w: 路径 %s 的路由占用已转给其它实体", errOldPathTaken, path)
			}
		}
	}
	if pub == nil {
		return fmt.Errorf("%w: 缺少访问面存储，无法复核路径 %s 的链接身份", errOldPathTaken, path)
	}
	if strings.TrimSpace(registered.Locator) == "" {
		return fmt.Errorf("%w: 路径 %s 缺少登记时的访问面定位器，无法复核归属", errOldPathTaken, path)
	}
	st, ierr := pub.Inspect(path)
	if ierr != nil {
		return ierr
	}
	if st == nil || st.Kind == publish.PublicationNone || st.Locator == nil {
		return nil
	}
	if current := strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key); current != registered.Locator {
		return fmt.Errorf("%w: 路径 %s 的访问面链接已指向别的产物", errOldPathTaken, path)
	}
	return nil
}

// withdrawProjectDeactivatedLinks 严格使用回执记录中持久化的 SiteID 解析站点发布空间；缺失归属时拒绝物理撤链，绝不回落统一根。
func (s *Service) withdrawProjectDeactivatedLinks(ctx context.Context, projectID, receiptID string) error {
	if s == nil || s.routes == nil {
		return fmt.Errorf("%w: 缺少访问面或回执端口，无法复核归属", errOldPathTaken)
	}
	return s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		if aerr := s.model.LockProjectEntityAdvisoryTx(ctx, tx, projectID); aerr != nil {
			return aerr
		}
		row, lerr := s.routes.LoadDeactivationReceiptTx(ctx, tx, projectReceiptOwner(projectID), projectID, receiptID)
		if lerr != nil {
			return lerr
		}
		if row.ReceiptState != "pending" {
			return nil
		}
		if !deactivationBusinessCommittedFromData(row.ReceiptData) {
			return fmt.Errorf("%w: 下线意图的业务变更尚未提交", errOldPathTaken)
		}
		siteID := deactivationSiteIDFromData(row.ReceiptData)
		if siteID == "" {
			return fmt.Errorf("%w: 项目级下线回执 %s 缺少 siteId，拒绝操作物理访问面", errOldPathTaken, receiptID)
		}
		paths := normalizeOldPaths(deactivationOldPathsFromData(row.ReceiptData))
		if len(paths) == 0 {
			return fmt.Errorf("%w: 回执缺少路径事实，无法复核归属", errOldPathTaken)
		}
		rows := deactivationPathArtifactsFromData(row.ReceiptData)
		lockPaths := make([]string, len(paths))
		for i, p := range paths {
			lockPaths[i] = siteID + ":" + p
		}
		return s.withPaths(lockPaths, func() error {
			for _, p := range paths {
				if strings.TrimSpace(p) == "" {
					continue
				}
				identity, ok := rows[p]
				if !ok || identity.Locator == "" && identity.ArtifactID == "" && identity.ReceiptID == "" {
					return fmt.Errorf("%w: 路径 %s 缺少登记时的归属身份", errOldPathTaken, p)
				}
				pub, oerr := s.verifyProjectRedirectOwnerWithPub(ctx, tx, projectID, siteID, p, identity)
				if oerr != nil {
					return oerr
				}
				if derr := pub.Deactivate(p); derr != nil {
					return fmt.Errorf("撤掉访问路径 %s 失败: %w", p, derr)
				}
			}
			return nil
		})
	})
}

const publisherRouteKindRedirect = pagemodel.RouteKindRedirect

const publisherRouteKindReserved = "reserved"

func (s *Service) verifyProjectRedirectOwner(ctx context.Context, tx *gorm.DB, projectID, siteID, path string,
	registered pubcontract.ReceiptPathIdentity) error {
	_, err := s.verifyProjectRedirectOwnerWithPub(ctx, tx, projectID, siteID, path, registered)
	return err
}

func (s *Service) verifyProjectRedirectOwnerWithPub(ctx context.Context, tx *gorm.DB, projectID, siteID, path string,
	registered pubcontract.ReceiptPathIdentity) (publish.PublicationStore, error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, fmt.Errorf("%w: 缺少 siteId，无法校验重定向路径 %s 的站点归属", errOldPathTaken, path)
	}
	if s.routes != nil {
		owner, oerr := s.routeOwnerForSite(ctx, tx, projectID, sid, path)
		if oerr != nil && !errors.Is(oerr, gorm.ErrRecordNotFound) {
			return nil, oerr
		}
		if oerr == nil && owner != nil {
			if (strings.TrimSpace(owner.ProjectID) != "" && owner.ProjectID != projectID) || owner.SiteID != sid {
				return nil, fmt.Errorf("%w: 路径 %s 已属于其它工程或站点", errOldPathTaken, path)
			}
			if owner.RouteKind != "" && owner.RouteKind != publisherRouteKindRedirect {
				return nil, fmt.Errorf("%w: 路径 %s 已被其它实体作为 %s 占用", errOldPathTaken, path, owner.RouteKind)
			}
		}
	}
	pub, perr := s.publicationForSite(sid)
	if perr != nil {
		return nil, fmt.Errorf("%w: 解析站点发布空间失败: %v", errOldPathTaken, perr)
	}
	if strings.TrimSpace(registered.Locator) == "" {
		return nil, fmt.Errorf("%w: 路径 %s 缺少登记时的访问面定位器，无法复核归属", errOldPathTaken, path)
	}
	st, ierr := pub.Inspect(path)
	if ierr != nil {
		return nil, ierr
	}
	if st == nil || st.Kind == publish.PublicationNone || st.Locator == nil {
		return pub, nil
	}
	if st.Kind != publish.PublicationRedirect {
		return nil, fmt.Errorf("%w: 路径 %s 的访问面已被改成 %s", errOldPathTaken, path, st.Kind)
	}

	if current := strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key); current != registered.Locator {
		return nil, fmt.Errorf("%w: 路径 %s 的访问面链接已指向别的产物", errOldPathTaken, path)
	}
	return pub, nil
}

func deactivationPathArtifactsFromData(raw []byte) map[string]pubcontract.ReceiptPathIdentity {
	if len(raw) == 0 {
		return nil
	}
	var probe struct {
		PathArtifacts map[string]pubcontract.ReceiptPathIdentity `json:"pathArtifacts"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil
	}
	return probe.PathArtifacts
}

func DeactivationBusinessCommittedFromData(raw []byte) bool {
	return deactivationBusinessCommittedFromData(raw)
}

func DeactivationPathArtifactsFromData(raw []byte) map[string]pubcontract.ReceiptPathIdentity {
	return deactivationPathArtifactsFromData(raw)
}

func deactivationBusinessCommittedFromData(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	var probe struct {
		BusinessCommitted bool `json:"businessCommitted"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return false
	}
	return probe.BusinessCommitted
}

func deactivationOldPathsFromData(raw []byte) []string {
	if len(raw) == 0 {
		return nil
	}
	var probe struct {
		OldPaths []string `json:"oldPaths"`
		OldPath  string   `json:"oldPath"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil
	}
	if len(probe.OldPaths) == 0 && strings.TrimSpace(probe.OldPath) != "" {
		return []string{probe.OldPath}
	}
	return probe.OldPaths
}
