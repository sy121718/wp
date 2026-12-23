package pubservice

import (
	"context"
	"errors"
	json "go_wp/pkg/jsonx"
	"strings"
	"time"

	"gorm.io/gorm"

	pubdto "go_wp/internal/module/publication/dto"
	pubenums "go_wp/internal/module/publication/enums"
	pubmodel "go_wp/internal/module/publication/model"
	"go_wp/pkg/logger"
	"go_wp/pkg/rls"
)

func (s *Service) RenameReserved(ctx context.Context, req *pubdto.RenameReservedReq) (err error) {
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.Transaction(ctx, func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, req.ProjectID); err != nil {
			return err
		}
		return s.RenameReservedTx(ctx, tx, req)
	})
}

func (s *Service) Activate(ctx context.Context, req *pubdto.ActivateReq) (res *pubdto.RouteResp, err error) {
	if req == nil || strings.TrimSpace(req.SiteID) == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	sid := strings.TrimSpace(req.SiteID)
	path, err := normalizePath(req.Path)
	if err != nil {
		return nil, err
	}
	owner, err := parseRouteOwner(req.PageID, req.PresentationID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	receiptData, merr := json.Marshal(receiptPayload{To: req.ArtifactID})
	if merr != nil {
		receiptData = json.RawMessage(`{}`)
	}
	receipt := &pubmodel.ReceiptEntity{
		SourceType: owner.sourceType(), SourceID: owner.sourceID(),
		Action: receiptAction(req.Action, "activate"), Path: path,
		ToArtifact: strPtr(req.ArtifactID), ReceiptState: pubmodel.ReceiptPending,
		ReceiptData: receiptData, CreateTime: now,
	}

	if cerr := s.model.Transaction(ctx, func(tx *gorm.DB) error {
		return s.model.CreateReceiptTx(ctx, tx, receipt)
	}); cerr != nil {
		logger.Scene("publication").With("url", path).With("kind", "activate").Error(cerr, "pending 回执写入失败")
		return nil, cerr
	}

	err = s.model.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, req.ProjectID); serr != nil {
			return serr
		}
		if aerr := s.model.ActivateRouteForSiteTx(ctx, tx, req.ProjectID, sid, path, owner.pageIDPtr(), owner.presentationIDPtr(), req.ArtifactID, now); aerr != nil {
			return aerr
		}
		return s.model.MarkReceiptStateTx(ctx, tx, receipt.ID, pubmodel.ReceiptCommitted, now)
	})
	if err != nil {

		if rberr := s.model.Transaction(ctx, func(tx *gorm.DB) error {
			return s.model.MarkReceiptStateTx(ctx, tx, receipt.ID, pubmodel.ReceiptRolledBack, time.Now().UTC())
		}); rberr != nil {
			logger.Scene("publication").With("url", path).With("receiptId", receipt.ID).
				Error(rberr, "pending 回执补偿失败（保持 pending 供恢复流程处理）")
		}
		if errors.Is(err, errRouteOccupied) {
			return nil, pubenums.Err(pubenums.ErrRouteOccupied)
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pubenums.Err(pubenums.ErrRouteNotFound)
		}
		logger.Scene("publication").With("url", path).With("kind", "activate").Error(err, "路由激活失败")
		return nil, err
	}
	var route *pubmodel.RouteEntity
	if sid := strings.TrimSpace(req.SiteID); sid != "" {
		route, err = s.model.GetRouteForSite(ctx, req.ProjectID, sid, path)
	} else {
		route, err = s.model.GetRoute(ctx, req.ProjectID, path)
	}
	if err != nil {
		return nil, err
	}
	return routeResp(route), nil
}

func activatedRouteEntity(req *pubdto.ActivateReq, path string, owner routeOwner, now time.Time) *pubmodel.RouteEntity {
	return &pubmodel.RouteEntity{
		ProjectID: req.ProjectID, SiteID: strings.TrimSpace(req.SiteID), Path: path,
		PageID: owner.pageIDPtr(), PresentationID: owner.presentationIDPtr(),
		RouteKind: pubmodel.RouteActive, ArtifactID: strPtr(req.ArtifactID), UpdatedAt: now,
	}
}

func (s *Service) ReservePath(ctx context.Context, req *pubdto.ReserveReq) (err error) {
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	sid := strings.TrimSpace(req.SiteID)
	if sid == "" {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	path, err := normalizePath(req.Path)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	err = s.model.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, req.ProjectID); serr != nil {
			return serr
		}
		return s.model.ReservePathForSiteTx(ctx, tx, req.ProjectID, sid, path, req.PageID, now)
	})
	if errors.Is(err, errRouteOccupied) {
		return pubenums.Err(pubenums.ErrRouteOccupied)
	}
	return err
}

