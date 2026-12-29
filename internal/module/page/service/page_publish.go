package pageservice

import (
	"context"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"go_wp/internal/builder/publish"
	artifactcontract "go_wp/internal/module/artifact/contract"
	artifactenums "go_wp/internal/module/artifact/enums"
	l10ncontract "go_wp/internal/module/l10n/contract"
	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/builder"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/l10n"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
	"gorm.io/gorm"
	"strings"
	"time"
)

const systemCreator = ""

func (s *Service) Build(ctx context.Context, req *pagedto.BuildReq) (res *pagedto.PublishResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, ErrInvalidParam
	}
	page, err := s.getExistingPage(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if req.ExpectedVersion > 0 && req.ExpectedVersion != page.DraftVersion {
		return nil, ErrDraftVersionConflict
	}
	if err := verifyDraftDigest(page, req.DocumentDigest); err != nil {
		return nil, err
	}

	manual := len(req.AuditDocument) != 0
	if manual {
		if !req.Performance || req.ExpectedVersion != page.DraftVersion {
			return nil, ErrInvalidParam
		}
		_, doc, err := validateDraft(page.DraftPath, req.AuditDocument)
		if err != nil {
			return nil, err
		}
		page.DraftDocument = doc
	}

	lang := buildLang(req.Lang)

	if pageExcludesLang(page, lang) {
		return nil, ErrPageLangExcluded
	}

	plan, persistPlan, err := s.publicationPlanFor(ctx, page, lang)
	if err != nil {
		return nil, err
	}
	// 主题结构绑定在编译期合并；冻结输入必须基于合并后的文档，否则主题绑定的结构模板
	// 会在发布编译时被误判为“不在本次冻结输入中”。
	frozenDoc := page.DraftDocument
	if merged, merr := s.mergeAppearanceForSite(ctx, page.ProjectID, page.SiteID, frozenDoc); merr != nil {
		return nil, merr
	} else if len(merged) > 0 {
		frozenDoc = merged
	}
	frozenRefs, err := s.freezeReferences(ctx, page.ProjectID, frozenDoc)
	if err != nil {
		return nil, err
	}
	plan.References = frozenRefs.Unwrap()
	persistPlan = true
	path, err := s.sitePathOfWithPlan(ctx, lang, page, &plan)
	if err != nil {
		return nil, err
	}
	if manual {
		return s.inspectDraftPerformance(ctx, page, path, lang, &plan)
	}
	logger.Scene("build").With("pageId", page.ID).With("lang", lang).With("path", path).
		With("planHash", plan.Hash()).Info("开始构建")
	artifact, err := s.compilePageArtifact(ctx, page, path, lang, page.DraftDocument, &plan)
	if err != nil {
		logger.Scene("build").With("pageId", page.ID).Error(err, "构建失败")
		return nil, mapPublishError(err)
	}
	hash := artifact.Hash

	artifactID, deps, err := s.ensureArtifactRow(ctx, page, hash, page.DraftDocument, lang)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()

	if err = s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		if derr := s.persistDependenciesTx(ctx, tx, page.ProjectID, page.ID, artifactID, deps); derr != nil {
			return derr
		}

		if persistPlan {
			if perr := s.model.UpdatePublicationPlanRecordTx(ctx, tx, page.ID, lang, plan, page.DraftVersion, now); perr != nil {
				return perr
			}
		}

		return s.model.MarkStagedLangTx(ctx, tx, page.ProjectID, page.ID, lang, artifactID, hash, page.DraftVersion, now)
	}); err != nil {
		logger.Scene("build").With("pageId", page.ID).With("artifactID", artifactID).Error(err, "依赖记录/暂存指针写入失败")
		return nil, err
	}

	s.inspectBuiltArtifact(ctx, page.ProjectID, hash, path, lang, s.pathListedInSitemapForSite(page.SiteID, path))
	logger.Scene("build").With("pageId", page.ID).With("hash", hash).Info("构建完成")
	res = &pagedto.PublishResp{
		PageID: page.ID, Status: publish.StateReady,
		StagedHash: hash, DraftPath: page.DraftPath,
	}
	if req.Performance {
		res.Performance, err = s.performance.checkBuild(ctx, performanceKey(page, lang, artifact), artifact.Entries["index.html"])
		if err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (s *Service) Publish(ctx context.Context, req *pagedto.PublishReq) (res *pagedto.PublishResp, err error) {
	return s.publish(ctx, req, true)
}

func (s *Service) PublishAllLanguages(ctx context.Context, req *pagedto.PublishReq) (res *pagedto.PublishAllResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, ErrInvalidParam
	}
	page, err := s.getExistingPage(ctx, req.ID)
	if err != nil {
		return nil, err
	}

	langs, err := s.publishLangsOf(ctx, page.ProjectID)
	if err != nil {
		return nil, err
	}
	// 冻结快照必须基于合并站点外观后的文档，否则站点结构模板及其内嵌块不会进入冻结输入与依赖登记。
	frozenDoc := page.DraftDocument
	if merged, merr := s.mergeAppearanceForSite(ctx, page.ProjectID, page.SiteID, frozenDoc); merr != nil {
		return nil, merr
	} else if len(merged) > 0 {
		frozenDoc = merged
	}
	references, err := s.freezeReferences(ctx, page.ProjectID, frozenDoc)
	if err != nil {
		return nil, err
	}
	ctx = pipeline.WithReferenceSnapshot(ctx, references)
	ctx = withTargetLangs(ctx, pageExcludedFiltered(langs, page))
	res = &pagedto.PublishAllResp{
		PageID:  page.ID,
		Results: make([]pagedto.LangPublishResp, 0, len(langs)),
	}
	logger.Scene("publication").With("pageId", page.ID).
		With("langs", strings.Join(langs, ",")).Info("一键发布全部启用语言")
	for _, lang := range langs {
		if cerr := ctx.Err(); cerr != nil {
			res.Results = append(res.Results, pagedto.LangPublishResp{
				Lang: lang, Status: "failed", Error: cerr.Error(),
			})
			break
		}

		if pageExcludesLang(page, lang) {
			res.Results = append(res.Results, pagedto.LangPublishResp{Lang: lang, Status: langPublishSkipped})
			res.Skipped++
			continue
		}
		if _, berr := s.Build(ctx, &pagedto.BuildReq{ID: req.ID, Lang: lang}); berr != nil {
			logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
				Error(berr, "一键发布：语言构建失败")
			res.Results = append(res.Results, pagedto.LangPublishResp{
				Lang: lang, Status: "failed", Error: berr.Error(),
			})
			continue
		}
		pr, perr := s.publish(ctx, &pagedto.PublishReq{ID: req.ID, Lang: lang}, false)
		if perr != nil {
			logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
				Error(perr, "一键发布：语言发布失败")
			res.Results = append(res.Results, pagedto.LangPublishResp{
				Lang: lang, Status: "failed", Error: perr.Error(),
			})
			continue
		}
		item := pagedto.LangPublishResp{Lang: lang, Status: "ok"}
		if pr != nil {
			item.ActiveHash = pr.ActiveHash
		}
		res.Results = append(res.Results, item)
		res.Published++
	}
	return res, nil
}

