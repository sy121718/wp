package producthttp

import (
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// ProductSettingsPageTemplate 是商品设置页。
const ProductSettingsPageTemplate = "admin/product/product_settings.html"

// ProductSettingsPage 渲染商品设置页。
func (h *ProductHandle) ProductSettingsPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[productdto.ProductSettingsQueryReq](c)
	if err != nil {
		return nil, err
	}
	data, err := h.svc.SettingsPageFacts(c.Request().Context(), q.Project)
	if err != nil {
		return nil, err
	}
	return c.View(ProductSettingsPageTemplate, data), nil
}

// ProductSettingsSave 保存商品设置。
func (h *ProductHandle) ProductSettingsSave(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[productdto.ProductSettingsFormReq](c)
	if err != nil {
		return nil, err
	}
	in := &productdto.ProductSettingsResp{
		WarnBelowCost:           form.WarnBelowCost == "1",
		DefaultBundleLayout:     strings.TrimSpace(form.DefaultBundleLayout),
		CatalogPageSize:         formInt(form.CatalogPageSize),
		DefaultProductStatus:    strings.TrimSpace(form.DefaultProductStatus),
		AllowComments:           form.AllowComments == "1",
		CommentPurchaseRequired: form.CommentPurchaseRequired == "1",
		CatalogMode:             form.CatalogMode == "1",
		NewBadgeDays:            formInt(form.NewBadgeDays),
	}
	if err := h.svc.SaveProductSettings(c.Request().Context(), strings.TrimSpace(form.ProjectID), in,
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}

// formInt 解析设置表单里的可选数字字段：空串或非法值归零（范围收敛归 service）。
func formInt(raw string) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return v
}

// ProductSettingsTemplateBind 设默认商品详情/列表模板并写设置审计。
func (h *ProductHandle) ProductSettingsTemplateBind(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[productdto.ProductTemplateBindFormReq](c)
	if err != nil {
		return nil, err
	}
	if form.Role != contenttemplatecontract.TemplateRoleDetail && form.Role != contenttemplatecontract.TemplateRoleArchive {
		return nil, paramErr()
	}
	if err := h.svc.BindFrontTemplate(c.Request().Context(), form, builtin.CurrentUserID(c), builtin.OperatorName(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
