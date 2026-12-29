package presentationservice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	pipeline "go_wp/internal/builder/publish"
	presentationcontract "go_wp/internal/module/presentation/contract"
	presentationdto "go_wp/internal/module/presentation/dto"
	presentationenums "go_wp/internal/module/presentation/enums"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/pkg/seo"
	"go_wp/pkg/utils"
)

const maxPublishTargetEntityTypeLen = 64

// PublishTargetLinkDeps 是 PublishTargetService 执行真实撤回、路由下线与站点文件刷新所需的晚接依赖。
type PublishTargetLinkDeps struct {
	Routes     pubcontract.PublicationService
	Projects   projectcontract.ProjectReader
	PathLocker publish.PublicationPathLocker
}

// PublishTargetService 管理实体向站点的投放意愿、批量替换与真实撤回。
type PublishTargetService struct {
	db       *gorm.DB
	targets  *presentationmodel.PublishTargetModel
	routes   pubcontract.PublicationService
	project  projectcontract.ProjectReader
	pathLock publish.PublicationPathLocker
}

var _ presentationcontract.PublishTargetService = (*PublishTargetService)(nil)

func NewPublishTargetService(db *gorm.DB) *PublishTargetService {
	return &PublishTargetService{
		db:       db,
		targets:  presentationmodel.NewPublishTargetModel(db),
		pathLock: publish.DefaultPathLocker(),
	}
}

// Link 装配路由、工程与路径锁端口；nil 字段不会覆盖已有依赖。
func (s *PublishTargetService) Link(d PublishTargetLinkDeps) {
	if s == nil {
		return
	}
	if d.Routes != nil {
		s.routes = d.Routes
	}
	if d.Projects != nil {
		s.project = d.Projects
	}
	if d.PathLocker != nil {
		s.pathLock = d.PathLocker
	}
}

func validatePublishTargetKey(projectID, siteID, entityType, entityID string) (pID, sID, eType, eID string, err error) {
	pID, err = requireUUID(projectID, "projectId")
	if err != nil {
		return "", "", "", "", err
	}
	sID, err = requireUUID(siteID, "siteId")
	if err != nil {
		return "", "", "", "", err
	}
	eType, err = requireEntityType(entityType)
	if err != nil {
		return "", "", "", "", err
	}
	eID, err = requireUUID(entityID, "entityId")
	if err != nil {
		return "", "", "", "", err
	}
	return pID, sID, eType, eID, nil
}

func invalidPublishTargetField(field string) error {
	return facing.WithFields(presentationenums.Err(presentationenums.ErrInvalidParam), map[string]facing.Msg{
		field: {Key: presentationenums.ErrInvalidParam},
	})
}

func requireUUID(raw, field string) (string, error) {
	v := strings.TrimSpace(raw)
	if _, err := uuid.Parse(v); err != nil {
		return "", invalidPublishTargetField(field)
	}
	return v, nil
}

func requireEntityType(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > maxPublishTargetEntityTypeLen {
		return "", invalidPublishTargetField("entityType")
	}
	return v, nil
}

func normalizeTargetSiteIDs(siteIDs []string) ([]string, error) {
	out := make([]string, 0, len(siteIDs))
	seen := make(map[string]bool, len(siteIDs))
	for _, raw := range siteIDs {
		sid, err := requireUUID(raw, "targetSiteIds")
		if err != nil {
			return nil, err
		}
		if seen[sid] {
			continue
		}
		seen[sid] = true
		out = append(out, sid)
	}
	return out, nil
}

func toPublishTargetResp(e *presentationmodel.SitePublishTargetEntity) *presentationdto.PublishTargetResp {
	if e == nil {
		return nil
	}
	return &presentationdto.PublishTargetResp{
		ProjectID:   e.ProjectID,
		SiteID:      e.SiteID,
		EntityType:  e.EntityType,
		EntityID:    e.EntityID,
		Enabled:     e.Enabled,
		Revision:    e.Revision,
		SEOOverride: e.SEOOverride,
		CreatedAt:   e.CreatedAt,
		UpdatedAt:   e.UpdatedAt,
	}
}

