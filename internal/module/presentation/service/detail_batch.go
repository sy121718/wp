package presentationservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
)

// 与先切换再补账的 switch_active 不同，这种回执只在整批账本提交后才可见。
const activateCommittedDetail = "activate_committed_detail"

type detailBuild struct {
	inst    *presentationmodel.InstanceEntity
	create  bool
	frozen  *publishFreeze
	results []langBuildResult
}

// PublishDetails 先编译全部不可变产物，再一次提交所有实例、路由、语言账本和待激活回执。
func (s *Service) PublishDetails(ctx context.Context, projectID, entityType string, targets []presentationcontract.DetailTarget) (resultErr error) {
	started := time.Now()
	if len(targets) == 0 || entityType == "" || projectID == "" || s.routes == nil {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	type detailKey struct {
		siteID   string
		entityID string
	}
	seenKeys := make(map[detailKey]struct{}, len(targets))
	seenEntityIDs := make(map[string]struct{}, len(targets))
	ids := make([]string, 0, len(targets))
	sortedTargets := make([]presentationcontract.DetailTarget, 0, len(targets))
	for _, target := range targets {
		siteID := strings.TrimSpace(target.SiteID)
		entityID := strings.TrimSpace(target.EntityID)
		if entityID == "" || siteID == "" || uuid.Validate(siteID) != nil {
			return presentationenums.Err(presentationenums.ErrInvalidParam)
		}
		k := detailKey{siteID: siteID, entityID: entityID}
		if _, dup := seenKeys[k]; dup {
			return presentationenums.Err(presentationenums.ErrInvalidParam)
		}
		seenKeys[k] = struct{}{}
		target.SiteID = siteID
		target.EntityID = entityID
		sortedTargets = append(sortedTargets, target)
		if _, ok := seenEntityIDs[entityID]; !ok {
			seenEntityIDs[entityID] = struct{}{}
			ids = append(ids, entityID)
		}
	}
	slices.SortFunc(sortedTargets, func(a, b presentationcontract.DetailTarget) int {
		if c := strings.Compare(a.SiteID, b.SiteID); c != 0 {
			return c
		}
		return strings.Compare(a.EntityID, b.EntityID)
	})
	rows, err := s.m.DetailInstances(ctx, projectID, entityType, ids)
	if err != nil {
		return err
	}
	existing := make(map[detailKey]*presentationmodel.InstanceEntity, len(rows))
	for _, row := range rows {
		existing[detailKey{siteID: strings.TrimSpace(row.SiteID), entityID: row.EntityID}] = row
	}
	builds := make([]detailBuild, 0, len(sortedTargets))
	// 与单篇入口共用发布历史；失败时不能把回滚掉的产物当成已发布版本。
	defer func() {
		duration := time.Since(started)
		for _, b := range builds {
			trigger := presentationmodel.PublishTriggerManual
			if b.create {
				trigger = presentationmodel.PublishTriggerCreate
			}
			s.recordPublishAttempt(ctx, b.inst, publishIntent{trigger: trigger}, b.frozen.langs, 1,
				derefString(b.inst.ActiveArtifactID), resultErr, duration)
		}
	}()
	for _, target := range sortedTargets {
		siteID := target.SiteID
		id := target.EntityID
		inst := existing[detailKey{siteID: siteID, entityID: id}]
		create := inst == nil
		if create {
			path, err := s.normalizeLogicalPath(ctx, projectID, target.DefaultPath)
			if err != nil || path == "" || target.DefaultPath == "" {
				return presentationenums.Err(presentationenums.ErrInvalidPath)
			}
			if err := s.ensureLogicalPathFreeForSite(ctx, projectID, siteID, path, ""); err != nil {
				return err
			}
			now := time.Now().UTC()
			inst = &presentationmodel.InstanceEntity{ID: uuid.NewString(), ProjectID: projectID, SiteID: siteID, EntityType: entityType, EntityID: id,
				InstanceRole: presentationmodel.InstanceRoleDetail, URLPath: path, Stale: true, CreatedAt: now, UpdatedAt: now}
		}
		frozen, err := s.freezeDetailInputs(ctx, inst, publishIntent{resolveDoc: func(ctx context.Context, row *presentationmodel.InstanceEntity) (*contenttemplatecontract.ResolvedTemplate, error) {
			tpl, err := s.resolveBoundTemplate(ctx, row, "")
			if err != nil {
				return nil, err
			}
			if create {
				row.TemplateID = tpl.TemplateID
			}
			return instanceDocumentFor(row, tpl), nil
		}})
		if err != nil {
			return publishFailedErr(err)
		}
		results, _, err := s.compileLangs(ctx, inst, frozen)
		if err != nil {
			return err
		}
		builds = append(builds, detailBuild{inst, create, frozen, results})
	}
	return s.commitDetailBatch(ctx, projectID, builds)
}

func (s *Service) commitDetailBatch(ctx context.Context, projectID string, builds []detailBuild) error {
	var claimed []string
	claimedBySite := make(map[string][]string)
	var siteOrder []string
	for _, b := range builds {
		sid := strings.TrimSpace(b.inst.SiteID)
		if _, ok := claimedBySite[sid]; !ok {
			siteOrder = append(siteOrder, sid)
		}
		for i := range b.results {
			result := &b.results[i]
			state, err := s.inspectOwnedPathForSite(b.inst.SiteID, projectID, b.inst.ID, result.accessPath)
			if err != nil {
				return err
			}
			if state.Kind == publish.PublicationRedirect {
				return errOldPathFSTargetForeign
			}
			// 同址重建期间仍可访问上一版；首次出现的路径要等交换成功才可被目录引用。
			result.pathPending = state.Kind != publish.PublicationPage
			claimed = append(claimed, result.accessPath)
			claimedBySite[sid] = append(claimedBySite[sid], result.accessPath)
		}
	}
	for _, sid := range siteOrder {
		pub, perr := publish.PublicationStoreForSpace(publish.ActiveRoot(), sid)
		if perr != nil {
			return fmt.Errorf("解析站点发布空间失败: %w", perr)
		}
		if err := pub.ValidateSwitchPaths(claimedBySite[sid]); err != nil {
			return presentationenums.Err(presentationenums.ErrPathOccupied)
		}
	}
	batchID := uuid.NewString()
	_, uncertain, err := s.m.InTransaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		for _, b := range builds {
			if err := s.commitDetailTx(ctx, tx, b, batchID, len(claimed)); err != nil {
				return err
			}
		}
		return nil
	})
	if uncertain {
		s.NotifyPendingReceipt()
	}
	if err != nil {
		return err
	}
	// 请求取消也不能撤销已提交的批次。未完成的切换由同一个回执处理器继续执行。
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), pendingReceiptConvergeTimeout)
	defer cancel()
	_, replaced, err := s.applyDetailBatch(finish, batchID)
	if err != nil {
		return s.detailAccessPending(batchID, err)
	}
	if replaced > 0 {
		return errPublishStateMoved
	}
	for _, b := range builds {
		var active []string
		for _, r := range b.results {
			active = append(active, r.accessPath)
		}
		s.notifyIndexNow(finish, b.inst, active...)
	}
	s.scheduleSiteFilesRefresh(finish, projectID)
	return nil
}

