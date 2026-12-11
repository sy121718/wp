package producthttp

import (
	"strings"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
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
		`name="catalogPageSize"`,
		`name="defaultProductStatus"`,
		`name="commentPurchaseRequired"`,
		`name="catalogMode"`,
		`name="newBadgeDays"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("商品设置页缺少 %q", want)
		}
	}
	if strings.Contains(body, "基础资料") {
		t.Fatal("商品设置页不应保留冗余的「基础资料」入口卡片")
	}
}

func TestProductSettingsPageRendersPreviewFramesWithoutDoubleQuery(t *testing.T) {
	detailTpl := &contenttemplatedto.TemplateResp{ID: "tpl-d1", Name: "标准商品详情", IsDefault: true}
	archiveTpl := &contenttemplatedto.TemplateResp{ID: "tpl-a1", Name: "标准商品目录", IsDefault: true}
	data := productPageLayoutData(map[string]any{
		"Projects":        []any{},
		"SelectedProject": "p1",
		"Settings": &productdto.ProductSettingsResp{
			WarnBelowCost:           true,
			DefaultBundleLayout:     "grid",
			CatalogPageSize:         24,
			DefaultProductStatus:    "published",
			CommentPurchaseRequired: true,
			NewBadgeDays:            7,
		},
		"Binding": &productdto.FrontTemplateBindingResp{
			DetailOptions:  []*contenttemplatedto.TemplateResp{detailTpl},
			ArchiveOptions: []*contenttemplatedto.TemplateResp{archiveTpl},
			DetailDefault:  detailTpl,
			ArchiveDefault: archiveTpl,
		},
		"Buttons": map[string]any{},
	})
	body := renderAdminTemplate(t, "admin/product/product_settings.html", data)
	for _, want := range []string{
		`class="template-bind-slots"`,
		`class="template-bind-grid"`,
		`class="template-bind-card"`,
		`class="preview-thumb"`,
		`/admin/products/settings/template-preview?project=p1&amp;role=detail&amp;template=tpl-d1`,
		`/admin/products/settings/template-preview?project=p1&amp;role=archive&amp;template=tpl-a1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("商品设置模板预览页缺少 %q", want)
		}
	}
	if strings.Contains(body, "?project=p1?project=") {
		t.Fatal("预览 URL 出现双 ? 查询串拼接错误")
	}
}
