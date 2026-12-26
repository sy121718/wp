package orderhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	inventorycontract "go_wp/internal/module/inventory/contract"
	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

var returnStatusValues = []string{
	"", "requested", "approved", "received", "completed", "rejected", "cancelled",
}

func statusLabelFacts(values []string, resolve func(string) (string, string)) map[string]orderdto.StatusLabelFact {
	facts := make(map[string]orderdto.StatusLabelFact, len(values))
	for _, value := range values {
		key, fallback := resolve(value)
		facts[value] = orderdto.StatusLabelFact{Key: key, Fallback: fallback}
	}
	return facts
}

func returnStatusPageFacts(values []string, filterStatus string, returns []*orderdto.ReturnResp, detail *orderdto.ReturnDetailResp) map[string]orderdto.StatusLabelFact {
	statuses := append([]string(nil), values...)
	statuses = append(statuses, filterStatus)
	for _, item := range returns {
		if item != nil {
			statuses = append(statuses, item.Status)
		}
	}
	if detail != nil {
		if detail.Return != nil {
			statuses = append(statuses, detail.Return.Status)
		}
	}
	return statusLabelFacts(statuses, orderenums.ReturnStatusLabel)
}

func orderStatusPageFacts(values []string, detail *orderdto.ReturnDetailResp) map[string]orderdto.StatusLabelFact {
	statuses := append([]string(nil), values...)
	if detail != nil && detail.Order != nil {
		statuses = append(statuses, detail.Order.Status)
	}
	return statusLabelFacts(statuses, orderenums.OrderStatusLabel)
}

func (h *Handle) enabledWarehouses(ctx context.Context, projectID string) []*inventorycontract.WarehouseResp {
	if h.inventory == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	list, err := h.inventory.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return nil
	}
	out := make([]*inventorycontract.WarehouseResp, 0, len(list))
	for _, w := range list {
		if w == nil || strings.TrimSpace(w.ID) == "" {
			continue
		}
		if w.Status != "" && w.Status != "active" {
			continue
		}
		out = append(out, w)
	}
	return out
}

var returnFacingExtras = []string{
	orderenums.MsgReturnApproved, orderenums.MsgReturnRejected, orderenums.MsgReturnReceived,
	orderenums.ErrReturnRejectReasonRequired, orderenums.ErrReturnNotReviewable, orderenums.ErrReturnNotReceivable,
	orderenums.ErrReturnNotFound,
}

func returnFacingError(c *web.Ctx, err error) string {
	if err == nil {
		return ""
	}
	if key := returnFacingText(err.Error()); key != "" {
		return response.MsgText(c, facing.Msg{Key: key, Fallback: key})
	}
	logger.Scene("order-return").With("path", c.Request().URL.Path).Error(err, "退货页读取失败")
	return response.InternalText(c)
}

func returnFacingText(raw string) string {
	msg := strings.TrimSpace(raw)
	if msg == "" {
		return ""
	}
	if hit := orderFacingText(msg); hit != "" {
		return hit
	}
	for _, allowed := range returnFacingExtras {
		if msg == allowed {
			return msg
		}
	}
	return ""
}

func toReturnWarehouses(in []*inventorycontract.WarehouseResp) []orderdto.ReturnWarehouseResp {
	out := make([]orderdto.ReturnWarehouseResp, 0, len(in))
	for _, w := range in {
		if w == nil {
			continue
		}
		out = append(out, orderdto.ReturnWarehouseResp{ID: w.ID, Name: w.Name, Code: w.Code, IsDefault: w.IsDefault})
	}
	return out
}

// ------------------------------------------------------------ 退货审核写端点

const returnReceivePath = "/api/order/return/receive"

// ApproveReturn 通过退货申请（HTML 片段出口）。
func (h *Handle) ApproveReturn(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		return h.returnBulkApprove(c)
	}
	form, err := binding.Form[orderdto.ReturnReviewForm](c)
	if err != nil {
		return nil, err
	}
	if form.ReturnID == 0 {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if form.AutoReceive {
		if status, key := mw.CasbinDecide(c, returnReceivePath, http.MethodPost); status != 0 {
			return nil, facing.WithStatus(facing.New(key), status)
		}
	}
	req := &orderdto.ReturnReviewReq{
		ReturnID:      form.ReturnID,
		Remark:        form.Remark,
		AutoReceive:   form.AutoReceive,
		WarehouseID:   form.WarehouseID,
		TransactionID: form.TransactionID,
	}
	applyReturnOperator(c, req)
	if _, err := h.svc.ApproveReturn(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkReturnApproved, "退货申请已通过。"), nil
}

