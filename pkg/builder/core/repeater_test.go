package core

import (
	"strings"
	"testing"
)

func TestAlignedRepeaterRejectsDrift(t *testing.T) {
	type entry struct {
		Title string `json:"title"`
		Open  bool   `json:"open"`
	}
	type props struct {
		Items []entry `json:"items"`
		Text  string  `json:"text"`
	}
	valid := AlignedRepeaterSpec{AlignKey: "items", Field: "title", Noun: "项", Label: "标题", AddText: "添加"}
	for _, tc := range []struct {
		name string
		edit func(*AlignedRepeaterSpec)
		want string
	}{
		{"数组键拼错", func(s *AlignedRepeaterSpec) { s.AlignKey = "tabs" }, "props.tabs"},
		{"标量冒充数组", func(s *AlignedRepeaterSpec) { s.AlignKey = "text" }, "结构体数组"},
		{"文案键拼错", func(s *AlignedRepeaterSpec) { s.Field = "label" }, "[].label"},
		{"布尔冒充文案", func(s *AlignedRepeaterSpec) { s.Field = "open" }, "字符串"},
		{"附加字段不存在", func(s *AlignedRepeaterSpec) { s.Extra = []RepeaterExtra{{Key: "opened", Label: "展开"}} }, "[].opened"},
		{"附加字段类型错误", func(s *AlignedRepeaterSpec) { s.Extra = []RepeaterExtra{{Key: "title", Label: "标题"}} }, "重复"},
		{"重复附加字段", func(s *AlignedRepeaterSpec) {
			s.Extra = []RepeaterExtra{{Key: "open", Label: "展开"}, {Key: "open", Label: "展开"}}
		}, "重复"},
		{"文本字段配布尔字段", func(s *AlignedRepeaterSpec) { s.Extra = []RepeaterExtra{{Key: "open", Label: "展开", Kind: "text"}} }, "字符串字段"},
		{"未知控件类型", func(s *AlignedRepeaterSpec) { s.Extra = []RepeaterExtra{{Key: "open", Label: "展开", Kind: "date"}} }, "不支持"},
		{"缺少显示名", func(s *AlignedRepeaterSpec) { s.Noun = "" }, "不能为空"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := valid
			tc.edit(&spec)
			if err := ValidateAlignedRepeater(&props{}, spec); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("应拒绝 %s，实际 %v", tc.want, err)
			}
		})
	}
	valid.Extra = []RepeaterExtra{{Key: "open", Label: "展开"}}
	if err := ValidateAlignedRepeater(&props{}, valid); err != nil {
		t.Fatal(err)
	}
	// 字符串类附加字段按声明类型校验。
	type richEntry struct {
		Label string `json:"label"`
		Icon  string `json:"icon"`
		Link  string `json:"link"`
		Open  bool   `json:"open"`
	}
	type richProps struct {
		Items []richEntry `json:"items"`
	}
	rich := AlignedRepeaterSpec{AlignKey: "items", Field: "label", Noun: "项", Label: "标题", AddText: "添加",
		Extra: []RepeaterExtra{
			{Key: "icon", Label: "图标", Kind: "icon"},
			{Key: "link", Label: "链接", Kind: "url"},
			{Key: "open", Label: "展开"},
		}}
	if err := ValidateAlignedRepeater(&richProps{}, rich); err != nil {
		t.Fatalf("字符串类附加字段应通过: %v", err)
	}

	// 行内下拉 + 条件显示：select 必须有选项，条件只能引用同行的 select。
	type actionEntry struct {
		Label string `json:"label"`
		Kind  string `json:"kind"`
		URL   string `json:"url"`
		Image string `json:"image"`
	}
	type actionProps struct {
		Items []actionEntry `json:"items"`
	}
	action := AlignedRepeaterSpec{AlignKey: "items", Field: "label", Noun: "操作", Label: "名称", AddText: "添加", Plain: true,
		Extra: []RepeaterExtra{
			{Key: "kind", Label: "行为", Kind: "select", Options: []RepeaterOption{{Value: "link", Label: "链接"}, {Value: "qr", Label: "二维码"}}},
			{Key: "url", Label: "链接", Kind: "text", ShowWhen: &RepeaterShowWhen{Key: "kind", Values: []string{"link"}}},
			{Key: "image", Label: "图片", Kind: "media", ShowWhen: &RepeaterShowWhen{Key: "kind", Values: []string{"qr"}}},
		}}
	if err := ValidateAlignedRepeater(&actionProps{}, action); err != nil {
		t.Fatalf("下拉与条件字段应通过: %v", err)
	}
	bad := action
	bad.Extra = []RepeaterExtra{{Key: "kind", Label: "行为", Kind: "select"}}
	if err := ValidateAlignedRepeater(&actionProps{}, bad); err == nil || !strings.Contains(err.Error(), "没有任何选项") {
		t.Fatalf("无选项的下拉必须失败，实际 %v", err)
	}
	bad = action
	bad.Extra = []RepeaterExtra{
		{Key: "kind", Label: "行为", Kind: "select", Options: []RepeaterOption{{Value: "link"}}},
		{Key: "url", Label: "链接", Kind: "text", ShowWhen: &RepeaterShowWhen{Key: "kind", Values: []string{"link"}}},
	}
	if err := ValidateAlignedRepeater(&actionProps{}, bad); err != nil {
		t.Fatalf("条件引用同行下拉应通过: %v", err)
	}
	bad = action
	bad.Extra = []RepeaterExtra{
		{Key: "url", Label: "链接", Kind: "text", ShowWhen: &RepeaterShowWhen{Key: "kind", Values: []string{"link"}}},
	}
	if err := ValidateAlignedRepeater(&actionProps{}, bad); err == nil || !strings.Contains(err.Error(), "select") {
		t.Fatalf("条件引用不存在的下拉必须失败，实际 %v", err)
	}
	if err := ValidateAlignedRepeater(nil, valid); err == nil {
		t.Fatal("缺 PropsSpec 必须失败")
	}
}

