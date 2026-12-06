package producthttp

import (
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/casbin"
	pkgenums "go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/seo/scoring"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

const (
	productAssignModule = "product"
	// ProductAssignFormTemplate 是通用分配抽屉的公共模板。
	ProductAssignFormTemplate = "admin/product/drawers/product_assign_form.html"

	productSEOPanelTemplate = "admin/product/components/product_seo_panel.html"
)

// myProductIDs 返回分配给我或我的角色的商品 id。
func (h *ProductHandle) myProductIDs(c *web.Ctx) ([]string, error) {
	if h.assignments == nil {
		return []string{}, nil
	}
	uid := builtin.CurrentUserID(c)
	if uid == 0 {
		return []string{}, nil
	}
	roles, err := casbin.GetRoleCodesByUserID(strconv.FormatUint(uid, 10))
	if err != nil {
		return nil, err
	}
	return h.assignments.VisibleRecordIDs(c.Request().Context(), productAssignModule, uid, roles)
}

// ProductAssignForm 渲染商品分配抽屉。
func (h *ProductHandle) ProductAssignForm(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	query, err := binding.Query[productdto.ProductAssignQueryReq](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(query.ProjectID)
	recordID := strings.TrimSpace(query.RecordID)
	if projectID == "" || recordID == "" {
		return nil, paramErr()
	}
	product, err := h.svc.Get(ctx, &productdto.GetReq{ProjectID: projectID, ID: recordID})
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, notFoundErr()
	}
	form := &assignment.FormView{
		CSRF:      pageview.CSRF(c),
		ProjectID: projectID,
		RecordID:  recordID,
	}
	subjects, err := h.assignments.Subjects(ctx, productAssignModule, recordID)
	if err != nil {
		return nil, err
	}
	checked := make(map[string]bool, len(subjects))
	for _, sub := range subjects {
		checked[sub.Type+"\x00"+sub.Key] = true
	}
	catalog, err := h.assignables.AssignableSubjects(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range catalog {
		opt := assignment.Option{Type: item.Type, Key: item.Key, Label: item.Label}
		opt.Checked = checked[item.Type+"\x00"+item.Key]
		switch item.Type {
		case assignment.SubjectAdmin:
			form.Admins = append(form.Admins, opt)
		case assignment.SubjectRole:
			form.Roles = append(form.Roles, opt)
		}
	}
	return c.Fragment(ProductAssignFormTemplate, form), nil
}

// ProductAssignSave 整体替换商品的分配。
func (h *ProductHandle) ProductAssignSave(c *web.Ctx) (web.Result, error) {
	ctx := c.Request().Context()
	form, err := binding.Form[productdto.ProductAssignFormReq](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(form.ProjectID)
	recordID := strings.TrimSpace(form.RecordID)
	if projectID == "" || recordID == "" {
		return nil, paramErr()
	}
	if _, err := h.svc.Get(ctx, &productdto.GetReq{ProjectID: projectID, ID: recordID}); err != nil {
		return nil, err
	}
	if err := h.assignments.Replace(ctx, productAssignModule,
		recordID, assignment.SubjectsFrom(form.AdminIDs, form.RoleCodes), builtin.CurrentUserID(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// seoTitleSources 交出 SEO 标题查重所需的外部来源。
func (h *ProductHandle) seoTitleSources() productservice.SeoTitleExtraSources {
	return productservice.SeoTitleExtraSources{Pages: h.seoPages, ContentsConfigured: h.seoContents != nil}
}

// SeoScore 返回商品评分事实的 Jet HTML，不保存编辑内容。
func (h *ProductHandle) SeoScore(c *web.Ctx) (web.Result, error) {
	return h.seoScorePanel(c, scoring.KindProduct)
}

// CategorySeoScore 返回分类评分事实的 Jet HTML。
func (h *ProductHandle) CategorySeoScore(c *web.Ctx) (web.Result, error) {
	return h.seoScorePanel(c, scoring.KindCategory)
}

// BrandSeoScore 返回品牌评分事实的 Jet HTML。
func (h *ProductHandle) BrandSeoScore(c *web.Ctx) (web.Result, error) {
	return h.seoScorePanel(c, scoring.KindBrand)
}

// seoScorePanel 是三个评分入口的唯一实现：实体类别是唯一差异。
func (h *ProductHandle) seoScorePanel(c *web.Ctx, kind scoring.PageKind) (web.Result, error) {
	req, err := binding.Form[productdto.ScorePanelReq](c)
	if err != nil {
		return nil, err
	}
	res, err := productservice.SeoScore(c.Request().Context(), h.svc, h.instances, h.seoTitleSources(), kind, req, response.RequestLanguage(c))
	if err != nil {
		return nil, err
	}
	return c.Fragment(productSEOPanelTemplate, res), nil
}

// paramErr 是控制器侧手工参数判定的唯一出口：与 binding 的绑定错同一条事实。
func paramErr() error {
	return facing.WithStatus(facing.New(pkgenums.ErrInvalidParams), http.StatusBadRequest)
}

// notFoundErr 是记录不存在的事实。
func notFoundErr() error {
	return facing.WithStatus(productenums.Err(productenums.ErrNotFound), http.StatusNotFound)
}
