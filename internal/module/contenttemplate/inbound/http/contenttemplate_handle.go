package contenttemplatehttp

import (
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"net/http"
	"strings"

	pageview "go_wp/pkg/view"

	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

type Handle struct {
	svc contenttemplatecontract.ContentTemplateService

	// 后台模板页用：工程筛选、商品与内容读口、计划分配抽屉。
	projects    projectcontract.ProjectLister
	products    productcontract.ProductService
	contents    contentcontract.ContentService
	assignments *assignment.Store
	assignables assignment.Directory
}

// ContentTemplatePagePorts 是模板后台页面所需的读口；只在装配页面路由时传。
type ContentTemplatePagePorts struct {
	Projects    projectcontract.ProjectLister
	Products    productcontract.ProductService
	Contents    contentcontract.ContentService
	Assignments *assignment.Store
	Assignables assignment.Directory
}

func NewHandle(svc contenttemplatecontract.ContentTemplateService,
	pages ...ContentTemplatePagePorts) *Handle {
	h := &Handle{svc: svc}
	if len(pages) > 0 {
		d := pages[0]
		h.projects, h.products, h.contents = d.Projects, d.Products, d.Contents
		h.assignments, h.assignables = d.Assignments, d.Assignables
	}
	return h
}

func (h *Handle) Create(c *web.Ctx) {
	req, err := binding.ParseJSON[contenttemplatedto.CreateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgCreateSuccess, res)
}

// Activate 接收标准表单，成功后由 Jet 返回统一成功片段。
func (h *Handle) Activate(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[contenttemplatedto.ActivateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	if _, err := h.svc.Activate(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, "contenttemplate", err)
		return
	}
	pageview.Success(c)
}

const contentTemplateConditionsFormTemplate = "admin/contenttemplate/drawers/content_template_conditions_form.html"

// ContentTemplateConditionsForm 渲染内容模板分发条件配置抽屉。
func (h *Handle) ContentTemplateConditionsForm(c *web.Ctx) {
	q, err := binding.ParseQuery[contenttemplatedto.ConditionsFormQueryReq](c)
	if err != nil {
		pageview.FailParam(c, contentTemplateErrScene)
		return
	}
	tpl, err := h.svc.Get(c.Request().Context(), &contenttemplatedto.GetReq{ID: strings.TrimSpace(q.ID)})
	if err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	if tpl == nil {
		pageview.FailStatus(c, http.StatusNotFound, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrNotFound))
		return
	}
	pageview.RenderFragment(c, contentTemplateConditionsFormTemplate,
		buildConditionsDrawerView(strings.TrimSpace(q.ProjectID), tpl))
}

func buildConditionsDrawerView(projectID string, tpl *contenttemplatedto.TemplateResp) *contenttemplatedto.TemplateConditionsDrawerResp {
	view := &contenttemplatedto.TemplateConditionsDrawerResp{
		ProjectID: projectID,
		ID:        tpl.ID,
		Name:      tpl.Name,
		Priority:  tpl.Priority,
	}
	if len(tpl.Conditions) > 0 {
		var cond contenttemplatecontract.TemplateConditions
		if err := json.Unmarshal(tpl.Conditions, &cond); err == nil {
			view.CategoryIDsRaw = strings.Join(cond.CategoryIDs, ",")
			view.BrandIDsRaw = strings.Join(cond.BrandIDs, ",")
			view.TagsRaw = strings.Join(cond.Tags, ",")
		}
	}
	return view
}

// UpdateConditionsForm 更新模板的条件分发规则与优先级，复用模板修改权限点。
func (h *Handle) UpdateConditionsForm(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseForm[contenttemplatedto.UpdateConditionsReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	if _, err := h.svc.UpdateConditions(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) Update(c *web.Ctx) {
	req, err := binding.ParseJSON[contenttemplatedto.UpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Update(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgUpdateSuccess, res)
}

// Delete 接收标准表单：id 表示单条，ids 表示批量，两种形态互斥；
// 同一次 BulkDelete 事务完成整批删除，成功走统一成功出口，失败走共享失败出口。
func (h *Handle) Delete(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contenttemplatedto.DeleteForm](c)
	if err != nil {
		return nil, err
	}
	req, err := contenttemplateservice.DeleteRequestOf(form)
	if err != nil {
		return nil, err
	}
	if err := h.svc.BulkDelete(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// CreateTemplate 是统一模板中心「新建模板」的页面写端点：
// 根据类型与角色填充预设骨架文档并创建模板。
func (h *Handle) CreateTemplate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[contenttemplatedto.TemplateCreateFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := contenttemplateservice.PresetRequestOf(form)
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.Create(c.Request().Context(), req); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// CreateArticleTemplate 是内容模板页「新建文章详情模板」的页面写端点：
// 用默认文章结构建一套 detail 模板，成功后回到列表进入编辑入口。
func (h *Handle) CreateArticleTemplate(c *web.Ctx) {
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
	if _, err := h.svc.Create(c.Request().Context(), &contenttemplatedto.CreateReq{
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

func (h *Handle) Get(c *web.Ctx) {
	req, err := binding.ParseQuery[contenttemplatedto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Get(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgDetailSuccess, res)
}

func (h *Handle) List(c *web.Ctx) {
	req, err := binding.ParseQuery[contenttemplatedto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	list, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgListSuccess, list)
}