func (s *Service) publish(ctx context.Context, req *pagedto.PublishReq, refreshPeers bool) (res *pagedto.PublishResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return nil, ErrInvalidParam
	}
	page, err := s.getExistingPage(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if err := verifyDraftDigest(page, req.DocumentDigest); err != nil {
		return nil, err
	}
	lang := buildLang(req.Lang)

	if pageExcludesLang(page, lang) {
		return nil, ErrPageLangExcluded
	}

	plan, persistPlan, err := s.publicationPlanFor(ctx, page, lang)
	if err != nil {
		return nil, err
	}
	requiredLangs := pageExcludedFiltered(plan.SiteLangs, page)
	path, err := s.sitePathOfWithPlan(ctx, lang, page, &plan)
	if err != nil {
		return nil, err
	}
	logger.Scene("publication").With("pageId", page.ID).With("lang", lang).With("path", path).
		With("planHash", plan.Hash()).Info("开始发布")

	stagedArt, err := s.stagedArtifactOf(ctx, page, lang)
	if err != nil {
		return nil, err
	}
	if stagedArt.ArtifactKey == "" || stagedArt.PageID != page.ID {
		return nil, ErrNoStagedArtifact
	}

	s.persistDependenciesFromManifest(ctx, page.ProjectID, page.ID, stagedArt.ID, stagedArt.Manifest)

	if err = s.ensureRouteNotOccupied(ctx, page.ProjectID, page.SiteID, path, page.ID); err != nil {
		logger.Scene("publication").With("pageId", page.ID).With("path", path).Warn("发布被拒绝：路径已被占用")
		return nil, err
	}
	// 构建期预检：本批冻结的全部语种路径都要能落到 page_routes。
	// 预检不代替激活事务里的最终并发裁决。
	if err = s.precheckFrozenRoutes(ctx, page, &plan); err != nil {
		logger.Scene("publication").With("pageId", page.ID).Warn("发布被拒绝：冻结路径预检未通过")
		return nil, err
	}
	// 跨批次重定向环：本批 301 与库里已有重定向拼起来成环时拒绝激活，
	// 否则访客会被永久重定向在两个地址之间。
	if err = s.precheckRedirectCycle(ctx, page, &plan); err != nil {
		logger.Scene("publication").With("pageId", page.ID).Warn("发布被拒绝：重定向计划与已有重定向构成环")
		return nil, err
	}

	compiled, compileErr := s.compilePageArtifact(ctx, page, path, lang, page.DraftDocument, &plan)
	if compileErr != nil {
		logger.Scene("build").With("pageId", page.ID).Error(compileErr, "发布前复构建失败")
		return nil, mapPublishError(compileErr)
	}
	built := compiled.Hash
	if built != stagedArt.ArtifactHash {
		refreshed, rerr := s.refreshStaleStagedArtifact(ctx, page, lang, path, built, stagedArt, plan)
		if rerr != nil {
			return nil, rerr
		}
		built = refreshed
	}

	// 在开启回执、事务和路径锁之前核验本次实际产物。未经过画布构建的调用也必须通过。
	if err := s.performance.require(ctx, performanceKey(page, lang, compiled), compiled.Entries["index.html"]); err != nil {
		return nil, err
	}
	fromArtifactID := s.publishedArtifactIDOf(ctx, page, lang)

	oldPath, perr := s.publishedPathOf(ctx, page, lang)
	if perr != nil {
		return nil, perr
	}

	receiptID, rerr := s.beginPublishReceipt(ctx, publishReceiptInput{
		Action:    pubcontract.ReceiptActionSwitchActive,
		ProjectID: page.ProjectID, SiteID: page.SiteID, PageID: page.ID, Path: path, Lang: lang,
		FromArtifactID: fromArtifactID, ToArtifactID: stagedArt.ID, OldPath: oldPath, Redirect: plannedRedirect(plan, oldPath, path),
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

	activationPlan := (*publish.PublicationPlan)(nil)
	if persistPlan {
		activationPlan = &plan
	}

	now := time.Now().UTC()
	hash := ""
	activated := false
	txErr := s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		snap, lerr := s.model.LockPageForActivationTx(ctx, tx, page.ProjectID, page.ID)
		if lerr != nil {
			return lerr
		}
		if snap.InputVersion != page.InputVersion {

			logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
				With("captured", page.InputVersion).With("current", snap.InputVersion).
				Warn("发布放弃：捕获的输入代次已过期（期间内容或依赖变更）")
			return ErrInputMoved
		}

		if serr := s.publisher.VerifyArtifactAtPath(path, stagedArt.ArtifactHash); serr != nil {
			return serr
		}
		if stagedArt.ArtifactHash != built {

			return ErrRebuildRequired
		}

		if ferr := s.publishWindowFaultHit(); ferr != nil {
			return ferr
		}

		if merr := s.model.MarkPublishedLangTx(ctx, tx, page.ProjectID, pagemodel.PublicationRecord{
			PageID: page.ID, Lang: lang, ActivePath: path,
			ArtifactID: stagedArt.ID, ArtifactHash: stagedArt.ArtifactHash, PublishedAt: now,
			InputVersion: page.InputVersion,

			ReceiptID: receiptSeq,
		}, requiredLangs...); merr != nil {
			return merr
		}
		if activationPlan != nil {
			if perr := s.model.UpdatePublicationPlanRecordTx(ctx, tx, page.ID, lang, *activationPlan, page.DraftVersion, now); perr != nil {
				return perr
			}
		}
		// 路由唯一性裁决必须在切换磁盘符号链接之前完成，避免同路径并发发布时后到者短暂覆盖线上产物。
		if err := s.activatePageRouteTx(ctx, tx, page, oldPath, path, stagedArt.ID); err != nil {
			return err
		}

		pub, perr := s.publicationForSite(page.SiteID)
		if perr != nil {
			return fmt.Errorf("解析站点发布空间失败: %w", perr)
		}
		if aerr := s.withPath(page.SiteID+":"+path, func() error {
			return pub.Activate(path, publish.ArtifactLocator(stagedArt.ArtifactHash))
		}); aerr != nil {
			logger.Scene("build").With("pageId", page.ID).Error(aerr, "激活失败（线上保持不变）")
			return fmt.Errorf("激活失败（线上版本保持不变）: %w", aerr)
		}
		activated = true
		hash = stagedArt.ArtifactHash
		if ferr := s.postSwitchFaultHit(); ferr != nil {
			return ferr
		}
		return nil
	})
	if txErr != nil {
		if !activated {

			s.abortPublishReceipt(ctx, receiptID, "提交段未切换访问面")
			logger.Scene("publication").With("pageId", page.ID).Error(txErr, "发布失败（访问面未切换）")
			return nil, mapPublishError(txErr)
		}

		s.keepPublishReceiptPending(receiptID, "DB 激活状态写入失败")
		logger.Scene("publication").With("pageId", page.ID).With("hash", hash).
			Error(txErr, "发布 FS 已激活，但 DB 激活状态事务失败（线上已生效，交收敛判定）")
		return nil, fmt.Errorf("发布已生效但数据库状态同步失败: %w", txErr)
	}

	oldPathSettleFailed := false
	if s.routes != nil && oldPath != "" && !sameCanonicalPath(oldPath, path) {
		if derr := s.settleOldPathLockedForSite(ctx, page.ID, page.ProjectID, page.SiteID, path, oldPath, plannedRedirect(plan, oldPath, path)); derr != nil {
			if errors.Is(derr, errOldPathTaken) {
				logger.Scene("publication").With("pageId", page.ID).With("oldPath", oldPath).
					Warn("发布后旧路径已不归本页：不处置（由当前归属者负责）")
			} else {
				s.keepPublishReceiptPending(receiptID, "旧路径访问面处置失败")
				logger.Scene("publication").With("pageId", page.ID).With("oldPath", oldPath).
					Error(derr, "发布后旧路径处置失败（DB 已一致，回执留 pending 重放）")
				oldPathSettleFailed = true
			}
		}
	}

	if !oldPathSettleFailed {
		if cerr := s.completePublishReceipt(ctx, receiptID); cerr != nil {
			logger.Scene("publication").With("pageId", page.ID).With("receiptId", receiptID).
				Error(cerr, "发布回执结案失败（状态已一致，收敛例程会幂等收尾）")

			s.NotifyPendingReceipt()
		}
	}
	logger.Scene("publication").With("pageId", page.ID).With("hash", hash).Info("发布完成")

	s.scheduleSiteFilesRefresh(ctx, page.ProjectID)
	if oldPath != path {
		s.invalidateActionTarget(ctx, page.ID)
	}
	s.notifyIndexNow(ctx, page.ProjectID, path)

	if refreshPeers {
		s.refreshPeerLocaleLinks(ctx, page, plan, lang)
	}
	s.enqueueAutoL10n(ctx, page.ProjectID, page.ID)
	return &pagedto.PublishResp{
		PageID: page.ID, Status: publish.StatePublished, ActiveHash: hash,
		DraftPath: page.DraftPath, PublishedAt: now.Format(time.RFC3339),
	}, nil
}

