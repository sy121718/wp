package producthttp

import (
	"strings"
	"testing"

	productdto "go_wp/internal/module/product/dto"
)

// 商品设置页与文章设置页共用同一个「前端模板绑定」部件：两个 slot、写端点与空态都要渲染出来。
func TestProductSettingsPageRendersSharedBindingCard(t *testing.T) {
	data := productPageLayoutData(map[string]any{
		"Projects":        []any{},
		"SelectedProject": "p1",
		"Settings":        &productdto.ProductSettingsResp{},
		"Binding":         &productdto.FrontTemplateBindingResp{},
		"Buttons":         map[string]any{},
	})
	body := renderAdminTemplate(t, "admin/product/product_settings.html", data)
	for _, want := range []string{
		"前端模板绑定",
		"默认商品详情模板",
		"默认商品列表模板",
		`action="/admin/products/settings/template-bind"`,
		`name="role" value="detail"`,
		`name="role" value="archive"`,
		"暂无模板",
		"条件分发与全部模板",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("商品设置页缺少 %q", want)
		}
	}
}