func (s *PublishTargetService) SetTarget(ctx context.Context, projectID, siteID, entityType, entityID string, enabled bool, seoOverride json.RawMessage) (*presentationdto.PublishTargetResp, error) {
	pID, sID, eType, eID, err := validatePublishTargetKey(projectID, siteID, entityType, entityID)
	if err != nil {
		return nil, err
	}
	if !enabled {
		if err := s.withdrawTargetPublication(ctx, pID, sID, eType, eID, true, seoOverride); err != nil {
			return nil, err
		}
		row, gerr := s.targets.Get(ctx, pID, sID, eType, eID)
		if gerr != nil {
			return nil, gerr
		}
		return toPublishTargetResp(row), nil
	}

	now := time.Now().UTC()
	e := &presentationmodel.SitePublishTargetEntity{
		ProjectID:   pID,
		SiteID:      sID,
		EntityType:  eType,
		EntityID:    eID,
		Enabled:     true,
		SEOOverride: seoOverride,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := rls.InProjectScope(ctx, s.db, pID, func(tx *gorm.DB) error {
		return s.targets.UpsertTx(ctx, tx, e)
	}); err != nil {
		return nil, err
	}
	row, gerr := s.targets.Get(ctx, pID, sID, eType, eID)
	if gerr != nil {
		return nil, gerr
	}
	return toPublishTargetResp(row), nil
}

func (s *PublishTargetService) DisableTarget(ctx context.Context, projectID, siteID, entityType, entityID string) error {
	pID, sID, eType, eID, err := validatePublishTargetKey(projectID, siteID, entityType, entityID)
	if err != nil {
		return err
	}
	return s.withdrawTargetPublication(ctx, pID, sID, eType, eID, false, nil)
}

func (s *PublishTargetService) ReplaceTargets(ctx context.Context, projectID, entityType, entityID string, targetSiteIDs []string) ([]string, error) {
	pID, err := requireUUID(projectID, "projectId")
	if err != nil {
		return nil, err
	}
	receipts, err := rls.InProjectScopeTx(ctx, s.db, pID, func(tx *gorm.DB) ([]presentationdto.TargetWithdrawReceipt, error) {
		return s.ReplaceTargetsTx(ctx, tx, pID, entityType, entityID, targetSiteIDs)
	})
	if err != nil {
		return nil, err
	}
	disabledSiteIDs := make([]string, 0, len(receipts))
	for _, r := range receipts {
		disabledSiteIDs = append(disabledSiteIDs, r.SiteID)
	}
	if err := s.FinalizeWithdrawReceipts(ctx, pID, receipts); err != nil {
		return disabledSiteIDs, err
	}
	return disabledSiteIDs, nil
}

// CreateTargetsTx 只登记本事务新建实体的投放意愿，不触发发布或撤回。
func (s *PublishTargetService) CreateTargetsTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType string, entityIDs []string) error {
	if tx == nil || len(entityIDs) == 0 {
		return invalidPublishTargetField("entityIds")
	}
	pid, err := requireUUID(projectID, "projectId")
	if err != nil {
		return err
	}
	sid, err := requireUUID(siteID, "siteId")
	if err != nil {
		return err
	}
	typ, err := requireEntityType(entityType)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	rows := make([]presentationmodel.SitePublishTargetEntity, 0, len(entityIDs))
	for _, id := range entityIDs {
		eid, err := requireUUID(id, "entityId")
		if err != nil {
			return err
		}
		rows = append(rows, presentationmodel.SitePublishTargetEntity{
			ProjectID: pid, SiteID: sid, EntityType: typ, EntityID: eid,
			Enabled: true, Revision: 1, SEOOverride: json.RawMessage("{}"), CreatedAt: now, UpdatedAt: now,
		})
	}
	return s.targets.CreateTargetsTx(ctx, tx, pid, rows)
}

