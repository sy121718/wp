package expandsearch

import (
	"testing"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder/core"
)

// 缺省几何与时长必须是确定值：组件面板未填值时也要有可展开的输入框与合理过渡。
func TestDefaultProps(t *testing.T) {
	p := Widget.Palette().DefaultProps
	if got := p["width"]; got != defaultWidth {
		t.Errorf("缺省宽度 = %v, 期望 %q", got, defaultWidth)
	}
	if got := p["duration"]; got != defaultDuration {
		t.Errorf("缺省时长 = %v, 期望 %d", got, defaultDuration)
	}
	if got := effectiveWidth(&Props{}); got != "320px" {
		t.Errorf("effectiveWidth(空) = %q, 期望 320px", got)
	}
	if got := effectiveDuration(&Props{}); got != 450 {
		t.Errorf("effectiveDuration(空) = %d, 期望 450", got)
	}
	if got := effectiveDuration(&Props{Duration: -1}); got != 450 {
		t.Errorf("effectiveDuration(负) = %d, 期望回落 450", got)
	}
	if got := effectiveWidth(&Props{Width: "50%"}); got != "50%" {
		t.Errorf("effectiveWidth(自定义) = %q, 期望 50%%", got)
	}
	if got := effectiveDuration(&Props{Duration: 800}); got != 800 {
		t.Errorf("effectiveDuration(自定义) = %d, 期望 800", got)
	}
}

// validateExtra 只校验自己的两个字段：宽度必须是安全 CSS 值，时长不能为负或过大。
func TestValidateExtra(t *testing.T) {
	cases := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空 props 合法", &Props{}, false},
		{"缺省宽度合法", &Props{Width: defaultWidth, Duration: defaultDuration}, false},
		{"百分比宽度合法", &Props{Width: "50%"}, false},
		{"自定义时长合法", &Props{Duration: 1200}, false},
		{"宽度含协议被拒绝", &Props{Width: "url(http://evil)"}, true},
		{"时长为负拒绝", &Props{Duration: -1}, true},
		{"时长过大拒绝", &Props{Duration: maxDuration + 1}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateExtra(tc.props, "n1")
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", tc.props, err, tc.wantErr)
			}
		})
	}
}

// Atom.Validate 走完整校验链，确认 ValidateExtra 真的接进组件注册。
func TestAtomValidate(t *testing.T) {
	raw, err := json.Marshal(&Props{Duration: -1})
	if err != nil {
		t.Fatal(err)
	}
	node := &core.Node{ID: "n1", Name: "展开搜索框", Type: Type, Props: raw}
	if err := Widget.Validate(node, map[string]bool{}); err == nil {
		t.Fatal("负时长应被 Atom.Validate 拒绝")
	}
	raw, err = json.Marshal(&Props{Width: "320px", Duration: 450})
	if err != nil {
		t.Fatal(err)
	}
	node = &core.Node{ID: "n2", Name: "展开搜索框", Type: Type, Props: raw}
	if err := Widget.Validate(node, map[string]bool{}); err != nil {
		t.Fatalf("合法 props 不应报错: %v", err)
	}
}
