package pageservice

import (
	"context"
	"errors"
	"fmt"
	"go_wp/internal/builder/publish"
	artifactcontract "go_wp/internal/module/artifact/contract"
	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	pubenums "go_wp/internal/module/publication/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/seo"
	"gorm.io/gorm"
	"os"
	"strings"
	"time"
)

// updateDraftURLOnly 处理尚未发布的页面：只迁移草稿路径与保留路由，不触碰访问面。
func (s *Service) updateDraftURLOnly(ctx context.Context, page *pagemodel.PageEntity,
	oldPath, newPath, lang string, routeLangs []string, publishedPath string) (*pagedto.PublishResp, error) {
	now := time.Now().UTC()
	if err := s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		if merr := s.model.MoveDraftPathTx(ctx, tx, page.ProjectID, page.ID, newPath, now); merr != nil {
			return merr
		}
		return s.renameReservedAllLangsTx(ctx, tx, renameReservedInput{
			ProjectID: page.ProjectID, SiteID: page.SiteID, PageID: page.ID,
			OldLogical: oldPath, NewLogical: newPath, TargetLang: lang, Langs: routeLangs,
		})
	}); err != nil {
		logger.Scene("page").With("pageId", page.ID).Error(err, "纯草稿路径迁移失败")
		return nil, err
	}
	logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).With("newPath", newPath).
		Info("纯草稿 URL 修改完成（仅迁移路径与保留路由）")
	return &pagedto.PublishResp{
		PageID: page.ID, Status: publish.StateDraft, DraftPath: newPath,
		PublishedAt: now.Format(time.RFC3339),
	}, nil
}

