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
		WarnBelowCost:       form.WarnBelowCost == "1",
		DefaultBundleLayout: strings.TrimSpace(form.DefaultBundleLayout),
	}
	if err := h.svc.SaveProductSettings(c.Request().Context(), strings.TrimSpace(form.ProjectID), in,
		strconv.FormatInt(int64(builtin.CurrentUserID(c)), 10), builtin.OperatorName(c)); err != nil {
		return nil, err
	}
	return web.Success(), nil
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