func (s *Service) DeleteRoutesByPage(ctx context.Context, req *pubdto.DeleteRoutesReq) (err error) {
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.DeleteRoutesByPage(ctx, req.ProjectID, req.PageID)
}

func (s *Service) DeleteRoutesByPresentation(ctx context.Context, req *pubdto.DeleteRoutesByPresentationReq) (err error) {
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.DeleteRoutesByPresentation(ctx, req.ProjectID, req.PresentationID)
}

// ListReferencedArtifactIDs 汇总跨工程的路由保护集合。任何工程读取失败都不能交出部分结果。
func (s *Service) ListReferencedArtifactIDs(ctx context.Context, projectIDs []string) ([]string, error) {
	var ids []string
	seen := make(map[string]bool)
	for _, projectID := range projectIDs {
		refs, err := s.model.ListReferencedArtifactIDs(ctx, projectID)
		if err != nil {
			return nil, err
		}
		for _, id := range refs {
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
	}
	return ids, nil
}

func (s *Service) ListActivePaths(ctx context.Context, req *pubdto.ListActivePathsReq) (paths []string, err error) {
	if req == nil {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	paths, err = s.model.ListRoutePathsByPage(ctx, req.ProjectID, req.PageID)
	if err != nil {
		return nil, err
	}
	return paths, nil
}

func (s *Service) ListActivePathsByPresentation(ctx context.Context, req *pubdto.ListActivePathsByPresentationReq) (paths []string, err error) {
	if req == nil {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	paths, err = s.model.ListRoutePathsByPresentation(ctx, req.ProjectID, req.PresentationID)
	if err != nil {
		return nil, err
	}
	return paths, nil
}

// ListActivePathsByPresentationTx 在业务事务内读取完整的待下线路径。
func (s *Service) ListActivePathsByPresentationTx(ctx context.Context, tx *gorm.DB, req *pubdto.ListActivePathsByPresentationReq) ([]string, error) {
	if tx == nil {
		return nil, errTxRequired
	}
	if req == nil {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.ListRoutePathsByPresentationTx(ctx, tx, req.ProjectID, req.PresentationID)
}

func (s *Service) ListRedirectPathsTx(ctx context.Context, tx *gorm.DB, req *pubdto.ListRedirectPathsReq) (paths []string, err error) {
	if tx == nil {
		return nil, errTxRequired
	}
	if req == nil {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	owner, err := parseRouteOwner(req.PageID, req.PresentationID)
	if err != nil {
		return nil, err
	}
	return s.model.ListRedirectPathsByOwnerTx(ctx, tx, req.ProjectID, owner.pageID, owner.presentationID)
}

func (s *Service) IsPathOccupied(ctx context.Context, req *pubdto.IsOccupiedReq) (occupied bool, err error) {
	if req == nil {
		return false, pubenums.Err(pubenums.ErrInvalidParam)
	}
	path, err := normalizePath(req.Path)
	if err != nil {
		return false, err
	}

	return s.model.IsPathOccupied(ctx, req.ProjectID, req.SiteID, path, req.ExcludePageID, req.ExcludePresentationID)
}

func (s *Service) Deactivate(ctx context.Context, req *pubdto.DeactivateReq) (err error) {
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	path, err := normalizePath(req.Path)
	if err != nil {
		return err
	}
	var derr error
	if sid := strings.TrimSpace(req.SiteID); sid != "" {
		derr = s.model.DeactivateRouteForSite(ctx, req.ProjectID, sid, path, req.PageID, req.PresentationID)
	} else {
		derr = s.model.DeactivateRoute(ctx, req.ProjectID, path, req.PageID, req.PresentationID)
	}
	if derr != nil {
		logger.Scene("publication").With("url", path).With("kind", "deactivate").Error(derr, "路由取消失败")
		return derr
	}
	return nil
}

func (s *Service) Redirect(ctx context.Context, req *pubdto.RedirectReq) (res *pubdto.RouteResp, err error) {
	if req == nil || strings.TrimSpace(req.SiteID) == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	oldPath, err := normalizePath(req.OldPath)
	if err != nil {
		return nil, err
	}
	owner, err := parseRouteOwner(req.PageID, req.PresentationID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()

	var toArtifact *string
	if strings.TrimSpace(req.ArtifactID) != "" {
		toArtifact = strPtr(req.ArtifactID)
	}
	receiptData, merr := json.Marshal(map[string]string{"redirect": req.ArtifactID})
	if merr != nil {
		receiptData = json.RawMessage(`{}`)
	}
	receipt := &pubmodel.ReceiptEntity{
		SourceType: owner.sourceType(), SourceID: owner.sourceID(),
		Action: "redirect", Path: oldPath,
		ToArtifact: toArtifact, ReceiptState: pubmodel.ReceiptPending,
		ReceiptData: receiptData, CreateTime: now,
	}

	if cerr := s.model.Transaction(ctx, func(tx *gorm.DB) error {
		return s.model.CreateReceiptTx(ctx, tx, receipt)
	}); cerr != nil {
		logger.Scene("publication").With("url", oldPath).With("kind", "redirect").Error(cerr, "pending 回执写入失败")
		return nil, cerr
	}

	err = s.model.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := rls.ScopeTx(tx, req.ProjectID); serr != nil {
			return serr
		}
		var rerr error
		if sid := strings.TrimSpace(req.SiteID); sid != "" {
			rerr = s.model.RedirectForSiteTx(ctx, tx, req.ProjectID, sid, oldPath, owner.pageID, owner.presentationID, toArtifact, now)
		} else {
			rerr = s.model.RedirectInTx(ctx, tx, req.ProjectID, oldPath, owner.pageID, owner.presentationID, toArtifact, now)
		}
		if rerr != nil {
			return rerr
		}
		return s.model.MarkReceiptStateTx(ctx, tx, receipt.ID, pubmodel.ReceiptCommitted, now)
	})
	if err != nil {

		if rberr := s.model.Transaction(ctx, func(tx *gorm.DB) error {
			return s.model.MarkReceiptStateTx(ctx, tx, receipt.ID, pubmodel.ReceiptRolledBack, time.Now().UTC())
		}); rberr != nil {
			logger.Scene("publication").With("url", oldPath).With("receiptId", receipt.ID).
				Error(rberr, "pending 回执补偿失败（保持 pending 供恢复流程处理）")
		}
		if errors.Is(err, errRouteOccupied) {
			return nil, pubenums.Err(pubenums.ErrRouteOccupied)
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, pubenums.Err(pubenums.ErrRouteNotFound)
		}
		logger.Scene("publication").With("url", oldPath).With("kind", "redirect").Error(err, "路由重定向失败")
		return nil, err
	}
	var route *pubmodel.RouteEntity
	if sid := strings.TrimSpace(req.SiteID); sid != "" {
		route, err = s.model.GetRouteForSite(ctx, req.ProjectID, sid, oldPath)
	} else {
		route, err = s.model.GetRoute(ctx, req.ProjectID, oldPath)
	}
	if err != nil {
		return nil, err
	}
	return routeResp(route), nil
}

func redirectedRouteEntity(req *pubdto.RedirectReq, oldPath string, owner routeOwner, toArtifact *string, now time.Time) *pubmodel.RouteEntity {
	return &pubmodel.RouteEntity{
		ProjectID: req.ProjectID, SiteID: strings.TrimSpace(req.SiteID), Path: oldPath,
		PageID: owner.pageIDPtr(), PresentationID: owner.presentationIDPtr(),
		RouteKind: pubmodel.RouteRedirect, ArtifactID: toArtifact, UpdatedAt: now,
	}
}

var errTxRequired = errors.New("publication: 事务透传变体需要非空的事务句柄")

func (s *Service) ActivateTx(ctx context.Context, tx *gorm.DB, req *pubdto.ActivateReq) (res *pubdto.RouteResp, err error) {
	if tx == nil {
		return nil, errTxRequired
	}
	if req == nil || strings.TrimSpace(req.SiteID) == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	sid := strings.TrimSpace(req.SiteID)
	path, nerr := normalizePath(req.Path)
	if nerr != nil {
		return nil, nerr
	}
	owner, oerr := parseRouteOwner(req.PageID, req.PresentationID)
	if oerr != nil {
		return nil, oerr
	}
	now := time.Now().UTC()
	receiptData, merr := json.Marshal(receiptPayload{To: req.ArtifactID})
	if merr != nil {
		receiptData = json.RawMessage("{}")
	}
	receipt := &pubmodel.ReceiptEntity{
		SourceType: owner.sourceType(), SourceID: owner.sourceID(),
		Action: receiptAction(req.Action, "activate"), Path: path,
		ToArtifact: strPtr(req.ArtifactID), ReceiptState: pubmodel.ReceiptPending,
		ReceiptData: receiptData, CreateTime: now,
	}
	if cerr := s.model.CreateReceiptTx(ctx, tx, receipt); cerr != nil {
		return nil, cerr
	}
	if aerr := s.model.ActivateRouteForSiteTx(ctx, tx, req.ProjectID, sid, path, owner.pageIDPtr(), owner.presentationIDPtr(), req.ArtifactID, now); aerr != nil {
		if errors.Is(aerr, errRouteOccupied) {
			return nil, pubenums.Err(pubenums.ErrRouteOccupied)
		}
		return nil, aerr
	}
	if rerr := s.model.MarkReceiptStateTx(ctx, tx, receipt.ID, pubmodel.ReceiptCommitted, now); rerr != nil {
		return nil, rerr
	}
	return routeResp(activatedRouteEntity(req, path, owner, now)), nil
}

func (s *Service) RouteOwnerTx(ctx context.Context, tx *gorm.DB, projectID, path string) (*pubdto.RouteOwnerResp, error) {
	row, err := s.model.RouteOwnerTx(ctx, tx, projectID, path)
	if err != nil {
		return nil, err
	}
	out := &pubdto.RouteOwnerResp{
		ProjectID: row.ProjectID, SiteID: row.SiteID, Path: row.Path, RouteKind: row.RouteKind,
		PageID: row.PageID, PresentationID: row.PresentationID, ArtifactID: row.ArtifactID,
	}
	return out, nil
}

func (s *Service) RouteOwnerForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID, path string) (*pubdto.RouteOwnerResp, error) {
	row, err := s.model.RouteOwnerForSiteTx(ctx, tx, projectID, siteID, path)
	if err != nil {
		return nil, err
	}
	return &pubdto.RouteOwnerResp{
		ProjectID: row.ProjectID, SiteID: row.SiteID, Path: row.Path, RouteKind: row.RouteKind,
		PageID: row.PageID, PresentationID: row.PresentationID, ArtifactID: row.ArtifactID,
	}, nil
}

// RouteOwnersTx 在调用方事务内一次读取多条路径的当前归属记录。
func (s *Service) RouteOwnersTx(ctx context.Context, tx *gorm.DB, projectID string, paths []string) (map[string]*pubdto.RouteOwnerResp, error) {
	if tx == nil {
		return nil, errTxRequired
	}
	rows, err := s.model.RouteOwnersTx(ctx, tx, projectID, paths)
	if err != nil {
		return nil, err
	}
	return routeOwnerRespMap(rows), nil
}

// RouteOwnersForSiteTx 在调用方事务内按站点维度一次读取多条路径的当前归属记录。
func (s *Service) RouteOwnersForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, paths []string) (map[string]*pubdto.RouteOwnerResp, error) {
	if tx == nil {
		return nil, errTxRequired
	}
	rows, err := s.model.RouteOwnersForSiteTx(ctx, tx, projectID, siteID, paths)
	if err != nil {
		return nil, err
	}
	return routeOwnerRespMap(rows), nil
}

func routeOwnerRespMap(rows map[string]*pubmodel.RouteEntity) map[string]*pubdto.RouteOwnerResp {
	out := make(map[string]*pubdto.RouteOwnerResp, len(rows))
	for p, row := range rows {
		if row == nil {
			continue
		}
		out[p] = &pubdto.RouteOwnerResp{
			ProjectID: row.ProjectID, SiteID: row.SiteID, Path: row.Path, RouteKind: row.RouteKind,
			PageID: row.PageID, PresentationID: row.PresentationID, ArtifactID: row.ArtifactID,
		}
	}
	return out
}

func (s *Service) DeactivateTx(ctx context.Context, tx *gorm.DB, req *pubdto.DeactivateReq) (err error) {
	if tx == nil {
		return errTxRequired
	}
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	path, nerr := normalizePath(req.Path)
	if nerr != nil {
		return nerr
	}
	var derr error
	if sid := strings.TrimSpace(req.SiteID); sid != "" {
		derr = s.model.DeactivateRouteForSiteTx(ctx, tx, req.ProjectID, sid, path, req.PageID, req.PresentationID)
	} else {
		derr = s.model.DeactivateRouteTx(ctx, tx, req.ProjectID, path, req.PageID, req.PresentationID)
	}
	if derr != nil {
		return derr
	}
	return nil
}

// DeactivateBatchTx 在调用方事务内一次批量撤下多条激活路径。
func (s *Service) DeactivateBatchTx(ctx context.Context, tx *gorm.DB, projectID string, paths []string, pageID, presentationID string) error {
	if tx == nil {
		return errTxRequired
	}
	if len(paths) == 0 {
		return nil
	}
	clean, nerr := normalizePaths(paths)
	if nerr != nil {
		return nerr
	}
	return s.model.DeactivateRoutesBatchTx(ctx, tx, projectID, clean, pageID, presentationID)
}

// DeactivateBatchForSiteTx 在调用方事务内按站点维度一次批量撤下多条激活路径。
func (s *Service) DeactivateBatchForSiteTx(ctx context.Context, tx *gorm.DB, projectID, siteID string, paths []string, pageID, presentationID string) error {
	if tx == nil {
		return errTxRequired
	}
	if len(paths) == 0 {
		return nil
	}
	clean, nerr := normalizePaths(paths)
	if nerr != nil {
		return nerr
	}
	return s.model.DeactivateRoutesBatchForSiteTx(ctx, tx, projectID, siteID, clean, pageID, presentationID)
}

func normalizePaths(paths []string) ([]string, error) {
	clean := make([]string, 0, len(paths))
	for _, raw := range paths {
		p, nerr := normalizePath(raw)
		if nerr != nil {
			return nil, nerr
		}
		clean = append(clean, p)
	}
	return clean, nil
}

func (s *Service) RedirectTx(ctx context.Context, tx *gorm.DB, req *pubdto.RedirectReq) (res *pubdto.RouteResp, err error) {
	if tx == nil {
		return nil, errTxRequired
	}
	if req == nil || strings.TrimSpace(req.SiteID) == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	oldPath, nerr := normalizePath(req.OldPath)
	if nerr != nil {
		return nil, nerr
	}
	owner, oerr := parseRouteOwner(req.PageID, req.PresentationID)
	if oerr != nil {
		return nil, oerr
	}
	now := time.Now().UTC()

	var toArtifact *string
	if strings.TrimSpace(req.ArtifactID) != "" {
		toArtifact = strPtr(req.ArtifactID)
	}
	receiptData, merr := json.Marshal(map[string]string{"redirect": req.ArtifactID})
	if merr != nil {
		receiptData = json.RawMessage("{}")
	}
	receipt := &pubmodel.ReceiptEntity{
		SourceType: owner.sourceType(), SourceID: owner.sourceID(),
		Action: "redirect", Path: oldPath,
		ToArtifact: toArtifact, ReceiptState: pubmodel.ReceiptPending,
		ReceiptData: receiptData, CreateTime: now,
	}
	if cerr := s.model.CreateReceiptTx(ctx, tx, receipt); cerr != nil {
		return nil, cerr
	}
	var rerr error
	if sid := strings.TrimSpace(req.SiteID); sid != "" {
		rerr = s.model.RedirectForSiteTx(ctx, tx, req.ProjectID, sid, oldPath, owner.pageID, owner.presentationID, toArtifact, now)
	} else {
		rerr = s.model.RedirectInTx(ctx, tx, req.ProjectID, oldPath, owner.pageID, owner.presentationID, toArtifact, now)
	}
	if rerr != nil {
		if errors.Is(rerr, errRouteOccupied) {
			return nil, pubenums.Err(pubenums.ErrRouteOccupied)
		}
		return nil, rerr
	}
	if rerr := s.model.MarkReceiptStateTx(ctx, tx, receipt.ID, pubmodel.ReceiptCommitted, now); rerr != nil {
		return nil, rerr
	}
	return routeResp(redirectedRouteEntity(req, oldPath, owner, toArtifact, now)), nil
}

func (s *Service) RenameReservedTx(ctx context.Context, tx *gorm.DB, req *pubdto.RenameReservedReq) (err error) {
	if tx == nil {
		return errTxRequired
	}
	if req == nil || strings.TrimSpace(req.SiteID) == "" || strings.TrimSpace(req.PageID) == "" {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	oldPath, nerr := normalizePath(req.OldPath)
	if nerr != nil {
		return nerr
	}
	newPath, nerr := normalizePath(req.NewPath)
	if nerr != nil {
		return nerr
	}
	if oldPath == newPath {
		return nil
	}
	rerr := s.model.RenameReservedForSiteTx(ctx, tx, req.ProjectID, req.SiteID, req.PageID, oldPath, newPath, req.OnlyReserved, time.Now().UTC())
	if rerr != nil {
		if errors.Is(rerr, errRouteOccupied) {
			return pubenums.Err(pubenums.ErrRouteOccupied)
		}
		return rerr
	}
	return nil
}

func (s *Service) ReservePathTx(ctx context.Context, tx *gorm.DB, req *pubdto.ReserveReq) (err error) {
	if tx == nil {
		return errTxRequired
	}
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	sid := strings.TrimSpace(req.SiteID)
	if sid == "" {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	path, nerr := normalizePath(req.Path)
	if nerr != nil {
		return nerr
	}
	if rerr := s.model.ReservePathForSiteTx(ctx, tx, req.ProjectID, sid, path, req.PageID, time.Now().UTC()); rerr != nil {
		if errors.Is(rerr, errRouteOccupied) {
			return pubenums.Err(pubenums.ErrRouteOccupied)
		}
		return rerr
	}
	return nil
}

// ReservePathsTx 在调用方事务内一次占坑页面的全部站点语言路径。
func (s *Service) ReservePathsTx(ctx context.Context, tx *gorm.DB, projectID, siteID, pageID string, paths []string) (err error) {
	if tx == nil {
		return errTxRequired
	}
	if strings.TrimSpace(siteID) == "" {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	if len(paths) == 0 {
		return nil
	}
	clean := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		p, nerr := normalizePath(raw)
		if nerr != nil {
			return nerr
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		clean = append(clean, p)
	}
	if rerr := s.model.ReservePathsTx(ctx, tx, projectID, siteID, pageID, clean, time.Now().UTC()); rerr != nil {
		if errors.Is(rerr, errRouteOccupied) {
			return pubenums.Err(pubenums.ErrRouteOccupied)
		}
		return rerr
	}
	return nil
}

func (s *Service) DeleteRoutesByPageTx(ctx context.Context, tx *gorm.DB, req *pubdto.DeleteRoutesReq) (err error) {
	if tx == nil {
		return errTxRequired
	}
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.DeleteRoutesByPageTx(ctx, tx, req.ProjectID, req.PageID)
}

func (s *Service) DeleteRoutesByPresentationTx(ctx context.Context, tx *gorm.DB, req *pubdto.DeleteRoutesByPresentationReq) (err error) {
	if tx == nil {
		return errTxRequired
	}
	if req == nil {
		return pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.DeleteRoutesByPresentationTx(ctx, tx, req.ProjectID, req.PresentationID)
}

// ListActiveRoutes 返回本工程全部激活路由及其实体归属，供构建期冻结全站路由表。
// 菜单与语言切换器只认这份事实：本地化 slug 不会因为按前缀替换而指到 404。
func (s *Service) ListActiveRoutes(ctx context.Context, projectID string) ([]pubdto.ActiveRoute, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	routes, err := s.model.ListActiveRoutes(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return activeRoutesResp(routes), nil
}

// ListActiveRoutesBySite 按站点返回激活路由及其实体归属，防止同工程多站点同路径串站。
func (s *Service) ListActiveRoutesBySite(ctx context.Context, projectID, siteID string) ([]pubdto.ActiveRoute, error) {
	if strings.TrimSpace(projectID) == "" || strings.TrimSpace(siteID) == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	routes, err := s.model.ListActiveRoutesBySite(ctx, projectID, strings.TrimSpace(siteID))
	if err != nil {
		return nil, err
	}
	return activeRoutesResp(routes), nil
}

func activeRoutesResp(routes []pubmodel.RouteEntity) []pubdto.ActiveRoute {
	out := make([]pubdto.ActiveRoute, 0, len(routes))
	for _, r := range routes {
		item := pubdto.ActiveRoute{SiteID: r.SiteID, Path: r.Path}
		if r.PageID != nil {
			item.PageID = strings.TrimSpace(*r.PageID)
		}
		if r.PresentationID != nil {
			item.PresentationID = strings.TrimSpace(*r.PresentationID)
		}
		out = append(out, item)
	}
	return out
}

// ListRedirectPaths 返回本工程当前处于 301/302 重定向的路径集合。
// 激活前用它拼出已有重定向边，与本批要写出的边一起查环。
func (s *Service) ListRedirectPaths(ctx context.Context, projectID string) ([]string, error) {
	if strings.TrimSpace(projectID) == "" {
		return nil, pubenums.Err(pubenums.ErrInvalidParam)
	}
	return s.model.ListRedirectPaths(ctx, projectID)
}