func (s *Service) UpdateURL(ctx context.Context, req *pagedto.UpdateURLReq) (res *pagedto.PublishResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, ErrInvalidParam
	}

	newPath, err := normalizePagePath(req.NewPath)
	if err != nil {
		return nil, err
	}
	page, err := s.getExistingPage(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err == nil {
			s.invalidateActionTarget(ctx, page.ID)
			if page != nil {
				s.scheduleSiteFilesRefresh(ctx, page.ProjectID)
			}
		}
	}()

	routeLangs, lerr := s.publishLangsOf(ctx, page.ProjectID)
	if lerr != nil {
		logger.Scene("page").With("pageId", page.ID).
			Error(lerr, "改 URL 中止：站点语言清单不可读，不带着不完整的语言集合去切访问面")
		return nil, lerr
	}
	lang := buildLang(req.Lang)
	rule := s.langURLRuleOf(ctx, page.ProjectID)
	kernelNewPath, err := sitePath(rule, lang, newPath)
	if err != nil {
		return nil, ErrInvalidPath
	}
	oldPath := page.DraftPathValue()
	oldRoutePath, err := sitePath(rule, lang, oldPath)
	if err != nil {
		return nil, ErrInvalidPath
	}

	if err = s.ensureRouteNotOccupied(ctx, page.ProjectID, page.SiteID, kernelNewPath, page.ID); err != nil {
		logger.Scene("page").With("pageId", page.ID).With("newPath", kernelNewPath).Warn("改 URL 被拒绝：新路径已被占用")
		return nil, err
	}
	logger.Scene("page").With("pageId", page.ID).With("lang", lang).With("newPath", kernelNewPath).Info("开始修改 URL")

	publishedPath, perr := s.publishedPathOf(ctx, page, lang)
	if perr != nil {
		return nil, perr
	}
	if publishedPath == "" {
		publishedPath = oldRoutePath
	}
	if kernelNewPath == publishedPath {
		return nil, ErrInvalidParam
	}

	if publishedPath != "" {

		var owner *pubcontract.RouteOwnerResp
		oerr := s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
			var (
				row  *pubcontract.RouteOwnerResp
				rerr error
			)
			if strings.TrimSpace(page.SiteID) != "" {
				row, rerr = s.routes.RouteOwnerForSiteTx(ctx, tx, page.ProjectID, page.SiteID, publishedPath)
			} else {
				row, rerr = s.routes.RouteOwnerTx(ctx, tx, page.ProjectID, publishedPath)
			}
			owner = row
			return rerr
		})
		switch {
		case errors.Is(oerr, gorm.ErrRecordNotFound):

		case oerr != nil:
			return nil, oerr
		case owner != nil && owner.RouteKind != publisherRouteKindReserved &&
			(owner.PageID == nil || *owner.PageID != page.ID):
			logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).
				Warn("改 URL 被拒绝：旧路径已被其它实体接管，不能在本页名下处置")
			return nil, pubenums.Err(pubenums.ErrRouteActiveRename)
		}
	}

	plan, persistPlan, err := s.publicationPlanFor(ctx, page, lang)
	if err != nil {
		return nil, err
	}

	hasPublished := page.ActiveArtifactID != nil && strings.TrimSpace(*page.ActiveArtifactID) != ""

	if !hasPublished {
		return s.updateDraftURLOnly(ctx, page, oldPath, newPath, lang, routeLangs, publishedPath)
	}

	srcDoc := page.DraftDocument
	if page.ActiveArtifactID != nil && strings.TrimSpace(*page.ActiveArtifactID) != "" {
		art, derr := s.artifacts.DetailByID(ctx, &artifactcontract.DetailByIDReq{ID: *page.ActiveArtifactID})
		if derr != nil {
			return nil, fmt.Errorf("页面活动产物缺失（artifact_id=%s），无法修改 URL: %w", *page.ActiveArtifactID, derr)
		}
		srcDoc = page.DraftDocumentFor(art.SourceDocument)
	}

	receiptID, rerr := s.beginPublishReceipt(ctx, publishReceiptInput{
		Action:    pubcontract.ReceiptActionUpdateURL,
		ProjectID: page.ProjectID, SiteID: page.SiteID, PageID: page.ID,
		Path: kernelNewPath, Lang: lang,
		FromArtifactID: s.publishedArtifactIDOf(ctx, page, lang),
		OldPath:        publishedPath,
		Redirect:       req.WithRedirect,

		CapturedInputVersion: page.InputVersion,
		FromReceiptID:        s.capturedFromReceiptID(ctx, page.ProjectID, page.ID, lang),
	})
	if rerr != nil {
		return nil, rerr
	}
	receiptSeq, seqErr := parseReceiptID(receiptID)
	if seqErr != nil {
		s.abortPublishReceipt(ctx, receiptID, "回执 id 无法解析为数值身份")
		return nil, ErrPublishLedgerUnavailable
	}

	var newHash string
	var artifactRowID string
	var deps []publish.Dependency
	var updated bool
	var txErr error
	lockPaths := []string{sitePathLockKey(page.SiteID, kernelNewPath), sitePathLockKey(page.SiteID, publishedPath)}
	lockErr := s.withPaths(lockPaths, func() error {
		compiled, cerr := s.compilePageArtifact(ctx, page, kernelNewPath, "", srcDoc, &plan)
		if cerr != nil {
			s.abortPublishReceipt(ctx, receiptID, "访问面切换失败")
			logger.Scene("page").With("pageId", page.ID).Error(cerr, "URL 修改失败")
			return cerr
		}
		newHash = compiled.Hash
		if snap, serr := s.model.GetByID(ctx, page.ID, page.ProjectID); serr != nil {
			s.abortPublishReceipt(ctx, receiptID, "读取页面输入代次失败")
			return serr
		} else if snap.InputVersion != page.InputVersion {
			s.abortPublishReceipt(ctx, receiptID, "捕获的输入代次已过期")
			return ErrInputMoved
		}
		loc := publish.ArtifactLocator(newHash)
		pub, perr := s.publicationForSite(page.SiteID)
		if perr != nil {
			s.abortPublishReceipt(ctx, receiptID, "访问面切换失败")
			return fmt.Errorf("解析站点发布空间失败: %w", perr)
		}
		if aerr := pub.Activate(kernelNewPath, loc); aerr != nil {
			s.abortPublishReceipt(ctx, receiptID, "访问面切换失败")
			logger.Scene("page").With("pageId", page.ID).Error(aerr, "URL 修改失败")
			return fmt.Errorf("激活失败（线上版本保持不变）: %w", aerr)
		}

		if publishedPath != "" && publishedPath != kernelNewPath {
			if req.WithRedirect {
				if ra, rerr := publish.NewRedirectArtifact(kernelNewPath, 301); rerr != nil {
					logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).Error(rerr, "旧 URL 301 产物构造失败（新 URL 已生效）")
				} else if rl, perr := s.store.PutRedirect(ra); perr != nil {
					logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).Error(perr, "旧 URL 301 产物落盘失败（新 URL 已生效）")
				} else if aerr := pub.Activate(publishedPath, rl); aerr != nil {
					logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).Error(aerr, "旧 URL 301 激活失败（新 URL 已生效）")
				}
			} else if derr := pub.Deactivate(publishedPath); derr != nil {
				logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).Error(derr, "旧 URL 取消激活失败（新 URL 已生效）")
			}
		}

		var aerr error
		artifactRowID, deps, aerr = s.ensureArtifactRow(ctx, page, newHash, srcDoc, lang)
		if aerr != nil {

			s.keepPublishReceiptPending(receiptID, "产物归档失败")
			logger.Scene("page").With("pageId", page.ID).With("hash", newHash).Error(aerr, "URL 修改后产物归档失败")
			return fmt.Errorf("产物归档失败: %w", aerr)
		}
		updated, txErr = s.updateURLCommitUnderLock(ctx, page, lang, newHash, compiled.CanonicalPath, kernelNewPath, newPath, oldPath,
			publishedPath, req.WithRedirect, routeLangs, plan, persistPlan, receiptID, receiptSeq, artifactRowID, deps)
		return nil
	})
	if lockErr != nil {
		return nil, mapPublishError(lockErr)
	}

	if txErr != nil {
		if handled := s.settleUpdateURLFailure(ctx, page, lang, kernelNewPath, receiptID, updated, txErr); handled != nil {
			return nil, handled
		}
	}

	if serr := s.syncOtherLangFS(ctx, page, lang, oldPath, newPath, req.WithRedirect); serr != nil {
		s.keepPublishReceiptPending(receiptID, "其它语种访问面迁移失败")
		logger.Scene("page").With("pageId", page.ID).With("lang", lang).
			Error(serr, "改 URL 后其它语种访问面迁移失败（DB 已迁移，回执留 pending 交收敛）")
	}

	oldPathSettleFailed := false
	if derr := s.settleOldPathLockedForSite(ctx, page.ID, page.ProjectID, page.SiteID, kernelNewPath, publishedPath, req.WithRedirect); derr != nil {
		if errors.Is(derr, errOldPathTaken) {
			logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).
				Warn("改 URL 完成后旧路径已不归本页：不处置（由当前归属者负责）")
		} else {
			s.keepPublishReceiptPending(receiptID, "旧路径访问面处置失败")
			logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).
				Error(derr, "改 URL 后旧路径处置失败（DB 已一致，回执留 pending 重放）")

			oldPathSettleFailed = true
		}
	}
	if !oldPathSettleFailed {
		if cerr := s.completePublishReceipt(ctx, receiptID); cerr != nil {
			logger.Scene("page").With("pageId", page.ID).With("receiptId", receiptID).
				Error(cerr, "改 URL 回执结案失败（状态已一致，收敛例程会幂等收尾）")

			s.NotifyPendingReceipt()
		}
	}
	logger.Scene("page").With("pageId", page.ID).With("oldPath", publishedPath).With("newPath", newPath).Info("URL 修改完成")
	return &pagedto.PublishResp{
		PageID: page.ID, Status: publish.StatePublished, ActiveHash: newHash,
		OldPath: publishedPath, DraftPath: newPath,
		PublishedAt: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (s *Service) publishedPathOf(ctx context.Context, page *pagemodel.PageEntity, lang string) (string, error) {
	pub, err := s.model.GetPublication(ctx, page.ID, lang)
	if err == nil && pub != nil {
		return pub.ActivePath, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	if !i18n.SiteLangURLsSeparated(pipeline.SiteLangURLModeOf(ctx, s.project, page.ProjectID)) {
		return page.ActivePathValue(), nil
	}
	return "", nil
}

func (s *Service) updateURLCommitUnderLock(ctx context.Context, page *pagemodel.PageEntity, lang, activeHash, activeCanonicalPath, kernelNewPath, newPath, oldPath, publishedPath string, withRedirect bool, routeLangs []string, plan publish.PublicationPlan, persistPlan bool, receiptID string, receiptSeq int64, artifactRowID string, deps []publish.Dependency) (updated bool, txErr error) {

	activationPlan := (*publish.PublicationPlan)(nil)
	if persistPlan {
		activationPlan = &plan
	}

	txErr = s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		snap, lerr := s.model.LockPageForActivationTx(ctx, tx, page.ProjectID, page.ID)
		if lerr != nil {
			return lerr
		}

		_, withdrawHash, ok := s.updateURLArtifactAtForSite(page.SiteID, kernelNewPath)
		if !ok || withdrawHash != activeHash {
			return errUpdateURLWithdrawn
		}

		if publishedPath != "" && publishedPath != kernelNewPath && s.activeArtifactHashAtForSite(page.SiteID, publishedPath) != "" &&
			s.activeKindAtForSite(page.SiteID, publishedPath) != publish.PublicationRedirect && publishedPath != activeCanonicalPath {
			return errUpdateURLWithdrawn
		}
		if snap.InputVersion != page.InputVersion {
			logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
				With("captured", page.InputVersion).With("current", snap.InputVersion).
				Warn("改 URL 放弃：捕获的输入代次已过期（期间内容或依赖变更）")
			return ErrInputMoved
		}
		if ferr := s.publishWindowFaultHit(); ferr != nil {
			return ferr
		}

		if aerr := s.applyUpdateURL(ctx, tx, updateURLApplyInput{
			Page: page, ArtifactRowID: artifactRowID, ArtifactHash: activeHash, Lang: lang,
			KernelNewPath: kernelNewPath, NewLogicalPath: newPath,
			OldLogicalPath: oldPath, OldKernelPath: publishedPath,
			WithRedirect: withRedirect, Deps: deps, RouteLangs: routeLangs,
			Plan: activationPlan, ReceiptID: receiptSeq,
		}); aerr != nil {
			return aerr
		}
		updated = true
		return nil
	})
	return updated, txErr
}

