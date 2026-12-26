package pageservice

import (
	"context"
	"errors"
	"fmt"
	publish "go_wp/pkg/publish"
	"strings"
	"time"

	pagedto "go_wp/internal/module/page/dto"
	pagemodel "go_wp/internal/module/page/model"
	pubcontract "go_wp/internal/module/publication/contract"

	"go_wp/pkg/logger"
	"go_wp/pkg/utils"

	"gorm.io/gorm"
)

const maxRedirectHops = 32

const (
	redirectOwnerPage         = "page"
	redirectOwnerPresentation = "presentation"
)

type redirectRecord struct {
	sourcePath string
	siteID     string

	targetPath string
	statusCode int
	effective  bool
	enabled    bool
	ownerKind  string
	ownerID    string
	updatedAt  time.Time
}

func redirectRecordKey(siteID, path string) string {
	return strings.TrimSpace(siteID) + ":" + path
}

func parseRedirectStatus(code int) (int, error) {
	if code == 0 {
		return 301, nil
	}
	if code != 301 && code != 302 {
		return 0, ErrInvalidParam
	}
	return code, nil
}

func redirectToggleTarget(enabled bool, target string) string {
	if enabled {
		return "0"
	}
	if strings.TrimSpace(target) == "" {
		return ""
	}
	return "1"
}

func parseRedirectEnabled(raw string, fallback bool) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "":
		return fallback
	case "0", "false", "no", "off", "disabled":
		return false
	default:
		return true
	}
}

func isExternalRedirectURL(target string) bool {
	low := strings.ToLower(strings.TrimSpace(target))
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}

func matchRedirectFilter(it pagedto.RedirectItemResp, req *pagedto.RedirectListReq) bool {
	if kw := strings.ToLower(strings.TrimSpace(req.Keyword)); kw != "" {
		if !strings.Contains(strings.ToLower(it.SourcePath), kw) &&
			!strings.Contains(strings.ToLower(it.TargetPath), kw) &&
			!strings.Contains(strings.ToLower(it.OwnerTitle), kw) {
			return false
		}
	}
	if st := strings.TrimSpace(req.Status); st != "" && st != "all" {
		if fmt.Sprintf("%d", it.StatusCode) != st {
			return false
		}
	}
	if en := strings.ToLower(strings.TrimSpace(req.Enabled)); en != "" && en != "all" {
		switch en {
		case "enabled", "1", "true":
			return it.Enabled
		case "disabled", "0", "false":
			return !it.Enabled
		}
	}
	return true
}

func (s *Service) ListRedirects(ctx context.Context, req *pagedto.RedirectListReq) (res *pagedto.RedirectListResp, err error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	res = &pagedto.RedirectListResp{Projects: []pagedto.RedirectProjectOptionResp{}, Items: []pagedto.RedirectItemResp{}}
	if s.project != nil {
		projects, lerr := s.project.List(ctx)
		if lerr != nil {
			return nil, lerr
		}
		for _, p := range projects {
			res.Projects = append(res.Projects, pagedto.RedirectProjectOptionResp{ID: p.ID, Name: p.Name})
		}
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" && len(res.Projects) > 0 {
		projectID = res.Projects[0].ID
	}
	res.ProjectID = projectID
	if projectID == "" {
		return res, nil
	}

	if s.sites == nil {
		return nil, ErrRedirectUnavailable
	}
	res.Sites, err = s.sites.ListSites(ctx, projectID)
	if err != nil {
		return nil, err
	}
	siteID := strings.TrimSpace(req.SiteID)
	for _, site := range res.Sites {
		if site.IsDefault || res.DefaultSiteID == "" {
			res.DefaultSiteID = site.ID
		}
		if site.ID == siteID {
			res.SelectedSiteID = site.ID
		}
	}
	if siteID != res.SelectedSiteID {
		return nil, ErrInvalidParam
	}
	records, order, err := s.redirectRecords(ctx, projectID)
	if err != nil {
		return nil, err
	}
	ownerLabels, err := s.redirectOwnerLabels(ctx, projectID, records)
	if err != nil {
		return nil, err
	}
	for _, source := range order {
		if siteID != "" && records[source].siteID != siteID {
			continue
		}
		item := buildRedirectItem(records, source, ownerLabels)
		res.Total++
		if item.Effective {
			res.EffectiveCount++
		}
		if item.MultiHop {
			res.MultiHopCount++
		}
		if item.Loop {
			res.LoopCount++
		}
		if matchRedirectFilter(item, req) {
			res.Items = append(res.Items, item)
		}
	}
	return res, nil
}