// 正常发布和回执前滚必须在写语言账本的同一事务里把新路径占位转为激活。
// 旧路径的 DB 路由撤除与物理访问面撤链/301 统一交由提交后的 settleOldPathLockedForSite 完成，
// 避免在事务内提前删除旧路由导致提交后归属复核误判 errOldPathTaken 而永久跳过物理撤链。
func (s *Service) activatePageRouteTx(ctx context.Context, tx *gorm.DB, page *pagemodel.PageEntity, _, path, artifactID string) error {
	if s.routes == nil {
		return nil
	}
	if _, aerr := s.routes.ActivateTx(ctx, tx, &pubcontract.ActivateReq{
		ProjectID: page.ProjectID, SiteID: page.SiteID, Path: path, PageID: page.ID, ArtifactID: artifactID,
	}); aerr != nil {
		return fmt.Errorf("访问面已切换但路径归属复验失败（另一实体已接管该路径）: %w", aerr)
	}

	return nil
}

func (s *Service) siteSettingsOf(ctx context.Context, projectID string) projectcontract.SiteSettings {
	if s.project == nil || strings.TrimSpace(projectID) == "" {
		return projectcontract.SiteSettings{}
	}
	project, err := s.project.Detail(ctx, &projectcontract.DetailReq{ID: projectID})
	if err != nil || project == nil {
		return projectcontract.SiteSettings{}
	}
	return projectcontract.ParseSiteSettings(project.Settings)
}