func (s *Service) settleUpdateURLFailure(ctx context.Context, page *pagemodel.PageEntity, lang, kernelNewPath, receiptID string, updated bool, txErr error) error {
	switch {
	case errors.Is(txErr, errUpdateURLWithdrawn):

		s.keepPublishReceiptPending(receiptID, "新路径访问面已被别的激活替代")
		logger.Scene("page").With("pageId", page.ID).With("newPath", kernelNewPath).
			Warn("改 URL 放弃：锁内发现新路径上的产物已不是本次激活的那一份")
	case !updated && errors.Is(txErr, ErrInputMoved):

		s.keepPublishReceiptPending(receiptID, "访问面已切换但输入代次已过期，留 pending 交收敛判定")
		s.NotifyPendingReceipt()
		logger.Scene("page").With("pageId", page.ID).With("newPath", kernelNewPath).
			Error(txErr, "URL 修改放弃（访问面已切换且输入已变，回执保持 pending 交收敛判定）")
	case !updated:

		s.keepPublishReceiptPending(receiptID, "改 URL 提交段失败")
		logger.Scene("page").With("pageId", page.ID).With("newPath", kernelNewPath).
			Error(txErr, "URL 修改失败（数据库未落定，回执保持 pending 交收敛重放）")
	default:

		s.keepPublishReceiptPending(receiptID, "DB 状态写入失败")
		logger.Scene("page").With("pageId", page.ID).With("newPath", kernelNewPath).
			Error(txErr, "URL 修改 FS 已切换，但 DB 事务失败（线上已生效，恢复会补齐）")
	}
	if errors.Is(txErr, ErrInputMoved) || errors.Is(txErr, errUpdateURLWithdrawn) {
		return mapPublishError(txErr)
	}
	if updated {
		return fmt.Errorf("URL 修改已生效但数据库状态同步失败: %w", txErr)
	}
	return mapPublishError(txErr)
}