// ReplaceTargetsTx 在调用方工程事务内同步投放账本、下线实例与路由并登记待清理回执。
// 物理文件删除与站点文件刷新严禁在事务内执行；调用方提交成功后必须调用 FinalizeWithdrawReceipts。
func (s *PublishTargetService) ReplaceTargetsTx(ctx context.Context, tx *gorm.DB, projectID, entityType, entityID string, targetSiteIDs []string) ([]presentationdto.TargetWithdrawReceipt, error) {
	if tx == nil {
		return nil, facing.WithStatus(errors.New("ReplaceTargetsTx 需要有效事务"), 500)
	}
	pID, err := requireUUID(projectID, "projectId")
	if err != nil {
		return nil, err
	}
	eType, err := requireEntityType(entityType)
	if err != nil {
		return nil, err
	}
	eID, err := requireUUID(entityID, "entityId")
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeTargetSiteIDs(targetSiteIDs)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	disabledSiteIDs, rerr := s.targets.ReplaceTargetsTx(ctx, tx, pID, eType, eID, normalized, now)
	if rerr != nil {
		return nil, rerr
	}
	receipts := make([]presentationdto.TargetWithdrawReceipt, 0, len(disabledSiteIDs))
	for _, sid := range disabledSiteIDs {
		rec, werr := s.withdrawSiteInTx(ctx, tx, pID, sid, eType, eID, now)
		if werr != nil {
			return nil, werr
		}
		receipts = append(receipts, rec)
	}
	return receipts, nil
}

// FinalizeWithdrawReceipts 在数据库事务提交后逐条执行与启动恢复完全同源的撤回清理判据。
func (s *PublishTargetService) FinalizeWithdrawReceipts(ctx context.Context, projectID string, receipts []presentationdto.TargetWithdrawReceipt) error {
	var postErrs []error
	for _, r := range receipts {
		if err := s.executeWithdrawReceipt(ctx, pubcontract.PendingReceiptResp{
			ID:             r.ReceiptID,
			SourceType:     pubcontract.ReceiptSourceProject,
			SourceID:       projectID,
			ProjectID:      r.ProjectID,
			SiteID:         r.SiteID,
			EntityType:     r.EntityType,
			EntityID:       r.EntityID,
			TargetRevision: r.Revision,
			Action:         pubcontract.ReceiptActionWithdrawTarget,
			OldPaths:       r.Paths,
		}); err != nil {
			postErrs = append(postErrs, fmt.Errorf("站点 %s 撤回后置清理失败: %w", r.SiteID, err))
		}
	}
	return errors.Join(postErrs...)
}

// withdrawTargetPublication 统一执行投放停用与真实撤回编排：
// 1. 事务内停用 site_publish_targets 并推进 revision（不因已停用而跳过，保证物理清理与刷新可幂等重试恢复）；
// 2. 保留展示实例行及编辑配置，清空已发布指向、推进 input_version 并标记 stale = true；
// 3. 事务内通过 routes.DeactivateTx 下线该站点对应公开路由；
// 4. 同一事务内登记 withdraw_target 待清理回执（持久化站点、路径、原定位器与投放代次）；
// 5. 事务提交后通过 executeWithdrawReceipt（与启动恢复完全同源）在路径锁内复核并清理物理软链与站点文件。
func (s *PublishTargetService) withdrawTargetPublication(ctx context.Context, projectID, siteID, entityType, entityID string, upsertDisabled bool, seoOverride json.RawMessage) error {
	now := time.Now().UTC()
	rec, err := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (presentationdto.TargetWithdrawReceipt, error) {
		if upsertDisabled {
			if err := s.targets.UpsertTx(ctx, tx, &presentationmodel.SitePublishTargetEntity{
				ProjectID:   projectID,
				SiteID:      siteID,
				EntityType:  entityType,
				EntityID:    entityID,
				Enabled:     false,
				SEOOverride: seoOverride,
				CreatedAt:   now,
				UpdatedAt:   now,
			}); err != nil {
				return presentationdto.TargetWithdrawReceipt{}, err
			}
		} else {
			if _, err := s.targets.DisableTx(ctx, tx, projectID, siteID, entityType, entityID, now); err != nil {
				return presentationdto.TargetWithdrawReceipt{}, err
			}
		}
		return s.withdrawSiteInTx(ctx, tx, projectID, siteID, entityType, entityID, now)
	})
	if err != nil {
		logger.Scene("publication").With("project", projectID).With("site", siteID).
			With("entityType", entityType).With("entityId", entityID).
			Error(err, "撤回站点投放事务失败")
		return err
	}
	return s.FinalizeWithdrawReceipts(ctx, projectID, []presentationdto.TargetWithdrawReceipt{rec})
}