func (s *Service) refreshPeerLocaleLinks(ctx context.Context, page *pagemodel.PageEntity, plan publish.PublicationPlan, lang string) {
	if s == nil || page == nil || ctx.Err() != nil {
		return
	}

	if len(plan.SiteLangs) <= 1 || len(plan.SiteLangs) > maxCrossLinkRefreshLangs {
		return
	}
	pubs, err := s.model.ListPublications(ctx, page.ID)
	if err != nil {
		logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
			Error(err, "互指刷新跳过：读取本页发布状态失败")
		return
	}

	published := make(map[string]string, len(pubs))
	for i := range pubs {
		if pubs[i].ActivePath != "" && planHasLang(plan, pubs[i].Lang) {
			published[pubs[i].Lang] = pubs[i].ArtifactHash
		}
	}
	if len(published) <= 1 {
		return
	}
	refreshed := make([]string, 0, len(published)-1)
	for _, peer := range plan.SiteLangs {
		if ctx.Err() != nil {
			break
		}
		if peer == lang {
			continue
		}
		activeHash, ok := published[peer]
		if !ok {

			continue
		}

		if s.refreshPeerLocaleLink(ctx, page, peer, activeHash) {
			refreshed = append(refreshed, peer)
		}
	}
	if len(refreshed) > 0 {

		logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
			With("refreshed", strings.Join(refreshed, ",")).
			Info("互指刷新完成：其余已发布语言已重建为与新发布面互指")
	}
}

const maxCrossLinkRefreshLangs = 32

func (s *Service) refreshPeerLocaleLink(ctx context.Context, page *pagemodel.PageEntity, peerLang, activeHash string) bool {

	peerPlan, ok := s.frozenPublicationPlan(ctx, page, peerLang)
	if !ok {
		return false
	}

	staging, serr := s.model.GetStaging(ctx, page.ID, peerLang)
	if serr != nil || staging == nil || staging.DraftVersion != page.DraftVersion {
		return false
	}
	path, perr := s.sitePathOfWithPlan(ctx, peerLang, page, peerPlan)
	if perr != nil {
		logger.Scene("publication").With("pageId", page.ID).With("lang", peerLang).
			Error(perr, "互指刷新跳过：语言访问路径解析失败")
		return false
	}
	peerArtifact, berr := s.compilePageArtifact(ctx, page, path, peerLang, page.DraftDocument, peerPlan)
	if berr != nil {
		logger.Scene("publication").With("pageId", page.ID).With("lang", peerLang).
			Error(berr, "互指刷新跳过：按冻结计划重编译失败")
		return false
	}
	candidate := peerArtifact.Hash
	if candidate == activeHash {

		return false
	}
	logger.Scene("publication").With("pageId", page.ID).With("lang", peerLang).
		With("from", activeHash).With("to", candidate).
		Info("互指刷新：其余语言已上线的这一份重新构建并激活")
	if _, perr = s.publish(ctx, &pagedto.PublishReq{ID: page.ID, Lang: peerLang}, false); perr != nil {
		logger.Scene("publication").With("pageId", page.ID).With("lang", peerLang).
			Error(perr, "互指刷新失败（保持原状，等待下一次发布或重建收敛）")
		return false
	}
	return true
}

