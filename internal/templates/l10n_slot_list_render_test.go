package templates

import (
	"strings"
	"testing"
)

// l10nSlotListFacts 复刻槽位列表片段的渲染事实（纯 html 槽位走 Trix，其余走原生控件）。
type l10nSlotListFacts struct {
	ProjectID, EntityType, EntityID, Lang string
	Rows                                  []l10nTestSlot
}

// TestL10nSlotListRendersRichTextSlot 回归：html 槽位曾因为 block 参数用位置传参
// （Jet 报 `missing name for block parameter 'value'`）导致整页 HTTP 500；
// 同时断言富文本槽位的隐藏输入带 data-l10n-target，复制原文 / 套用记忆才找得到目标。
func TestL10nSlotListRendersRichTextSlot(t *testing.T) {
	data := map[string]any{
		"ProjectID":  "pr1",
		"EntityType": "article",
		"EntityID":   "a1",
		"Lang":       "en-US",
		"Rows": []l10nTestSlot{
			{Path: "title", Kind: "plain", Source: "夏季新品", Approved: "Summer picks", Version: 2, Synced: true},
			{Path: "body", Kind: "html", Source: "<p>正文</p>", Draft: "<p>Body</p>", DraftEngine: "ai", Version: 2, Missing: true},
			{Path: "route/slug", Kind: "slug", Source: "about-us", Version: 2, Missing: true},
		},
		"canAccess": func(path string, method ...string) bool {
			return len(method) > 0 && method[0] == "POST" &&
				(path == "/api/translations/ai" || path == "/api/translations/save" || path == "/api/translations/save-batch")
		},
	}
	// 测试环境不装载完整词库；只固定 slotSlug 一条译文，用来验证 route/slug
	// 确实命中槽位名映射，而不是把原始路径当标题。
	scope := groupDRenderScope()
	scope.Translate = func(key, fallback string) string {
		if key == "slotSlug" {
			return "路径片段"
		}
		return fallback
	}
	out, err := render(t, groupDSet(t), "admin/l10n/components/slot_list", data, scope)
	if err != nil {
		t.Fatalf("槽位列表渲染失败: %v", err)
	}

	// 富文本槽位：Trix 输入存在，且隐藏输入被 admin.ts 的 [data-l10n-target] 找得到。
	if !strings.Contains(out, `id="rich-texts-slot-1"`) {
		t.Fatalf("html 槽位应渲染 Trix 的隐藏输入：%s", out)
	}
	if !strings.Contains(out, `data-l10n-target="1"`) {
		t.Fatalf("富文本槽位的隐藏输入缺少 data-l10n-target，复制原文会静默失效：%s", out)
	}
	if !strings.Contains(out, `trix-editor input="rich-texts-slot-1"`) {
		t.Fatalf("html 槽位应挂上 trix-editor：%s", out)
	}
	// 普通槽位仍走原生控件，且目标标识不变。
	if !strings.Contains(out, `data-l10n-target="0"`) {
		t.Fatalf("普通槽位缺少 data-l10n-target：%s", out)
	}

	// 单卡动作各自成表：独立表单才有 CSRF 头，才不会 403；批量表单不包卡片。
	aiForm := strings.Index(out, `method="post" action="/api/translations/ai"`)
	clearForm := strings.Index(out, `method="post" action="/api/translations/save"`)
	batchForm := strings.Index(out, `id="l10n-batch-form"`)
	if aiForm < 0 || clearForm < 0 || batchForm < 0 {
		t.Fatalf("AI / 回退 / 批量三个提交入口都必须存在：%s", out)
	}
	if !strings.Contains(out[:batchForm], "卡片") && strings.Count(out, "data-write") < 3 {
		t.Fatalf("三个写入口都要声明 data-write（否则没有 CSRF 头）：%s", out)
	}
	for _, want := range []string{`name="csrf_token"`, `name="action" value="clear"`, `name="action" value="enqueue"`} {
		if !strings.Contains(out, want) {
			t.Errorf("槽位列表缺少 %q", want)
		}
	}

	// 页面实体的 route/slug 命中中文槽位名，而不是把原始路径当标题。
	if !strings.Contains(out, `<h2 class="card-title">路径片段</h2>`) {
		t.Errorf("route/slug 槽位应显示中文名「路径片段」：%s", out)
	}
	// 单卡 AI 翻译只回写本卡结果区，不再用整块 #l10n-slots 换掉槽位编辑器。
	ai := out[aiForm:]
	if end := strings.Index(ai, "</form>"); end >= 0 {
		ai = ai[:end]
	}
	if !strings.Contains(ai, `data-write-target="result"`) || !strings.Contains(ai, `<div data-write-result></div>`) {
		t.Errorf("单卡 AI 翻译必须声明卡内结果区：%s", ai)
	}
	if strings.Contains(ai, `#l10n-slots`) {
		t.Errorf("单卡 AI 翻译不能以整块槽位列表为交换目标：%s", ai)
	}
	if strings.Contains(out, "richEditorIn(") {
		t.Errorf("模板源码泄漏到渲染结果：block 未被求值")
	}
}