func (h *Handle) RejectReturn(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	if orderBulkFormIDs(c) != nil {
		return h.returnBulkReject(c)
	}
	form, err := binding.Form[orderdto.ReturnReviewForm](c)
	if err != nil {
		return nil, err
	}
	if form.ReturnID == 0 {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	req := &orderdto.ReturnReviewReq{ReturnID: form.ReturnID, Remark: form.Remark}
	applyReturnOperator(c, req)
	if _, err := h.svc.RejectReturn(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkReturnRejected, "退货申请已拒绝。"), nil
}

func (h *Handle) ReceiveReturn(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.ReturnReceiveForm](c)
	if err != nil {
		return nil, err
	}
	id, name := operatorFromContext(c)
	if _, err := h.svc.ReceiveReturn(c.Request().Context(), &orderdto.ReturnReceiveReq{ReturnID: form.ReturnID, WarehouseID: form.WarehouseID, Remark: form.Remark, TransactionID: form.TransactionID, Original: form.Original, OperatorID: id, OperatorName: name, OperatorType: "admin"}); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkReturnReceived, "退货已收货，库存与退款已处理。"), nil
}

func applyReturnOperator(c *web.Ctx, req *orderdto.ReturnReviewReq) {
	id, name := operatorFromContext(c)
	req.OperatorType = "admin"
	req.OperatorID = id
	req.OperatorName = name
}

// ListReturns 列出退货单（JSON 数据出口）。
func (h *Handle) ListReturns(c *web.Ctx) (any, error) {
	req, err := binding.Query[orderdto.ReturnListReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	res, err := h.svc.ListReturns(ctx, req)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return res, nil
}

// GetReturn 取一条退货单（JSON 数据出口）。
func (h *Handle) GetReturn(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.ReturnGetQuery](c)
	if err != nil {
		return nil, err
	}
	id := orderQueryID(query.ReturnID)
	if id == 0 {
		return nil, facing.WithStatus(facing.New(orderenums.ErrInvalidParam), http.StatusBadRequest)
	}
	ctx := c.Request().Context()
	res, err := h.svc.GetReturn(ctx, id)
	if err != nil {
		if msg := orderFacingText(err.Error()); msg != "" {
			return nil, facing.WithStatus(facing.New(msg), http.StatusBadRequest)
		}
		return nil, facing.WithStatus(facing.New(orderenums.ErrInternal), http.StatusBadRequest)
	}
	return res, nil
}

// returnBulkApprove 是勾选多条退货的批量通过。
func (h *Handle) returnBulkApprove(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.ReturnReviewForm](c)
	if err != nil {
		return nil, err
	}
	if err := h.approveReturnBatch(c, form); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) approveReturnBatch(c *web.Ctx, form *orderdto.ReturnReviewForm) error {
	ids, err := orderNormalizeBulkIDs(c, form.ReturnIDs)
	if err != nil {
		return err
	}
	reqs, err := returnApproveReqs(c, form, ids)
	if err != nil {
		return err
	}
	if err := h.svc.ApproveReturnBatch(c.Request().Context(), reqs); err != nil {
		return orderBulkRejected(c, err, "批量同意退货申请失败", ids[0])
	}
	return nil
}

func returnApproveReqs(c *web.Ctx, form *orderdto.ReturnReviewForm,
	ids []string) ([]*orderdto.ReturnReviewReq, error) {
	operatorID, operatorName := operatorFromContext(c)
	return returnReviewReqs(ids, form.Remark, operatorID, operatorName), nil
}

func (h *Handle) returnBulkReject(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.ReturnReviewForm](c)
	if err != nil {
		return nil, err
	}
	if err := h.rejectReturnBatch(c, form); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) rejectReturnBatch(c *web.Ctx, form *orderdto.ReturnReviewForm) error {
	ids, err := orderNormalizeBulkIDs(c, form.ReturnIDs)
	if err != nil {
		return err
	}
	reqs, err := returnRejectReqs(c, form, ids)
	if err != nil {
		return err
	}
	if err := h.svc.RejectReturnBatch(c.Request().Context(), reqs); err != nil {
		return orderBulkRejected(c, err, "批量驳回退货申请失败", ids[0])
	}
	return nil
}

func returnRejectReqs(c *web.Ctx, form *orderdto.ReturnReviewForm,
	ids []string) ([]*orderdto.ReturnReviewReq, error) {
	remark := strings.TrimSpace(form.Remark)
	if remark == "" {
		return nil, facing.WithStatus(facing.New(orderenums.BulkReturnRejectReasonRequired), http.StatusBadRequest)
	}
	operatorID, operatorName := operatorFromContext(c)
	return returnReviewReqs(ids, remark, operatorID, operatorName), nil
}

func returnReviewReqs(ids []string, remark string, operatorID uint64,
	operatorName string) []*orderdto.ReturnReviewReq {
	reqs := make([]*orderdto.ReturnReviewReq, 0, len(ids))
	for _, rawID := range ids {
		id, _ := strconv.ParseUint(rawID, 10, 64)
		reqs = append(reqs, &orderdto.ReturnReviewReq{
			ReturnID:     id,
			Remark:       remark,
			OperatorType: orderOperatorTypeAdmin,
			OperatorID:   operatorID,
			OperatorName: operatorName,
		})
	}
	return reqs
}