func (s *Service) Rollback(ctx context.Context, req *pagedto.RollbackReq) (res *pagedto.PublishResp, err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" || strings.TrimSpace(req.TargetHash) == "" {
		return nil, ErrInvalidParam
	}
	page, err := s.getExistingPage(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	logger.Scene("page").With("pageId", page.ID).With("targetHash", req.TargetHash).Info("开始回滚")
	targetArt, err := s.artifacts.Detail(ctx, &artifactcontract.DetailReq{PageID: page.ID, Hash: req.TargetHash})
	if err != nil {
		logger.Scene("page").With("pageId", page.ID).Error(err, "回滚目标产物缺失")
		return nil, ErrRollbackTargetMiss
	}

	lang := buildLang(req.Lang)
	if strings.TrimSpace(targetArt.Lang) != "" {
		lang = targetArt.Lang
	}
	if err = s.ensureRouteNotOccupied(ctx, page.ProjectID, page.SiteID, targetArt.CanonicalPath, page.ID); err != nil {
		logger.Scene("page").With("pageId", page.ID).With("path", targetArt.CanonicalPath).Warn("回滚被拒绝：目标路径已被占用")
		return nil, err
	}
	oldPath, perr := s.publishedPathOf(ctx, page, lang)
	if perr != nil {
		return nil, perr
	}
	fromArtifactID := s.publishedArtifactIDOf(ctx, page, lang)
	receiptID, rerr := s.beginPublishReceipt(ctx, publishReceiptInput{
		Action:    pubcontract.ReceiptActionRollback,
		ProjectID: page.ProjectID, SiteID: page.SiteID, PageID: page.ID, Path: targetArt.CanonicalPath, Lang: lang,
		FromArtifactID: fromArtifactID, ToArtifactID: targetArt.ID, OldPath: oldPath,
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

	now := time.Now().UTC()
	rolledBack := false
	txErr := s.model.TransactionScoped(ctx, page.ProjectID, func(tx *gorm.DB) error {
		if _, lerr := s.model.LockPageForActivationTx(ctx, tx, page.ProjectID, page.ID); lerr != nil {
			return lerr
		}

		if ferr := s.publishWindowFaultHit(); ferr != nil {
			return ferr
		}
		if verr := s.publisher.ArtifactExists(targetArt.ArtifactHash); verr != nil {
			return verr
		}
		// 路由唯一性裁决与账本写入必须先于磁盘访问面切换，避免回滚覆盖他人线上内容。
		if aerr := s.applyRollbackTx(ctx, tx, page.ProjectID, page.SiteID, pagemodel.PublicationRecord{
			PageID: page.ID, Lang: lang, ActivePath: targetArt.CanonicalPath,
			ArtifactID: targetArt.ID, ArtifactHash: targetArt.ArtifactHash, PublishedAt: now,

			ReceiptID: receiptSeq,
		}, oldPath); aerr != nil {
			return aerr
		}
		pub, perr := s.publicationForSite(page.SiteID)
		if perr != nil {
			return fmt.Errorf("解析站点发布空间失败: %w", perr)
		}
		if aerr := s.withPath(page.SiteID+":"+targetArt.CanonicalPath, func() error {
			return pub.Activate(targetArt.CanonicalPath, publish.ArtifactLocator(targetArt.ArtifactHash))
		}); aerr != nil {
			logger.Scene("build").With("pageId", page.ID).Error(aerr, "回滚失败")
			return fmt.Errorf("回滚激活失败（线上版本保持不变）: %w", aerr)
		}
		rolledBack = true

		if ferr := s.postSwitchFaultHit(); ferr != nil {
			return ferr
		}
		return nil
	})
	if txErr != nil {
		if !rolledBack {
			s.abortPublishReceipt(ctx, receiptID, "访问面切换失败")
			logger.Scene("page").With("pageId", page.ID).Error(txErr, "回滚失败（访问面未切换）")
			return nil, mapPublishError(txErr)
		}

		s.keepPublishReceiptPending(receiptID, "DB 激活状态写入失败")
		logger.Scene("page").With("pageId", page.ID).With("hash", req.TargetHash).
			Error(txErr, "回滚 FS 已激活，但 DB 激活状态事务失败（线上已生效，交收敛判定）")
		return nil, fmt.Errorf("回滚已生效但数据库状态同步失败: %w", txErr)
	}

	oldPathSettleFailed := false
	if s.routes != nil && oldPath != "" && !sameCanonicalPath(oldPath, targetArt.CanonicalPath) {
		if derr := s.settleOldPathLockedForSite(ctx, page.ID, page.ProjectID, page.SiteID, targetArt.CanonicalPath, oldPath, false); derr != nil {
			if errors.Is(derr, errOldPathTaken) {
				logger.Scene("publication").With("pageId", page.ID).With("oldPath", oldPath).
					Warn("回滚后旧路径已不归本页：不处置（由当前归属者负责）")
			} else {
				s.keepPublishReceiptPending(receiptID, "旧路径访问面处置失败")
				logger.Scene("publication").With("pageId", page.ID).With("oldPath", oldPath).
					Error(derr, "回滚后旧路径处置失败（DB 已一致，回执留 pending 重放）")
				oldPathSettleFailed = true
			}
		}
	}
	if !oldPathSettleFailed {
		if cerr := s.completePublishReceipt(ctx, receiptID); cerr != nil {
			logger.Scene("page").With("pageId", page.ID).With("receiptId", receiptID).
				Error(cerr, "回滚回执结案失败（状态已一致，收敛例程会幂等收尾）")

			s.NotifyPendingReceipt()
		}
	}
	logger.Scene("page").With("pageId", page.ID).With("targetHash", req.TargetHash).Info("回滚完成")
	return &pagedto.PublishResp{
		PageID: page.ID, Status: publish.StatePublished, ActiveHash: req.TargetHash,
		DraftPath: page.DraftPath, PublishedAt: now.Format(time.RFC3339),
	}, nil
}

func (s *Service) stagedArtifactOf(ctx context.Context, page *pagemodel.PageEntity, lang string) (*artifactcontract.ArtifactResp, error) {
	artifactID := ""
	st, err := s.model.GetStaging(ctx, page.ID, lang)
	switch {
	case err == nil && st != nil:
		artifactID = st.ArtifactID
	case err != nil && !errors.Is(err, gorm.ErrRecordNotFound):
		return nil, err
	}

	if artifactID == "" {
		if page.StagedArtifactID == nil || *page.StagedArtifactID == "" {
			return nil, ErrNoStagedArtifact
		}
		artifactID = *page.StagedArtifactID
	}
	art, derr := s.artifacts.DetailByID(ctx, &artifactcontract.DetailByIDReq{ID: artifactID})
	if derr != nil {

		if facing.KeyOf(derr) == artifactenums.ErrArtifactNotFound {
			return nil, ErrNoStagedArtifact
		}
		logger.Scene("publication").With("pageId", page.ID).With("artifactID", artifactID).
			Error(derr, "查询暂存产物失败")
		return nil, derr
	}
	if art.Lang != "" && art.Lang != lang {

		return nil, ErrNoStagedArtifact
	}
	return art, nil
}

func (s *Service) ensureArtifactRow(ctx context.Context, page *pagemodel.PageEntity, hash string, sourceDocument json.RawMessage, lang string) (string, []publish.Dependency, error) {
	existing, err := s.artifacts.Detail(ctx, &artifactcontract.DetailReq{PageID: page.ID, Hash: hash})
	loc := publish.ArtifactLocator(hash)
	art, err := s.store.GetArtifact(loc)
	if err != nil {
		return "", nil, err
	}
	if existing != nil && existing.ID != "" {
		return existing.ID, art.Manifest.Dependencies, nil
	}
	manifestJSON, err := json.Marshal(art.Manifest)
	if err != nil {
		return "", nil, err
	}
	recorded, err := s.artifacts.Record(ctx, &artifactcontract.RecordReq{
		ArtifactID:       uuid.NewString(),
		PageID:           page.ID,
		Version:          page.DraftVersion,
		Lang:             lang,
		SourceDocument:   sourceDocument,
		SchemaVersion:    art.Manifest.PageDocumentSchemaVersion,
		SourceHash:       art.Manifest.SourceHash,
		BuildInputHash:   art.Manifest.BuildInputHash,
		ArtifactProvider: "local",
		ArtifactKey:      loc.Key,
		ArtifactHash:     hash,
		CompilerVersion:  art.Manifest.CompilerVersion,

		RegistryVersion: builder.RegistryVersion(),
		Manifest:        manifestJSON,
		CreatedBy:       systemCreator,
	})
	if err != nil {
		return "", nil, err
	}
	return recorded.ID, art.Manifest.Dependencies, nil
}

func (s *Service) compilePageArtifact(ctx context.Context, page *pagemodel.PageEntity, path, lang string,
	doc json.RawMessage, plan *publish.PublicationPlan) (*publish.Artifact, error) {
	in := publish.BuildInput{
		PageID: page.ID, Lang: lang, Path: path, DocJSON: doc, Plan: plan,
		Usage: &publish.CompileUsage{}, Diagnostics: publish.NewDiagnosticSink(),
	}
	return s.publisher.CompileArtifact(ctx, in)
}

// verifyDraftDigest 用规范化文档摘要确认当前草稿就是调用方刚保存的那份；空摘要保持内部调用兼容。
func verifyDraftDigest(page *pagemodel.PageEntity, expected string) error {
	expected = strings.TrimSpace(expected)
	if expected == "" || page == nil {
		return nil
	}
	actual, err := builder.DocumentDigest(page.DraftDocument)
	if err != nil {
		return err
	}
	if actual != expected {
		return ErrDraftVersionConflict
	}
	return nil
}

// refreshStaleStagedArtifact 在暂存产物落后于站点级状态时按当前草稿复构建并刷新暂存归档。
func (s *Service) refreshStaleStagedArtifact(ctx context.Context, page *pagemodel.PageEntity, lang, path, built string,
	stagedArt *artifactcontract.ArtifactResp, plan publish.PublicationPlan) (string, error) {
	staging, gerr := s.model.GetStaging(ctx, page.ID, lang)
	if gerr != nil || staging == nil || staging.DraftVersion != page.DraftVersion {
		return "", ErrRebuildRequired
	}
	recompiled, ferr := s.compilePageArtifact(ctx, page, path, lang, page.DraftDocument, &plan)
	if ferr != nil {
		return "", mapPublishError(ferr)
	}
	refreshed := recompiled.Hash
	if refreshed != built {
		return "", ErrRebuildRequired
	}
	logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
		Warn("暂存产物落后于站点级状态（如其它语言刚发布），已按当前草稿重新构建")

	artifactID, deps, aerr := s.ensureArtifactRow(ctx, page, refreshed, page.DraftDocument, lang)
	if aerr != nil {
		return "", aerr
	}
	s.persistDependencies(ctx, page.ProjectID, page.ID, artifactID, deps)

	stagedArt.ID = artifactID
	stagedArt.ArtifactHash = refreshed
	s.inspectBuiltArtifact(ctx, page.ProjectID, refreshed, path, lang, true)
	return refreshed, nil
}

func mapPublishError(err error) error {
	return err
}
func publicationPlanFromManifest(raw []byte) *publish.PublicationPlan {
	if len(raw) == 0 {
		return nil
	}
	var m publish.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	plan := publish.PublicationPlan{SiteLangs: m.SiteLangs, DefaultLang: m.SiteDefaultLang, References: m.References.Clone()}
	if plan.Empty() {
		return nil
	}
	n := plan.Normalize()
	return &n
}

func (s *Service) frozenPublicationPlan(ctx context.Context, page *pagemodel.PageEntity, lang string) (*publish.PublicationPlan, bool) {
	if s.model == nil || page == nil || strings.TrimSpace(lang) == "" {
		return nil, false
	}
	row, err := s.model.GetPublicationPlan(ctx, page.ID, lang)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
				Error(err, "发布计划读取失败：本次按当前站点语言配置解析并重新冻结")
		}
		return nil, false
	}
	var plan publish.PublicationPlan
	if uerr := json.Unmarshal(row.Plan, &plan); uerr != nil {
		logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
			Error(uerr, "发布计划解析失败：本次按当前站点语言配置解析并重新冻结")
		return nil, false
	}
	if plan.Empty() {
		return nil, false
	}
	if row.DraftVersion != page.DraftVersion {
		logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
			With("planDraftVersion", row.DraftVersion).With("draftVersion", page.DraftVersion).
			Info("草稿已更新：按当前站点语言配置重新冻结发布计划")
		return nil, false
	}

	if planHasExcludedLang(plan, page.ExcludedLangs) {
		logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
			With("excluded", strings.Join(page.ExcludedLangs, ",")).
			Info("本页排除了计划里包含的语言：按当前产出范围重新冻结发布计划")
		return nil, false
	}
	if !s.frozenRoutesMatch(ctx, page, plan) {
		logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
			Info("本地化路径已变更（slug 槽位批准）：按当前已审值重新冻结发布计划")
		return nil, false
	}
	return &plan, true
}