func (s *Service) ensureRouteNotOccupied(ctx context.Context, projectID, siteID, path, selfPageID string) error {
	if s.routes == nil {
		return nil
	}
	occupied, err := s.routes.IsPathOccupied(ctx, &pubcontract.IsOccupiedReq{
		ProjectID: projectID, SiteID: siteID, Path: path, ExcludePageID: selfPageID,
	})
	if err != nil {
		return err
	}
	if occupied {
		return ErrPathOccupied
	}
	return nil
}

func siteBaseURL() string {
	return strings.TrimSpace(os.Getenv("WP_SITE_BASE_URL"))
}

func (s *Service) auditOrphanArtifacts(ctx context.Context) (orphans []pagedto.OrphanArtifactResp, checked int, err error) {
	if s == nil || s.store == nil {
		return nil, 0, nil
	}
	owners := []publish.OwnerProvider{
		func(ctx context.Context) ([]string, error) {
			return s.pageArtifactHashes(ctx)
		},
	}
	if s.externalArtifactOwners != nil {
		owners = append(owners, s.externalArtifactOwners)
	}
	found, n, aerr := publish.AuditOrphanArtifacts(ctx, s.store.Root, owners...)
	if aerr != nil {
		return nil, n, aerr
	}
	orphans = make([]pagedto.OrphanArtifactResp, 0, len(found))
	var bytes int64
	for _, o := range found {
		orphans = append(orphans, pagedto.OrphanArtifactResp{Hash: o.Hash, Path: o.Path, Bytes: o.Bytes, Files: o.Files})
		bytes += o.Bytes
	}
	if len(orphans) > 0 {

		logger.Scene("page").With("count", len(orphans)).With("bytes", bytes).
			Info("产物对账发现无人认领的目录（交由产物 GC 按保留期回收）")
	}
	return orphans, n, nil
}