func (s *Service) resolveRedirectTargetAndOwner(ctx context.Context, projectID, siteID string, records map[string]*redirectRecord, source, rawTarget string) (string, *pagemodel.PageRouteEntity, error) {
	target, err := publish.NormalizeRedirectTarget(strings.TrimSpace(rawTarget))
	if err != nil {
		return "", nil, ErrInvalidPath
	}
	if isExternalRedirectURL(target) {
		return target, nil, nil
	}
	if source == target {
		return "", nil, ErrRedirectLoop
	}
	tail := target
	if records != nil {
		tail, err = resolveRedirectTail(records, siteID, source, target)
		if err != nil {
			return "", nil, err
		}
	}
	owner, err := s.model.GetActiveRouteByPathForSite(ctx, projectID, siteID, tail)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tail, nil, nil
		}
		return "", nil, err
	}
	return tail, owner, nil
}

// 单站点工程可由唯一站点确定写入范围，多站点必须明确指定，不能据路径任选站点。
func (s *Service) redirectWriteSite(ctx context.Context, projectID, raw string) (string, error) {
	if s.sites == nil {
		return "", ErrRedirectUnavailable
	}
	siteID := strings.TrimSpace(raw)
	if siteID != "" {
		site, err := s.sites.GetSite(ctx, projectID, siteID)
		if err != nil {
			return "", err
		}
		if site == nil || site.ID != siteID {
			return "", ErrInvalidParam
		}
		return siteID, nil
	}
	sites, err := s.sites.ListSites(ctx, projectID)
	if err != nil {
		return "", err
	}
	if len(sites) != 1 || sites[0].ID == "" {
		return "", ErrInvalidParam
	}
	return sites[0].ID, nil
}

func (s *Service) CreateRedirect(ctx context.Context, req *pagedto.RedirectCreateReq) (res *pagedto.RedirectItemResp, err error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	if s.routes == nil || s.publication == nil || s.store == nil {
		return nil, ErrRedirectUnavailable
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return nil, ErrInvalidParam
	}
	statusCode, err := parseRedirectStatus(req.StatusCode)
	if err != nil {
		return nil, err
	}
	enabled := parseRedirectEnabled(req.Enabled, true)

	source, err := publish.NormalizeURL(strings.TrimSpace(req.SourcePath))
	if err != nil || source == "/" {
		return nil, ErrInvalidPath
	}
	siteID, err := s.redirectWriteSite(ctx, projectID, req.SiteID)
	if err != nil {
		return nil, err
	}
	occupied, err := s.routes.IsPathOccupied(ctx, &pubcontract.IsOccupiedReq{ProjectID: projectID, SiteID: siteID, Path: source})
	if err != nil {
		return nil, err
	}
	if occupied {
		return nil, ErrRedirectOccupied
	}
	records, _, err := s.redirectRecords(ctx, projectID)
	if err != nil {
		return nil, err
	}
	tail, owner, err := s.resolveRedirectTargetAndOwner(ctx, projectID, siteID, records, source, req.TargetPath)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	row := &pagemodel.PageRouteEntity{
		ProjectID:      projectID,
		SiteID:         siteID,
		Path:           source,
		RouteKind:      pagemodel.RouteKindRedirect,
		UpdatedAt:      now,
		Enabled:        enabled,
		RedirectTarget: tail,
		RedirectStatus: statusCode,
	}
	if owner != nil {
		row.PageID = owner.PageID
		row.PresentationID = owner.PresentationID
	}
	if row.PageID != nil || row.PresentationID != nil {
		redirectReq := &pubcontract.RedirectReq{ProjectID: projectID, SiteID: row.SiteID, OldPath: source}
		if row.PageID != nil {
			redirectReq.PageID = *row.PageID
		} else {
			redirectReq.PresentationID = *row.PresentationID
		}
		if _, err = s.routes.Redirect(ctx, redirectReq); err != nil {
			return nil, err
		}
	}
	if err = s.model.UpsertRedirectRoute(ctx, row); err != nil {
		return nil, err
	}
	if enabled {
		if werr := s.activateRedirectOrCleanup(ctx, projectID, row.SiteID, source, tail, statusCode); werr != nil {
			return nil, werr
		}
	}
	logger.Scene("page").With("source", source).With("target", tail).With("status", statusCode).Info("重定向已新增")

	return &pagedto.RedirectItemResp{
		SourcePath:  source,
		TargetPath:  tail,
		StatusCode:  statusCode,
		Effective:   enabled,
		Enabled:     enabled,
		SiteID:      row.SiteID,
		NextEnabled: redirectToggleTarget(enabled, tail),
		External:    isExternalRedirectURL(tail),
		OwnerKind:   ownerKindOf(row),
		OwnerID:     ownerIDOf(row),
		UpdatedAt:   now.Local().Format(utils.LayoutSecond),
	}, nil
}

