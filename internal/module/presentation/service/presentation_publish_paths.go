package presentationservice

import (
	"context"
	"errors"
	"fmt"
	"go_wp/internal/builder/publish"
	presentationmodel "go_wp/internal/module/presentation/model"
	projectcontract "go_wp/internal/module/project/contract"
	pubcontract "go_wp/internal/module/publication/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	publish "go_wp/pkg/publish"
	"go_wp/pkg/rls"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
	"strconv"
	"strings"
	"time"
)

func receiptOldPaths(item pubcontract.PendingReceiptResp) []string {
	seen := make(map[string]bool, len(item.OldPaths)+1)
	out := make([]string, 0, len(item.OldPaths)+1)
	for _, p := range item.OldPaths {
		v := strings.TrimSpace(p)
		if v == "" || seen[v] || strings.EqualFold(v, strings.TrimSpace(item.Path)) {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	if v := strings.TrimSpace(item.OldPath); v != "" && !seen[v] &&
		!strings.EqualFold(v, strings.TrimSpace(item.Path)) {
		out = append(out, v)
	}
	return out
}

func firstOldPath(plan []oldPathIntent) string {
	if len(plan) == 0 {
		return ""
	}
	return plan[0].oldPath
}

func oldPathList(plan []oldPathIntent) []string {
	out := make([]string, 0, len(plan))
	for _, p := range plan {
		out = append(out, p.oldPath)
	}
	return out
}

func firstNonEmpty(values ...string) string {
	return utils.FirstNonEmpty(values...)
}

func siteScopedPaths(siteID string, paths []string) []string {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return paths
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = sid + ":" + p
	}
	return out
}

func (s *Service) disposeOldPathsTx(ctx context.Context, tx *gorm.DB,
	inst *presentationmodel.InstanceEntity, oldPaths []string, newPath, artifactID string, withRedirect bool) error {
	var (
		rule         publish.LangURLRule
		langs        []string
		defaultLang  string
		targetByLang map[string]string
	)
	if withRedirect {
		rule = pipeline.LangURLRuleForProject(ctx, s.project, inst.ProjectID)
		langs, _ = s.publishLangsOf(ctx, inst.ProjectID)
		defaultLang = projectcontract.DefaultLocale(ctx, s.project, inst.ProjectID)
		if pubs, perr := s.m.ListPublicationsTx(tx, inst.ID); perr == nil && len(pubs) > 0 {
			targetByLang = make(map[string]string, len(pubs))
			for _, pub := range pubs {
				if p := strings.TrimSpace(pub.ActivePath); p != "" {
					targetByLang[pub.Lang] = p
				}
			}
		}
	}
	return s.withPaths(siteScopedPaths(inst.SiteID, oldPaths), func() error {
		for _, oldPath := range oldPaths {
			if oerr := s.reverifyOldPathOwnershipTx(ctx, tx, inst, oldPath); oerr != nil {
				return oerr
			}
			target := newPath
			if withRedirect {
				target = resolveRedirectTargetForOldPath(rule, langs, defaultLang, newPath, oldPath, targetByLang)
				if target == oldPath {
					continue
				}
			}
			if derr := s.disposeOldPathTx(ctx, tx, inst, oldPath, target, artifactID, withRedirect); derr != nil {
				return derr
			}
		}
		return nil
	})
}

// resolveRedirectTargetForOldPath 为多语言旧路径匹配同语种新规范路径，避免外语错跳或 all_prefix 跳 404。
func resolveRedirectTargetForOldPath(rule publish.LangURLRule, langs []string, defaultLang, newLogical, oldPath string, targetByLang map[string]string) string {
	if len(langs) > 0 {
		if lang, _, ok := rule.Locate(oldPath, langs); ok {
			if p := strings.TrimSpace(targetByLang[lang]); p != "" {
				return p
			}
			if p, err := pipeline.SitePath(rule, lang, newLogical); err == nil && strings.TrimSpace(p) != "" {
				return p
			}
		}
	}
	if defaultLang != "" {
		if p := strings.TrimSpace(targetByLang[defaultLang]); p != "" {
			return p
		}
		if p, err := pipeline.SitePath(rule, defaultLang, newLogical); err == nil && strings.TrimSpace(p) != "" {
			return p
		}
	}
	return newLogical
}

func (s *Service) reverifyOldPathOwnershipTx(ctx context.Context, tx *gorm.DB,
	inst *presentationmodel.InstanceEntity, oldPath string) error {
	if s.routes != nil {
		owner, oerr := s.routes.RouteOwnerForSiteTx(ctx, tx, inst.ProjectID, inst.SiteID, oldPath)
		if oerr != nil && !errors.Is(oerr, gorm.ErrRecordNotFound) {
			return oerr
		}
		if oerr == nil && owner != nil {
			if owner.ProjectID != inst.ProjectID {
				return fmt.Errorf("%w: 旧路径 %s 已属于其它工程", errOldPathFSTargetForeign, oldPath)
			}
			if owner.PresentationID == nil || *owner.PresentationID != inst.ID {
				return fmt.Errorf("%w: 旧路径 %s 的路由占用已转给其它实体", errOldPathFSTargetForeign, oldPath)
			}
		}
	}
	_, err := s.inspectOwnedPathForSite(inst.SiteID, inst.ProjectID, inst.ID, oldPath)
	return err
}

func (s *Service) disposeOldPathTx(ctx context.Context, tx *gorm.DB,
	inst *presentationmodel.InstanceEntity, oldPath, newPath, artifactID string, withRedirect bool) error {
	pub, perr := s.publicationForSite(inst.SiteID)
	if perr != nil {
		return fmt.Errorf("解析站点发布空间失败: %w", perr)
	}
	if withRedirect {
		ra, rerr := publish.NewRedirectArtifact(newPath, 301)
		if rerr != nil {
			return rerr
		}
		loc, perr := s.store.PutRedirect(ra)
		if perr != nil {
			return perr
		}
		if s.routes != nil {
			if _, derr := s.routes.RedirectTx(ctx, tx, &pubcontract.RedirectReq{
				ProjectID: inst.ProjectID, SiteID: inst.SiteID, OldPath: oldPath,
				PresentationID: inst.ID, ArtifactID: artifactID,
			}); derr != nil {
				return derr
			}
		}
		if aerr := pub.Activate(oldPath, loc); aerr != nil {
			return aerr
		}
		return s.flattenRedirectChainTx(ctx, tx, inst, oldPath, newPath, artifactID, loc)
	}
	if s.routes != nil {
		if derr := s.routes.DeactivateTx(ctx, tx, &pubcontract.DeactivateReq{
			ProjectID: inst.ProjectID, SiteID: inst.SiteID, Path: oldPath, PresentationID: inst.ID,
		}); derr != nil {
			return derr
		}
	}
	return pub.Deactivate(oldPath)
}

var errOldPathFSTargetForeign = errors.New("旧路径的访问面链接已被其他产物接管")

// 各工程路由按工程隔离，但本地访问面按站点空间隔离。页面归属必须取自实际产物，
// 不能把“本工程没有别的路由”或登记时看到的链接当成归属证明。
func (s *Service) inspectOwnedPathForSite(siteID, projectID, instanceID, path string) (*publish.PublicationState, error) {
	pub, perr := s.publicationForSite(siteID)
	if perr != nil {
		return nil, fmt.Errorf("解析站点发布空间失败: %w", perr)
	}
	return s.inspectOwnedPathWithPub(projectID, instanceID, path, pub)
}

func (s *Service) inspectOwnedPathWithPub(projectID, instanceID, path string, pub publish.PublicationStore) (*publish.PublicationState, error) {
	st, err := pub.Inspect(path)
	if err != nil {
		return nil, err
	}
	if st == nil || st.Kind == publish.PublicationNone || st.Kind == publish.PublicationRedirect {
		return st, nil
	}
	if st.Kind != publish.PublicationPage || st.Locator == nil {
		return nil, errOldPathFSTargetForeign
	}
	art, err := s.store.GetArtifact(*st.Locator)
	if err != nil {
		return nil, err
	}
	if art == nil || art.Manifest.SourceType != publish.SourceTypePresentation || art.Manifest.SourceID != instanceID ||
		art.Manifest.References == nil || art.Manifest.References.ProjectID != projectID {
		return nil, fmt.Errorf("%w: %s", errOldPathFSTargetForeign, path)
	}
	return st, nil
}

// flattenRedirectChainTx 把同一实例此前指向 oldPath 的所有 301 重定向直接压平指向 newPath，
// 并显式跳过 newPath 自身，彻底消除 A->B->C 多跳链及切回历史路径时的 A->A 自环。
func (s *Service) flattenRedirectChainTx(ctx context.Context, tx *gorm.DB,
	inst *presentationmodel.InstanceEntity, oldPath, newPath, artifactID string, loc publish.Locator) error {
	if s.routes == nil || s.publication == nil || inst == nil {
		return nil
	}
	pub, perr := s.publicationForSite(inst.SiteID)
	if perr != nil {
		return fmt.Errorf("解析站点发布空间失败: %w", perr)
	}
	candidates, err := s.routes.ListRedirectPathsTx(ctx, tx, &pubcontract.ListRedirectPathsReq{
		ProjectID:      inst.ProjectID,
		PresentationID: inst.ID,
	})
	if err != nil {
		return err
	}
	for _, cand := range candidates {
		cand = strings.TrimSpace(cand)
		if cand == "" || cand == oldPath || cand == newPath {
			continue
		}
		st, ierr := pub.Inspect(cand)
		if ierr != nil || st == nil || st.Kind != publish.PublicationRedirect || st.Redirect == nil {
			continue
		}
		if strings.TrimSpace(st.Redirect.TargetPath) != oldPath {
			continue
		}
		if _, rerr := s.routes.RedirectTx(ctx, tx, &pubcontract.RedirectReq{
			ProjectID:      inst.ProjectID,
			SiteID:         inst.SiteID,
			OldPath:        cand,
			PresentationID: inst.ID,
			ArtifactID:     artifactID,
		}); rerr != nil {
			return rerr
		}
		if aerr := pub.Activate(cand, loc); aerr != nil {
			return aerr
		}
	}
	return nil
}

var errOldPathWithoutSuccessEvidence = errors.New("旧路径处置回执缺少关联的成功回执证据")

func (s *Service) convergeSupersededAttemptTx(ctx context.Context, tx *gorm.DB,
	inst *presentationmodel.InstanceEntity, item pubcontract.PendingReceiptResp,
	expectedHash string, versionMoved, superseded bool) error {

	if lang := strings.TrimSpace(item.Lang); lang != "" {

		if merr := s.m.MarkPublishedLangTx(tx, presentationmodel.PublicationRecord{
			PresentationID: inst.ID, Lang: lang, ActivePath: item.Path,
			ArtifactID: item.ToArtifactID, ArtifactHash: expectedHash,
			ReceiptID: strings.TrimSpace(item.ID), PublishedAt: time.Now().UTC(),
		}); merr != nil {
			return merr
		}
	}

	if _, serr := s.m.MarkStaleWithoutVersionTx(tx, inst.ProjectID, []string{inst.ID}, time.Now().UTC()); serr != nil {
		return serr
	}
	logger.Scene("publication").With("instanceId", inst.ID).With("url", item.Path).
		With("versionMoved", versionMoved).With("superseded", superseded).
		Warn("未结案的多语言发布回执被同版本的新 attempt 或更新的输入取代；链接仍指向本产物，已对齐账本并安排重建")
	return nil
}

func (s *Service) langLedgerSupersededTx(ctx context.Context, tx *gorm.DB,
	instanceID string, item pubcontract.PendingReceiptResp) bool {
	lang := strings.TrimSpace(item.Lang)
	if lang == "" || strings.TrimSpace(item.ToArtifactID) == "" {
		return false
	}

	ledgerReceiptID, rerr := s.m.PublishedReceiptIDTx(tx, instanceID, lang)
	if rerr != nil {
		return false
	}
	if ledgerReceiptID != "" {
		return ledgerReceiptID != strings.TrimSpace(item.ID)
	}
	artifactID, err := s.m.PublishedArtifactIDTx(tx, instanceID, lang)
	if err != nil || artifactID == "" {
		return false
	}
	return artifactID != strings.TrimSpace(item.ToArtifactID)
}

func capturedInputVersionOf(item pubcontract.PendingReceiptResp) int64 {
	if v := item.CapturedInputVersion; v > 0 {
		return v
	}
	return 0
}

func (s *Service) artifactHashByID(ctx context.Context, artifactID string) (string, error) {
	id := strings.TrimSpace(artifactID)
	if id == "" {
		return "", nil
	}
	hash, err := s.m.GetArtifactHash(ctx, id)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(hash), nil
}

// activeArtifactHashForSite 读取指定站点发布空间下 path 当前激活的产物哈希。
func (s *Service) activeArtifactHashForSite(siteID, path string) string {
	pub, err := s.publicationForSite(siteID)
	if err != nil {
		return ""
	}
	return activeArtifactHashWithPub(pub, path)
}

func activeArtifactHashWithPub(pub publish.PublicationStore, path string) string {
	if pub == nil {
		return ""
	}
	state, err := pub.Inspect(path)
	if err != nil || state == nil || state.Locator == nil {
		return ""
	}

	if state.Kind != publish.PublicationPage {
		return ""
	}
	return strings.TrimPrefix(state.Locator.Key, artifactLocatorKeyPrefix)
}

func (s *Service) receiptPathStillCurrent(ctx context.Context, inst *presentationmodel.InstanceEntity,
	item pubcontract.PendingReceiptResp) bool {
	lang := strings.TrimSpace(item.Lang)
	if lang == "" {
		return true
	}
	// 优先认已提交的语言账本路径（本地化自定义路由发布后与默认规则路径不同，不能按默认规则反推误回滚）。
	if pub, err := s.m.GetPublication(ctx, inst.ID, lang); err == nil && pub != nil {
		if strings.TrimSpace(pub.ActivePath) == strings.TrimSpace(item.Path) {
			return true
		}
	}
	rule := pipeline.LangURLRuleForProject(ctx, s.project, inst.ProjectID)
	path, perr := pipeline.SitePath(rule, lang, s.instanceLogicalPath(ctx, inst))
	if perr != nil {
		return false
	}
	return path == item.Path
}

func (s *Service) locateInstanceForReceipt(ctx context.Context, projectID, instanceID string) (*presentationmodel.InstanceEntity, error) {
	if id := strings.TrimSpace(projectID); id != "" {
		inst, err := s.m.GetInstance(ctx, id, instanceID)
		if err == nil {
			return inst, nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	}
	return s.findOneInstanceAnyProject(ctx, instanceID)
}

type deactivationIntent struct {
	ReceiptID     string
	ProjectID     string
	InstanceID    string
	Paths         []string
	PathArtifacts map[string]pubcontract.ReceiptPathIdentity
}

func (s *Service) pathIdentities(ctx context.Context, inst *presentationmodel.InstanceEntity,
	paths []string) map[string]pubcontract.ReceiptPathIdentity {
	pubs, perr := s.m.ListPublicationsForInstance(ctx, inst.ID)
	if perr != nil {
		logger.Scene("build").With("instanceId", inst.ID).
			Warn("读取实例语言账本失败，下线意图的路径归属按链接事实记录: " + perr.Error())
		pubs = nil
	}
	return s.identitiesForPathsForSite(inst.SiteID, pubs, paths)
}

func publicationIdentity(pubs []presentationmodel.PublicationEntity, key string) pubcontract.ReceiptPathIdentity {
	var id pubcontract.ReceiptPathIdentity
	for _, pub := range pubs {
		if strings.TrimSpace(pub.ActivePath) != key {
			continue
		}
		if pub.ArtifactID != nil {
			id.ArtifactID = strings.TrimSpace(*pub.ArtifactID)
		}
		if pub.ReceiptID != nil {
			id.ReceiptID = strings.TrimSpace(*pub.ReceiptID)
		}
		break
	}
	return id
}

func (s *Service) identitiesForPathsForSite(siteID string, pubs []presentationmodel.PublicationEntity, paths []string) map[string]pubcontract.ReceiptPathIdentity {
	var pub publish.PublicationStore
	if s.publication != nil {
		if scoped, perr := s.publicationForSite(siteID); perr == nil {
			pub = scoped
		} else {
			logger.Scene("build").With("siteId", siteID).
				Warn("解析站点发布空间失败，下线意图的路径归属不记录访问面定位器: " + perr.Error())
		}
	}
	return s.identitiesForPathsWithPub(pubs, paths, pub)
}

func (s *Service) identitiesForPathsWithPub(pubs []presentationmodel.PublicationEntity, paths []string,
	pub publish.PublicationStore) map[string]pubcontract.ReceiptPathIdentity {
	out := make(map[string]pubcontract.ReceiptPathIdentity, len(paths))
	for _, p := range paths {
		key := strings.TrimSpace(p)
		if key == "" {
			continue
		}
		id := publicationIdentity(pubs, key)
		if pub != nil {
			if st, ierr := pub.Inspect(key); ierr == nil && st != nil && st.Locator != nil {
				id.Locator = strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key)
			}
		}
		if id.ArtifactID != "" || id.ReceiptID != "" || id.Locator != "" {
			out[key] = id
		}
	}
	return out
}

func (s *Service) registerDeactivationIntent(ctx context.Context, inst *presentationmodel.InstanceEntity,
	paths []string) (*deactivationIntent, error) {
	if s.routes == nil {
		return nil, errors.New("下线意图登记端口未装配")
	}

	if strings.TrimSpace(inst.ProjectID) == "" || strings.TrimSpace(inst.ID) == "" {
		return nil, errors.New("下线意图缺少实例归属事实")
	}
	ids := s.pathIdentities(ctx, inst, paths)
	id, rerr := s.routes.BeginPublishReceipt(ctx, &pubcontract.BeginPublishReceiptReq{
		ProjectID:      inst.ProjectID,
		SiteID:         inst.SiteID,
		Path:           strings.TrimSpace(inst.URLPath),
		PresentationID: inst.ID,
		Action:         pubcontract.ReceiptActionDeactivate,
		OldPaths:       append([]string(nil), paths...),
		OldPath:        firstPath(paths),
		PathArtifacts:  ids,
	})
	if rerr != nil {
		return nil, fmt.Errorf("登记下线意图失败（未改动访问面）: %w", rerr)
	}
	return &deactivationIntent{
		ReceiptID: id, ProjectID: inst.ProjectID, InstanceID: inst.ID,
		Paths: append([]string(nil), paths...), PathArtifacts: ids,
	}, nil
}

func firstPath(paths []string) string {
	for _, p := range paths {
		if v := strings.TrimSpace(p); v != "" {
			return v
		}
	}
	return ""
}

func deactivationPathsUnchanged(registered []string, current []string) error {
	want := make(map[string]struct{}, len(registered))
	for _, p := range publish.NormalizePathList(registered) {
		want[p] = struct{}{}
	}
	got := make(map[string]struct{}, len(current))
	for _, p := range publish.NormalizePathList(current) {
		got[p] = struct{}{}
	}
	if len(want) != len(got) {
		return fmt.Errorf("%w: 登记的下线路径集合与当前不一致", errPublishStateMoved)
	}
	for p := range want {
		if _, ok := got[p]; !ok {
			return fmt.Errorf("%w: 登记的下线路径集合与当前不一致", errPublishStateMoved)
		}
	}
	return nil
}

func (s *Service) completeDeactivationIntent(ctx context.Context,
	inst *presentationmodel.InstanceEntity, intent *deactivationIntent) error {
	if intent == nil {
		return nil
	}
	if len(intent.Paths) == 0 {
		return s.completePublishReceipt(ctx, intent.ReceiptID)
	}

	executed, werr := s.withdrawDeactivatedLinksLockedForSite(ctx, inst.ProjectID, inst.SiteID, inst.ID, intent.ReceiptID)
	if werr != nil {
		s.lastOldPathPending.Store(1)
		s.NotifyPendingReceipt()
		return fmt.Errorf("实例已删除，但访问面链接下线失败（回执 %s 保持 pending 待重放）: %w",
			intent.ReceiptID, werr)
	}
	if !executed {
		return nil
	}
	return s.completePublishReceipt(ctx, intent.ReceiptID)
}

func (s *Service) ensureDeactivationPathsUnchanged(ctx context.Context,
	inst *presentationmodel.InstanceEntity, registered []string) error {
	return deactivationPathsUnchanged(registered, s.instanceActivePaths(ctx, inst))
}

func (s *Service) withdrawDeactivatedLinksWithPub(ctx context.Context, tx *gorm.DB, projectID, siteID, instanceID string,
	ids map[string]pubcontract.ReceiptPathIdentity, paths []string, pub publish.PublicationStore) error {
	if len(paths) == 0 {
		return nil
	}
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return fmt.Errorf("%w: 缺少 siteId，拒绝撤掉物理访问面", errOldPathFSTargetForeign)
	}
	return s.withPaths(siteScopedPaths(sid, paths), func() error {
		for _, p := range paths {
			if strings.TrimSpace(p) == "" {
				continue
			}
			if oerr := s.verifyDeactivatedPathOwnerWithPub(ctx, tx, projectID, sid, instanceID, p, ids[p], pub); oerr != nil {
				return oerr
			}
			if derr := pub.Deactivate(p); derr != nil {
				return fmt.Errorf("撤掉访问路径 %s 失败: %w", p, derr)
			}
		}
		return nil
	})
}

