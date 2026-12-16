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
	"go_wp/pkg/builder"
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
	if werr := s.withdrawDeactivatedLinks(ctx, in.ProjectID, in.PageID, in.ReceiptID); werr != nil {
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

func (s *Service) withdrawDeactivatedLinks(ctx context.Context, projectID, pageID, receiptID string) error {
	if s == nil || s.publication == nil || s.routes == nil {

		return fmt.Errorf("%w: 缺少访问面或回执端口，无法复核归属", errOldPathTaken)
	}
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
		paths := normalizeOldPaths(deactivationOldPathsFromData(row.ReceiptData))
		if len(paths) == 0 {

			return fmt.Errorf("%w: 回执缺少路径事实，无法复核归属", errOldPathTaken)
		}
		rows := deactivationPathArtifactsFromData(row.ReceiptData)
		return s.withPaths(paths, func() error {
			for _, p := range paths {
				if strings.TrimSpace(p) == "" {
					continue
				}
				identity, ok := rows[p]
				if !ok || identity.Locator == "" && identity.ArtifactID == "" && identity.ReceiptID == "" {

					return fmt.Errorf("%w: 路径 %s 缺少登记时的归属身份", errOldPathTaken, p)
				}
				if oerr := s.verifyDeactivatedPathOwner(ctx, tx, projectID, pageID, p, identity); oerr != nil {
					return oerr
				}
				if derr := s.publication.Deactivate(p); derr != nil {
					return fmt.Errorf("撤掉访问路径 %s 失败: %w", p, derr)
				}
			}
			return nil
		})
	})
}

func (s *Service) verifyDeactivatedPathOwner(ctx context.Context, tx *gorm.DB, projectID, pageID, path string,
	registered pubcontract.ReceiptPathIdentity) error {
	if s.routes != nil {
		owner, oerr := s.routes.RouteOwnerTx(ctx, tx, projectID, path)
		if oerr != nil && !errors.Is(oerr, gorm.ErrRecordNotFound) {
			return oerr
		}
		if oerr == nil && owner != nil {
			if owner.ProjectID != projectID {
				return fmt.Errorf("%w: 路径 %s 已属于其它工程", errOldPathTaken, path)
			}
			if owner.PageID == nil || *owner.PageID != pageID {
				return fmt.Errorf("%w: 路径 %s 的路由占用已转给其它实体", errOldPathTaken, path)
			}
		}
	}
	if s.publication == nil {
		return fmt.Errorf("%w: 缺少访问面存储，无法复核路径 %s 的链接身份", errOldPathTaken, path)
	}
	if strings.TrimSpace(registered.Locator) == "" {

		return fmt.Errorf("%w: 路径 %s 缺少登记时的访问面定位器，无法复核归属", errOldPathTaken, path)
	}
	st, ierr := s.publication.Inspect(path)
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

func (s *Service) withdrawProjectDeactivatedLinks(ctx context.Context, projectID, receiptID string) error {
	if s == nil || s.publication == nil || s.routes == nil {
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
		paths := normalizeOldPaths(deactivationOldPathsFromData(row.ReceiptData))
		if len(paths) == 0 {
			return fmt.Errorf("%w: 回执缺少路径事实，无法复核归属", errOldPathTaken)
		}
		rows := deactivationPathArtifactsFromData(row.ReceiptData)
		return s.withPaths(paths, func() error {
			for _, p := range paths {
				if strings.TrimSpace(p) == "" {
					continue
				}
				identity, ok := rows[p]
				if !ok || identity.Locator == "" && identity.ArtifactID == "" && identity.ReceiptID == "" {
					return fmt.Errorf("%w: 路径 %s 缺少登记时的归属身份", errOldPathTaken, p)
				}
				if oerr := s.verifyProjectRedirectOwner(ctx, tx, projectID, p, identity); oerr != nil {
					return oerr
				}
				if derr := s.publication.Deactivate(p); derr != nil {
					return fmt.Errorf("撤掉访问路径 %s 失败: %w", p, derr)
				}
			}
			return nil
		})
	})
}

const publisherRouteKindRedirect = pagemodel.RouteKindRedirect

const publisherRouteKindReserved = "reserved"

func (s *Service) verifyProjectRedirectOwner(ctx context.Context, tx *gorm.DB, projectID, path string,
	registered pubcontract.ReceiptPathIdentity) error {
	if s.routes != nil {
		owner, oerr := s.routes.RouteOwnerTx(ctx, tx, projectID, path)
		if oerr != nil && !errors.Is(oerr, gorm.ErrRecordNotFound) {
			return oerr
		}
		if oerr == nil && owner != nil {
			if strings.TrimSpace(owner.ProjectID) != "" && owner.ProjectID != projectID {
				return fmt.Errorf("%w: 路径 %s 已属于其它工程", errOldPathTaken, path)
			}
			if owner.RouteKind != "" && owner.RouteKind != publisherRouteKindRedirect {
				return fmt.Errorf("%w: 路径 %s 已被其它实体作为 %s 占用", errOldPathTaken, path, owner.RouteKind)
			}
		}
	}
	if s.publication == nil {
		return fmt.Errorf("%w: 缺少访问面存储，无法复核路径 %s 的链接身份", errOldPathTaken, path)
	}
	if strings.TrimSpace(registered.Locator) == "" {
		return fmt.Errorf("%w: 路径 %s 缺少登记时的访问面定位器，无法复核归属", errOldPathTaken, path)
	}
	st, ierr := s.publication.Inspect(path)
	if ierr != nil {
		return ierr
	}
	if st == nil || st.Kind == publish.PublicationNone || st.Locator == nil {
		return nil
	}
	if st.Kind != publish.PublicationRedirect {
		return fmt.Errorf("%w: 路径 %s 的访问面已被改成 %s", errOldPathTaken, path, st.Kind)
	}

	if current := strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key); current != registered.Locator {
		return fmt.Errorf("%w: 路径 %s 的访问面链接已指向别的产物", errOldPathTaken, path)
	}
	return nil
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

// diagnosticsOf 把构建器的降级诊断转成发布内核的中立事实。
func diagnosticsOf(items []builder.Degrade) []publish.Diagnostic {
	if len(items) == 0 {
		return nil
	}
	out := make([]publish.Diagnostic, 0, len(items))
	for _, d := range items {
		out = append(out, publish.Diagnostic{
			Slot: d.Slot, NodeID: d.NodeID, NodeType: d.NodeType,
			Kind: string(d.Kind), RefID: d.RefID, Reason: d.Reason,
		})
	}
	return out
}
