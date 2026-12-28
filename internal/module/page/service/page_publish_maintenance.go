package pageservice

import (
	"context"
	"errors"
	"fmt"
	"go_wp/internal/builder/publish"
	artifactcontract "go_wp/internal/module/artifact/contract"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/seo"
	"go_wp/pkg/seo/compliance"
	"go_wp/pkg/utils"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxAutoRebuildPages = 20

type pageRebuildPlan struct {
	Page *pagemodel.PageEntity

	Langs []string

	PublishLangs []string

	DraftVersion int64
	InputHash    string

	InputVersion int64

	Intent string
}

func (p *pageRebuildPlan) publishes(lang string) bool {
	if p == nil {
		return false
	}
	for _, l := range p.PublishLangs {
		if l == lang {
			return true
		}
	}
	return false
}

func normalizeRebuildIntent(raw string) string {
	if strings.TrimSpace(raw) == pagecontract.BuildIntentManual {
		return pagecontract.BuildIntentManual
	}
	return pagecontract.BuildIntentDependency
}

func (s *Service) planPageRebuild(ctx context.Context, page *pagemodel.PageEntity, langs []string, intent string) (*pageRebuildPlan, error) {
	if page == nil {
		return nil, ErrPageNotFound
	}
	plan := &pageRebuildPlan{
		Page: page, Intent: normalizeRebuildIntent(intent),
		DraftVersion: page.DraftVersion, InputHash: hash(page.DraftDocument),

		InputVersion: page.InputVersion,
	}
	if len(langs) == 0 {
		resolved, err := s.publishLangsOf(ctx, page.ProjectID)
		if err != nil {
			return nil, err
		}
		langs = resolved
	}
	plan.Langs = langs
	if plan.Intent == pagecontract.BuildIntentManual {
		return plan, nil
	}

	for _, lang := range langs {
		path, err := s.publishedPathOf(ctx, page, lang)
		if err != nil {
			return nil, fmt.Errorf("读取语言 %s 的发布状态失败: %w", lang, err)
		}
		if path != "" {
			plan.PublishLangs = append(plan.PublishLangs, lang)
		}
	}
	return plan, nil
}

func (s *Service) rebuildPage(ctx context.Context, plan *pageRebuildPlan) (rebuilt, published int, err error) {
	if plan == nil || plan.Page == nil {
		return 0, 0, ErrInvalidParam
	}
	manual := plan.Intent == pagecontract.BuildIntentManual
	var errs []error
	for _, lang := range plan.Langs {
		if cerr := ctx.Err(); cerr != nil {
			errs = append(errs, cerr)
			break
		}
		if _, berr := s.Build(ctx, &pagedto.BuildReq{ID: plan.Page.ID, Lang: lang}); berr != nil {
			errs = append(errs, fmt.Errorf("语言 %s 构建失败: %w", lang, berr))
			continue
		}
		rebuilt++
		if manual || !plan.publishes(lang) {
			continue
		}

		if _, perr := s.publish(ctx, &pagedto.PublishReq{ID: plan.Page.ID, Lang: lang}, false); perr != nil {
			errs = append(errs, fmt.Errorf("语言 %s 重新发布失败: %w", lang, perr))
			continue
		}
		published++
	}
	// 队列可能只重建一个语种，收尾必须按整页所需语种核对。
	if len(errs) == 0 && !manual && rebuilt > 0 && plan.Page.RebuildFailedAt != nil {
		var required []string
		if published > 0 {
			langs, lerr := s.publishLangsOf(ctx, plan.Page.ProjectID)
			if lerr != nil {
				return rebuilt, published, lerr
			}
			required = pageExcludedFiltered(langs, plan.Page)
		}
		if ferr := s.model.FinishRebuild(ctx, plan.Page, required); ferr != nil {
			return rebuilt, published, ferr
		}
	}
	return rebuilt, published, errors.Join(errs...)
}

func (s *Service) RunPageBuildJob(ctx context.Context, req *pagedto.PageBuildJobReq) error {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return ErrInvalidParam
	}
	page, err := s.getExistingPage(ctx, req.ID)
	if err != nil {

		return err
	}
	intent := normalizeRebuildIntent(req.Intent)
	var langs []string
	if lang := strings.TrimSpace(req.Lang); lang != "" {
		langs = []string{lang}
	} else if intent == pagecontract.BuildIntentManual {

		langs = []string{buildLang("")}
	}

	plan, perr := s.planPageRebuild(ctx, page, langs, intent)
	if perr != nil {
		s.markRebuildFailure(ctx, page, pageRebuildStagePlan)
		return perr
	}
	if req.DraftVersion > 0 && req.DraftVersion != page.DraftVersion {
		logger.Scene("build").With("pageId", page.ID).With("lang", req.Lang).
			With("frozenDraftVersion", req.DraftVersion).With("currentDraftVersion", page.DraftVersion).
			Info("构建任务冻结的草稿版本已落后于当前草稿，本次按当前草稿重建（依赖重建以最新草稿为准）")
	}
	rebuilt, published, rerr := s.rebuildPage(ctx, plan)
	if rerr != nil {
		logger.Scene("build").With("pageId", page.ID).With("lang", req.Lang).With("intent", plan.Intent).
			With("rebuilt", rebuilt).With("published", published).Error(rerr, "构建任务执行失败（页面保持 stale）")
		s.markRebuildFailure(ctx, page, pageRebuildStageBuild)
		return rerr
	}

	logger.Scene("build").With("pageId", page.ID).With("lang", req.Lang).With("intent", plan.Intent).
		With("rebuilt", rebuilt).With("published", published).Info("构建任务执行完成")
	return nil
}