func (s *Service) verifyDeactivatedPathOwnerWithPub(ctx context.Context, tx *gorm.DB, projectID, siteID, instanceID, path string,
	registered pubcontract.ReceiptPathIdentity, pub publish.PublicationStore) error {
	if s.routes != nil {
		sid := strings.TrimSpace(siteID)
		if sid == "" {
			return fmt.Errorf("%w: 缺少 siteId，无法校验路径 %s 的站点归属", errOldPathFSTargetForeign, path)
		}
		rs, ok := s.routes.(interface {
			RouteOwnerForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (*pubcontract.RouteOwnerResp, error)
		})
		if !ok || rs == nil {
			return fmt.Errorf("%w: 路由契约不支持按站点查询归属", errOldPathFSTargetForeign)
		}
		owner, oerr := rs.RouteOwnerForSiteTx(ctx, tx, projectID, sid, path)
		if oerr != nil && !errors.Is(oerr, gorm.ErrRecordNotFound) {
			return oerr
		}
		if oerr == nil && owner != nil {
			if owner.ProjectID != projectID || owner.SiteID != sid {
				return fmt.Errorf("%w: 路径 %s 已属于其它工程或站点", errOldPathFSTargetForeign, path)
			}
			if owner.PresentationID == nil || *owner.PresentationID != instanceID {
				return fmt.Errorf("%w: 路径 %s 的路由占用已转给其它实体", errOldPathFSTargetForeign, path)
			}
		}
	}
	return s.verifyDeactivatedTargetWithPub(projectID, instanceID, path, registered, pub)
}

