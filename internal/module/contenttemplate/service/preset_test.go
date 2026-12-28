package contenttemplateservice

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "go_wp/internal/builder/extensions"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	"go_wp/internal/templates"
	"go_wp/pkg/builder"
	json "go_wp/pkg/jsonx"
)

type stubContentResolver struct{}

func (stubContentResolver) ResolveString(field string) (string, error) {
	switch {
	case strings.Contains(field, "Image"), strings.Contains(field, "image"), strings.Contains(field, "logo"), strings.Contains(field, "Avatar"):
		return "/static/img/store/prod-pour-over.webp", nil
	case strings.Contains(field, "price"), strings.Contains(field, "Price"):
		return "268.00", nil
	default:
		return "素物器所示范内容", nil
	}
}

type stubCollectionResolver struct{}

func (stubCollectionResolver) ResolveCollection(_ context.Context, source string, _ map[string]string) ([]map[string]any, error) {
	if strings.Contains(source, "product") {
		return []map[string]any{
			{"name": "素物手冲咖啡礼盒", "priceRange": "398.00", "defaultImage": "/static/img/store/prod-pour-over.webp"},
		}, nil
	}
	return []map[string]any{
		{"title": "三分钟读懂手冲水温", "excerpt": "从研磨度到闷蒸时间。", "featuredImage": "/static/img/store/blog-pour-over-guide.webp"},
	}, nil
}

func compactJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		t.Fatalf("JSON 归一化失败: %v\nraw=%s", err, string(raw))
	}
	return buf.String()
}

func TestDefaultTemplatePresetsCompileAndMatchDefaultsSQL(t *testing.T) {
	cases := []struct {
		entityType string
		role       string
		name       string
		file       string
	}{
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "默认页眉", ""},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "默认页脚", ""},
		{contenttemplatecontract.EntityTypeAnnouncement, contenttemplatecontract.TemplateRoleDetail, "全站公告条", ""},
		{contenttemplatecontract.EntityTypePopup, contenttemplatecontract.TemplateRoleDetail, "首单营销弹窗", ""},
		{"product", contenttemplatecontract.TemplateRoleDetail, "商品详情页", ""},
		{"product", contenttemplatecontract.TemplateRoleArchive, "商品目录页", ""},
		{"product_category", contenttemplatecontract.TemplateRoleArchive, "商品分类归档页", ""},
		{"product_brand", contenttemplatecontract.TemplateRoleArchive, "商品品牌归档页", ""},
		{"product_tag", contenttemplatecontract.TemplateRoleArchive, "商品标签归档页", ""},
		{"article", contenttemplatecontract.TemplateRoleDetail, "文章详情页", ""},
		{"article", contenttemplatecontract.TemplateRoleArchive, "文章列表页", ""},
		{"article_category", contenttemplatecontract.TemplateRoleArchive, "文章分类归档页", ""},
		{contenttemplatecontract.EntityTypeCommerce, contenttemplatecontract.TemplateRoleCart, "购物车页", ""},
		{contenttemplatecontract.EntityTypeCommerce, contenttemplatecontract.TemplateRoleCheckout, "订单结算页", ""},
		{contenttemplatecontract.EntityTypeCommerce, contenttemplatecontract.TemplateRoleOrders, "我的订单页", ""},
		{contenttemplatecontract.EntityTypeCommerce, contenttemplatecontract.TemplateRoleAccount, "会员中心页", ""},
		{contenttemplatecontract.EntityTypeSystem, contenttemplatecontract.TemplateRoleSearch, "全站搜索页", ""},
		{contenttemplatecontract.EntityTypeSystem, contenttemplatecontract.TemplateRoleNotFound, "404 页面", ""},
		// 11 套新增页眉
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 极简纯白单行", "header_minimal_clean.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 居中标志对称", "header_centered_brand.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 悬浮液态玻璃胶囊", "header_floating_glass.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 暗夜极客信号栏", "header_dark_geek.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 全屏大字抽屉", "header_fullscreen_drawer.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 电商双层全功能", "header_commerce_mega.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · SaaS 双操作转化", "header_saas_cta.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 外贸多语言询盘", "header_b2b_global.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 报刊杂志报头", "header_editorial_masthead.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 东方雅致浅宣", "header_warm_editorial.json"},
		{contenttemplatecontract.EntityTypeHeader, contenttemplatecontract.TemplateRoleDetail, "页眉 · 霓虹磨砂流光", "header_neon_cyber.json"},
		// 11 套新增页脚
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 极简单行", "footer_minimal_bar.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 巨幕品牌大字", "footer_giant_brand.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 动态跑马灯宣言", "footer_marquee_kinetic.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 转化横幅双层", "footer_cta_banded.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 电商服务保障五栏", "footer_commerce_trust.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · SaaS 生态与语言", "footer_saas_ecosystem.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · B2B 外贸与多地联系", "footer_b2b_factory.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 媒体订阅收口", "footer_editorial_newsletter.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 门店营业与预约", "footer_bistro_hours.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 极客悬浮 Dock 尾栏", "footer_floating_dock.json"},
		{contenttemplatecontract.EntityTypeFooter, contenttemplatecontract.TemplateRoleDetail, "页脚 · 悬浮磨砂卡片尾栏", "footer_glass_card.json"},
	}

	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("加载嵌入组件模板集失败: %v", err)
	}

	sqlBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "public", "schema", "defaults.sql"))
	if err != nil {
		t.Fatalf("读取 defaults.sql 失败: %v", err)
	}
	re := regexp.MustCompile(`v_doc\s*:=\s*'([^']+)'::jsonb`)
	matches := re.FindAllStringSubmatch(string(sqlBytes), -1)
	if len(matches) != len(cases) {
		t.Fatalf("defaults.sql 模板数量应为 %d，实际 %d", len(cases), len(matches))
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := defaultTemplateDocument(tc.entityType, tc.role)
			if tc.file != "" {
				doc = mustReadDefaultDoc(tc.file)
			}
			if strings.Contains(doc, "placehold.co") || strings.Contains(doc, "placeholder.png") {
				t.Fatalf("默认模板不得包含旧占位图")
			}
			page, perr := builder.ParsePage([]byte(doc))
			if perr != nil {
				t.Fatalf("ParsePage 失败: %v", perr)
			}
			if verr := builder.ValidatePage(page); verr != nil {
				t.Fatalf("ValidatePage 失败: %v", verr)
			}
			if _, cerr := builder.Compile(page,
				builder.WithComponentSet(set),
				builder.WithContentResolver(stubContentResolver{}),
				builder.WithCollectionResolver(stubCollectionResolver{}),
			); cerr != nil {
				t.Fatalf("Compile 失败: %v", cerr)
			}
			got := compactJSON(t, []byte(doc))
			want := compactJSON(t, []byte(matches[i][1]))
			if got != want {
				t.Fatalf("defaults/%s/%s 与 defaults.sql 第 %d 项不一致", tc.entityType, tc.role, i+1)
			}
		})
	}
}
