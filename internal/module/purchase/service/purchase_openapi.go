package purchaseservice

import (
	"context"
	"fmt"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/openapi"
	"go_wp/pkg/pagination"
	"go_wp/pkg/utils/money"
	"go_wp/pkg/web/actor"
	"gorm.io/gorm"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func (s *Service) SourceCatalog(ctx context.Context, q *purchasedto.PurchaseCatalogQuery) ([]purchasedto.PurchaseSourceSummary, error) {
	rows, err := s.ListSources(ctx, &purchasedto.ListSourceReq{ProjectID: q.ProjectID, Keyword: q.Keyword, Page: q.Page, Size: 30, IncludeDisabled: true})
	if err != nil {
		return nil, err
	}
	out := make([]purchasedto.PurchaseSourceSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, purchasedto.PurchaseSourceSummary{ID: r.ID, Code: r.Code, Name: r.Name, Type: r.Type, Status: r.Status})
	}
	return out, nil
}

func (s *Service) OrderCatalog(ctx context.Context, q *purchasedto.PurchaseCatalogQuery) ([]purchasedto.PurchaseOrderSummary, error) {
	f, page, size, err := s.purchaseOrderFilter(ctx, &purchasedto.ListPurchaseOrderReq{ProjectID: q.ProjectID, Keyword: q.Keyword, Page: q.Page, Size: 30})
	if err != nil {
		return nil, err
	}
	rows, err := s.m.ListPurchaseOrderRows(ctx, f, size, pagination.PageOffset(page, size))
	if err != nil {
		return nil, err
	}
	out := make([]purchasedto.PurchaseOrderSummary, 0, len(rows))
	for _, row := range rows {
		r := purchaseOrderRespFromRow(row)
		summary := purchasedto.PurchaseOrderSummary{ID: r.ID, Code: r.Code, SourceName: r.SourceName, WarehouseID: r.WarehouseID, Status: r.Status, Quantity: r.TotalQuantity, Received: r.ReceivedQuantity, Outstanding: r.OutstandingQuantity}
		if r.Status == purchaseenums.PurchaseStatusDraft {
			summary.DraftRemark = r.Remark
		}
		out = append(out, summary)
	}
	return out, nil
}

func (s *Service) PurchaseDraft(ctx context.Context, q *purchasedto.PurchaseDraftReq, dryRun bool) (*openapi.Mutation, error) {
	// 入口按最小货币单位精确验价。已有采购单业务接口以元为单位，限制整单上界并核对转换往返。
	cents, ok := money.ParseYuanToCents(q.UnitPrice)
	if !ok || cents <= 0 || q.Quantity <= 0 || cents > 999999999999/int64(q.Quantity) {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchasePriceInvalid)
	}
	price, err := strconv.ParseFloat(money.FormatCentsFixed(cents), 64)
	if converted, ok := money.YuanFloatToCentsChecked(price); err != nil || !ok || converted != cents {
		return nil, purchaseenums.Err(purchaseenums.ErrPurchasePriceInvalid)
	}
	curr := strings.ToUpper(q.Currency)
	in := &purchasedto.CreatePurchaseOrderReq{ProjectID: q.ProjectID, Code: q.Code, SourceID: q.SourceID, WarehouseID: q.WarehouseID, AsDraft: true, Currency: curr, OperatorID: strconv.FormatInt(actor.From(ctx).ID, 10), Remark: q.Remark, Lines: []purchasedto.PurchaseLineReq{{SKUCode: q.SKUCode, Quantity: q.Quantity, UnitPrice: price}}}
	row, err := s.createPurchaseOrder(ctx, in, dryRun)
	if err != nil {
		return nil, err
	}
	out := &openapi.Mutation{DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("保存采购草稿 %s，来源 %q，入库目标 %q，%s 共 %d 件，合计 %s %s。不下单、不入库", row.Code, row.SourceName, row.WarehouseName, row.Lines[0].SKUCode, q.Quantity, curr, money.FormatCentsFixed(cents*int64(q.Quantity))), DiffPreview: q}
	if !dryRun {
		out.ID = row.ID
	}
	return out, nil
}

func (s *Service) RevisePurchaseDraft(ctx context.Context, q *purchasedto.PurchaseRemarkReq, dryRun bool) (*openapi.Mutation, error) {
	remark := strings.TrimSpace(q.Remark)
	if q.ExpectedRemark == nil || remark == "" || remark == *q.ExpectedRemark {
		return nil, purchaseenums.Err(purchaseenums.ErrInvalidParam)
	}
	project, err := s.resolveProjectID(ctx, q.ProjectID)
	if err != nil {
		return nil, err
	}
	var code string
	err = s.m.Transaction(ctx, func(tx *gorm.DB) error {
		row, err := s.m.LockPurchaseOrderTx(ctx, tx, q.ID, project)
		if err != nil {
			return mapPurchaseOrderNotFound(err)
		}
		if row.Status != purchaseenums.PurchaseStatusDraft || row.FrozenAt != nil || row.Remark != *q.ExpectedRemark {
			return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusConflict)
		}
		code = row.Code
		if dryRun {
			return nil
		}
		return s.m.UpdatePurchaseOrderRemarkTx(ctx, tx, row.ID, project, remark, time.Now().UTC())
	})
	if err != nil {
		return nil, err
	}
	return &openapi.Mutation{ID: q.ID, DryRun: dryRun, WouldAffectCount: 1, Summary: fmt.Sprintf("采购草稿 %s 的备注由 %q 修改为 %q", code, *q.ExpectedRemark, remark), DiffPreview: q}, nil
}