func (s *Service) activateRedirectOrCleanup(ctx context.Context, projectID, siteID, source, tail string, statusCode int) error {
	werr := s.writeRedirectArtifactWithStatus(siteID, source, tail, statusCode)
	if werr == nil {
		return nil
	}
	_, derr := s.model.DeleteRedirectRouteForSite(ctx, projectID, siteID, source)
	if derr != nil {
		logger.Scene("page").With("path", source).Error(derr, "重定向回滚失败：占用行残留，需人工清理")
	}
	return werr
}

// UpdateRedirect 修改已有重定向的源路径、目标路径、状态码或启用状态。
func (s *Service) UpdateRedirect(ctx context.Context, req *pagedto.RedirectUpdateReq) (*pagedto.RedirectItemResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" {
		return nil, ErrInvalidParam
	}
	if s.routes == nil || s.publication == nil || s.store == nil {
		return nil, ErrRedirectUnavailable
	}
	projectID := strings.TrimSpace(req.ProjectID)
	statusCode, err := parseRedirectStatus(req.StatusCode)
	if err != nil {
		return nil, err
	}
	oldSource, err := publish.NormalizeURL(strings.TrimSpace(req.OldSourcePath))
	if err != nil || oldSource == "/" {
		return nil, ErrInvalidPath
	}
	newSource, err := publish.NormalizeURL(strings.TrimSpace(req.SourcePath))
	if err != nil || newSource == "/" {
		return nil, ErrInvalidPath
	}
	effectiveSiteID, err := s.redirectWriteSite(ctx, projectID, req.SiteID)
	if err != nil {
		return nil, err
	}
	existing, err := s.model.GetRedirectRouteForSite(ctx, projectID, effectiveSiteID, oldSource)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRedirectNotFound
		}
		return nil, err
	}
	if newSource != oldSource {
		occupied, oerr := s.routes.IsPathOccupied(ctx, &pubcontract.IsOccupiedReq{ProjectID: projectID, SiteID: effectiveSiteID, Path: newSource})
		if oerr != nil {
			return nil, oerr
		}
		if occupied {
			return nil, ErrRedirectOccupied
		}
	}
	records, _, err := s.redirectRecords(ctx, projectID)
	if err != nil {
		return nil, err
	}
	tail, owner, err := s.resolveRedirectTargetAndOwner(ctx, projectID, effectiveSiteID, records, newSource, req.TargetPath)
	if err != nil {
		return nil, err
	}
	enabled := parseRedirectEnabled(req.Enabled, existing.Enabled)
	now := time.Now().UTC()
	updatedRow := &pagemodel.PageRouteEntity{
		ProjectID:      projectID,
		SiteID:         effectiveSiteID,
		Path:           newSource,
		RouteKind:      pagemodel.RouteKindRedirect,
		UpdatedAt:      now,
		Enabled:        enabled,
		RedirectTarget: tail,
		RedirectStatus: statusCode,
	}
	if owner != nil {
		updatedRow.PageID = owner.PageID
		updatedRow.PresentationID = owner.PresentationID
	}
	err = s.model.UpdateRedirectRouteForSite(ctx, projectID, effectiveSiteID, oldSource, updatedRow)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRedirectNotFound
		}
		return nil, err
	}
	if newSource != oldSource {
		if derr := s.deactivateRedirectPath(effectiveSiteID, oldSource); derr != nil {
			logger.Scene("page").With("site_id", effectiveSiteID).With("oldSource", oldSource).With("newSource", newSource).
				Error(derr, "停用旧重定向路径失败")
			return nil, ErrRedirectUnavailable
		}
	}
	if enabled {
		if werr := s.writeRedirectArtifactWithStatus(effectiveSiteID, newSource, tail, statusCode); werr != nil {
			return nil, werr
		}
	} else if derr := s.deactivateRedirectPath(effectiveSiteID, newSource); derr != nil {
		return nil, derr
	}
	return &pagedto.RedirectItemResp{
		SourcePath:  newSource,
		TargetPath:  tail,
		StatusCode:  statusCode,
		Effective:   enabled,
		Enabled:     enabled,
		SiteID:      effectiveSiteID,
		NextEnabled: redirectToggleTarget(enabled, tail),
		External:    isExternalRedirectURL(tail),
		OwnerKind:   ownerKindOf(updatedRow),
		OwnerID:     ownerIDOf(updatedRow),
		UpdatedAt:   now.Local().Format(utils.LayoutSecond),
	}, nil
}