func (s *Service) verifyDeactivatedTargetWithPub(projectID, instanceID, path string, registered pubcontract.ReceiptPathIdentity,
	pub publish.PublicationStore) error {
	st, ierr := s.inspectOwnedPathWithPub(projectID, instanceID, path, pub)
	if ierr != nil {
		return ierr
	}
	if st == nil || st.Kind == publish.PublicationNone {
		return nil
	}
	if st.Locator == nil || registered.Locator == "" {
		return errOldPathFSTargetForeign
	}
	if current := strings.TrimSpace(st.Locator.Provider + ":" + st.Locator.Key); current != registered.Locator {
		return fmt.Errorf("%w: 路径 %s 的访问面链接已指向别的产物", errOldPathFSTargetForeign, path)
	}
	return nil
}

func (s *Service) recoverDeactivateReceipt(ctx context.Context, item pubcontract.PendingReceiptResp) (bool, error) {
	if s == nil || s.publication == nil || s.routes == nil {
		return false, nil
	}
	receiptID, perr := strconv.ParseInt(strings.TrimSpace(item.ID), 10, 64)
	if perr != nil || receiptID <= 0 {
		return false, fmt.Errorf("下线回执 id 非法: %q", item.ID)
	}
	projectID := strings.TrimSpace(item.ProjectID)
	if projectID == "" || item.SourceID == "" {

		s.abortPublishReceipt(ctx, item.ID, "下线意图缺少工程/实例事实")
		return false, nil
	}

	lock := s.lockInstance("presentation", item.SourceID)
	lock.Lock()
	defer lock.Unlock()

	var (
		abandon bool
		done    bool
	)
	txErr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		if aerr := s.lockPresentationEntityOrAdvisory(ctx, tx, projectID, item.SourceID); aerr != nil {
			return aerr
		}
		row, lerr := s.routes.LoadDeactivationReceiptTx(ctx, tx,
			pubcontract.ReceiptOwner{SourceType: pubcontract.ReceiptSourcePresentation, SourceID: item.SourceID},
			projectID, item.ID)
		if lerr != nil {
			if errors.Is(lerr, gorm.ErrRecordNotFound) {
				abandon = true
				return nil
			}
			return lerr
		}
		if row.ReceiptState != "pending" {

			abandon = true
			return nil
		}
		if !deactivationBusinessCommitted(row.ReceiptData) {

			return nil
		}
		done = true
		return nil
	})
	if txErr != nil {

		return false, txErr
	}
	if abandon {
		s.abortPublishReceipt(ctx, item.ID, "下线意图对应的业务变更未提交（或已被并发结案），链接保持原样")
		return false, nil
	}
	if done {

		executed, werr := s.withdrawDeactivatedLinksLocked(ctx, projectID, item.SourceID, item.ID)
		if werr != nil {
			return false, werr
		}
		if !executed {

			return false, nil
		}
		if cerr := s.completePublishReceipt(ctx, item.ID); cerr != nil {
			return false, cerr
		}
		return true, nil
	}
	return false, nil
}