// frozenRoutesMatch 判断冻结的路由映射是否仍与当前已审 slug 一致。
// 不一致（含读取失败）一律视为需要重新冻结，绝不用过期路径发布。
func (s *Service) frozenRoutesMatch(ctx context.Context, page *pagemodel.PageEntity, plan publish.PublicationPlan) bool {
	if s == nil || s.l10n == nil || plan.Routes == nil || plan.Routes.Len() == 0 {
		return true
	}
	current, err := s.routesForEntity(ctx, page, page.DraftPath, plan.SiteLangs)
	if err != nil {
		return false
	}
	// 快照里同时有全站路由：只比对本页条目，别页路径变化由依赖失效驱动重建。
	snap := publish.NewRouteMapSnapshot(current)
	checked := 0
	for _, e := range plan.Routes.Entries {
		if e.EntityType != l10n.EntityPage || e.EntityID != page.ID {
			continue
		}
		checked++
		path, ok := snap.Path(e.EntityType, e.EntityID, e.Lang)
		if !ok || path != e.Path {
			return false
		}
	}
	return checked == snap.Len()
}

func (s *Service) publicationPlanFor(ctx context.Context, page *pagemodel.PageEntity, lang string) (publish.PublicationPlan, bool, error) {
	if frozen, ok := s.frozenPublicationPlan(ctx, page, lang); ok {

		s.warnPlanDrift(ctx, page, lang, *frozen)
		return *frozen, false, nil
	}
	inputs, err := pipeline.ResolveSiteLangInputs(ctx, s.project, page.ProjectID, pipeline.LangFallbackForbidden)
	if err != nil {
		return publish.PublicationPlan{}, false, err
	}

	inputs = dropExcludedLangs(inputs, page.ExcludedLangs)
	plan := pipeline.PlanOfSiteLangInputs(inputs)
	if plan.Empty() {
		return publish.PublicationPlan{}, false, pipeline.ErrLangTableUnavailable
	}

	// 冻结本批「实体 + 语种 → 规范完整路径」，编译与激活全程只读它。
	// 先取本页各语种的已审 slug，再与全站激活路由合并：菜单与语言切换器要能反查
	// 被引用的其他页面，否则本地化 slug 会被前缀替换指回旧路径。
	own, rerr := s.routesForEntity(ctx, page, page.DraftPath, plan.SiteLangs)
	if rerr != nil {
		return publish.PublicationPlan{}, false, rerr
	}
	site, serr := s.frozenSiteRoutes(ctx, page.ProjectID, page.SiteID, plan.SiteLangs)
	if serr != nil {
		logger.Scene("publication").With("pageId", page.ID).With("error", serr.Error()).
			Warn("全站激活路由读取失败：本次构建只冻结本页路径，菜单本地化回退语言前缀规则")
	}
	if merged := publish.MergeRouteEntries(site, own); len(merged) > 0 {
		plan.Routes = publish.NewRouteMapSnapshot(merged)
	}

	// 冻结本批激活要写出的 301 集合；激活期只读，不再现算。
	if redirects, derr := s.redirectPlanFor(ctx, page, plan); derr != nil {
		return publish.PublicationPlan{}, false, derr
	} else if redirects != nil {
		plan.Redirects = redirects
	}
	logger.Scene("publication").With("pageId", page.ID).With("lang", lang).
		With("planHash", plan.Hash()).Info("按当前站点语言配置冻结发布计划")
	return plan, true, nil
}