// ToggleRedirect 切换单条重定向的启用与停用状态（保留路由记录以便重新启用）。
func (s *Service) ToggleRedirect(ctx context.Context, req *pagedto.RedirectToggleReq) (*pagedto.RedirectItemResp, error) {
	if req == nil || strings.TrimSpace(req.ProjectID) == "" || (req.Enabled != "1" && req.Enabled != "0") {
		return nil, ErrInvalidParam
	}
	if s.publication == nil || s.store == nil {
		return nil, ErrRedirectUnavailable
	}
	projectID := strings.TrimSpace(req.ProjectID)
	path, err := publish.NormalizeURL(strings.TrimSpace(req.Path))
	if err != nil || path == "/" {
		return nil, ErrInvalidPath
	}
	effectiveSiteID, err := s.redirectWriteSite(ctx, projectID, req.SiteID)
	if err != nil {
		return nil, err
	}
	row, err := s.model.GetRedirectRouteForSite(ctx, projectID, effectiveSiteID, path)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRedirectNotFound
		}
		return nil, err
	}
	target := strings.TrimSpace(row.RedirectTarget)
	statusCode := row.RedirectStatus
	if statusCode != 301 && statusCode != 302 {
		statusCode = 301
	}
	pub, lockPath, perr := s.redirectPublication(effectiveSiteID, path)
	if perr != nil {
		return nil, perr
	}
	if st, ierr := pub.Inspect(path); ierr == nil && st != nil && st.Kind == publish.PublicationRedirect && st.Redirect != nil {
		if target == "" {
			target = strings.TrimSpace(st.Redirect.TargetPath)
		}
		if row.RedirectStatus == 0 {
			statusCode = st.Redirect.StatusCode
		}
	}
	_ = lockPath
	enabled := req.Enabled == "1"
	if enabled && target == "" {
		return nil, ErrRedirectTargetMiss
	}
	updated, err := s.model.SetRedirectEnabledForSite(ctx, projectID, effectiveSiteID, path, enabled)
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, ErrRedirectNotFound
	}
	if enabled {
		if werr := s.writeRedirectArtifactWithStatus(effectiveSiteID, path, target, statusCode); werr != nil {
			return nil, werr
		}
	} else {
		if derr := s.deactivateRedirectPath(effectiveSiteID, path); derr != nil {
			return nil, derr
		}
	}
	return &pagedto.RedirectItemResp{
		SourcePath:  path,
		TargetPath:  target,
		StatusCode:  statusCode,
		Effective:   enabled,
		Enabled:     enabled,
		SiteID:      effectiveSiteID,
		NextEnabled: redirectToggleTarget(enabled, target),
		External:    isExternalRedirectURL(target),
		OwnerKind:   ownerKindOf(row),
		OwnerID:     ownerIDOf(row),
		UpdatedAt:   time.Now().Local().Format(utils.LayoutSecond),
	}, nil
}

