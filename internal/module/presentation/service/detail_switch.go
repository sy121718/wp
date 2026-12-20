package presentationservice

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"gorm.io/gorm"

	presentationmodel "go_wp/internal/module/presentation/model"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
)

// applyDetailBatch 在同一个事务里锁定完整回执组、复核业务归属、交换目录并结案。
// 文件交换已经成功时绝不反向补偿，结案失败由下一轮按真实目标幂等确认。
func (s *Service) applyDetailBatch(ctx context.Context, batchID string) (completed, replaced int, err error) {
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		items, err := s.routes.LockReceiptBatchTx(ctx, tx, batchID)
		if err != nil || len(items) == 0 {
			// 领取页并非租约，其他执行者可能已在等待行锁期间整批结案。
			return err
		}
		projectID, action := items[0].ProjectID, items[0].Action
		if projectID == "" || (action != activateCommittedDetail && action != pubcontract.ReceiptActionDeactivate) {
			return errPublishStateMoved
		}
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		changesBySite := make(map[string][]publish.PathChange)
		var siteOrder []string
		appendChange := func(siteID string, cs ...publish.PathChange) {
			if len(cs) == 0 {
				return
			}
			sid := strings.TrimSpace(siteID)
			if _, ok := changesBySite[sid]; !ok {
				siteOrder = append(siteOrder, sid)
			}
			changesBySite[sid] = append(changesBySite[sid], cs...)
		}
		var superseded, pending []string
		// 回执按主键递增，与登记时实体 ID 的锁序相同。同一实例的各语言共用一次加锁读取。
		var sourceID, siteID string
		var ledger []presentationmodel.PublicationEntity
		var deleted bool
		for _, item := range items {
			if item.SourceType != pubcontract.ReceiptSourcePresentation || item.ProjectID != projectID || item.Action != action || item.SourceID == "" {
				return errPublishStateMoved
			}
			if action == pubcontract.ReceiptActionDeactivate {
				sid := strings.TrimSpace(item.SiteID)
				if sid == "" {
					return errPublishStateMoved
				}
				removals, err := s.detailDeactivationTx(ctx, tx, sid, item)
				if err != nil {
					return err
				}
				appendChange(sid, removals...)
				continue
			}
			if sourceID != item.SourceID {
				sourceID = item.SourceID
				siteID = ""
				locked, err := s.m.LockInstanceForActivationTx(ctx, tx, projectID, sourceID)
				deleted = errors.Is(err, gorm.ErrRecordNotFound)
				if !deleted {
					if err != nil {
						return err
					}
					if locked != nil {
						siteID = locked.SiteID
					}
					ledger, err = s.m.ListPublicationsTx(tx, sourceID)
					if err != nil {
						return err
					}
				}
			}
			if deleted {
				superseded = append(superseded, item.ID)
				continue
			}
			p := publicationForLang(ledger, item.Lang)
			if p == nil || derefString(p.ReceiptID) == "" {
				return errPublishStateMoved
			}
			if *p.ReceiptID != item.ID {
				superseded = append(superseded, item.ID)
				continue
			}
			change, err := s.detailActivationTxForSite(ctx, tx, siteID, item, p)
			if err != nil {
				return err
			}
			appendChange(siteID, change)
			if p.PathPending {
				pending = append(pending, item.ID)
			}
		}
		for _, sid := range siteOrder {
			siteChanges := changesBySite[sid]
			paths := make([]string, len(siteChanges))
			for i, change := range siteChanges {
				paths[i] = change.Path
			}
			if sid == "" {
				return errPublishStateMoved
			}
			pub, perr := publish.PublicationStoreForSpace(publish.ActiveRoot(), sid)
			if perr != nil {
				return perr
			}
			if err := s.withPaths(siteScopedPaths(sid, paths), func() error { return pub.Switch(ctx, siteChanges) }); err != nil {
				return err
			}
		}
		if len(pending) > 0 {
			if err := s.m.ConfirmPathsTx(tx, pending); err != nil {
				return err
			}
		}
		completed, replaced = len(items)-len(superseded), len(superseded)
		return s.routes.FinishReceiptBatchTx(ctx, tx, batchID, len(items), superseded)
	})
	if err != nil {
		return 0, 0, err
	}
	return completed, replaced, nil
}

// 在取得文件根锁前核实账本、路由和产物，根锁内只需再次比对已核实的入口。
func (s *Service) detailActivationTxForSite(ctx context.Context, tx *gorm.DB, siteID string, item pubcontract.PendingReceiptResp, p *presentationmodel.PublicationEntity) (publish.PathChange, error) {
	pub, perr := s.publicationForSite(siteID)
	if perr != nil {
		return publish.PathChange{}, perr
	}
	return s.detailActivationTxWithPubSite(ctx, tx, siteID, item, p, pub)
}