func deactivationSiteID(raw json.RawMessage) string {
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

func (s *Service) withdrawDeactivatedLinksLocked(ctx context.Context, projectID, instanceID,
	receiptID string) (executed bool, err error) {
	return s.withdrawDeactivatedLinksLockedWithSite(ctx, projectID, "", instanceID, receiptID)
}

func (s *Service) withdrawDeactivatedLinksLockedForSite(ctx context.Context, projectID, siteID, instanceID,
	receiptID string) (executed bool, err error) {
	return s.withdrawDeactivatedLinksLockedWithSite(ctx, projectID, strings.TrimSpace(siteID), instanceID, receiptID)
}

func (s *Service) withdrawDeactivatedLinksLockedWithSite(ctx context.Context, projectID, hintedSiteID, instanceID,
	receiptID string) (executed bool, err error) {
	txErr := s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, projectID); serr != nil {
			return serr
		}
		if aerr := s.lockPresentationEntityOrAdvisory(ctx, tx, projectID, instanceID); aerr != nil {
			return aerr
		}
		row, lerr := s.routes.LoadDeactivationReceiptTx(ctx, tx,
			pubcontract.ReceiptOwner{SourceType: pubcontract.ReceiptSourcePresentation, SourceID: instanceID},
			projectID, receiptID)
		if lerr != nil {
			return lerr
		}
		if row.ReceiptState != "pending" {
			return nil
		}
		if !deactivationBusinessCommitted(row.ReceiptData) {
			return fmt.Errorf("%w: 下线回执缺少已提交事实", errPublishStateMoved)
		}
		siteID := deactivationSiteID(row.ReceiptData)
		if siteID == "" {
			siteID = strings.TrimSpace(hintedSiteID)
		} else if hintedSiteID != "" && siteID != hintedSiteID {
			return fmt.Errorf("%w: 回执站点 %s 与调用方站点 %s 不一致", errOldPathFSTargetForeign, siteID, hintedSiteID)
		}
		if siteID == "" {
			return fmt.Errorf("%w: 下线回执 %s 缺少 siteId，拒绝操作物理访问面", errOldPathFSTargetForeign, receiptID)
		}
		pub, perr := s.publicationForSite(siteID)
		if perr != nil {
			return fmt.Errorf("解析站点发布空间失败: %w", perr)
		}
		ids := deactivationPathArtifacts(row.ReceiptData)

		lockedPaths := deactivationReceiptPaths(row.ReceiptData)
		if len(lockedPaths) == 0 {
			return fmt.Errorf("%w: 下线回执缺少路径事实", errPublishStateMoved)
		}
		executed = true
		return s.withdrawDeactivatedLinksWithPub(ctx, tx, projectID, siteID, instanceID, ids, lockedPaths, pub)
	})
	if txErr != nil {
		return false, txErr
	}
	return executed, nil
}

func (s *Service) lockPresentationEntityOrAdvisory(ctx context.Context, tx *gorm.DB,
	projectID, instanceID string) error {

	if aerr := s.m.LockPresentationEntityAdvisoryTx(ctx, tx, instanceID); aerr != nil {
		return aerr
	}

	if _, lerr := s.m.LockInstanceForActivationTx(ctx, tx, projectID, instanceID); lerr != nil {
		if errors.Is(lerr, gorm.ErrRecordNotFound) {
			return nil
		}
		return lerr
	}
	return nil
}

func deactivationReceiptPaths(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var probe struct {
		Path     string   `json:"path"`
		OldPath  string   `json:"oldPath"`
		OldPaths []string `json:"oldPaths"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil
	}
	main := strings.TrimSpace(probe.Path)
	out := make([]string, 0, len(probe.OldPaths)+1)
	for _, p := range publish.NormalizePathList(probe.OldPaths) {
		if p != main {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		if single := strings.TrimSpace(probe.OldPath); single != "" && single != main {
			out = append(out, single)
		}
	}
	return out
}

func deactivationBusinessCommitted(raw json.RawMessage) bool {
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

func deactivationPathArtifacts(raw json.RawMessage) map[string]pubcontract.ReceiptPathIdentity {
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