func (s *Service) commitDetailTx(ctx context.Context, tx *gorm.DB, b detailBuild, batchID string, size int) error {
	inst, frozen := b.inst, b.frozen
	if disabled, derr := s.m.IsPublishTargetDisabledTx(ctx, tx, inst.ProjectID, inst.SiteID, inst.EntityType, inst.EntityID); derr != nil {
		return derr
	} else if disabled {
		return errPublishTargetDisabled
	}
	if b.create {
		// 唯一约束仲裁并发新建。绝不把竞争者的实例作为本批新建项删除或覆盖。
		if err := s.m.CreateInstanceTx(tx, inst); err != nil {
			return err
		}
	} else {
		locked, err := s.m.LockInstanceForActivationTx(ctx, tx, inst.ProjectID, inst.ID)
		if err != nil {
			return err
		}
		if locked.InputVersion != frozen.inputVersion || !frozen.fingerprint.equal(fingerprintOfInstance(locked)) {
			return errPublishStateMoved
		}
	}
	now := time.Now().UTC()
	primary, snap, err := s.persistMultiLangArtifactsTx(ctx, tx, inst, frozen.tpl, b.results, now, frozen.logicalPath, frozen.defaultLang, frozen.mode)
	if err != nil {
		return err
	}
	for _, r := range b.results {
		if err := s.registerRouteTx(ctx, tx, inst, r.accessPath, r.artifactID); err != nil {
			return err
		}
		id, err := s.routes.BeginPublishReceiptTx(ctx, tx, &pubcontract.BeginPublishReceiptReq{
			BatchID: batchID, BatchSize: size, ProjectID: inst.ProjectID, SiteID: inst.SiteID, PresentationID: inst.ID, Action: activateCommittedDetail,
			Lang: r.lang, Path: r.accessPath, ToArtifactID: r.artifactID, CapturedInputVersion: frozen.inputVersion,
		})
		if err != nil {
			return err
		}
		if err := s.m.MarkPublishedLangTx(tx, presentationmodel.PublicationRecord{
			PresentationID: inst.ID, Lang: r.lang, ActivePath: r.accessPath, PathPending: r.pathPending, ArtifactID: r.artifactID,
			ArtifactHash: r.built.Hash, ReceiptID: id, PublishedAt: now,
		}); err != nil {
			return err
		}
	}
	return s.finalizeMultiLangBatchTx(ctx, tx, inst, snap, primary, now, frozen.inputVersion)
}