func (s *Service) notifyIndexNow(ctx context.Context, projectID string, paths ...string) {
	if s.project == nil || strings.TrimSpace(projectID) == "" || len(paths) == 0 {
		return
	}
	project, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil || project == nil {
		return
	}
	settings := projectcontract.ParseSiteSettings(project.Settings)
	seo.NotifyIndexNowAsync(siteBaseURL(), settings.IndexNowKey, paths)
}

type updateURLApplyInput struct {
	Page           *pagemodel.PageEntity
	ArtifactRowID  string
	ArtifactHash   string
	Lang           string
	KernelNewPath  string
	NewLogicalPath string

	OldLogicalPath string

	OldKernelPath string
	WithRedirect  bool

	RouteLangs []string

	Deps []publish.Dependency

	Plan *publish.PublicationPlan

	ReceiptID int64
}

func (s *Service) applyUpdateURL(ctx context.Context, tx *gorm.DB, in updateURLApplyInput) error {
	now := time.Now().UTC()
	{
		if merr := s.model.MoveDraftPathTx(ctx, tx, in.Page.ProjectID, in.Page.ID, in.NewLogicalPath, now); merr != nil {
			return merr
		}
		if ferr := s.publishWindowFaultHit(); ferr != nil {
			return ferr
		}
		if merr := s.model.MarkPublishedLangTx(ctx, tx, in.Page.ProjectID, pagemodel.PublicationRecord{
			PageID: in.Page.ID, Lang: in.Lang, ActivePath: in.KernelNewPath,
			ArtifactID: in.ArtifactRowID, ArtifactHash: in.ArtifactHash, PublishedAt: now,
			InputVersion: in.Page.InputVersion,
			ReceiptID:    in.ReceiptID,
		}, pageExcludedFiltered(in.RouteLangs, in.Page)...); merr != nil {
			return merr
		}

		if len(in.Deps) > 0 {
			if derr := s.persistDependenciesTx(ctx, tx, in.Page.ProjectID, in.Page.ID, in.ArtifactRowID, in.Deps); derr != nil {
				return derr
			}
		}
		if merr := s.migratePublishedLangPathsTx(ctx, tx, in); merr != nil {
			return merr
		}

		if in.Plan != nil {
			if perr := s.model.UpdatePublicationPlanRecordTx(ctx, tx, in.Page.ID, in.Lang, *in.Plan, in.Page.DraftVersion, now); perr != nil {
				return perr
			}
		}
		if s.routes == nil {
			return nil
		}
		if rerr := s.renameReservedAllLangsTx(ctx, tx, renameReservedInput{
			ProjectID: in.Page.ProjectID, SiteID: in.Page.SiteID, PageID: in.Page.ID,
			OldLogical: in.OldLogicalPath, NewLogical: in.NewLogicalPath,
			TargetLang: in.Lang, Langs: in.RouteLangs,
		}); rerr != nil {
			return rerr
		}
		if _, aerr := s.routes.ActivateTx(ctx, tx, &pubcontract.ActivateReq{
			ProjectID: in.Page.ProjectID, SiteID: in.Page.SiteID, Path: in.KernelNewPath,
			PageID: in.Page.ID, ArtifactID: in.ArtifactRowID,
		}); aerr != nil {
			return aerr
		}
		if in.OldKernelPath == "" || in.OldKernelPath == in.KernelNewPath {
			return nil
		}
		if in.WithRedirect {

			res, rerr := s.routes.RedirectTx(ctx, tx, &pubcontract.RedirectReq{
				ProjectID: in.Page.ProjectID, SiteID: in.Page.SiteID, OldPath: in.OldKernelPath, PageID: in.Page.ID,
			})
			if rerr != nil {
				return rerr
			}
			if res == nil {
				return fmt.Errorf("%w: %s（redirect 未命中本页占用行）", errOldPathTaken, in.OldKernelPath)
			}
			return nil
		}
		return s.routes.DeactivateTx(ctx, tx, &pubcontract.DeactivateReq{
			ProjectID: in.Page.ProjectID, SiteID: in.Page.SiteID, Path: in.OldKernelPath, PageID: in.Page.ID,
		})
	}
}

