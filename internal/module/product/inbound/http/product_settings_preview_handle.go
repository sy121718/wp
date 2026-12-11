package producthttp

import (
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// ProductSettingsPreviewNoticeTemplate 是商品模板预览帧里的替代页。
const ProductSettingsPreviewNoticeTemplate = "admin/preview_notice.html"

// ProductTemplatePreviewFrame 渲染「前端模板绑定」的预览帧：按槽位角色 + 模板 id
// 用工程内样例商品编译一次模板，成功直接交 HTML；失败/缺样例交独立提示文档。
func (h *ProductHandle) ProductTemplatePreviewFrame(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.Query[productdto.ProductTemplatePreviewReq](c)
	if err != nil {
		return nil, err
	}
	html, noticeKey, noticeFallback := productservice.CompileSettingsTemplatePreview(
		c.Request().Context(), h.svc, h.instances, req.Project, req.Template)
	if noticeKey != "" {
		return previewNotice(c, noticeKey, noticeFallback), nil
	}
	return web.Bytes("text/html; charset=utf-8", []byte(html)), nil
}

// previewNotice 渲染预览帧里的替代页：只交词条事实，文案由模板取词。
func previewNotice(c *web.Ctx, key, fallback string) web.Result {
	return c.View(ProductSettingsPreviewNoticeTemplate, web.Data{
		"Key": key, "Fallback": fallback, "Lang": response.RequestLanguage(c),
	})
}
