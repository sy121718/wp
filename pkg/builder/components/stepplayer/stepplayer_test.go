package stepplayer

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

func TestParseSteps(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want []string
	}{
		{"缺省无步骤", "", nil},
		{"全角逗号分隔", "设计，开发，上线", []string{"设计", "开发", "上线"}},
		{"中英逗号混用并去空段", " 设计, ，开发, ,上线 ", []string{"设计", "开发", "上线"}},
		{"单步", "仅一步", []string{"仅一步"}},
		{"纯逗号视为无步骤", ",,,", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := parseSteps(c.raw)
			if len(got) != len(c.want) {
				t.Fatalf("parseSteps(%q)=%v, want=%v", c.raw, got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("parseSteps(%q)[%d]=%q, want=%q", c.raw, i, got[i], c.want[i])
				}
			}
		})
	}
}

func TestDefaultProps(t *testing.T) {
	// 默认形状必须有内容、合法方向与合法当前步，拖入即可看到三步高亮第一步。
	d := Widget.Spec.DefaultProps
	if d["orientation"] != OrientationHorizontal {
		t.Fatalf("默认方向应是横向, got=%v", d["orientation"])
	}
	if d["current"] != 1 {
		t.Fatalf("默认当前步应为 1, got=%v", d["current"])
	}
	if n := len(parseSteps(d["steps"].(string))); n != 3 {
		t.Fatalf("默认应有 3 个步骤, got=%d", n)
	}
	v := BuildView(&Props{
		Steps:       d["steps"].(string),
		Current:     d["current"].(int),
		Orientation: d["orientation"].(string),
	})
	if !v.Visible || len(v.Steps) != 3 {
		t.Fatalf("默认视图应可见且有 3 步: %+v", v)
	}
	if !v.Steps[0].Current || v.Steps[1].State != StepTodo || v.Steps[2].State != StepTodo {
		t.Fatalf("默认当前步应是第一步，其余待办: %+v", v.Steps)
	}
}

func TestValidateExtra(t *testing.T) {
	cases := []struct {
		name    string
		props   *Props
		wantErr bool
	}{
		{"空 props 合法（静态组件允许无步骤）", &Props{}, false},
		{"三步当前第一步合法", &Props{Steps: "A,B,C", Current: 1}, false},
		{"三步当前第三步合法", &Props{Steps: "A,B,C", Current: 3}, false},
		{"当前步为 0 拒绝", &Props{Steps: "A,B", Current: 0}, true},
		{"当前步为负拒绝", &Props{Steps: "A,B", Current: -1}, true},
		{"当前步超出步骤数拒绝", &Props{Steps: "A,B,C", Current: 4}, true},
		{"全角逗号按 3 步计数", &Props{Steps: "甲，乙，丙", Current: 3}, false},
		{"全角逗号越界拒绝", &Props{Steps: "甲，乙，丙", Current: 4}, true},
		{"标题超长拒绝", &Props{Steps: strings.Repeat("步", 201)}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateExtra(c.props, "n1")
			if (err != nil) != c.wantErr {
				t.Fatalf("validateExtra(%+v) err=%v, wantErr=%v", c.props, err, c.wantErr)
			}
		})
	}
}

func TestBuildView(t *testing.T) {
	v := BuildView(&Props{Steps: "A，B,C", Current: 2, ShowNumbers: true})
	if v.Count != "3" || v.Now != "2" || v.Vertical {
		t.Fatalf("视图概要错误: %+v", v)
	}
	if len(v.Steps) != 3 {
		t.Fatalf("应有 3 步, got=%d", len(v.Steps))
	}
	for i, want := range []struct {
		state   string
		current bool
		done    bool
	}{
		{StepDone, false, true},
		{StepCurrent, true, false},
		{StepTodo, false, false},
	} {
		s := v.Steps[i]
		if s.State != want.state || s.Current != want.current || s.Done != want.done {
			t.Fatalf("第 %d 步状态=%+v, want=%+v", i, s, want)
		}
		if !s.ShowNumber || s.Number != string(rune('1'+i)) || s.Label != "ABC"[i:i+1] {
			t.Fatalf("第 %d 步展示数据错误: %+v", i, s)
		}
	}

	vertical := BuildView(&Props{Steps: "A,B", Current: 1, Orientation: OrientationVertical})
	if !vertical.Vertical || vertical.Steps[0].ShowNumber {
		t.Fatalf("纵向 / 默认序号开关错误: %+v", vertical)
	}
}

func TestNoSteps(t *testing.T) {
	// 无步骤是静态组件的合法空态：视图不可见，BuildView 不产生步骤，CSS 不 panic。
	for _, p := range []*Props{
		{},
		{Steps: " , , ", Current: 3, ShowNumbers: true},
	} {
		v := BuildView(p)
		if v.Visible || v.Count != "0" || v.Now != "0" || len(v.Steps) != 0 {
			t.Fatalf("无步骤应输出空视图, got=%+v", v)
		}
		var b core.CSSBuckets
		compileCSS("n1", p, &b)
		if !strings.Contains(b.String(), ".sky-c-n1 {") {
			t.Fatalf("无步骤仍需基础样式: %s", b.String())
		}
	}
}

func TestCompileCSS(t *testing.T) {
	horizontal := BuildView(&Props{Steps: "A,B", Current: 1})
	if horizontal.Vertical {
		t.Fatal("默认应为横向")
	}
	var b core.CSSBuckets
	compileCSS("n1", &Props{Steps: "A,B", Current: 1}, &b)
	css := b.String()
	for _, want := range []string{
		".sky-c-n1 {",
		".sky-c-n1 .sky-stepplayer-item.is-done .sky-stepplayer-dot {",
		".sky-c-n1 .sky-stepplayer-item.is-current .sky-stepplayer-dot {",
		"@keyframes sky-stepplayer-pulse {",
		"@media (hover: hover) {",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}

	var vb core.CSSBuckets
	compileCSS("t", &Props{Steps: "A,B", Current: 1, Orientation: OrientationVertical}, &vb)
	vcss := vb.String()
	for _, want := range []string{
		".sky-c-t .sky-stepplayer-item.is-current .sky-stepplayer-dot {",
		"flex-direction: column",
	} {
		if !strings.Contains(vcss, want) {
			t.Errorf("纵向 CSS 缺少 %q\n%s", want, vcss)
		}
	}
}
