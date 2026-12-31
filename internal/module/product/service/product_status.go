package productservice

import (
	"context"
	"strings"
	"time"

	"gorm.io/gorm"

	masterdataenums "go_wp/internal/module/masterdata/enums"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	"go_wp/pkg/facing"
	"go_wp/pkg/web/bulkids"
)

// applyStatusTx 在事务内改一个商品的状态：上架必须过可发布校验，并统一写失效通知、
// 变更记录与自动标签重算 —— 与编辑页改状态走同一套副作用，避免两条路径产生不同结果。
func (s *Service) applyStatusTx(ctx context.Context, tx *gorm.DB, e *productmodel.ProductEntity, status, operatorID string) error {
	if e == nil || e.Status == status {
		return nil
	}
	if status == productenums.StatusPublished && e.Status != productenums.StatusPublished {
		if err := s.validatePublishableTx(ctx, tx, e.ProjectID, e.ID); err != nil {
			return err
		}
	}
	before := productChangeSnapshot(e)
	e.Status = status
	e.UpdatedAt = time.Now().UTC()
	if status == productenums.StatusPublished {
		e.PublishedAt = &e.UpdatedAt
	}
	if err := s.m.UpdateTx(ctx, tx, e); err != nil {
		return mapContainerSKUConflict(err)
	}
	if err := s.enqueueProductInvalidationTx(ctx, tx, e.ProjectID, e.ID); err != nil {
		return err
	}
	return s.recordChangesTx(ctx, tx, productChangeInput(e, masterdataenums.ActionUpdate,
		masterdataenums.OriginProduct, operatorID, before, productChangeSnapshot(e)))
}

// UpdateStatus 是列表行内快捷上架 / 下架 / 归档。
func (s *Service) UpdateStatus(ctx context.Context, req *productdto.ProductStatusReq) (err error) {
	if req == nil || strings.TrimSpace(req.ID) == "" {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	status := strings.TrimSpace(req.Status)
	if !isProductStatus(status) {
		return productenums.Err(productenums.ErrInvalidParam)
	}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return err
	}
	return s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
			return serr
		}
		if xerr := s.m.LockPricingTagsTx(ctx, tx, projectID, productenums.TagKindRule); xerr != nil {
			return xerr
		}
		locked, lerr := s.m.GetForUpdateTx(ctx, tx, req.ID, projectID)
		if lerr != nil {
			return mapNotFound(lerr)
		}
		prior := *locked
		if xerr := s.applyStatusTx(ctx, tx, locked, status, req.OperatorID); xerr != nil {
			return xerr
		}
		if err := s.recordProductEditTx(ctx, tx, &prior, locked); err != nil {
			return err
		}
		_, xerr := s.recalcAutoTagsTx(ctx, tx, projectID)
		return xerr
	})
}

// BulkUpdateStatus 是批量上架 / 下架 / 归档：整批原子，失败时把可定位的条目交回。
func (s *Service) BulkUpdateStatus(ctx context.Context, req *productdto.BulkProductStatusReq) (res *productdto.BulkResultResp, err error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	status := strings.TrimSpace(req.Status)
	if !isProductStatus(status) {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	ids, nerr := bulkids.Normalize(req.IDs)
	if nerr != nil {
		return nil, bulkIDsErr(nerr)
	}
	res = &productdto.BulkResultResp{}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	rows, err := s.m.ListProductsByIDs(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(rows))
	for _, e := range rows {
		names[e.ID] = e.Name
	}
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
			return serr
		}
		if xerr := s.m.LockPricingTagsTx(ctx, tx, projectID, productenums.TagKindRule); xerr != nil {
			return xerr
		}
		lockedRows, lerr := s.m.ListProductsForUpdateTx(ctx, tx, projectID, ids)
		if lerr != nil {
			return lerr
		}
		byID := make(map[string]*productmodel.ProductEntity, len(lockedRows))
		for _, e := range lockedRows {
			byID[e.ID] = e
		}
		if len(lockedRows) != len(ids) {
			blocked := make([]facing.BlockedItem, 0, len(ids)-len(lockedRows))
			for _, id := range ids {
				if byID[id] == nil {
					blocked = append(blocked, bulkBlocked(id, names[id], productenums.ErrNotFound))
				}
			}
			return bulkRejected(blocked)
		}
		edits := productEdits{}
		changed := 0
		for _, id := range ids {
			e := byID[id]
			if e == nil {
				return mapNotFound(gorm.ErrRecordNotFound)
			}
			if e.Status == status {
				continue
			}
			prior := *e
			if xerr := s.applyStatusTx(ctx, tx, e, status, req.OperatorID); xerr != nil {
				return xerr
			}
			if err := edits.add(ctx, &prior, e, "batch"); err != nil {
				return err
			}
			changed++
		}
		if err := s.m.AppendEditsTx(ctx, tx, projectID, edits); err != nil {
			return err
		}
		res.Done = changed
		_, xerr := s.recalcAutoTagsTx(ctx, tx, projectID)
		return xerr
	}); err != nil {
		return nil, err
	}
	return res, nil
}