type invalidRepeaterComponent struct{}

func (*invalidRepeaterComponent) Type() string                          { return "test.invalidRepeater" }
func (*invalidRepeaterComponent) Validate(*Node, map[string]bool) error { return nil }
func (*invalidRepeaterComponent) AlignedRepeater() AlignedRepeaterSpec  { return AlignedRepeaterSpec{} }

// 新增的四种行内控件：前三种要求字符串字段，number 要求数值字段。
func TestAlignedRepeaterNewKinds(t *testing.T) {
	type entry struct {
		Label string  `json:"label"`
		Color string  `json:"color"`
		Body  string  `json:"body"`
		At    string  `json:"at"`
		Price float64 `json:"price"`
	}
	type props struct {
		Items []entry `json:"items"`
	}
	spec := AlignedRepeaterSpec{AlignKey: "items", Field: "label", Noun: "项", Label: "名称", AddText: "添加",
		Extra: []RepeaterExtra{
			{Key: "color", Label: "颜色", Kind: "color"},
			{Key: "body", Label: "正文", Kind: "richtext"},
			{Key: "at", Label: "时间", Kind: "datetime"},
			{Key: "price", Label: "价格", Kind: "number"},
		}}
	if err := ValidateAlignedRepeater(&props{}, spec); err != nil {
		t.Fatalf("新控件类型应通过: %v", err)
	}
	// number 配字符串字段必须拒绝。
	bad := spec
	bad.Extra = []RepeaterExtra{{Key: "color", Label: "颜色", Kind: "number"}}
	if err := ValidateAlignedRepeater(&props{}, bad); err == nil || !strings.Contains(err.Error(), "数值字段") {
		t.Fatalf("number 配字符串字段必须失败，实际 %v", err)
	}
}

func TestRegisterRejectsInvalidRepeater(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("声明错误必须在 Register 时失败")
		}
		if _, err := Lookup("test.invalidRepeater"); err == nil {
			t.Fatal("非法组件不得写入注册表")
		}
	}()
	Register(&invalidRepeaterComponent{}, fakeNodeView)
}