func (s *Service) enqueueOverflowBuildJobs(ctx context.Context, projectID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	if s.buildQueue == nil {
		logger.Scene("dependency").With("affected", len(ids)).
			Warn("自动重建超出单次上限且构建队列未接入，剩余页面保持 stale 等待后续触发")
		return fmt.Errorf("构建队列未接入，%d 个超限页面未排上队: %w", len(ids), ErrRebuildOverloaded)
	}
	reqs := make([]pagecontract.PageBuildTask, 0, len(ids)*2)
	var errs []error
	for _, id := range ids {
		page, err := s.pageForRebuild(ctx, projectID, id)
		if err != nil {
			errs = append(errs, fmt.Errorf("超限重建入队：页面 %s 定位失败: %w", id, err))
			continue
		}
		langs, lerr := s.publishLangsOf(ctx, page.ProjectID)
		if lerr != nil {
			logger.Scene("dependency").With("page_id", id).
				Error(lerr, "超限重建入队跳过：站点语言清单不可读，入队默认语言一种会让其余语言永久停在旧字节")
			errs = append(errs, fmt.Errorf("超限重建入队：页面 %s 的站点语言清单不可读: %w", id, lerr))
			continue
		}
		inputHash := hash(page.DraftDocument)
		for _, lang := range langs {
			reqs = append(reqs, pagecontract.PageBuildTask{
				PageID:         id,
				ProjectID:      page.ProjectID,
				Lang:           lang,
				Intent:         pagecontract.BuildIntentDependency,
				DraftVersion:   page.DraftVersion,
				BuildInputHash: inputHash,
			})
		}
	}
	queued := 0
	if len(reqs) > 0 {
		n, qerr := s.buildQueue.EnqueuePageBuilds(ctx, reqs)
		if qerr != nil {
			logger.Scene("dependency").With("count", len(reqs)).Error(qerr, "超限批量重建任务入队失败")
			errs = append(errs, fmt.Errorf("超限批量重建入队失败: %w", qerr))
		} else {
			queued = n
		}
	}
	logger.Scene("dependency").With("queued", queued).With("affected", len(ids)).
		Info("超限的自动重建已交给构建队列")
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

func (s *Service) RebuildArtifact(ctx context.Context, req *pagedto.RebuildArtifactReq) (res *pagedto.RebuildArtifactResp, err error) {
	if req == nil || strings.TrimSpace(req.ArtifactID) == "" {
		return nil, ErrInvalidParam
	}
	art, err := s.artifacts.DetailByID(ctx, &artifactcontract.DetailByIDReq{ID: req.ArtifactID})
	if err != nil {
		return nil, err
	}
	if len(art.SourceDocument) == 0 {
		return nil, fmt.Errorf("产物 %s 缺少冻结源文档，无法重建", art.ID)
	}
	res = &pagedto.RebuildArtifactResp{
		ArtifactID:   art.ID,
		Lang:         art.Lang,
		Path:         art.CanonicalPath,
		ExpectedHash: art.ArtifactHash,
	}

	if verr := s.publisher.ArtifactExists(art.ArtifactHash); verr == nil {
		res.Restored, res.HashMatched, res.AlreadyThere = true, true, true
		res.ActualHash = art.ArtifactHash
		return res, nil
	}

	rebuilt, rerr := s.publisher.RestoreArtifact(ctx, publish.BuildInput{
		PageID:  art.PageID,
		Lang:    art.Lang,
		Path:    art.CanonicalPath,
		DocJSON: art.SourceDocument,
		Plan:    publicationPlanFromManifest(art.Manifest),
	})
	if rerr != nil {
		res.Reason = "重新编译失败: " + rerr.Error()
		return res, fmt.Errorf("重建产物失败: %w", rerr)
	}
	res.ActualHash = rebuilt.Hash
	if rebuilt.Hash != art.ArtifactHash {
		res.Reason = fmt.Sprintf(
			"重建产物 hash 与元数据不一致（期望 %s，实际 %s）：构建输入已变化 —— "+
				"典型原因是组件注册表更新，或编译期依赖内容（CMS/主题/导航）变动。"+
				"该产物无法原样恢复；如需上线新版本请走正常发布流程（build + publish）。",
			art.ArtifactHash, rebuilt.Hash)
		logger.Scene("page").With("artifactId", art.ID).
			With("expected", art.ArtifactHash).With("actual", rebuilt.Hash).
			Warn("产物重建 hash 不一致（构建输入已变化）")
		return res, nil
	}
	res.Restored, res.HashMatched = true, true
	logger.Scene("page").With("artifactId", art.ID).With("hash", rebuilt.Hash).
		Info("产物文件重建成功（hash 一致）")
	return res, nil
}

func (s *Service) AuditPublication(ctx context.Context) (res *pagedto.PublicationAuditResp, err error) {
	issues, checked, aerr := s.publication.AuditActiveLinks()
	if aerr != nil {
		return nil, aerr
	}
	res = &pagedto.PublicationAuditResp{Checked: checked, Healthy: len(issues) == 0}
	res.Issues = make([]pagedto.PublicationIssueResp, 0, len(issues))
	for _, it := range issues {
		res.Issues = append(res.Issues, pagedto.PublicationIssueResp{URLPath: it.URLPath, Link: it.Link, Reason: it.Reason})
	}

	orphans, orphanChecked, oerr := s.auditOrphanArtifacts(ctx)
	if oerr != nil {
		logger.Scene("page").Error(oerr, "产物反向对账失败")
	} else {
		res.Orphans = orphans
		res.OrphanChecked = orphanChecked
	}
	if len(issues) > 0 {
		logger.Scene("page").With("count", len(issues)).Warn("激活面巡检发现异常链接")
	}
	return res, nil
}

const defaultArtifactRetentionDays = 30

func (s *Service) GarbageCollectArtifacts(ctx context.Context, req *pagedto.GCArtifactsReq) (res *pagedto.GCArtifactsResp, err error) {
	retention, dryRun := defaultArtifactRetentionDays, true
	if req != nil {
		if req.RetentionDays > 0 {
			retention = req.RetentionDays
		}
		if req.DryRun != nil {
			dryRun = *req.DryRun
		}
	}
	before := time.Now().UTC().AddDate(0, 0, -retention)
	res = &pagedto.GCArtifactsResp{RetentionDays: retention, DryRun: dryRun}

	defer func() {
		if res == nil || err != nil {
			return
		}
		objRes, oerr := s.collectOrphanContentObjects(ctx, retention, dryRun)
		if oerr != nil {

			logger.Scene("artifact").Error(oerr, "回收孤儿内容对象失败")
			return
		}
		if objRes == nil {
			return
		}
		res.OrphanObjects = objRes.Orphans
		res.ObjectsDeleted = objRes.Deleted
		res.ObjectsSkippedExternal = objRes.SkippedExtern
		res.ObjectsFailed = objRes.Failed
	}()

	if s.project == nil || s.routes == nil || s.artifacts == nil {
		return nil, errors.New("产物回收缺少工程、路由或产物依赖")
	}
	projectIDs, err := s.project.ListProjectIDs(ctx)
	if err != nil {
		return nil, err
	}
	protected, err := s.model.ListProtectedArtifactIDs(ctx, projectIDs)
	if err != nil {
		return nil, err
	}
	refs, rerr := s.routes.ListReferencedArtifactIDs(ctx, projectIDs)
	if rerr != nil {
		return nil, rerr
	}
	protected = append(protected, refs...)
	cands, err := s.artifacts.ListGCCandidates(ctx, before, protected)
	if err != nil {
		return nil, err
	}
	res.Scanned = len(cands)

	// 一次性批量查询所有候选 hash 的 available 产物 ID，避免在循环内逐个 COUNT(*) 与单条改状态。
	candHashes := make([]string, 0, len(cands))
	for _, c := range cands {
		if c.ArtifactHash != "" {
			candHashes = append(candHashes, c.ArtifactHash)
		}
	}
	availByHash, herr := s.artifacts.ListAvailableIDsByHashes(ctx, candHashes)
	if herr != nil {
		return nil, herr
	}
	// 所有保护来源在第一次删除前读完，缺少依赖或任一来源失败均中止回收。
	if s.externalArtifactOwners == nil {
		return nil, errors.New("产物回收缺少呈现实例引用来源")
	}
	extHashes, eerr := s.externalArtifactOwners(ctx)
	if eerr != nil {
		return nil, fmt.Errorf("查询实例活跃产物哈希失败: %w", eerr)
	}
	externalHashSet := make(map[string]bool, len(extHashes))
	for _, hash := range extHashes {
		if h := strings.TrimSpace(hash); h != "" {
			externalHashSet[h] = true
		}
	}
	knownHashes, kerr := s.collectKnownArtifactHashes(ctx, refs, extHashes)
	if kerr != nil {
		return nil, kerr
	}

	candIDSet := make(map[string]bool, len(cands))
	for _, c := range cands {
		candIDSet[c.ID] = true
	}

	gcPendingIDs := make([]string, 0, len(cands))
	deletedIDs := make([]string, 0, len(cands))
	deletedItemIdx := make([]int, 0, len(cands))
	deletedHashes := make(map[string]bool, len(cands))

	for _, c := range cands {
		item := pagedto.GCRecoveredArtifactResp{ID: c.ID, ArtifactHash: c.ArtifactHash, Lang: c.Lang}
		others := 0
		for _, availID := range availByHash[c.ArtifactHash] {
			if !candIDSet[availID] {
				others++
			}
		}
		if others > 0 || externalHashSet[c.ArtifactHash] {
			item.Action = "kept_shared"
			if externalHashSet[c.ArtifactHash] {
				item.Reason = "同 hash 仍被呈现实例产物引用，文件保留"
			} else {
				item.Reason = fmt.Sprintf("同 hash 仍被 %d 条存活产物行引用，文件保留", others)
			}
			res.SkippedShared++
			if !dryRun {
				gcPendingIDs = append(gcPendingIDs, c.ID)
			}
			res.Items = append(res.Items, item)
			continue
		}
		if dryRun {
			item.Action = "would_delete"
			res.Items = append(res.Items, item)
			continue
		}
		if !deletedHashes[c.ArtifactHash] {
			if derr := s.store.DeleteArtifact(publish.ArtifactLocator(c.ArtifactHash), c.ArtifactHash); derr != nil {
				item.Action, item.Reason = "delete_failed", derr.Error()
				res.Failed++
				logger.Scene("artifact").With("id", c.ID).With("hash", c.ArtifactHash).Error(derr, "产物文件删除失败")
				res.Items = append(res.Items, item)
				continue
			}
			deletedHashes[c.ArtifactHash] = true
		}
		item.Action = "deleted"
		deletedIDs = append(deletedIDs, c.ID)
		deletedItemIdx = append(deletedItemIdx, len(res.Items))
		res.Items = append(res.Items, item)
	}
	if !dryRun && len(gcPendingIDs) > 0 {
		if _, merr := s.artifacts.MarkPayloadState(ctx, gcPendingIDs, artifactcontract.PayloadStateGCPending); merr != nil {
			logger.Scene("artifact").With("count", len(gcPendingIDs)).Error(merr, "标记共享产物待回收状态失败")
			res.Failed += len(gcPendingIDs)
		}
	}
	if !dryRun && len(deletedIDs) > 0 {
		if _, merr := s.artifacts.MarkPayloadState(ctx, deletedIDs, artifactcontract.PayloadStateDeleted); merr != nil {
			for _, idx := range deletedItemIdx {
				res.Items[idx].Action = "state_failed"
				res.Items[idx].Reason = "文件已删但状态未更新: " + merr.Error()
			}
			res.Failed += len(deletedIDs)
		} else {
			res.Deleted += len(deletedIDs)
		}
	}
	if gc, ok := s.blockStaleInstances.(interface {
		PurgePresentationGarbage(ctx context.Context, before time.Time, protectedHashes []string, dryRun bool) (int, int, error)
	}); ok && gc != nil {
		// 仅传入页面自身及路由引用的哈希（排除 extHashes 全表展示产物哈希），避免展示产物回收永久空转（BUG-097）。
		pageProtectedHashes, perr := s.collectKnownArtifactHashes(ctx, refs, nil)
		if perr != nil {
			return nil, perr
		}
		artifactsDeleted, snapshotsDeleted, gerr := gc.PurgePresentationGarbage(ctx, before, pageProtectedHashes, dryRun)
		if gerr != nil {
			logger.Scene("artifact").Error(gerr, "回收实例产物与文档快照失败")
		} else if artifactsDeleted > 0 || snapshotsDeleted > 0 {
			logger.Scene("artifact").With("artifacts", artifactsDeleted).With("snapshots", snapshotsDeleted).
				With("dryRun", dryRun).Info("实例产物与文档快照回收完成")
		}
	}
	s.sweepOrphanArtifactDirs(ctx, before, knownHashes, dryRun)
	logger.Scene("artifact").With("scanned", res.Scanned).With("deleted", res.Deleted).
		With("skippedShared", res.SkippedShared).With("dryRun", dryRun).Info("产物回收完成")
	return res, nil
}

// collectKnownArtifactHashes 汇总所有仍可能被引用的内容 hash，避免孤儿目录清扫误删；
// 任一来源查询报错必须返回 error（fail-closed），绝不拿着残缺集合去清理磁盘目录。
func (s *Service) collectKnownArtifactHashes(ctx context.Context, refs, extHashes []string) ([]string, error) {
	seen := map[string]bool{}
	add := func(list []string) {
		for _, h := range list {
			if h = strings.TrimSpace(h); h != "" {
				seen[h] = true
			}
		}
	}
	lister, ok := s.artifacts.(interface {
		ListAllHashes(ctx context.Context) ([]string, error)
	})
	if !ok {
		return nil, errors.New("产物回收缺少页面哈希来源")
	}
	hashes, err := lister.ListAllHashes(ctx)
	if err != nil {
		return nil, fmt.Errorf("查询 page_artifacts 哈希失败: %w", err)
	}
	add(hashes)
	add(extHashes)
	if len(refs) > 0 && s.artifacts != nil {
		artsByID, derr := s.artifacts.DetailsByIDs(ctx, refs)
		if derr != nil {
			return nil, fmt.Errorf("批量查询路由引用产物哈希失败: %w", derr)
		}
		for _, art := range artsByID {
			if art != nil && strings.TrimSpace(art.ArtifactHash) != "" {
				seen[strings.TrimSpace(art.ArtifactHash)] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for h := range seen {
		out = append(out, h)
	}
	return out, nil
}

// sweepOrphanArtifactDirs 清理 artifacts/ 下超过宽限期且不在已知 hash 集合里的孤儿目录。
func (s *Service) sweepOrphanArtifactDirs(ctx context.Context, before time.Time, knownHashes []string, dryRun bool) {
	if s.store == nil || strings.TrimSpace(s.store.Root) == "" {
		return
	}
	root := filepath.Join(s.store.Root, "artifacts")
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	known := make(map[string]bool, len(knownHashes))
	for _, h := range knownHashes {
		known[h] = true
	}
	grace := time.Now().UTC().Add(-24 * time.Hour)
	if before.After(grace) {
		grace = before
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			return
		}
		if !e.IsDir() || e.Name() == "redirects" || strings.Contains(e.Name(), ".tmp-") {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil || info.ModTime().After(grace) || known[e.Name()] {
			continue
		}
		if !dryRun {
			if rerr := os.RemoveAll(filepath.Join(root, e.Name())); rerr != nil {
				logger.Scene("artifact").With("hash", e.Name()).Error(rerr, "清理孤儿产物目录失败")
				continue
			}
		}
		logger.Scene("artifact").With("hash", e.Name()).With("dryRun", dryRun).Info("清理孤儿产物目录")
	}
}

func (s *Service) collectOrphanContentObjects(ctx context.Context, retention int, dryRun bool) (res *artifactcontract.ContentObjectGCResp, err error) {
	if s.artifacts == nil {
		return nil, nil
	}
	return s.artifacts.GarbageCollectContentObjects(ctx, &artifactcontract.ContentObjectGCReq{
		RetentionDays: retention, DryRun: &dryRun,
	})
}

const seoLangProbePath = "/__seo_lang_probe__"

func (s *Service) seoLangs(ctx context.Context, projectID string) []compliance.LangRule {
	if s == nil || s.project == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	langs := pipeline.EnabledLangs(ctx, s.project, projectID)
	if len(langs) < 2 {
		return nil
	}
	return langRulesOf(pipeline.LangURLRuleForProject(ctx, s.project, projectID), langs)
}

func langRulesOf(rule publish.LangURLRule, langs []string) []compliance.LangRule {
	out := make([]compliance.LangRule, 0, len(langs))
	for _, lang := range langs {
		p, err := rule.Path(lang, seoLangProbePath)
		if err != nil {

			continue
		}
		out = append(out, compliance.LangRule{
			Code:   lang,
			Prefix: strings.TrimSuffix(p, seoLangProbePath),
		})
	}
	return out
}

func (s *Service) inspectArtifactSEO(hash, url, lang string, sitemapListed bool, langs []compliance.LangRule) (*compliance.Report, error) {
	if s == nil || s.store == nil {
		return nil, fmt.Errorf("产物存储未就绪")
	}
	if strings.TrimSpace(hash) == "" {
		return nil, fmt.Errorf("产物 hash 为空")
	}
	art, err := s.store.GetArtifact(publish.ArtifactLocator(hash))
	if err != nil {
		return nil, err
	}
	return compliance.Inspect(compliance.Artifact{
		URL: url, Lang: lang, ArtifactHash: hash,
		HTML: art.Entries["index.html"], Langs: langs, SitemapListed: sitemapListed,
		SiteBaseURL: seo.SiteBaseURL(),
	}), nil
}

func (s *Service) inspectBuiltArtifact(ctx context.Context, projectID, hash, url, lang string, sitemapListed bool) {
	langs := s.seoLangs(ctx, projectID)
	rep, err := s.inspectArtifactSEO(hash, url, lang, sitemapListed, langs)
	if err != nil {
		logger.Scene("build").With("hash", hash).With("url", url).Warn("构建期 SEO 合规校验跳过：产物字节不可读")
		return
	}
	logSEOReport("build", rep)
}

func (s *Service) pathListedInSitemapForSite(siteID, path string) bool {
	if s == nil || strings.TrimSpace(path) == "" {
		return false
	}
	pub, err := s.publicationForSite(siteID)
	if err != nil {
		return false
	}
	state, err := pub.Inspect(path)
	return err == nil && state != nil && state.Kind != "none"
}

func logSEOReport(scene string, rep *compliance.Report) {
	if rep == nil {
		return
	}
	for _, f := range rep.Findings {
		entry := logger.Scene(scene).
			With("url", f.URL).With("lang", f.Lang).With("rule", f.Rule).
			With("artifactHash", f.ArtifactHash).With("evidence", f.Evidence)
		if f.Level == compliance.LevelError {
			entry.Warn("构建期 SEO 合规校验：产物自相矛盾")
			continue
		}
		entry.Info("构建期 SEO 合规校验：需人工确认")
	}
}

func (s *Service) SEOPatrol(ctx context.Context, req *pagedto.SEOPatrolReq) (res *pagedto.SEOPatrolResp, err error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, ErrInvalidParam
	}
	projectID := strings.TrimSpace(req.ProjectID)
	langs := s.seoLangs(ctx, projectID)
	routes, err := s.model.ListActiveRoutesByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}

	arts := make([]compliance.Artifact, 0, len(routes))
	res = &pagedto.SEOPatrolResp{
		ProjectID: projectID,
		SampledAt: utils.NewJSONTime(time.Now().UTC()),
	}
	unchecked := func(url, reason string) {
		res.Unchecked = append(res.Unchecked, pagedto.SEOUncheckedRouteResp{URL: url, Reason: reason})
	}
	// 先一次性批量取齐全部激活页面路由引用的产物元数据，消除巡检循环内逐条 DetailByID。
	artIDs := make([]string, 0, len(routes))
	for _, rt := range routes {
		if rt.PresentationID != nil && strings.TrimSpace(*rt.PresentationID) != "" {
			continue
		}
		if rt.ArtifactID != nil && strings.TrimSpace(*rt.ArtifactID) != "" {
			artIDs = append(artIDs, strings.TrimSpace(*rt.ArtifactID))
		}
	}
	artsByID, derr := s.artifacts.DetailsByIDs(ctx, artIDs)
	if derr != nil {
		return nil, derr
	}

	for _, rt := range routes {
		url := seo.CanonicalPublicPath(rt.Path)
		if rt.PresentationID != nil && strings.TrimSpace(*rt.PresentationID) != "" {
			unchecked(url, "归属自动发布实例：其产物元数据不属于 page 模块（本轮未纳入）")
			continue
		}
		if rt.ArtifactID == nil || strings.TrimSpace(*rt.ArtifactID) == "" {
			unchecked(url, "激活路由没有指向产物")
			continue
		}
		art := artsByID[strings.TrimSpace(*rt.ArtifactID)]
		if art == nil || art.ArtifactHash == "" {
			unchecked(url, "产物元数据读取失败（产物行不存在或不可读）")
			continue
		}
		loaded, lerr := s.store.GetArtifact(publish.ArtifactLocator(art.ArtifactHash))
		if lerr != nil {
			unchecked(url, "产物文件缺失或不可读："+art.ArtifactHash)
			continue
		}
		arts = append(arts, compliance.Artifact{
			URL: url, Lang: art.Lang, ArtifactHash: art.ArtifactHash,
			HTML: loaded.Entries["index.html"], Langs: langs,
			SiteBaseURL:   seo.SiteBaseURL(),
			SitemapListed: true,
		})
	}

	site := compliance.InspectSite(arts)
	res.ChecksPerArtifact = site.Checks
	res.Checked = site.Checked
	res.Healthy = site.Healthy()
	res.Errors = site.ErrorCount()
	res.Warnings = site.WarnCount()
	res.Artifacts = make([]pagedto.SEOArtifactItemResp, 0, len(site.Reports))
	for _, r := range site.Reports {
		item := pagedto.SEOArtifactItemResp{
			URL: r.URL, Lang: r.Lang, ArtifactHash: r.ArtifactHash, Checks: r.Checks,
			Index: r.Index.Index, Follow: r.Index.Follow,
			RobotsExplicit: r.Index.Explicit, Robots: r.Index.Raw,
		}
		for _, f := range r.Findings {
			item.Findings = append(item.Findings, toSEOFindingItem(f))
		}
		res.Artifacts = append(res.Artifacts, item)
	}
	for _, f := range site.Findings {
		res.CrossFindings = append(res.CrossFindings, toSEOFindingItem(f))
	}
	if res.Errors > 0 {
		logger.Scene("page").With("projectId", projectID).
			With("checked", res.Checked).With("errors", res.Errors).With("warnings", res.Warnings).
			Warn("SEO 合规巡检发现产物自相矛盾")
	}
	return res, nil
}

func toSEOFindingItem(f compliance.Finding) pagedto.SEOFindingItemResp {
	return pagedto.SEOFindingItemResp{
		URL: f.URL, Lang: f.Lang, ArtifactHash: f.ArtifactHash,
		Rule: f.Rule, Level: string(f.Level), Evidence: f.Evidence, Expect: f.Expect,
	}
}