func (s *Service) applyRollbackTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, rec pagemodel.PublicationRecord, oldPath string) error {
	if merr := s.model.MarkPublishedLangTx(ctx, tx, projectID, rec); merr != nil {
		return merr
	}
	if s.routes == nil {
		return nil
	}
	if oldPath != "" && oldPath != rec.ActivePath {
		if derr := s.routes.DeactivateTx(ctx, tx, &pubcontract.DeactivateReq{
			ProjectID: projectID, SiteID: siteID, Path: oldPath, PageID: rec.PageID,
		}); derr != nil {
			return derr
		}
	}
	_, aerr := s.routes.ActivateTx(ctx, tx, &pubcontract.ActivateReq{
		ProjectID: projectID, SiteID: siteID, Path: rec.ActivePath, PageID: rec.PageID, ArtifactID: rec.ArtifactID,
	})
	return aerr
}

func sameCanonicalPath(a, b string) bool {
	if a == b {
		return true
	}
	na, errA := publish.NormalizeURL(a)
	nb, errB := publish.NormalizeURL(b)
	return errA == nil && errB == nil && na == nb
}

func (s *Service) settleOldPathLockedForSite(ctx context.Context, pageID, projectID, siteID, newPath, oldPath string, withRedirect bool) error {
	if strings.TrimSpace(oldPath) == "" || sameCanonicalPath(oldPath, newPath) {
		return nil
	}
	pub, pubErr := s.publicationForSite(siteID)
	if pubErr != nil {
		return fmt.Errorf("解析站点发布空间失败: %w", pubErr)
	}
	loc, perr := s.prepareOldPathSettleForSite(pub, newPath, oldPath, withRedirect)
	if perr != nil {
		return perr
	}

	var redirectCandidates []string
	txErr := s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		if _, lerr := s.model.LockPageForActivationTx(ctx, tx, projectID, pageID); lerr != nil {
			return lerr
		}
		return s.withPaths([]string{sitePathLockKey(siteID, newPath), sitePathLockKey(siteID, oldPath)}, func() error {

			ledgerPaths, cerr := s.model.PublicationActivePathsTx(ctx, tx, pageID)
			if cerr != nil {
				return cerr
			}
			stillOurs := false
			for _, p := range ledgerPaths {
				if p == oldPath {
					stillOurs = false
					break
				}
				if p == newPath {
					stillOurs = true
				}
			}
			if !stillOurs {
				logger.Scene("publication").With("pageId", pageID).With("newPath", newPath).
					Warn("旧路径处置复核：账本已不指向本次目标，不处置")
				return errOldPathTaken
			}
			if werr := s.writeOldPathSettleTx(ctx, tx, projectID, siteID, pageID, oldPath, withRedirect); werr != nil {
				return werr
			}
			if withRedirect && s.routes != nil {
				if cands, rerr := s.routes.ListRedirectPathsTx(ctx, tx, &pubcontract.ListRedirectPathsReq{
					ProjectID: projectID, PageID: pageID,
				}); rerr == nil {
					redirectCandidates = cands
				}
			}
			return nil
		})
	})
	if txErr != nil {
		return txErr
	}

	if ferr := s.settleOldPathFS(pub, oldPath, withRedirect, loc); ferr != nil {
		return fmt.Errorf("旧路径访问面处置失败 %s: %w", oldPath, ferr)
	}
	if withRedirect && loc != nil && pub != nil {
		for _, cand := range redirectCandidates {
			cand = strings.TrimSpace(cand)
			if cand == "" || cand == oldPath || cand == newPath {
				continue
			}
			st, ierr := pub.Inspect(cand)
			if ierr != nil || st == nil || st.Kind != publish.PublicationRedirect || st.Redirect == nil {
				continue
			}
			if strings.TrimSpace(st.Redirect.TargetPath) == oldPath {
				if aerr := pub.Activate(cand, *loc); aerr != nil {
					return aerr
				}
			}
		}
	}
	return nil
}

func (s *Service) prepareOldPathSettleForSite(pub publish.PublicationStore, newPath, oldPath string, withRedirect bool) (*publish.Locator, error) {
	if strings.TrimSpace(oldPath) == "" || oldPath == newPath {
		return nil, nil
	}
	if !withRedirect {
		return nil, nil
	}
	if s.store == nil || pub == nil {
		return nil, nil
	}
	ra, rerr := publish.NewRedirectArtifact(newPath, 301)
	if rerr != nil {
		return nil, rerr
	}
	loc, perr := s.store.PutRedirect(ra)
	if perr != nil {
		return nil, perr
	}
	return &loc, nil
}

var errOldPathTaken = errors.New("旧路径已被其它归属者占用或改写")

func containsPath(paths []string, path string) bool {
	for _, p := range paths {
		if p == path {
			return true
		}
	}
	return false
}