func (s *PublishTargetService) withdrawSiteInTx(ctx context.Context, tx *gorm.DB, projectID, siteID, entityType, entityID string, now time.Time) (presentationdto.TargetWithdrawReceipt, error) {
	pathsByInstance, err := s.targets.WithdrawInstancesForTargetTx(ctx, tx, projectID, siteID, entityType, entityID, now)
	if err != nil {
		return presentationdto.TargetWithdrawReceipt{}, err
	}
	var targetRevision int64
	if row, gerr := s.targets.GetTx(ctx, tx, projectID, siteID, entityType, entityID); gerr == nil && row != nil {
		targetRevision = row.Revision
	}
	var allPaths []string
	ownerByPath := make(map[string]string)
	for instID, instPaths := range pathsByInstance {
		merged := instPaths
		if s.routes != nil {
			extra, lerr := s.routes.ListActivePathsByPresentationTx(ctx, tx, &pubcontract.ListActivePathsByPresentationReq{
				ProjectID:      projectID,
				PresentationID: instID,
			})
			if lerr != nil {
				return presentationdto.TargetWithdrawReceipt{}, fmt.Errorf("读取实例 %s 激活路由失败: %w", instID, lerr)
			}
			merged = utils.MergeTrimmed("", append(merged, extra...))
			for _, p := range merged {
				ownerByPath[p] = instID
				if derr := s.routes.DeactivateTx(ctx, tx, &pubcontract.DeactivateReq{
					ProjectID:      projectID,
					SiteID:         siteID,
					Path:           p,
					PresentationID: instID,
				}); derr != nil {
					return presentationdto.TargetWithdrawReceipt{}, fmt.Errorf("下线站点 %s 路由 %s 失败: %w", siteID, p, derr)
				}
			}
		} else {
			for _, p := range merged {
				ownerByPath[p] = instID
			}
		}
		allPaths = append(allPaths, merged...)
	}
	allPaths = utils.MergeTrimmed("", allPaths)
	slices.Sort(allPaths)

	rec := presentationdto.TargetWithdrawReceipt{
		ProjectID:  projectID,
		SiteID:     siteID,
		EntityType: entityType,
		EntityID:   entityID,
		Revision:   targetRevision,
		Paths:      allPaths,
	}
	if s.routes != nil && len(allPaths) > 0 {
		pathArtifacts := make(map[string]pubcontract.ReceiptPathIdentity, len(allPaths))
		if pub, perr := publish.PublicationStoreForSpace(publish.ActiveRoot(), siteID); perr == nil {
			for _, p := range allPaths {
				id := pubcontract.ReceiptPathIdentity{ArtifactID: ownerByPath[p]}
				if st, ierr := pub.Inspect(p); ierr == nil && st != nil && st.Locator != nil {
					id.Locator = strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key)
				}
				pathArtifacts[p] = id
			}
		}
		primaryPath := allPaths[0]
		owner := pubcontract.ReceiptOwner{SourceType: pubcontract.ReceiptSourceProject, SourceID: projectID}
		receiptID, berr := s.routes.BeginPublishReceiptTx(ctx, tx, &pubcontract.BeginPublishReceiptReq{
			ProjectID:      projectID,
			SiteID:         siteID,
			Path:           primaryPath,
			Action:         pubcontract.ReceiptActionWithdrawTarget,
			EntityType:     entityType,
			EntityID:       entityID,
			TargetRevision: targetRevision,
			OldPaths:       allPaths,
			OldPath:        primaryPath,
			PathArtifacts:  pathArtifacts,
			Owner:          &owner,
		})
		if berr != nil {
			return presentationdto.TargetWithdrawReceipt{}, fmt.Errorf("登记撤回待清理回执失败: %w", berr)
		}
		if merr := s.routes.MarkDeactivationCommittedTx(ctx, tx, owner, projectID, receiptID, pathArtifacts); merr != nil {
			return presentationdto.TargetWithdrawReceipt{}, fmt.Errorf("标记撤回回执已提交失败: %w", merr)
		}
		rec.ReceiptID = receiptID
	}
	return rec, nil
}