func (s *Service) redirectPublication(siteID, path string) (publish.PublicationStore, string, error) {
	sid := strings.TrimSpace(siteID)
	if sid == "" {
		return nil, "", fmt.Errorf("重定向路径 %s 缺少 siteId，拒绝操作物理访问面", path)
	}
	pub, err := s.publicationForSite(sid)
	if err != nil {
		return nil, "", fmt.Errorf("解析站点发布空间失败: %w", err)
	}
	return pub, sid + ":" + path, nil
}

func (s *Service) deactivateRedirectPath(siteID, path string) error {
	pub, lockPath, err := s.redirectPublication(siteID, path)
	if err != nil {
		return err
	}
	return s.withPath(lockPath, func() error { return pub.Deactivate(path) })
}

func (s *Service) DeleteRedirect(ctx context.Context, req *pagedto.RedirectDeleteReq) (err error) {
	if req == nil {
		return ErrInvalidParam
	}
	if s.publication == nil || s.routes == nil {
		return ErrRedirectUnavailable
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return ErrInvalidParam
	}
	path, err := publish.NormalizeURL(strings.TrimSpace(req.Path))
	if err != nil {
		return ErrInvalidPath
	}

	effectiveSiteID, err := s.redirectWriteSite(ctx, projectID, req.SiteID)
	if err != nil {
		return err
	}
	var owner *pubcontract.RouteOwnerResp
	oerr := s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {
		var rerr error
		owner, rerr = s.routes.RouteOwnerForSiteTx(ctx, tx, projectID, effectiveSiteID, path)
		return rerr
	})
	if oerr != nil {
		if errors.Is(oerr, gorm.ErrRecordNotFound) {
			return ErrRedirectNotFound
		}
		return oerr
	}
	if owner == nil || owner.RouteKind != publisherRouteKindRedirect {
		return ErrRedirectConflict
	}
	if owner.SiteID != effectiveSiteID {
		return ErrRedirectConflict
	}
	intent, rerr := s.registerProjectDeactivationIntent(ctx, projectID, effectiveSiteID, path)
	if rerr != nil {
		return rerr
	}

	callbackCompleted := false
	txErr := s.model.TransactionScoped(ctx, projectID, func(tx *gorm.DB) error {

		if aerr := s.model.LockProjectEntityAdvisoryTx(ctx, tx, projectID); aerr != nil {
			return aerr
		}
		return s.withPath(effectiveSiteID+":"+path, func() error {
			if oerr := s.verifyProjectRedirectOwner(ctx, tx, projectID, effectiveSiteID, path, intent.PathArtifacts[path]); oerr != nil {
				return oerr
			}
			n, derr := s.model.DeleteRedirectRouteForSiteTx(ctx, tx, projectID, effectiveSiteID, path)
			if derr != nil {
				return derr
			}

			if n != 1 {
				return fmt.Errorf("%w: 路径 %s 的重定向行已不归本事务处置", ErrRedirectConflict, path)
			}
			if merr := s.markDeactivationCommitted(ctx, tx, intent); merr != nil {
				return merr
			}
			callbackCompleted = true
			return nil
		})
	})
	if txErr != nil && !callbackCompleted {

		s.abortPublishReceipt(ctx, intent.ReceiptID, "重定向删除的业务事务未提交，访问面保持原样")
		logger.Scene("page").With("path", path).Error(txErr, "重定向删除失败（业务事务未提交）")
		return redirectDeleteError(txErr)
	}
	if txErr != nil {

		s.keepPublishReceiptPending(intent.ReceiptID, "重定向删除的业务事务提交结果不明")
		logger.Scene("page").With("path", path).
			Error(txErr, "重定向删除提交结果不明（回执保持 pending 交收敛重判）")
		return mapPersistenceError(txErr)
	}
	if !callbackCompleted {
		s.abortPublishReceipt(ctx, intent.ReceiptID, "重定向删除的业务事务未置提交标记")
		return nil
	}

	if werr := s.withdrawProjectDeactivatedLinks(ctx, projectID, intent.ReceiptID); werr != nil {
		s.keepPublishReceiptPending(intent.ReceiptID, "重定向已删除，撤链失败")
		logger.Scene("page").With("path", path).
			Error(werr, "重定向已删除但撤链失败（回执保持 pending 交收敛重放）")
		return nil
	}
	if cerr := s.completePublishReceipt(ctx, intent.ReceiptID); cerr != nil {
		s.NotifyPendingReceipt()
		return nil
	}
	logger.Scene("page").With("path", path).Info("重定向已删除")
	return nil
}

