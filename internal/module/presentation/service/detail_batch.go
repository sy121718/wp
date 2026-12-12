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
	paths := make(map[string]string, len(targets))
	ids := make([]string, 0, len(targets))
	for _, target := range targets {
		if _, dup := paths[target.EntityID]; dup || strings.TrimSpace(target.EntityID) == "" {
			return presentationenums.Err(presentationenums.ErrInvalidParam)
		}
		paths[target.EntityID] = target.DefaultPath
		ids = append(ids, target.EntityID)
	}
	slices.Sort(ids)
	rows, err := s.m.DetailInstances(ctx, projectID, entityType, ids)
	if err != nil {
		return err
	}
	existing := make(map[string]*presentationmodel.InstanceEntity, len(rows))
	for _, row := range rows {
		existing[row.EntityID] = row
	}
	builds := make([]detailBuild, 0, len(ids))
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
	claimed := make(map[string]bool)
	for _, id := range ids {
		inst := existing[id]
		create := inst == nil
		if create {
			path, err := s.normalizeLogicalPath(ctx, projectID, paths[id])
			if err != nil || path == "" || paths[id] == "" {
				return presentationenums.Err(presentationenums.ErrInvalidPath)
			}
			if err := s.ensureLogicalPathFree(ctx, projectID, path, ""); err != nil {
				return err
			}
			now := time.Now().UTC()
			inst = &presentationmodel.InstanceEntity{ID: uuid.NewString(), ProjectID: projectID, EntityType: entityType, EntityID: id,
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
		for _, result := range results {
			if claimed[result.accessPath] {
				return presentationenums.Err(presentationenums.ErrPathOccupied)
			}
			if _, err := s.inspectOwnedPath(projectID, inst.ID, result.accessPath); err != nil {
				return err
			}
			claimed[result.accessPath] = true
		}
		builds = append(builds, detailBuild{inst, create, frozen, results})
	}
	var pending []pubcontract.PendingReceiptResp
	_, uncertain, err := s.m.InTransaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projectID); err != nil {
			return err
		}
		for _, b := range builds {
			items, err := s.commitDetailTx(ctx, tx, b)
			if err != nil {
				return err
			}
			pending = append(pending, items...)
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
	for _, item := range pending {
		applied, err := s.applyCommittedDetail(finish, item)
		if err != nil {
			return s.detailAccessPending(item.ID, err)
		}
		if !applied {
			s.NotifyPendingReceipt()
			return errPublishStateMoved
		}
	}
	for _, b := range builds {
		var active []string
		for _, r := range b.results {
			active = append(active, r.accessPath)
		}
		s.notifyIndexNow(finish, b.inst, active...)
	}
	return nil
}

func (s *Service) commitDetailTx(ctx context.Context, tx *gorm.DB, b detailBuild) ([]pubcontract.PendingReceiptResp, error) {
	inst, frozen := b.inst, b.frozen
	if b.create {
		// 唯一约束仲裁并发新建。绝不把竞争者的实例作为本批新建项删除或覆盖。
		if err := s.m.CreateInstanceTx(tx, inst); err != nil {
			return nil, err
		}
	} else {
		locked, err := s.m.LockInstanceForActivationTx(ctx, tx, inst.ProjectID, inst.ID)
		if err != nil {
			return nil, err
		}
		if locked.InputVersion != frozen.inputVersion || !frozen.fingerprint.equal(fingerprintOfInstance(locked)) {
			return nil, errPublishStateMoved
		}
	}
	now := time.Now().UTC()
	primary, snap, err := s.persistMultiLangArtifactsTx(ctx, tx, inst, frozen.tpl, b.results, now, frozen.logicalPath, frozen.defaultLang, nil)
	if err != nil {
		return nil, err
	}
	var pending []pubcontract.PendingReceiptResp
	for _, r := range b.results {
		if err := s.registerRouteTx(ctx, tx, inst, r.accessPath, r.artifactID); err != nil {
			return nil, err
		}
		id, err := s.routes.BeginPublishReceiptTx(ctx, tx, &pubcontract.BeginPublishReceiptReq{
			ProjectID: inst.ProjectID, PresentationID: inst.ID, Action: activateCommittedDetail,
			Lang: r.lang, Path: r.accessPath, ToArtifactID: r.artifactID, CapturedInputVersion: frozen.inputVersion,
		})
		if err != nil {
			return nil, err
		}
		if err := s.m.MarkPublishedLangTx(tx, presentationmodel.PublicationRecord{
			PresentationID: inst.ID, Lang: r.lang, ActivePath: r.accessPath, ArtifactID: r.artifactID,
			ArtifactHash: r.built.Hash, ReceiptID: id, PublishedAt: now,
		}); err != nil {
			return nil, err
		}
		pending = append(pending, pubcontract.PendingReceiptResp{ID: id, ProjectID: inst.ProjectID, SourceID: inst.ID,
			Lang: r.lang, Path: r.accessPath, ToArtifactID: r.artifactID})
	}
	return pending, s.finalizeMultiLangBatchTx(ctx, tx, inst, snap, primary, now, frozen.inputVersion)
}

// 行锁下复核回执身份而非仅对比哈希，避免迟到的重放覆盖更新的发布或下线。
func (s *Service) applyCommittedDetail(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	superseded := false
	err := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		_, err := s.m.LockInstanceForActivationTx(ctx, tx, item.ProjectID, item.SourceID)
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
		if p.ActivePath != item.Path || derefString(p.ArtifactID) != item.ToArtifactID {
			return errPublishStateMoved
		}
		loc := publish.ArtifactLocator(p.ArtifactHash)
		artifact, err := s.store.GetArtifact(loc)
		if err != nil {
			return err
		}
		if !rollbackTargetMatches(artifact, item.ProjectID, item.SourceID, item.Lang) || artifact.CanonicalPath != item.Path || artifact.Hash != p.ArtifactHash {
			return errPublishStateMoved
		}
		return s.withPath(item.Path, func() error {
			owner, err := s.routes.RouteOwnerTx(ctx, tx, item.ProjectID, item.Path)
			if err != nil {
				return err
			}
			if owner == nil || derefString(owner.PresentationID) != item.SourceID || derefString(owner.ArtifactID) != item.ToArtifactID {
				return errPublishStateMoved
			}
			state, err := s.inspectOwnedPath(item.ProjectID, item.SourceID, item.Path)
			if err != nil {
				return err
			}
			if state == nil || state.Locator == nil || *state.Locator != loc {
				if err := s.publication.Activate(item.Path, loc); err != nil {
					return err
				}
				if s.activeArtifactHash(item.Path) != p.ArtifactHash {
					return fmt.Errorf("访问面未指向回执 %s 的产物", item.ID)
				}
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
	for _, row := range rows {
		if err := s.ensureActionTargetUnused(ctx, projectID, row.ID); err != nil {
			return err
		}
	}
	intents := make([]*deactivationIntent, 0, len(rows))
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
			paths = dedupePaths(paths)
			for _, path := range paths {
				if _, err := s.inspectOwnedPath(projectID, row.ID, path); err != nil {
					return err
				}
			}
			owners := s.identitiesForPaths(pubs, paths)
			id, err := s.routes.BeginPublishReceiptTx(ctx, tx, &pubcontract.BeginPublishReceiptReq{ProjectID: projectID,
				PresentationID: row.ID, Action: pubcontract.ReceiptActionDeactivate, Path: row.URLPath,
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
			intents = append(intents, &deactivationIntent{ReceiptID: id, Paths: paths})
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
	for i, intent := range intents {
		if err := s.completeDeactivationIntent(finish, rows[i], intent); err != nil {
			return s.detailAccessPending(intent.ReceiptID, err)
		}
	}
	return nil
}

func (s *Service) detailAccessPending(id string, err error) error {
	logger.Scene("publication").With("receiptId", id).Error(err, "详情批次已提交，访问路径待重放")
	s.NotifyPendingReceipt()
	return facing.WithStatus(presentationenums.Err(presentationenums.ErrAccessPending), http.StatusServiceUnavailable)
}
