package feature

import (
	"context"
	"strings"
	"testing"

	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	presentationdto "go_wp/internal/module/presentation/dto"
)

// 设置页勾选默认详情模板 → 新建实例按新默认发布；已有实例走单条切换后重发布换排版。
// handler 侧只做 ParseForm→Activate→设置审计（渲染与角色校验见同模块单测），
// 这里验证勾选真正生效的链路：默认模板解析、重新发布、产物字节变化。
func TestProductSettingsTemplateBindRepublishesDetail(t *testing.T) {
	f := newDetailFixture(t)
	if f == nil {
		return
	}
	ctx := context.Background()
	before := createNamedTemplate(t, f, "绑定前商品模板", "MARK-BEFORE")
	after := createNamedTemplate(t, f, "绑定后商品模板", "MARK-AFTER")

	if _, err := f.templates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: before.ID}); err != nil {
		t.Fatalf("设为默认商品详情模板失败: %v", err)
	}
	first := f.createProduct(t, "绑定前商品", "bind-before", "纯棉", 88, 99)
	inst := f.publish(t, first, "/bind/before")
	if html := activeHTML(t, "/bind/before"); !strings.Contains(html, "MARK-BEFORE") {
		t.Fatalf("首次发布应使用绑定前的默认模板，实际: %s", html)
	}

	if _, err := f.templates.Activate(ctx, &contenttemplatedto.ActivateReq{ID: after.ID}); err != nil {
		t.Fatalf("切换默认商品详情模板失败: %v", err)
	}
	resolved, err := f.templates.ResolveTemplateScoped(ctx, f.projectID, "product")
	if err != nil {
		t.Fatalf("解析默认商品详情模板失败: %v", err)
	}
	if resolved.TemplateID != after.ID {
		t.Fatalf("默认模板应切到绑定后的模板，实际 %q", resolved.TemplateID)
	}

	// 新实例按新的工程默认发布。
	second := f.createProduct(t, "绑定后商品", "bind-after", "混纺", 66, 77)
	f.publish(t, second, "/bind/after")
	if html := activeHTML(t, "/bind/after"); !strings.Contains(html, "MARK-AFTER") {
		t.Fatalf("默认模板切换后新实例应使用新模板，实际: %s", html)
	}

	// 已发布实例按单条切换重发布：显式指定模板后产物换成新排版。
	res, err := f.pres.ReapplyPreset(ctx, &presentationdto.ReapplyPresetReq{
		InstanceID: inst.ID, ProjectID: f.projectID, TemplateID: after.ID,
	})
	if err != nil {
		t.Fatalf("单条切换模板后重发布失败: %v", err)
	}
	if res.RenderMode != "template" || res.TemplateID != after.ID {
		t.Fatalf("重发布后实例应跟随新模板：renderMode=%q template=%q", res.RenderMode, res.TemplateID)
	}
	html := activeHTML(t, "/bind/before")
	if !strings.Contains(html, "MARK-AFTER") {
		t.Fatalf("单条切换后产物应使用新模板，实际: %s", html)
	}
	if strings.Contains(html, "MARK-BEFORE") {
		t.Fatalf("单条切换后产物不应残留旧模板标记: %s", html)
	}

	list, err := f.templates.List(ctx, &contenttemplatedto.ListReq{ProjectID: f.projectID, EntityType: "product"})
	if err != nil {
		t.Fatalf("读取云模板列表失败: %v", err)
	}
	var defaults []string
	for _, tpl := range list {
		if tpl != nil && tpl.IsDefault {
			defaults = append(defaults, tpl.ID)
		}
	}
	if len(defaults) != 1 || defaults[0] != after.ID {
		t.Fatalf("设置页应只把绑定后的模板标为默认，实际 %v", defaults)
	}
}