// 行锁下复核回执身份而非仅对比哈希，避免迟到的重放覆盖更新的发布或下线。
func (s *Service) applyCommittedDetail(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	superseded := false
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		locked, err := s.m.LockInstanceForActivationTx(ctx, tx, item.ProjectID, item.SourceID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			superseded = true
			return nil
		}
		if err != nil {
			return err
		}
		rows, err := s.m.ListPublicationsTx(tx, item.SourceID)
		if err != nil {
			return err
		}
		p := publicationForLang(rows, item.Lang)
		if p == nil || derefString(p.ReceiptID) != item.ID {
			superseded = true
			return nil
		}
		pub, perr := s.publicationForSite(locked.SiteID)
		if perr != nil {
			return fmt.Errorf("解析站点发布空间失败: %w", perr)
		}
		// 历史无批次回执保留单入口协议，复用同一归属校验。
		return s.withPath(strings.TrimSpace(locked.SiteID)+":"+item.Path, func() error {
			change, err := s.detailActivationTxWithPubSite(ctx, tx, locked.SiteID, item, p, pub)
			if err != nil || change.Before == change.After {
				return err
			}
			if err := pub.Activate(item.Path, change.After); err != nil {
				return err
			}
			if activeArtifactHashWithPub(pub, item.Path) != p.ArtifactHash {
				return fmt.Errorf("访问面未指向回执 %s 的产物", item.ID)
			}
			return nil
		})
	})
	if err != nil {
		return false, err
	}
	if superseded {
		return false, s.routes.AbortPublishReceipt(ctx, item.ID)
	}
	return true, s.completePublishReceipt(ctx, item.ID)
}