// ConvergePendingWithdrawals 领取并收敛未完成的撤回待清理回执，与提交后即时清理使用完全相同的归属与代次判据。
func (s *PublishTargetService) ConvergePendingWithdrawals(ctx context.Context) (int, error) {
	if s == nil || s.routes == nil {
		return 0, nil
	}
	done := 0
	var errs []error
	lastBatch := ""
	for batch := 0; batch < pendingReceiptConvergeMaxBatches; batch++ {
		if cerr := ctx.Err(); cerr != nil {
			errs = append(errs, cerr)
			break
		}
		items, err := s.routes.ClaimPendingReceipts(ctx, &pubcontract.ReceiptsQueryReq{
			SourceType: pubcontract.ReceiptSourceProject,
			Actions:    []string{pubcontract.ReceiptActionWithdrawTarget},
			Limit:      pendingReceiptConvergeBatch,
		})
		if err != nil {
			errs = append(errs, err)
			break
		}
		if len(items) == 0 {
			break
		}
		batchKey := presentationReceiptBatchKey(items)
		if batchKey == lastBatch {
			break
		}
		lastBatch = batchKey
		batchDone := 0
		for _, item := range items {
			if eerr := s.executeWithdrawReceipt(ctx, item); eerr != nil {
				errs = append(errs, eerr)
				continue
			}
			batchDone++
		}
		done += batchDone
		if batchDone == 0 {
			break
		}
	}
	return done, errors.Join(errs...)
}