func (s *Service) detailActivationTxWithPubSite(ctx context.Context, tx *gorm.DB, siteID string, item pubcontract.PendingReceiptResp, p *presentationmodel.PublicationEntity, pub publish.PublicationStore) (publish.PathChange, error) {
	change := publish.PathChange{Path: item.Path, After: publish.ArtifactLocator(p.ArtifactHash)}
	if p.ActivePath != item.Path || derefString(p.ArtifactID) != item.ToArtifactID {
		return change, errPublishStateMoved
	}
	artifact, err := s.store.GetArtifact(change.After)
	if err != nil {
		return change, err
	}
	if !rollbackTargetMatches(artifact, item.ProjectID, item.SourceID, item.Lang) || artifact.CanonicalPath != item.Path || artifact.Hash != p.ArtifactHash {
		return change, errPublishStateMoved
	}
	if access := artifact.Manifest.Access; access != nil {
		guard, err := publish.ReadGuardMeta(filepath.Join(s.store.Root, change.After.Key))
		if err != nil || guard == nil || guard.Type != access.Type {
			return change, errPublishStateMoved
		}
	}
	var owner *pubcontract.RouteOwnerResp
	if strings.TrimSpace(siteID) != "" {
		owner, err = s.routes.RouteOwnerForSiteTx(ctx, tx, item.ProjectID, siteID, item.Path)
	} else {
		owner, err = s.routes.RouteOwnerTx(ctx, tx, item.ProjectID, item.Path)
	}
	if err != nil {
		return change, err
	}
	if owner == nil || owner.RouteKind != "active" || derefString(owner.PresentationID) != item.SourceID || derefString(owner.ArtifactID) != item.ToArtifactID {
		return change, errPublishStateMoved
	}
	state, err := s.inspectOwnedPathWithPub(item.ProjectID, item.SourceID, item.Path, pub)
	if err != nil {
		return change, err
	}
	if state.Kind == publish.PublicationRedirect {
		return change, errOldPathFSTargetForeign
	}
	if state.Locator != nil {
		change.Before = *state.Locator
	}
	return change, nil
}

// 删除实例后仍用同一个顾问锁串行化，只有登记时的准确目标可以撤下。
func (s *Service) detailDeactivationTx(ctx context.Context, tx *gorm.DB, siteID string, item pubcontract.PendingReceiptResp) ([]publish.PathChange, error) {
	projectID := item.ProjectID
	var changes []publish.PathChange
	if !item.BusinessCommitted || strings.TrimSpace(siteID) == "" {
		return nil, errPublishStateMoved
	}
	pub, perr := s.publicationForSite(siteID)
	if perr != nil {
		return nil, perr
	}
	if err := s.m.LockPresentationEntityAdvisoryTx(ctx, tx, item.SourceID); err != nil {
		return nil, err
	}
	if _, err := s.m.LockInstanceForActivationTx(ctx, tx, projectID, item.SourceID); !errors.Is(err, gorm.ErrRecordNotFound) {
		if err != nil {
			return nil, err
		}
		return nil, errPublishStateMoved
	}
	for _, path := range item.OldPaths {
		owner, oerr := s.routes.RouteOwnerForSiteTx(ctx, tx, projectID, siteID, path)
		if oerr != nil && !errors.Is(oerr, gorm.ErrRecordNotFound) {
			return nil, oerr
		}
		// 旧目标已撤下且同站点新实例已成功接管时，只确认事实，不改动新入口。
		if oerr == nil && owner != nil {
			if err := s.verifyReassignedDetailTx(tx, siteID, item, owner, pub); err != nil {
				return nil, err
			}
			continue
		}
		id := item.PathArtifacts[path]
		if err := s.verifyDeactivatedTargetWithPub(projectID, item.SourceID, path, id, pub); err != nil {
			return nil, err
		}
		var before publish.Locator
		if id.Locator != "" {
			before.Provider, before.Key, _ = strings.Cut(id.Locator, ":")
		}
		changes = append(changes, publish.PathChange{Path: path, Before: before})
	}
	return changes, nil
}

// 新归属必须同时有同站点路由、语言账本和实际产物证明；未知或仅有文件的占用保留待处理。
func (s *Service) verifyReassignedDetailTx(tx *gorm.DB, siteID string, item pubcontract.PendingReceiptResp, owner *pubcontract.RouteOwnerResp, pub publish.PublicationStore) error {
	id := derefString(owner.PresentationID)
	if owner.ProjectID != item.ProjectID || owner.SiteID != siteID || owner.RouteKind != "active" || id == "" || id == item.SourceID || owner.ArtifactID == nil {
		return errOldPathFSTargetForeign
	}
	st, err := s.inspectOwnedPathWithPub(item.ProjectID, id, owner.Path, pub)
	if err != nil {
		return err
	}
	if st.Kind != publish.PublicationPage || st.Locator == nil {
		return errOldPathFSTargetForeign
	}
	rows, err := s.m.ListPublicationsTx(tx, id)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ActivePath == owner.Path && derefString(row.ArtifactID) == *owner.ArtifactID && *st.Locator == publish.ArtifactLocator(row.ArtifactHash) {
			return nil
		}
	}
	return errOldPathFSTargetForeign
}