// UnpublishDetails 只删除同工程的详情实例。未发布过的实体保持草稿，所有路径在提交后才撤下。
func (s *Service) UnpublishDetails(ctx context.Context, projectID, entityType string, ids []string) error {
	if len(ids) == 0 || entityType == "" || projectID == "" || s.routes == nil {
		return presentationenums.Err(presentationenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return err
	}
	rows, err := s.m.DetailInstances(ctx, projectID, entityType, ids)
	if err != nil {
		return err
	}
	return s.unpublishInstances(ctx, projectID, rows)
}

func (s *Service) unpublishInstances(ctx context.Context, projectID string, rows []*presentationmodel.InstanceEntity) error {
	for _, row := range rows {
		if err := s.ensureActionTargetUnused(ctx, projectID, row.ID); err != nil {
			return err
		}
	}
	if len(rows) == 0 {
		return nil
	}
	batchID := uuid.NewString()
	_, uncertain, err := s.m.InTransaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		for _, row := range rows {
			if err := s.m.LockPresentationEntityAdvisoryTx(ctx, tx, row.ID); err != nil {
				return err
			}
			locked, err := s.m.LockInstanceForActivationTx(ctx, tx, projectID, row.ID)
			if err != nil {
				return err
			}
			if locked.InputVersion != row.InputVersion || !fingerprintOfInstance(locked).equal(fingerprintOfInstance(row)) {
				return errPublishStateMoved
			}
			pubs, err := s.m.ListPublicationsTx(tx, row.ID)
			if err != nil {
				return err
			}
			paths, err := s.routes.ListActivePathsByPresentationTx(ctx, tx, &pubcontract.ListActivePathsByPresentationReq{ProjectID: projectID, PresentationID: row.ID})
			if err != nil {
				return err
			}
			for _, p := range pubs {
				paths = append(paths, p.ActivePath)
			}
			paths = utils.MergeTrimmed("", paths)
			owners := make(map[string]pubcontract.ReceiptPathIdentity, len(paths))
			for _, path := range paths {
				st, err := s.inspectOwnedPathForSite(row.SiteID, projectID, row.ID, path)
				if err != nil {
					return err
				}
				if st.Kind == publish.PublicationRedirect {
					owner, err := s.routes.RouteOwnerForSiteTx(ctx, tx, projectID, row.SiteID, path)
					if err != nil {
						return err
					}
					if owner == nil || owner.RouteKind != "redirect" || derefString(owner.PresentationID) != row.ID {
						return errOldPathFSTargetForeign
					}
				}
				// 记录刚才核实的目标，不再二次读取可能已经换代的入口。
				id := publicationIdentity(pubs, path)
				if st.Locator != nil {
					id.Locator = st.Locator.Provider + ":" + st.Locator.Key
				}
				owners[path] = id
			}
			id, err := s.routes.BeginPublishReceiptTx(ctx, tx, &pubcontract.BeginPublishReceiptReq{ProjectID: projectID, SiteID: row.SiteID,
				BatchID: batchID, BatchSize: len(rows), PresentationID: row.ID, Action: pubcontract.ReceiptActionDeactivate, Path: row.URLPath,
				OldPaths: paths, OldPath: firstPath(paths), PathArtifacts: owners})
			if err != nil {
				return err
			}
			owner := pubcontract.ReceiptOwner{SourceType: pubcontract.ReceiptSourcePresentation, SourceID: row.ID}
			if err := s.routes.MarkDeactivationCommittedTx(ctx, tx, owner, projectID, id, owners); err != nil {
				return err
			}
			if err := s.routes.DeleteRoutesByPresentationTx(ctx, tx, &pubcontract.DeleteRoutesByPresentationReq{ProjectID: projectID, PresentationID: row.ID}); err != nil {
				return err
			}
			if err := s.m.DeleteInstanceTx(tx, projectID, row.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if uncertain {
		s.NotifyPendingReceipt()
	}
	if err != nil {
		return err
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), pendingReceiptConvergeTimeout)
	defer cancel()
	if _, _, err := s.applyDetailBatch(finish, batchID); err != nil {
		return s.detailAccessPending(batchID, err)
	}
	s.scheduleSiteFilesRefresh(finish, projectID)
	return nil
}

func (s *Service) detailAccessPending(batchID string, err error) error {
	logger.Scene("publication").With("batchId", batchID).Error(err, "详情批次已提交，访问路径待重放")
	s.NotifyPendingReceipt()
	return facing.WithStatus(presentationenums.Err(presentationenums.ErrAccessPending), http.StatusServiceUnavailable)
}