func sitePathLockKey(siteID, path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if siteID = strings.TrimSpace(siteID); siteID != "" {
		return siteID + ":" + path
	}
	return path
}

func (s *Service) writeOldPathSettleTx(ctx context.Context, tx *gorm.DB, projectID, siteID, pageID, oldPath string,
	withRedirect bool) error {
	if strings.TrimSpace(oldPath) == "" {
		return nil
	}
	return s.settleRouteWrite(ctx, tx, projectID, siteID, pageID, oldPath, withRedirect)
}

func (s *Service) settleRouteWrite(ctx context.Context, tx *gorm.DB, projectID, siteID, pageID, oldPath string, withRedirect bool) error {
	if s.routes != nil {
		if withRedirect {

			res, rerr := s.routes.RedirectTx(ctx, tx, &pubcontract.RedirectReq{
				ProjectID: projectID, SiteID: siteID, OldPath: oldPath, PageID: pageID,
			})
			if isRouteOccupiedErr(rerr) {
				return fmt.Errorf("%w: %s（redirect 未命中本页占用行，已归他人）", errOldPathTaken, oldPath)
			}
			if rerr != nil {
				return rerr
			}
			if res == nil {
				return fmt.Errorf("%w: %s（redirect 未命中本页占用行）", errOldPathTaken, oldPath)
			}
		} else {

			owned, oerr := s.routes.ListActivePaths(ctx, &pubcontract.ListActivePathsReq{
				ProjectID: projectID, PageID: pageID,
			})
			if oerr != nil {
				return oerr
			}
			if !containsPath(owned, oldPath) {
				return fmt.Errorf("%w: %s", errOldPathTaken, oldPath)
			}
			if derr := s.routes.DeactivateTx(ctx, tx, &pubcontract.DeactivateReq{
				ProjectID: projectID, SiteID: siteID, Path: oldPath, PageID: pageID,
			}); derr != nil {
				return derr
			}
		}
	}
	return nil
}

func isRouteOccupiedErr(err error) bool {
	return err != nil && errors.Is(err, facing.New(pubenums.ErrRouteOccupied))
}

func (s *Service) settleOldPathFS(pub publish.PublicationStore, oldPath string, withRedirect bool, loc *publish.Locator) error {
	if !withRedirect {
		if pub == nil {
			return nil
		}
		if derr := pub.Deactivate(oldPath); derr != nil {
			return fmt.Errorf("解除访问面激活失败 %s: %w", oldPath, derr)
		}
		return nil
	}
	if loc == nil || pub == nil {
		return nil
	}
	if aerr := pub.Activate(oldPath, *loc); aerr != nil {
		return aerr
	}
	logger.Scene("page").With("oldPath", oldPath).Info("旧路径的 301 已落盘并激活")
	return nil
}

// TODO(multi-site): 测试/调用方未传 siteID 时仍回退 s.publication；携带 siteID 的调用方请使用 InspectPublicationPathForSite。
func (s *Service) InspectPublicationPath(path string) (string, bool) {
	if s == nil {
		return "", false
	}
	return inspectPublicationPathWithPub(s.publication, path)
}

func (s *Service) InspectPublicationPathForSite(siteID, path string) (string, bool) {
	if s == nil {
		return "", false
	}
	pub, err := s.publicationForSite(siteID)
	if err != nil {
		return "", false
	}
	return inspectPublicationPathWithPub(pub, path)
}

func inspectPublicationPathWithPub(pub publish.PublicationStore, path string) (string, bool) {
	if pub == nil {
		return "", false
	}
	st, err := pub.Inspect(path)
	if err != nil || st == nil || st.Kind == publish.PublicationNone || st.Locator == nil {
		return "", false
	}
	return strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key), true
}

func (s *Service) activeKindAtForSite(siteID, path string) string {
	if s == nil {
		return ""
	}
	pub, err := s.publicationForSite(siteID)
	if err != nil {
		return ""
	}
	state, err := pub.Inspect(path)
	if err != nil || state == nil {
		return ""
	}
	return state.Kind
}

func (s *Service) activeArtifactHashAtForSite(siteID, path string) string {
	if s == nil {
		return ""
	}
	pub, err := s.publicationForSite(siteID)
	if err != nil {
		return ""
	}
	return activeArtifactHashAtWithPub(pub, path)
}

func activeArtifactHashAtWithPub(pub publish.PublicationStore, path string) string {
	if pub == nil {
		return ""
	}
	state, err := pub.Inspect(path)
	if err != nil || state == nil || state.Locator == nil {
		return ""
	}
	return strings.TrimPrefix(state.Locator.Key, "artifacts/")
}