func (s *PublishTargetService) executeWithdrawReceipt(ctx context.Context, item pubcontract.PendingReceiptResp) error {
	projectID := strings.TrimSpace(item.ProjectID)
	siteID := strings.TrimSpace(item.SiteID)
	entityType := strings.TrimSpace(item.EntityType)
	entityID := strings.TrimSpace(item.EntityID)
	if projectID == "" || siteID == "" {
		return fmt.Errorf("撤回回执 %s 缺少 projectId/siteId，拒绝操作物理访问面", item.ID)
	}
	paths := utils.MergeTrimmed("", item.OldPaths)
	pathArtifacts := item.PathArtifacts
	if item.ID != "" && s.routes != nil && (len(pathArtifacts) == 0 || !item.BusinessCommitted) {
		if lerr := rls.InProjectScope(ctx, s.db, projectID, func(tx *gorm.DB) error {
			row, rerr := s.routes.LoadDeactivationReceiptTx(ctx, tx,
				pubcontract.ReceiptOwner{SourceType: pubcontract.ReceiptSourceProject, SourceID: projectID},
				projectID, item.ID)
			if rerr != nil {
				return rerr
			}
			if row == nil {
				return fmt.Errorf("撤回回执 %s 记录不存在", item.ID)
			}
			if len(pathArtifacts) == 0 {
				pathArtifacts = deactivationPathArtifacts(row.ReceiptData)
			}
			if len(paths) == 0 {
				paths = deactivationReceiptPaths(row.ReceiptData)
			}
			return nil
		}); lerr != nil {
			logger.Scene("presentation").With("project", projectID).With("site", siteID).
				With("receipt", item.ID).Error(lerr, "读取撤回回执失败，保持回执 pending 等待收敛")
			return lerr
		}
	}

	var errs []error
	superseded := false
	if len(paths) > 0 {
		pub, perr := publish.PublicationStoreForSpace(publish.ActiveRoot(), siteID)
		if perr != nil {
			logger.Scene("publication").With("project", projectID).With("site", siteID).
				Error(perr, "撤回站点投放时解析站点发布空间失败")
			return perr
		}
		deactivateFn := func() error {
			// 在路径锁内复核投放状态与代次：已重新启用或已被更高代次取代的回执不得删除新产物。
			if row, gerr := s.targets.Get(ctx, projectID, siteID, entityType, entityID); gerr != nil {
				if !errors.Is(gerr, gorm.ErrRecordNotFound) {
					return fmt.Errorf("复核站点投放状态失败: %w", gerr)
				}
			} else if row != nil && (row.Enabled || (item.TargetRevision > 0 && row.Revision > item.TargetRevision)) {
				logger.Scene("publication").With("project", projectID).With("site", siteID).
					With("entityType", entityType).With("entityId", entityID).
					With("receiptRev", item.TargetRevision).With("currentRev", row.Revision).
					With("enabled", row.Enabled).
					Warn("撤回物理清理检测到投放已重投或进入新代次，跳过过期物理软链删除")
				superseded = true
				return nil
			}
			var derrs []error
			for _, p := range paths {
				reg := pathArtifacts[p]
				if s.routes != nil {
					if rs, ok := s.routes.(interface {
						RouteOwnerForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (*pubcontract.RouteOwnerResp, error)
					}); ok && rs != nil {
						reassigned, oerr := rls.InProjectScopeTx(ctx, s.db, projectID, func(tx *gorm.DB) (bool, error) {
							owner, rerr := rs.RouteOwnerForSiteTx(ctx, tx, projectID, siteID, p)
							if errors.Is(rerr, gorm.ErrRecordNotFound) {
								return false, nil
							}
							if rerr != nil {
								return false, rerr
							}
							if owner != nil && (owner.ProjectID != projectID || owner.SiteID != siteID ||
								reg.ArtifactID == "" || owner.PresentationID == nil || *owner.PresentationID != reg.ArtifactID) {
								return true, nil
							}
							return false, nil
						})
						if oerr != nil {
							derrs = append(derrs, fmt.Errorf("复核路径 %s 归属失败: %w", p, oerr))
							continue
						}
						if reassigned {
							logger.Scene("publication").With("project", projectID).With("site", siteID).
								With("path", p).Warn("撤回物理清理检测到路径已改属其他实体，跳过删除")
							continue
						}
					}
				}
				if reg.Locator != "" {
					if st, ierr := pub.Inspect(p); ierr == nil && st != nil && st.Kind != publish.PublicationNone && st.Locator != nil {
						cur := strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key)
						if cur != reg.Locator {
							logger.Scene("publication").With("project", projectID).With("site", siteID).
								With("path", p).With("expected", reg.Locator).With("actual", cur).
								Warn("撤回物理清理检测到访问面已指向新产物，跳过删除")
							continue
						}
					}
				}
				if derr := pub.Deactivate(p); derr != nil {
					logger.Scene("publication").With("project", projectID).With("site", siteID).
						With("path", p).Error(derr, "下线站点物理静态符号链接失败")
					derrs = append(derrs, fmt.Errorf("下线物理路径 %s 失败: %w", p, derr))
				}
			}
			return errors.Join(derrs...)
		}
		if s.pathLock != nil {
			if lerr := s.pathLock.WithPaths(siteScopedPaths(siteID, paths), deactivateFn); lerr != nil {
				errs = append(errs, lerr)
			}
		} else if derr := deactivateFn(); derr != nil {
			errs = append(errs, derr)
		}
	}
	if !superseded {
		if rerr := s.refreshSiteFiles(ctx, projectID, siteID); rerr != nil {
			errs = append(errs, rerr)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	if item.ID != "" && s.routes != nil {
		if cerr := s.routes.CompletePublishReceipt(ctx, item.ID); cerr != nil {
			return fmt.Errorf("结案撤回回执 %s 失败: %w", item.ID, cerr)
		}
	}
	return nil
}

func (s *PublishTargetService) refreshSiteFiles(ctx context.Context, projectID, siteID string) error {
	if s == nil || s.routes == nil || strings.TrimSpace(projectID) == "" || strings.TrimSpace(siteID) == "" {
		return nil
	}
	if s.project == nil {
		logger.Scene("publication").With("project", projectID).With("site", siteID).
			Warn("撤回站点投放时 ProjectReader 未装配，跳过 sitemap/robots/feed 刷新")
		return nil
	}
	langs, err := pipeline.ResolveSiteLangs(ctx, s.project, projectID, pipeline.LangFallbackForbidden)
	if err != nil {
		logger.Scene("publication").With("project", projectID).With("site", siteID).
			Error(err, "站点语言清单不可读，无法刷新撤回后的 sitemap/robots/feed")
		return err
	}
	settings := projectcontract.SiteSettings{}
	if proj, derr := s.project.Detail(ctx, &projectcontract.DetailReq{ID: projectID}); derr == nil && proj != nil {
		settings = projectcontract.ParseSiteSettings(proj.Settings)
	}
	defaultLang := projectcontract.DefaultLocale(ctx, s.project, projectID)
	mode := string(pipeline.SiteLangURLModeOf(ctx, s.project, projectID))
	baseURL := strings.TrimRight(strings.TrimSpace(seo.SiteBaseURL()), "/")
	if normalized := pipeline.NormalizeSiteBaseURL(settings.Domain); normalized != "" {
		baseURL = normalized
	}
	spaceRoot, perr := publish.SpaceRoot(publish.ActiveRoot(), siteID)
	if perr != nil {
		logger.Scene("publication").With("project", projectID).With("site", siteID).
			Error(perr, "站点发布空间解析失败，无法刷新撤回后的 sitemap/robots/feed")
		return perr
	}
	if rerr := s.routes.RefreshSiteFiles(ctx, projectID, baseURL, spaceRoot,
		langs, defaultLang, mode, settings.SitemapMode, settings.NotFoundHTML); rerr != nil {
		logger.Scene("publication").With("project", projectID).With("site", siteID).
			Error(rerr, "站点撤回后 sitemap/robots/feed 刷新失败")
		return rerr
	}
	return nil
}

func (s *PublishTargetService) ListByEntity(ctx context.Context, projectID, entityType, entityID string) ([]presentationdto.PublishTargetResp, error) {
	pID, err := requireUUID(projectID, "projectId")
	if err != nil {
		return nil, err
	}
	eType, err := requireEntityType(entityType)
	if err != nil {
		return nil, err
	}
	eID, err := requireUUID(entityID, "entityId")
	if err != nil {
		return nil, err
	}
	rows, err := s.targets.ListByEntity(ctx, pID, eType, eID)
	if err != nil {
		return nil, err
	}
	out := make([]presentationdto.PublishTargetResp, 0, len(rows))
	for i := range rows {
		out = append(out, *toPublishTargetResp(&rows[i]))
	}
	return out, nil
}

func (s *PublishTargetService) ListTargetSiteIDsByEntity(ctx context.Context, projectID, entityType, entityID string) ([]string, error) {
	pID, err := requireUUID(projectID, "projectId")
	if err != nil {
		return nil, err
	}
	eType, err := requireEntityType(entityType)
	if err != nil {
		return nil, err
	}
	eID, err := requireUUID(entityID, "entityId")
	if err != nil {
		return nil, err
	}
	return s.targets.ListTargetSiteIDsByEntity(ctx, pID, eType, eID)
}

func (s *PublishTargetService) ListEnabledBySite(ctx context.Context, projectID, siteID, entityType string) ([]string, error) {
	pID, err := requireUUID(projectID, "projectId")
	if err != nil {
		return nil, err
	}
	sID, err := requireUUID(siteID, "siteId")
	if err != nil {
		return nil, err
	}
	eType, err := requireEntityType(entityType)
	if err != nil {
		return nil, err
	}
	return s.targets.ListEnabledBySite(ctx, pID, sID, eType)
}

func (s *PublishTargetService) IsExplicitlyDisabled(ctx context.Context, projectID, siteID, entityType, entityID string) (bool, error) {
	pID, sID, eType, eID, err := validatePublishTargetKey(projectID, siteID, entityType, entityID)
	if err != nil {
		return false, err
	}
	return s.targets.IsExplicitlyDisabled(ctx, pID, sID, eType, eID)
}