func redirectDeleteError(err error) error {
	if errors.Is(err, ErrRedirectConflict) {
		return ErrRedirectConflict
	}
	return mapPersistenceError(err)
}

func (s *Service) MergeRedirectChain(ctx context.Context, req *pagedto.RedirectMergeReq) (res *pagedto.RedirectItemResp, err error) {
	if req == nil {
		return nil, ErrInvalidParam
	}
	if s.publication == nil || s.store == nil {
		return nil, ErrRedirectUnavailable
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return nil, ErrInvalidParam
	}
	path, err := publish.NormalizeURL(strings.TrimSpace(req.Path))
	if err != nil {
		return nil, ErrInvalidPath
	}
	siteID, err := s.redirectWriteSite(ctx, projectID, req.SiteID)
	if err != nil {
		return nil, err
	}
	records, _, err := s.redirectRecords(ctx, projectID)
	if err != nil {
		return nil, err
	}
	recKey := redirectRecordKey(siteID, path)
	rec := records[recKey]
	if rec == nil {
		return nil, ErrRedirectNotFound
	}
	if !rec.effective || strings.TrimSpace(rec.targetPath) == "" {
		return nil, ErrRedirectTargetMiss
	}
	tail, err := resolveRedirectTail(records, rec.siteID, path, rec.targetPath)
	if err != nil {
		return nil, err
	}
	if tail == rec.targetPath {
		item := buildRedirectItem(records, recKey, nil)
		return &item, nil
	}

	statusCode := rec.statusCode
	if statusCode != 301 && statusCode != 302 {
		statusCode = 301
	}
	if err = s.writeRedirectArtifactWithStatus(rec.siteID, path, tail, statusCode); err != nil {
		return nil, err
	}
	if _, uerr := s.model.UpdateRedirectTargetForSite(ctx, projectID, rec.siteID, path, tail, statusCode, time.Now().UTC()); uerr != nil {
		return nil, uerr
	}
	logger.Scene("page").With("source", path).With("from", rec.targetPath).With("to", tail).Info("重定向链已合并")

	item := buildRedirectItem(records, recKey, nil)
	item.TargetPath = tail
	item.FinalPath = ""
	item.MultiHop = false
	item.Loop = false
	item.StatusCode = statusCode
	item.Effective = true
	return &item, nil
}

