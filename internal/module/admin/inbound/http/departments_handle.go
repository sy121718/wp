package adminhttp

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
)

const DepartmentsPageTemplate = "admin/system/departments"

type adminDeptRow struct {
	ID        uint64
	DeptName  string
	DeptCode  string
	ParentID  uint64
	Status    int
	SortOrder int
	Remark    string
	Indent    string
}

func flattenAdminDeptTree(nodes []admindto.DeptTreeNode, depth int, out *[]adminDeptRow) {
	indent := strings.Repeat("　", (depth-1)*2)
	for _, n := range nodes {
		*out = append(*out, adminDeptRow{
			ID: n.ID, DeptName: n.DeptName, DeptCode: n.DeptCode, ParentID: n.ParentID,
			Status: n.Status, SortOrder: n.SortOrder, Remark: n.Remark, Indent: indent,
		})
		if len(n.Children) > 0 {
			flattenAdminDeptNodePtrs(n.Children, depth+1, out)
		}
	}
}

func flattenAdminDeptNodePtrs(nodes []*admindto.DeptTreeNode, depth int, out *[]adminDeptRow) {
	indent := strings.Repeat("　", (depth-1)*2)
	for _, n := range nodes {
		if n == nil {
			continue
		}
		*out = append(*out, adminDeptRow{
			ID: n.ID, DeptName: n.DeptName, DeptCode: n.DeptCode, ParentID: n.ParentID,
			Status: n.Status, SortOrder: n.SortOrder, Remark: n.Remark, Indent: indent,
		})
		if len(n.Children) > 0 {
			flattenAdminDeptNodePtrs(n.Children, depth+1, out)
		}
	}
}

func (h *Handle) DeptTree(c *gin.Context) {
	list, err := h.dept.DeptTree(c.Request.Context())
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, list)
}

func (h *Handle) DeptDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.DeptDetailReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.dept.DeptDetail(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) DeptCreate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.DeptCreateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if err := h.dept.DeptCreate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) DeptUpdate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.DeptUpdateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if err := h.dept.DeptUpdate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) DeptDelete(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.DeptDeleteReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if err := h.dept.DeptDelete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) DeptUserList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.DeptUserListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.dept.DeptUserList(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) DeptUserSave(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.DeptUserSaveReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if err := h.dept.DeptUserSave(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) DepartmentsPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.DeptPageListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	page, limit := req.GetPage(), req.GetLimit()
	keyword := strings.TrimSpace(req.Keyword)
	res, err := h.dept.DeptPage(c.Request.Context(), page, limit, keyword)
	if err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	data := &admindto.DepartmentListPageResp{
		Menu:          "depts",
		Rows:          res.Rows,
		Parents:       res.Parents,
		Total:         res.Total,
		FilterKeyword: keyword,
	}
	if !view.AttachPaginationView(data, "/admin/departments",
		map[string]string{"keyword": keyword},
		pagination.Page{Total: res.Total, Page: page, Limit: limit}) {
		logger.Scene("admin").Error(errors.New("部门视图缺少 Pagination 字段"), "分页事实挂载失败")
	}
	view.RenderPage(c, DepartmentsPageTemplate, data)
}

func (h *Handle) DepartmentsCreate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.DeptCreateReq](c)
	if !ok {
		return
	}
	if err := h.dept.DeptCreate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) DepartmentsUpdate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.DeptUpdateReq](c)
	if !ok {
		return
	}
	if err := h.dept.DeptUpdate(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) DepartmentsDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.DeptDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	if err := h.dept.DeptDelete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) DepartmentsBulkDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.DeptDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	if err := h.dept.DeptDelete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, adminErrScene, err)
		return
	}
	response.Success(c)
}
