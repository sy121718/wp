package mailhttp

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"

	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// SegmentList 是分群数据接口（/api/mail/segment/list）。
func (h *Handle) SegmentList(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.PageQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, serr := h.svc.ListSegmentsPage(c.Request.Context(), "", parseInt(query.Page, 1), 200)
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	response.Success(c, res)
}

// SegmentSaveAPI 是分群创建/编辑数据接口（JSON 输入）。
func (h *Handle) SegmentSaveAPI(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.SaveSegmentReq](c)
	if err != nil {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, serr := h.svc.SaveSegment(c.Request.Context(), req)
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	response.Success(c, res)
}

// SegmentPreviewAPI 是分群人数预览接口。
func (h *Handle) SegmentPreviewAPI(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.SegmentPreviewReq](c)
	if err != nil {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, serr := h.svc.PreviewSegment(c.Request.Context(), req)
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	response.Success(c, res)
}

// SegmentDeleteAPI 是分群删除数据接口。
func (h *Handle) SegmentDeleteAPI(c *gin.Context) {
	req, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if derr := h.svc.DeleteSegment(c.Request.Context(), mailIDOfText(req.ID)); derr != nil {
		pageview.FailScene(c, "mail", derr)
		return
	}
	response.Success(c, map[string]any{"deleted": true})
}

// ListListAPI 是订阅列表数据接口。
func (h *Handle) ListListAPI(c *gin.Context) {
	list, err := h.svc.ListLists(c.Request.Context(), false)
	if err != nil {
		pageview.FailScene(c, "mail", err)
		return
	}
	response.Success(c, list)
}

// ListSaveAPI 是订阅列表保存接口。
func (h *Handle) ListSaveAPI(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.SaveListReq](c)
	if err != nil {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	res, serr := h.svc.SaveList(c.Request.Context(), req)
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	response.Success(c, res)
}

// ListDeleteAPI 是订阅列表删除接口。
func (h *Handle) ListDeleteAPI(c *gin.Context) {
	req, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if derr := h.svc.DeleteList(c.Request.Context(), mailIDOfText(req.ID)); derr != nil {
		pageview.FailScene(c, "mail", derr)
		return
	}
	response.Success(c, map[string]any{"deleted": true})
}

// ContactExport 导出联系人个人数据（GDPR，JSON 下载）。
func (h *Handle) ContactExport(c *gin.Context) {
	q, perr := binding.ParseQuery[maildto.ContactIDQuery](c)
	if perr != nil || q.ID == 0 {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	payload, serr := h.svc.ExportContactData(c.Request.Context(), q.ID,
		builtin.CurrentUserIDText(c), builtin.OperatorName(c))
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="contact-`+strconv.FormatUint(q.ID, 10)+`.json"`)
	c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
}

// ContactErase 彻底删除联系人（GDPR，保留哈希邮箱的抑制记录）。
func (h *Handle) ContactErase(c *gin.Context) {
	req, err := binding.ParseForm[maildto.MailIDForm](c)
	if err != nil {
		pageview.FailScene(c, "mail", mailenums.Err(mailenums.ErrInvalidParam))
		return
	}
	if derr := h.svc.EraseContactData(c.Request.Context(), mailIDOfText(req.ID),
		builtin.CurrentUserIDText(c), builtin.OperatorName(c)); derr != nil {
		pageview.FailScene(c, "mail", derr)
		return
	}
	response.Success(c, map[string]any{"erased": true})
}

// TemplatePresetsAPI 返回内置模板预设（body_json 可直接用于新建模板）。
func (h *Handle) TemplatePresetsAPI(c *gin.Context) {
	items, err := h.svc.ListTemplatePresets(c.Request.Context())
	if err != nil {
		pageview.FailScene(c, "mail", err)
		return
	}
	response.Success(c, items)
}

// TemplateVersionsAPI 列出模板最近 20 个历史版本。
func (h *Handle) TemplateVersionsAPI(c *gin.Context) {
	q, perr := binding.ParseQuery[maildto.TemplateVersionQuery](c)
	if perr != nil {
		pageview.FailParam(c, "mail")
		return
	}
	items, serr := h.svc.ListTemplateVersions(c.Request.Context(), q.TemplateID)
	if serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	response.Success(c, items)
}

// TemplateRollbackAPI 把模板回滚到指定历史版本。
func (h *Handle) TemplateRollbackAPI(c *gin.Context) {
	req, err := binding.ParseForm[maildto.TemplateRollbackForm](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	ver, _ := strconv.ParseInt(strings.TrimSpace(req.Version), 10, 64)
	if ver <= 0 {
		pageview.FailParam(c, "mail")
		return
	}
	if serr := h.svc.RollbackTemplate(c.Request.Context(), req.TemplateKey, req.Locale, ver); serr != nil {
		pageview.FailScene(c, "mail", serr)
		return
	}
	response.Success(c, map[string]any{"rolledBack": true})
}

// VariableCatalogAPI 返回编辑器「插入变量」目录。
func (h *Handle) VariableCatalogAPI(c *gin.Context) {
	catalog, err := h.svc.VariableCatalog(c.Request.Context())
	if err != nil {
		pageview.FailScene(c, "mail", err)
		return
	}
	response.Success(c, catalog)
}