func (s *Service) updateURLArtifactAtForSite(siteID, path string) (*publish.Artifact, string, bool) {
	if s == nil {
		return nil, "", false
	}
	pub, err := s.publicationForSite(siteID)
	if err != nil {
		return nil, "", false
	}
	return s.updateURLArtifactAtWithPub(pub, path)
}

func (s *Service) updateURLArtifactAtWithPub(pub publish.PublicationStore, path string) (*publish.Artifact, string, bool) {
	if s == nil || pub == nil || s.store == nil {
		return nil, "", false
	}
	state, err := pub.Inspect(path)
	if err != nil || state == nil || state.Kind != publish.PublicationPage || state.Locator == nil {
		return nil, "", false
	}
	art, aerr := s.store.GetArtifact(*state.Locator)
	if aerr != nil || art == nil || art.CanonicalPath != path {
		return nil, "", false
	}
	hash := strings.TrimPrefix(state.Locator.Key, "artifacts/")
	if hash == "" {
		hash = art.Hash
	}
	return art, hash, true
}

func (s *Service) ensureUpdateURLArtifactRow(ctx context.Context, page *pagemodel.PageEntity, hash, fromArtifactID, lang string) (string, []publish.Dependency, error) {
	if strings.TrimSpace(hash) == "" {
		return "", nil, errors.New("改 URL 恢复：产物 hash 为空")
	}
	if existing, derr := s.artifacts.Detail(ctx, &artifactcontract.DetailReq{PageID: page.ID, Hash: hash}); derr == nil && existing != nil && existing.ID != "" {
		return existing.ID, nil, nil
	}
	source := json.RawMessage(nil)
	if id := strings.TrimSpace(fromArtifactID); id != "" {
		if old, oerr := s.artifacts.DetailByID(ctx, &artifactcontract.DetailByIDReq{ID: id}); oerr == nil && old != nil {
			source = old.SourceDocument
		}
	}
	if len(source) == 0 {
		source = page.DraftDocument
		logger.Scene("page").With("pageId", page.ID).With("hash", hash).
			Warn("改 URL 恢复：取不到活动产物的冻结源文档，回退当前草稿归档（该产物行的 source_document 可能与产物字节不符）")
	}
	rowID, deps, aerr := s.ensureArtifactRow(ctx, page, hash, source, lang)
	if aerr != nil {
		return "", nil, aerr
	}

	return rowID, deps, nil
}

// syncOtherLangFS 在逻辑路径迁移提交后，把其它已发布语种的访问面软链从旧本地化路径迁到新路径。
func (s *Service) syncOtherLangFS(ctx context.Context, page *pagemodel.PageEntity, targetLang, oldLogical, newLogical string, withRedirect bool) error {
	if s == nil || page == nil {
		return nil
	}
	pubStore, perr := s.publicationForSite(page.SiteID)
	if perr != nil {
		return fmt.Errorf("解析站点发布空间失败: %w", perr)
	}
	pubs, err := s.model.ListPublications(ctx, page.ID)
	if err != nil {
		return err
	}
	rule := s.langURLRuleOf(ctx, page.ProjectID)
	for _, pub := range pubs {
		if strings.EqualFold(pub.Lang, targetLang) || strings.TrimSpace(pub.ArtifactHash) == "" {
			continue
		}
		pubLang := buildLang(pub.Lang)
		oldPath, oerr := sitePath(rule, pubLang, oldLogical)
		newPath, nerr := sitePath(rule, pubLang, newLogical)
		if oerr != nil || nerr != nil || oldPath == "" || oldPath == newPath {
			continue
		}
		loc := publish.ArtifactLocator(pub.ArtifactHash)
		if aerr := pubStore.Activate(newPath, loc); aerr != nil {
			return fmt.Errorf("迁移 %s 新路径 %s 失败: %w", pub.Lang, newPath, aerr)
		}
		if !withRedirect {
			if derr := pubStore.Deactivate(oldPath); derr != nil {
				return fmt.Errorf("停用 %s 旧路径 %s 失败: %w", pub.Lang, oldPath, derr)
			}
			continue
		}
		if s.store == nil {
			continue
		}
		ra, rerr := publish.NewRedirectArtifact(newPath, 301)
		if rerr != nil {
			return rerr
		}
		rl, perr := s.store.PutRedirect(ra)
		if perr != nil {
			return perr
		}
		if aerr := pubStore.Activate(oldPath, rl); aerr != nil {
			return fmt.Errorf("激活 %s 旧路径重定向失败: %w", pub.Lang, aerr)
		}
	}
	return nil
}
