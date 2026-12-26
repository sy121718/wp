package inventorydto

import (
	"net/url"
	"strings"

	inventoryenums "go_wp/internal/module/inventory/enums"
	"go_wp/pkg/web/bulkids"
)

type ReasonFormReq struct {
	ProjectID string `form:"projectId"`
	ID        string `form:"id"`

	Code      string `form:"code"`
	Name      string `form:"name"`
	Direction string `form:"direction"`
	Status    string `form:"status"`
	Sort      string `form:"sort"`

	submitted map[string]bool
}

// ReasonDeleteFormReq 是列表页删除自定义原因的表单入参。
type ReasonDeleteFormReq struct {
	ProjectID string `form:"projectId"`
	ID        string `form:"id" binding:"required"`
}

// DeleteReq 收敛成 service 入参：工程范围由表单带入，缺失时由 service 解析。
func (r ReasonDeleteFormReq) DeleteReq() *DeleteReasonReq {
	return &DeleteReasonReq{ID: r.ID, ProjectID: r.ProjectID}
}

var reasonFormKeys = []string{"code", "name", "direction", "status", "sort"}

func (r *ReasonFormReq) BindForm(values url.Values) error {
	r.submitted = make(map[string]bool, len(reasonFormKeys))
	for _, key := range reasonFormKeys {
		_, r.submitted[key] = values[key]
	}
	return nil
}

func (r *ReasonFormReq) Submitted(key string) bool { return r.submitted[key] }

func (r *ReasonFormReq) CreateReq() *CreateReasonReq {
	return &CreateReasonReq{
		ProjectID: strings.TrimSpace(r.ProjectID),
		Code:      strings.TrimSpace(r.Code),
		Name:      strings.TrimSpace(r.Name),
		Direction: strings.TrimSpace(r.Direction),
		Sort:      formInt(r.Sort, 0),
	}
}

func (r *ReasonFormReq) UpdateReq() *UpdateReasonReq {
	req := &UpdateReasonReq{ProjectID: strings.TrimSpace(r.ProjectID), ID: strings.TrimSpace(r.ID)}
	if name := strings.TrimSpace(r.Name); r.Submitted("name") {
		req.Name = &name
	}
	if status := strings.TrimSpace(r.Status); status != "" {
		req.Status = &status
	}
	if sortRaw := strings.TrimSpace(r.Sort); r.Submitted("sort") && sortRaw != "" {
		sort := formInt(sortRaw, 0)
		req.Sort = &sort
	}
	return req
}

type ReasonBulkFormReq struct {
	ProjectID string   `form:"projectId"`
	Status    string   `form:"status"`
	IDs       []string `form:"ids"`
}

func selectedReasonIDs(raw []string) ([]string, error) {
	ids, err := bulkids.Normalize(raw)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, inventoryenums.Err(inventoryenums.InventoryBulkReasonNoneSelected)
	}
	return ids, nil
}

// BulkStatusRequest 核对批量选择并构造服务请求。
func (r *ReasonBulkFormReq) BulkStatusRequest() (*BulkReasonStatusReq, error) {
	status := strings.TrimSpace(r.Status)
	if status != inventoryenums.StatusActive && status != inventoryenums.StatusDisabled {
		return nil, inventoryenums.Err(inventoryenums.ErrReasonStatusInvalid)
	}
	ids, err := selectedReasonIDs(r.IDs)
	if err != nil {
		return nil, err
	}
	if len(ids) != len(r.IDs) {
		return nil, inventoryenums.Err(inventoryenums.ErrInvalidParam)
	}
	return &BulkReasonStatusReq{IDs: ids, ProjectID: r.ProjectID, Status: status}, nil
}

// ReasonBulkDeleteFormReq 是变动原因批量删除表单。
type ReasonBulkDeleteFormReq struct {
	ProjectID string   `form:"projectId"`
	IDs       []string `form:"ids"`
}

// BulkDeleteRequest 核对批量选择并构造删除请求。
func (r *ReasonBulkDeleteFormReq) BulkDeleteRequest() (*DeleteReasonsReq, error) {
	ids, err := selectedReasonIDs(r.IDs)
	if err != nil {
		return nil, err
	}
	return &DeleteReasonsReq{IDs: ids, ProjectID: r.ProjectID}, nil
}