func planHasLang(plan publish.PublicationPlan, lang string) bool {
	for _, l := range plan.SiteLangs {
		if l == lang {
			return true
		}
	}
	return false
}

func (s *Service) warnPlanDrift(ctx context.Context, page *pagemodel.PageEntity, lang string, plan publish.PublicationPlan) {
	if s == nil || s.project == nil || page == nil || plan.Empty() {
		return
	}
	current, err := s.project.EnabledLangs(ctx, page.ProjectID)
	if err != nil || len(current) == 0 {
		return
	}

	current = dropExcludedLangs(pipeline.SiteLangInputs{SiteLangs: current}, page.ExcludedLangs).SiteLangs
	added, removed := langSetDiff(plan.SiteLangs, current)
	if added == nil && removed == nil {
		return
	}
	sc := logger.Scene("publication")
	ev := sc.With("pageId", page.ID).With("lang", lang).
		With("frozen", strings.Join(plan.SiteLangs, ",")).
		With("current", strings.Join(current, ","))

	if len(added) > 0 {
		ev.With("added", strings.Join(added, ",")).
			Info("站点语言清单新增了语言，但本页的冻结发布计划不含它：既有产物按冻结值发布，新语言需在草稿改动后的重新发布中生效")
	}
	if len(removed) > 0 {
		ev.With("removed", strings.Join(removed, ",")).
			Warn("站点语言清单已移除本页冻结计划里的语言：既有产物仍按冻结值声明互指，请确认该语言的路由已下线或安排重新发布")
	}
}

func langSetDiff(frozen, current []string) (added, removed []string) {
	frozenSet := make(map[string]bool, len(frozen))
	for _, l := range frozen {
		frozenSet[strings.TrimSpace(l)] = true
	}
	currentSet := make(map[string]bool, len(current))
	for _, l := range current {
		currentSet[strings.TrimSpace(l)] = true
	}
	for _, l := range current {
		if l = strings.TrimSpace(l); l != "" && !frozenSet[l] {
			added = append(added, l)
		}
	}
	for _, l := range frozen {
		if l = strings.TrimSpace(l); l != "" && !currentSet[l] {
			removed = append(removed, l)
		}
	}
	if len(added) == 0 && len(removed) == 0 {
		return nil, nil
	}
	return added, removed
}

func (s *Service) sitePathOfWithPlan(ctx context.Context, lang string, page *pagemodel.PageEntity, plan *publish.PublicationPlan) (string, error) {
	// 冻结快照优先：本批路径在构建前就已解析完毕，编译期不再手拼语言前缀。
	if plan != nil && plan.Routes != nil {
		if path, ok := plan.Routes.Path(l10n.EntityPage, page.ID, lang); ok {
			return path, nil
		}
	}
	rule := s.langURLRuleOf(ctx, page.ProjectID)
	if plan != nil && strings.TrimSpace(plan.DefaultLang) != "" {
		rule = pipeline.LangURLRuleForProjectWithDefault(ctx, s.project, page.ProjectID, plan.DefaultLang)
	}
	// 无冻结快照（预览 / 历史计划）时按已审本地化 slug 现算。
	if routes, rerr := s.routesForEntity(ctx, page, page.DraftPath, []string{lang}); rerr != nil {
		return "", rerr
	} else if len(routes) == 1 {
		return routes[0].Path, nil
	}
	path, err := sitePath(rule, lang, page.DraftPath)
	if err != nil {
		return "", ErrInvalidPath
	}
	return path, nil
}

