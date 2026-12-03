package contenttemplatehttp

import (
	"go_wp/pkg/binding"
	"net/http"
	"strings"

	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	"go_wp/pkg/response"
)

type Handle struct {
	svc contenttemplatecontract.ContentTemplateService
}

func NewHandle(svc contenttemplatecontract.ContentTemplateService) *Handle {
	return &Handle{svc: svc}
}

func (h *Handle) Create(c *gin.Context) {
	req, err := binding.ParseJSON[contenttemplatedto.CreateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgCreateSuccess, res)
}

// Activate 接收标准表单，成功后由 Jet 返回统一成功片段。
func (h *Handle) Activate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[contenttemplatedto.ActivateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	if _, err := h.svc.Activate(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "contenttemplate", err)
		return
	}
	pageview.Success(c)
}

// UpdateConditionsForm 更新模板的条件分发规则与优先级，复用模板修改权限点。
func (h *Handle) UpdateConditionsForm(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[contenttemplatedto.UpdateConditionsReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	if _, err := h.svc.UpdateConditions(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) Update(c *gin.Context) {
	req, err := binding.ParseJSON[contenttemplatedto.UpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Update(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgUpdateSuccess, res)
}

// Delete 接收标准表单：id 表示单条，ids 表示批量，两种形态互斥；
// 同一次 BulkDelete 事务完成整批删除，成功走统一成功出口，失败走共享失败出口。
func (h *Handle) Delete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[contenttemplatedto.DeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	req, err := contenttemplateservice.DeleteRequestOf(form)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene, err)
		return
	}
	if err := h.svc.BulkDelete(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

// CreateTemplate 是统一模板中心「新建模板」的页面写端点：
// 根据类型与角色填充预设骨架文档并创建模板。
func (h *Handle) CreateTemplate(c *gin.Context) {
	req, err := binding.ParseForm[contenttemplatedto.TemplateCreateFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	create, err := contenttemplateservice.PresetRequestOf(req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene, err)
		return
	}
	if _, err := h.svc.Create(c.Request.Context(), create); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

// CreateArticleTemplate 是内容模板页「新建文章详情模板」的页面写端点：
// 用默认文章结构建一套 detail 模板，成功后回到列表进入编辑入口。
func (h *Handle) CreateArticleTemplate(c *gin.Context) {
	req, err := binding.ParseForm[contenttemplatedto.ArticleTemplateCreateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if _, err := h.svc.Create(c.Request.Context(), &contenttemplatedto.CreateReq{
		EntityType:    "article",
		Name:          name,
		TemplateRole:  "detail",
		ProjectID:     projectID,
		DraftDocument: contenttemplateservice.ArticleDetailPreset(),
	}); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) Get(c *gin.Context) {
	req, err := binding.ParseQuery[contenttemplatedto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Get(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgDetailSuccess, res)
}

func (h *Handle) List(c *gin.Context) {
	req, err := binding.ParseQuery[contenttemplatedto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	list, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgListSuccess, list)
}
