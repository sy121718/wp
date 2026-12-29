package contenttemplatehttp

import (
	"context"
	"strings"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	contenttemplateservice "go_wp/internal/module/contenttemplate/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
)

type Handle struct {
	listReader contenttemplateservice.TemplateListReader
	create     func(ctx context.Context, req *contenttemplatedto.CreateReq) (res *contenttemplatedto.TemplateResp, err error)
	update     func(ctx context.Context, req *contenttemplatedto.UpdateReq) (res *contenttemplatedto.TemplateResp, err error)
	bulkDelete func(ctx context.Context, req *contenttemplatedto.BulkDeleteReq) error
	get        func(ctx context.Context, req *contenttemplatedto.GetReq) (res *contenttemplatedto.TemplateResp, err error)
	service    *contenttemplateservice.Service

	// 后台模板页用：工程筛选、样例实体回调、计划分配抽屉。
	projects        projectcontract.ProjectLister
	sampleProductID func(ctx context.Context, projectID string) (string, error)
	sampleArticleID func(ctx context.Context, projectID string) (string, error)
	assignments     *assignment.Store
	assignables     assignment.Directory
}

// ContentTemplatePagePorts 是模板后台页面所需的读口；只在装配页面路由时传。
type ContentTemplatePagePorts struct {
	Projects        projectcontract.ProjectLister
	SampleProductID func(ctx context.Context, projectID string) (string, error)
	SampleArticleID func(ctx context.Context, projectID string) (string, error)
	Assignments     *assignment.Store
	Assignables     assignment.Directory
}

func NewHandle(svc *contenttemplateservice.Service,
	pages ...ContentTemplatePagePorts) *Handle {
	h := &Handle{
		create:     svc.Create,
		update:     svc.Update,
		bulkDelete: svc.BulkDelete,
		get:        svc.Get,
		listReader: svc,
		service:    svc,
	}
	if len(pages) > 0 {
		d := pages[0]
		h.projects = d.Projects
		h.sampleProductID, h.sampleArticleID = d.SampleProductID, d.SampleArticleID
		h.assignments, h.assignables = d.Assignments, d.Assignables
	}
	return h
}

func (h *Handle) Create(c *web.Ctx) (any, error) {
	req, err := binding.JSON[contenttemplatedto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	return h.create(c.Context(), req)
}

// Activate 接收标准表单，成功后由 Action 协议返回统一成功消息。
func (h *Handle) Activate(c *web.Ctx) error {
	req, err := binding.Form[contenttemplatedto.ActivateReq](c)
	if err != nil {
		return err
	}

	_, err = h.service.Activate(c.Context(), req)
	return err
}

// ContentTemplateConditionsForm 渲染内容模板分发条件配置抽屉。
func (h *Handle) ContentTemplateConditionsForm(c *web.Ctx) (any, error) {
	q, err := binding.Query[contenttemplatedto.ConditionsFormQueryReq](c)
	if err != nil {
		return nil, err
	}

	tpl, err := h.get(c.Context(), &contenttemplatedto.GetReq{ID: strings.TrimSpace(q.ID), ProjectID: strings.TrimSpace(q.ProjectID)})
	if err != nil {
		return nil, err
	}
	if tpl == nil {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrNotFound)
	}

	return buildConditionsDrawerView(strings.TrimSpace(q.ProjectID), tpl), nil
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
func (h *Handle) UpdateConditionsForm(c *web.Ctx) error {
	req, err := binding.Form[contenttemplatedto.UpdateConditionsReq](c)
	if err != nil {
		return err
	}

	_, err = h.service.UpdateConditions(c.Context(), req)
	return err
}

func (h *Handle) Update(c *web.Ctx) (any, error) {
	req, err := binding.JSON[contenttemplatedto.UpdateReq](c)
	if err != nil {
		return nil, err
	}
	return h.update(c.Context(), req)
}

// Delete 接收标准表单：id 表示单条，ids 表示批量，两种形态互斥；
// 同一次 BulkDelete 事务完成整批删除，成功后走 Action 协议。
func (h *Handle) Delete(c *web.Ctx) error {
	form, err := binding.Form[contenttemplatedto.DeleteForm](c)
	if err != nil {
		return err
	}

	req, err := contenttemplateservice.DeleteRequestOf(form)
	if err != nil {
		return err
	}
	return h.bulkDelete(c.Context(), req)
}

// CreateTemplate 是统一模板中心「新建模板」的页面写端点：
// 根据类型与角色填充预设骨架文档并创建模板。
func (h *Handle) CreateTemplate(c *web.Ctx) error {
	form, err := binding.Form[contenttemplatedto.TemplateCreateFormReq](c)
	if err != nil {
		return err
	}

	req, err := contenttemplateservice.PresetRequestOf(form)
	if err != nil {
		return err
	}
	_, err = h.create(c.Context(), req)
	return err
}

// CreateArticleTemplate 是内容模板页「新建文章详情模板」的页面写端点：
// 用默认文章结构建一套 detail 模板，成功后回到列表进入编辑入口。
func (h *Handle) CreateArticleTemplate(c *web.Ctx) error {
	req, err := binding.Form[contenttemplatedto.ArticleTemplateCreateReq](c)
	if err != nil {
		return err
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		return contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	projectID := strings.TrimSpace(req.ProjectID)
	_, err = h.create(c.Context(), &contenttemplatedto.CreateReq{
		EntityType:    "article",
		Name:          name,
		TemplateRole:  "detail",
		ProjectID:     projectID,
		DraftDocument: contenttemplateservice.ArticleDetailPreset(),
	})
	return err
}

func (h *Handle) Get(c *web.Ctx) (any, error) {
	req, err := binding.Query[contenttemplatedto.GetReq](c)
	if err != nil {
		return nil, err
	}
	return h.get(c.Context(), req)
}

func (h *Handle) ThemeDrafts(c *web.Ctx) (any, error) {
	req, err := binding.Query[contenttemplatedto.ThemeDraftsReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.ThemeDrafts(c.Context(), req)
}
