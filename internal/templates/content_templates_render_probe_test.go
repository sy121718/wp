package templates

import (
	"testing"

	"go_wp/pkg/facing"
)

// 内容模板列表页必须能用「错误事实」渲染：字段从成品句改成 Msg 后，
// 模板的字段访问与取词分支要真的跑得通（不能因为方法不识别而整页中断）。
// 取词走 render 注入的执行期 t（含位置参数分派），这里不重复给。
func TestContentTemplatesRendersMessageFacts(t *testing.T) {
	set := newAdminTitleSet(t)
	data := map[string]any{
		"lang": "zh-CN", "langs": LanguageOptions("zh-CN"), "csrf_token": "tok",
		"Title": "MsgContentTemplatesTitle", "Menu": "content-templates",
		"Projects": []any{}, "SelectedProject": "", "EntityType": "",
		"Err":   facing.Msg{Key: "hint.key", Fallback: "出错了"},
		"Ready": true, "Templates": []any{}, "TemplateCount": 0,
		"ImpactAvailable": false,
		"ImpactNote":      facing.Msg{Key: "impact.key", Fallback: "影响面不完整", Args: []string{"2"}},
		"NavGroups":       []any{}, "Buttons": map[string]bool{},
	}
	if _, err := render(t, set, "admin/contenttemplate/content_templates.html", data); err != nil {
		t.Fatalf("渲染失败：%v", err)
	}
}
