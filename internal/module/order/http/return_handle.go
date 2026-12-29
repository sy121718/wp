package orderhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	orderdto "go_wp/internal/module/order/dto"
	orderenums "go_wp/internal/module/order/enums"
	orderservice "go_wp/internal/module/order/service"
	"go_wp/pkg/binding"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/web"
)

type returnActions interface {
	ApproveReturn(ctx context.Context, req *orderdto.ReturnReviewReq) (res *orderdto.ReturnResp, err error)
	GetReturn(ctx context.Context, returnID uint64) (res *orderdto.ReturnDetailResp, err error)
	ListReturns(ctx context.Context, req *orderdto.ReturnListReq) (res *orderdto.ReturnListResp, err error)
	RejectReturn(ctx context.Context, req *orderdto.ReturnReviewReq) (res *orderdto.ReturnResp, err error)
}

// ------------------------------------------------------------ 退货审核写端点

const returnReceivePath = "/api/order/return/receive"

// ApproveReturn 通过退货申请（HTML 片段出口）。
func (h *Handle) ApproveReturn(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.ReturnReviewForm](c)
	if err != nil {
		return nil, err
	}
	if form.ReturnIDs != nil {
		return web.Done(h.approveReturnBatch(c, form))
	}
	if form.ReturnID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	if form.AutoReceive {
		if err := mw.CasbinDecide(c, returnReceivePath, http.MethodPost); err != nil {
			return nil, err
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
	if _, err := h.returns.ApproveReturn(c.Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkReturnApproved, "退货申请已通过。"), nil
}

func (h *Handle) RejectReturn(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[orderdto.ReturnReviewForm](c)
	if err != nil {
		return nil, err
	}
	if form.ReturnIDs != nil {
		return web.Done(h.rejectReturnBatch(c, form))
	}
	if form.ReturnID == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	req := &orderdto.ReturnReviewReq{ReturnID: form.ReturnID, Remark: form.Remark}
	applyReturnOperator(c, req)
	if _, err := h.returns.RejectReturn(c.Context(), req); err != nil {
		return nil, err
	}
	return web.SuccessMessage(orderenums.OkReturnRejected, "退货申请已拒绝。"), nil
}

func (h *Handle) ReceiveReturn(c *web.Ctx) error {
	form, err := binding.Form[orderdto.ReturnReceiveForm](c)
	if err != nil {
		return err
	}
	id, name := operatorFromContext(c)
	_, err = h.svc.ReceiveReturn(c.Context(), &orderdto.ReturnReceiveReq{ReturnID: form.ReturnID, WarehouseID: form.WarehouseID, Remark: form.Remark, TransactionID: form.TransactionID, Original: form.Original, OperatorID: id, OperatorName: name, OperatorType: "admin"})
	return err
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
	return h.returns.ListReturns(c.Context(), req)
}

// GetReturn 取一条退货单（JSON 数据出口）。
func (h *Handle) GetReturn(c *web.Ctx) (any, error) {
	query, err := binding.Query[orderdto.ReturnGetQuery](c)
	if err != nil {
		return nil, err
	}
	id := orderQueryID(query.ReturnID)
	if id == 0 {
		return nil, orderenums.Err(orderenums.ErrInvalidParam)
	}
	return h.returns.GetReturn(c.Context(), id)
}

func (h *Handle) approveReturnBatch(c *web.Ctx, form *orderdto.ReturnReviewForm) error {
	ids, err := orderservice.NormalizeBatchIDs(form.ReturnIDs)
	if err != nil {
		return err
	}
	reqs, err := returnApproveReqs(c, form, ids)
	if err != nil {
		return err
	}
	if err := h.svc.ApproveReturnBatch(c.Context(), reqs); err != nil {
		return orderBulkRejected(c, err, "批量同意退货申请失败", ids[0])
	}
	return nil
}

func returnApproveReqs(c *web.Ctx, form *orderdto.ReturnReviewForm,
	ids []string) ([]*orderdto.ReturnReviewReq, error) {
	operatorID, operatorName := operatorFromContext(c)
	return returnReviewReqs(ids, form.Remark, operatorID, operatorName), nil
}

func (h *Handle) rejectReturnBatch(c *web.Ctx, form *orderdto.ReturnReviewForm) error {
	ids, err := orderservice.NormalizeBatchIDs(form.ReturnIDs)
	if err != nil {
		return err
	}
	reqs, err := returnRejectReqs(c, form, ids)
	if err != nil {
		return err
	}
	if err := h.svc.RejectReturnBatch(c.Context(), reqs); err != nil {
		return orderBulkRejected(c, err, "批量驳回退货申请失败", ids[0])
	}
	return nil
}

func returnRejectReqs(c *web.Ctx, form *orderdto.ReturnReviewForm,
	ids []string) ([]*orderdto.ReturnReviewReq, error) {
	remark := strings.TrimSpace(form.Remark)
	if remark == "" {
		return nil, orderenums.Err(orderenums.BulkReturnRejectReasonRequired)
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