// BulkUpdateCategory 是批量改分类：空 categoryIds 表示清空，主分类取列表首项。
func (s *Service) BulkUpdateCategory(ctx context.Context, req *productdto.BulkProductCategoryReq) (res *productdto.BulkResultResp, err error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	ids, nerr := bulkids.Normalize(req.IDs)
	if nerr != nil {
		return nil, bulkIDsErr(nerr)
	}
	res = &productdto.BulkResultResp{}
	projectID, err := s.resolveProjectID(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	categoryIDs, err := s.validateCategoryIDs(ctx, projectID, req.CategoryIDs)
	if err != nil {
		return nil, err
	}
	rows, err := s.m.ListProductsByIDs(ctx, ids, projectID)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(rows))
	for _, e := range rows {
		names[e.ID] = e.Name
	}
	if err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		if serr := s.productWriteScopeTx(ctx, tx, projectID); serr != nil {
			return serr
		}
		if xerr := s.m.LockPricingTagsTx(ctx, tx, projectID, productenums.TagKindRule); xerr != nil {
			return xerr
		}
		lockedRows, lerr := s.m.ListProductsForUpdateTx(ctx, tx, projectID, ids)
		if lerr != nil {
			return lerr
		}
		byID := make(map[string]*productmodel.ProductEntity, len(lockedRows))
		for _, e := range lockedRows {
			byID[e.ID] = e
		}
		if len(lockedRows) != len(ids) {
			blocked := make([]facing.BlockedItem, 0, len(ids)-len(lockedRows))
			for _, id := range ids {
				if byID[id] == nil {
					blocked = append(blocked, bulkBlocked(id, names[id], productenums.ErrNotFound))
				}
			}
			return bulkRejected(blocked)
		}
		primary := ""
		if len(categoryIDs) > 0 {
			primary = categoryIDs[0]
		}
		edits := productEdits{}
		changed := 0
		for _, id := range ids {
			e := byID[id]
			if e == nil {
				return mapNotFound(gorm.ErrRecordNotFound)
			}
			prior := *e
			before := productChangeSnapshot(e)
			e.CategoryIDs = orJSONList(categoryIDs)
			e.PrimaryCategoryID = &primary
			if primary == "" {
				e.PrimaryCategoryID = nil
			}
			e.UpdatedAt = time.Now().UTC()
			if xerr := s.m.UpdateTx(ctx, tx, e); xerr != nil {
				return mapContainerSKUConflict(xerr)
			}
			if xerr := s.enqueueProductInvalidationTx(ctx, tx, e.ProjectID, e.ID); xerr != nil {
				return xerr
			}
			if xerr := s.recordChangesTx(ctx, tx, productChangeInput(e, masterdataenums.ActionUpdate,
				masterdataenums.OriginProduct, req.OperatorID, before, productChangeSnapshot(e))); xerr != nil {
				return xerr
			}
			if err := edits.add(ctx, &prior, e, "batch"); err != nil {
				return err
			}
			changed++
		}
		if err := s.m.AppendEditsTx(ctx, tx, projectID, edits); err != nil {
			return err
		}
		res.Done = changed
		_, xerr := s.recalcAutoTagsTx(ctx, tx, projectID)
		return xerr
	}); err != nil {
		return nil, err
	}
	return res, nil
}