func (s *Service) redirectRecords(ctx context.Context, projectID string) (recs map[string]*redirectRecord, order []string, err error) {
	rows, err := s.model.ListRedirectRoutes(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	recs = make(map[string]*redirectRecord, len(rows))
	order = make([]string, 0, len(rows))
	for i := range rows {
		row := rows[i]
		statusCode := row.RedirectStatus
		if statusCode != 301 && statusCode != 302 {
			statusCode = 301
		}
		rec := &redirectRecord{
			sourcePath: row.Path,
			siteID:     strings.TrimSpace(row.SiteID),
			targetPath: strings.TrimSpace(row.RedirectTarget),
			statusCode: statusCode,
			enabled:    row.Enabled,
			updatedAt:  row.UpdatedAt,
		}
		rec.ownerKind, rec.ownerID = ownerKindOf(&row), ownerIDOf(&row)
		if s.publication != nil {
			pub, _, perr := s.redirectPublication(rec.siteID, row.Path)
			if perr != nil {
				logger.Scene("page").With("path", row.Path).Warn("解析站点发布空间失败：" + perr.Error())
			} else {
				switch st, ierr := pub.Inspect(row.Path); {
				case ierr != nil:

					logger.Scene("page").With("path", row.Path).Warn("重定向激活状态读取失败：" + ierr.Error())
				case st != nil && st.Kind == publish.PublicationRedirect && st.Redirect != nil:
					rec.effective = true
					rec.targetPath = st.Redirect.TargetPath
					rec.statusCode = st.Redirect.StatusCode
				}
			}
		}
		key := redirectRecordKey(rec.siteID, row.Path)
		recs[key] = rec
		order = append(order, key)
	}
	return recs, order, nil
}

func (s *Service) redirectOwnerLabels(ctx context.Context, projectID string, recs map[string]*redirectRecord) (labels map[string]string, err error) {
	ids := make([]string, 0, len(recs))
	for _, rec := range recs {
		if rec.ownerKind == redirectOwnerPage && rec.ownerID != "" {
			ids = append(ids, rec.ownerID)
		}
	}
	labels = map[string]string{}
	if len(ids) == 0 {
		return labels, nil
	}
	pages, err := s.model.FindPagesByIDs(ctx, projectID, ids)
	if err != nil {
		return nil, err
	}
	for i := range pages {
		labels[pages[i].ID] = pages[i].DraftPath
	}
	return labels, nil
}

func (s *Service) writeRedirectArtifactWithStatus(siteID, sourcePath, targetPath string, statusCode int) (err error) {
	ra, err := publish.NewRedirectArtifact(targetPath, statusCode)
	if err != nil {
		return err
	}
	loc, err := s.store.PutRedirect(ra)
	if err != nil {
		return err
	}
	pub, lockPath, err := s.redirectPublication(siteID, sourcePath)
	if err != nil {
		return err
	}
	return s.withPath(lockPath, func() error { return pub.Activate(sourcePath, loc) })
}

func resolveRedirectTail(recs map[string]*redirectRecord, siteID, sourcePath, targetPath string) (string, error) {
	visited := map[string]bool{sourcePath: true}
	cur := targetPath
	for hop := 0; hop <= maxRedirectHops; hop++ {
		if visited[cur] {
			return "", ErrRedirectLoop
		}
		visited[cur] = true
		rec, ok := recs[redirectRecordKey(siteID, cur)]
		if !ok || !rec.effective || strings.TrimSpace(rec.targetPath) == "" {
			return cur, nil
		}
		cur = rec.targetPath
	}
	return "", ErrRedirectLoop
}

func buildRedirectItem(recs map[string]*redirectRecord, key string, ownerLabels map[string]string) pagedto.RedirectItemResp {
	rec, ok := recs[key]
	if !ok || rec == nil {

		return pagedto.RedirectItemResp{SourcePath: key}
	}
	item := pagedto.RedirectItemResp{
		SourcePath:  rec.sourcePath,
		SiteID:      rec.siteID,
		NextEnabled: redirectToggleTarget(rec.enabled, rec.targetPath),
		TargetPath:  rec.targetPath,
		StatusCode:  rec.statusCode,
		Effective:   rec.effective,
		Enabled:     rec.enabled,
		External:    isExternalRedirectURL(rec.targetPath),
		OwnerKind:   rec.ownerKind,
		OwnerID:     rec.ownerID,
		UpdatedAt:   rec.updatedAt.Local().Format(utils.LayoutSecond),
	}
	if rec.ownerKind == redirectOwnerPage && ownerLabels != nil {
		item.OwnerTitle = ownerLabels[rec.ownerID]
	}
	if !rec.effective || strings.TrimSpace(rec.targetPath) == "" {
		return item
	}
	tail, err := resolveRedirectTail(recs, rec.siteID, rec.sourcePath, rec.targetPath)
	switch {
	case err != nil:

		item.Loop = true
	case tail != rec.targetPath:
		item.MultiHop = true
		item.FinalPath = tail
	}
	return item
}

func ownerKindOf(row *pagemodel.PageRouteEntity) string {
	if row.PresentationID != nil {
		return redirectOwnerPresentation
	}
	if row.PageID != nil {
		return redirectOwnerPage
	}
	return ""
}

func ownerIDOf(row *pagemodel.PageRouteEntity) string {
	if row.PresentationID != nil {
		return *row.PresentationID
	}
	if row.PageID != nil {
		return *row.PageID
	}
	return ""
}

func RedirectFilter(q pagedto.RedirectListReq) (*pagedto.RedirectListReq, bool) {
	q.Keyword = strings.TrimSpace(q.Keyword)
	q.Status = strings.TrimSpace(q.Status)
	q.Enabled = strings.TrimSpace(q.Enabled)
	return &q, q.Keyword != "" || q.Status != "" || q.Enabled != ""
}
