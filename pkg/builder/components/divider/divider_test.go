package divider

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	"go_wp/pkg/l10n"
)

func TestValidateExtra(t *testing.T) {
	inset := func(kind string) Inset { return Inset{Kind: kind} }
	tests := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空 props 合法", &Props{}, false},
		{"线粗合法", &Props{Weight: "2px"}, false},
		{"线粗非注入宽松放行", &Props{Weight: "abc"}, false},
		{"线粗注入非法", &Props{Weight: "1px;background:red"}, true},
		{"颜色合法", &Props{Color: "#333"}, false},
		{"颜色非法", &Props{Color: "red;"}, true},
		{"宽度合法", &Props{Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "50%"}}}, false},
		{"宽度非注入宽松放行", &Props{Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "110%"}}}, false},
		{"宽度注入非法", &Props{Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "50%;"}}}, true},
		{"text 嵌入缺文案", &Props{Inset: inset(InsetText)}, true},
		{"text 嵌入有文案", &Props{Inset: Inset{Kind: InsetText, Text: "或"}}, false},
		{"icon 嵌入合法(旧值 star)", &Props{Inset: Inset{Kind: InsetIcon, IconName: "star"}}, false},
		{"icon 嵌入合法(旧值 dot)", &Props{Inset: Inset{Kind: InsetIcon, IconName: "dot"}}, false},
		{"icon 嵌入合法(全量图标库)", &Props{Inset: Inset{Kind: InsetIcon, IconName: "sparkles"}}, false},
		{"icon 嵌入缺图标", &Props{Inset: inset(InsetIcon)}, true},
		{"icon 嵌入非法图标", &Props{Inset: Inset{Kind: InsetIcon, IconName: "no-such-icon-xyz"}}, true},
		{"嵌入间距非法", &Props{Inset: Inset{Kind: InsetText, Text: "或", Spacing: "10px;"}}, true},
		{"嵌入字号合法", &Props{Inset: Inset{Kind: InsetText, Text: "或", FontSize: "14px"}}, false},
		{"嵌入字号注入非法", &Props{Inset: Inset{Kind: InsetText, Text: "或", FontSize: "1em;"}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := testValidateGeometry(tt.props, "n1")
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tt.props, err, tt.wantErr)
			}
		})
	}
}

func TestCompileCSS(t *testing.T) {
	tests := []struct {
		name  string
		props *Props
		wants []string
		not   []string
	}{
		{
			name:  "纯线缺省 solid 1px currentColor",
			props: &Props{},
			wants: []string{"border-top: 1px solid currentColor", "margin: 0"},
		},
		{
			name:  "dashed 线型",
			props: &Props{Style: LineDashed},
			wants: []string{"border-top: 1px dashed currentColor"},
		},
		{
			name:  "double 缺省权重提升到 3px",
			props: &Props{Style: LineDouble},
			wants: []string{"border-top: 3px double currentColor"},
		},
		{
			name:  "自定义颜色与权重",
			props: &Props{Weight: "2px", Color: "#f00"},
			wants: []string{"border-top: 2px solid #f00"},
		},
		{
			name:  "text 嵌入居中 flex 等分",
			props: &Props{Inset: Inset{Kind: InsetText, Text: "或"}},
			wants: []string{"display: flex", "flex: 1", ".dt-inset"},
		},
		{
			name:  "text 嵌入靠左 flex 0.5/1.5",
			props: &Props{Inset: Inset{Kind: InsetText, Text: "或", Position: PosLeft}},
			wants: []string{"flex: 0.5", "flex: 1.5"},
		},
		{
			name:  "宽度 50% 左对齐",
			props: &Props{Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "50%"}}, Align: "left"},
			wants: []string{"width: 50%", "margin-right: auto", ".sky-c-n1.sky-c-n1 {"},
			not:   []string{"margin-left: 0"},
		},
		{
			name:  "宽度右对齐",
			props: &Props{Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "50%"}}, Align: "right"},
			wants: []string{"width: 50%", "margin-left: auto"},
			not:   []string{"margin-right: auto"},
		},
		{
			name:  "未设宽度右对齐兜底半宽",
			props: &Props{Align: "right"},
			wants: []string{"width: 50%", "margin-left: auto"},
		},
		{
			name:  "未设宽度居中不产出对齐与兜底宽度",
			props: &Props{Align: "center"},
			not:   []string{"margin-left: auto", "margin-right: auto", "width: 50%"},
		},
		{
			name:  "宽度 auto 时保留作者外边距",
			props: &Props{Align: "right", Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "auto"}}},
			not:   []string{"margin-left: auto"},
		},
		{
			name:  "宽度 100% 时保留作者外边距",
			props: &Props{Align: "center", Advanced: core.AdvancedProps{Width: core.ResponsiveString{Desktop: "100%"}}},
			not:   []string{"margin-left: auto", "margin-right: auto"},
		},
		{
			name:  "有嵌入且未设宽度右对齐兜底半宽",
			props: &Props{Align: "right", Inset: Inset{Kind: InsetText, Text: "或"}},
			wants: []string{"width: 50%", "margin-left: auto"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := &core.CSSBuckets{}
			testCompileGeometryCSS("n1", tt.props, b)
			css := b.String()
			for _, want := range tt.wants {
				if !strings.Contains(css, want) {
					t.Errorf("CSS 缺少 %q\n%s", want, css)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(css, n) {
					t.Errorf("CSS 不应包含 %q\n%s", n, css)
				}
			}
		})
	}
}

// 缺陷 4 的核对：Translatable 声明的是扁平字段名 text，值路径由 collectValue 按
// json key 递归命中（inset.text）；core 的收集规则禁止点号，写 inset.text 会被直接拒绝。
func TestTranslatableFieldResolvesNestedInsetText(t *testing.T) {
	if err := core.ValidateTranslatable(&Props{}, Widget.Translatable()); err != nil {
		t.Fatalf("Translatable 声明必须通过校验: %v", err)
	}
	if err := core.ValidateTranslatable(&Props{}, []string{"inset.text"}); err == nil {
		t.Fatal("点号路径必须被拒绝（core.ValidateTranslatable 的字段名规则）")
	}
	meta, ok := core.TranslatableFieldMeta(Type, "text")
	if !ok {
		t.Fatal("text 未解析到控件元数据")
	}
	if meta.Kind != l10n.KindText || meta.MaxLen != 50 || meta.Control != core.ControlText {
		t.Fatalf("text 元数据 = %+v，期望 kind=text/maxRunes=50/control=text", meta)
	}
}

func TestDividerIconControlAndFullCatalogRender(t *testing.T) {
	controls, err := core.ParseControls(&Props{})
	if err != nil {
		t.Fatalf("ParseControls 失败: %v", err)
	}
	var found bool
	for _, c := range controls {
		if c.Key == "inset.iconName" {
			found = true
			if c.Kind != core.ControlIcon || core.ShowIfExpr(c.ShowIf) != "inset.kind:icon" {
				t.Fatalf("inset.iconName 控件不符: %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("缺少 inset.iconName 控件")
	}
	for _, name := range []string{"star", "diamond", "dot", "sparkles"} {
		v := BuildView(&Props{Inset: Inset{Kind: InsetIcon, IconName: name}})
		if !v.IsInset || v.IsText || strings.TrimSpace(v.InsetIconContent) == "" {
			t.Fatalf("图标 %q 未渲染出 SVG 路径: %+v", name, v)
		}
	}
}