// routesForEntity 用已审本地化 slug 解析页面各语种规范路径。
//
// l10n 未装配（预览或未启用多语言）时返回空，调用方回退站点语言规则。
func (s *Service) routesForEntity(ctx context.Context, page *pagemodel.PageEntity, defaultPath string, langs []string) ([]publish.RouteEntry, error) {
	if s == nil || s.l10n == nil || page == nil {
		return nil, nil
	}
	reader, ok := s.l10n.(l10ncontract.RouteReader)
	if !ok {
		return nil, nil
	}
	return reader.RoutesFor(ctx, page.ProjectID, l10n.EntityRef{Type: l10n.EntityPage, ID: page.ID}, defaultPath, langs)
}

// precheckFrozenRoutes 校验本批冻结路径：同页多语种不得撞同一路径，
// 每条路径在 page_routes 上不得被别的实体占用。
func (s *Service) precheckFrozenRoutes(ctx context.Context, page *pagemodel.PageEntity, plan *publish.PublicationPlan) error {
	if s.routes == nil || plan == nil || plan.Routes == nil {
		return nil
	}
	seen := make(map[string]string, plan.Routes.Len())
	for _, e := range plan.Routes.Entries {
		if e.EntityType != l10n.EntityPage || e.EntityID != page.ID {
			continue
		}
		if prev, ok := seen[e.Path]; ok {
			logger.Scene("publication").With("pageId", page.ID).With("path", e.Path).
				With("lang", e.Lang).With("conflictLang", prev).
				Warn("冻结路径重复：同一路径被多个语种占用")
			return ErrPathOccupied
		}
		seen[e.Path] = e.Lang
		if err := s.ensureRouteNotOccupied(ctx, page.ProjectID, page.SiteID, e.Path, page.ID); err != nil {
			logger.Scene("publication").With("pageId", page.ID).With("path", e.Path).With("lang", e.Lang).
				Warn("冻结路径预检未通过：路径已被占用")
			return err
		}
	}
	return nil
}

// frozenSiteRoutes 冻结本工程全部激活路由，供语言切换器、站内链接与跨实体路径引用共用。
//
// 只读控制面发布状态：预览或未装配发布服务时返回空，调用方回退站点语言规则。
func (s *Service) frozenSiteRoutes(ctx context.Context, projectID, siteID string, langs []string) ([]publish.RouteEntry, error) {
	if s == nil || s.routes == nil || strings.TrimSpace(projectID) == "" || len(langs) == 0 {
		return nil, nil
	}
	var (
		active []pubcontract.ActiveRoute
		err    error
	)
	if sid := strings.TrimSpace(siteID); sid != "" {
		active, err = s.routes.ListActiveRoutesBySite(ctx, projectID, sid)
	} else {
		active, err = s.routes.ListActiveRoutes(ctx, projectID)
	}
	if err != nil {
		return nil, err
	}
	return pipeline.RouteEntriesOfActive(s.langURLRuleOf(ctx, projectID), langs, active), nil
}

// precheckRedirectCycle 拦住跨批次重定向环。
//
// 本批要写出的 301 边与库里已有的重定向边拼在一起后，任何落在环上的
// 本批边都拒绝激活：一旦写出去，访客会在两个地址之间被永久重定向。
func (s *Service) precheckRedirectCycle(ctx context.Context, page *pagemodel.PageEntity, plan *publish.PublicationPlan) error {
	if s == nil || page == nil || plan == nil || plan.Redirects == nil || plan.Redirects.Len() == 0 {
		return nil
	}
	edges := append(s.existingRedirectEdges(ctx, page.ProjectID, page.SiteID), plan.Redirects.Edges()...)
	loop := publish.FindRedirectLoop(edges)
	if len(loop) == 0 {
		return nil
	}
	inLoop := make(map[string]bool, len(loop))
	for _, p := range loop {
		inLoop[p] = true
	}
	for _, m := range plan.Redirects.Moves {
		if inLoop[m.From] {
			logger.Scene("publication").With("pageId", page.ID).With("from", m.From).With("to", m.To).
				Warn("301 计划落在重定向环上")
			return ErrRedirectCycle
		}
	}
	return nil
}

// existingRedirectEdges 读库里已有重定向行在当前站点发布空间的目标路径。
// 目标路径是 301 产物里的 Location，只能经本站发布状态反查；读失败按无边处理。
func (s *Service) existingRedirectEdges(ctx context.Context, projectID, siteID string) []publish.RedirectEdge {
	if s == nil || s.routes == nil {
		return nil
	}
	pub, perr := s.publicationForSite(siteID)
	if perr != nil || pub == nil {
		return nil
	}
	paths, err := s.routes.ListRedirectPaths(ctx, projectID)
	if err != nil || len(paths) == 0 {
		return nil
	}
	out := make([]publish.RedirectEdge, 0, len(paths))
	for _, p := range paths {
		state, ierr := pub.Inspect(p)
		if ierr != nil || state == nil || state.Redirect == nil {
			continue
		}
		to := strings.TrimSpace(state.Redirect.TargetPath)
		if to == "" {
			continue
		}
		out = append(out, publish.RedirectEdge{From: p, To: to})
	}
	return out
}

// pageExcludedFiltered 返回页面实际启用（排除已排除语种）的语言集合，用于多语 stale 对齐判定。
func pageExcludedFiltered(langs []string, page *pagemodel.PageEntity) []string {
	if page == nil || len(page.ExcludedLangs) == 0 {
		return langs
	}
	excluded := make(map[string]bool, len(page.ExcludedLangs))
	for _, l := range page.ExcludedLangs {
		excluded[strings.TrimSpace(l)] = true
	}
	out := make([]string, 0, len(langs))
	for _, l := range langs {
		if !excluded[l] {
			out = append(out, l)
		}
	}
	return out
}
