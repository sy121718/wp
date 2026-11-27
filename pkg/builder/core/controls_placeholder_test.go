package core

import (
	"testing"

	"go_wp/pkg/jsonx"
)

// 渐变这类取值自带逗号：ct tag 若按逗号盲切，placeholder= 会被劈成几段，
// 残段落进默认分支变成假的 select 选项 —— 检查器里凭空多出几个选项。
type placeholderProps struct {
	Gradient string `json:"gradient" ct:"safe,maxlen=300,sec=border,label=渐变边框,placeholder=linear-gradient(90deg,#f43f5e,#3b82f6),help=流动动画仅支持 conic-gradient 渐变"`
	Title    string `json:"title" ct:"input,label=标题"`
}

func TestControlPlaceholderSurvivesCommas(t *testing.T) {
	controls, err := ParseControls(&placeholderProps{})
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if len(controls) != 2 {
		t.Fatalf("控件数不符: %d", len(controls))
	}
	g := controls[0]
	if g.Placeholder != "linear-gradient(90deg,#f43f5e,#3b82f6)" {
		t.Errorf("placeholder 被切坏了: %q", g.Placeholder)
	}
	if g.Help != "流动动画仅支持 conic-gradient 渐变" {
		t.Errorf("help 不符: %q", g.Help)
	}
	if len(g.Options) != 0 {
		t.Errorf("提示参数不该变成选项: %+v", g.Options)
	}
	if ttl := controls[1]; ttl.Placeholder != "" || ttl.Help != "" {
		t.Errorf("未声明提示的字段不该带上提示: %q %q", ttl.Placeholder, ttl.Help)
	}
}

func TestSchemaJSONCarriesPlaceholder(t *testing.T) {
	raw, err := SchemaJSON(&placeholderProps{})
	if err != nil {
		t.Fatalf("生成 schema 失败: %v", err)
	}
	var items []ControlSchema
	if err := jsonx.Unmarshal(raw, &items); err != nil {
		t.Fatalf("解析 schema 失败: %v", err)
	}
	// 条目按 section 排序（content 在前），按 key 取而不是按位置。
	var found bool
	for _, it := range items {
		if it.Key == "gradient" {
			found = true
			if it.Placeholder == "" || it.Help == "" {
				t.Fatalf("schema 未透传 placeholder/help: %+v", it)
			}
		}
	}
	if !found {
		t.Fatalf("schema 缺少 gradient 控件: %s", raw)
	}
}
