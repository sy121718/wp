package stepper

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
	json "go_wp/pkg/jsonx"
)

func props(t *testing.T, raw string) *Props {
	t.Helper()
	var p Props
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("解析 props 失败: %v", err)
	}
	return &p
}

// cssBlockOf 取出某个选择器的规则块（从「选择器 {」到配对的 }），用于断言块内声明。
func cssBlockOf(css, sel string) string {
	i := strings.Index(css, sel+" {")
	if i < 0 {
		return ""
	}
	depth, j := 0, i
	for ; j < len(css); j++ {
		switch css[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return css[i : j+1]
			}
		}
	}
	return css[i:]
}

func TestBuildViewStates(t *testing.T) {
	p := props(t, `{"current":3,"steps":[{"label":"填写"},{"label":"确认"},{"label":"支付"},{"label":"完成"}]}`)
	v := BuildView(p)
	if len(v.Steps) != 4 {
		t.Fatalf("步骤数 = %d, want 4", len(v.Steps))
	}
	// current=3：前两步已完成、第三步当前、第四步未到达。
	want := []struct{ done, cur bool }{{true, false}, {true, false}, {false, true}, {false, false}}
	for i, w := range want {
		if v.Steps[i].Done != w.done || v.Steps[i].Current != w.cur {
			t.Errorf("第 %d 步(done=%v,cur=%v) want (done=%v,cur=%v)", i+1,
				v.Steps[i].Done, v.Steps[i].Current, w.done, w.cur)
		}
	}
	if v.Steps[3].IsLast != true || v.Steps[2].IsLast != false {
		t.Error("IsLast 只在最后一步为真")
	}
	// 进度 = (3-1)/(4-1) = 66%
	if v.Progress != 66 {
		t.Errorf("Progress = %d, want 66", v.Progress)
	}
}

func TestProgressSingleAndFirst(t *testing.T) {
	if v := BuildView(props(t, `{"steps":[{"label":"唯一"}]}`)); v.Progress != 0 {
		t.Errorf("单步骤进度应为 0，实际 %d", v.Progress)
	}
	if v := BuildView(props(t, `{"current":1,"steps":[{"label":"A"},{"label":"B"}]}`)); v.Progress != 0 {
		t.Errorf("第一步进度应为 0，实际 %d", v.Progress)
	}
	if v := BuildView(props(t, `{"current":2,"steps":[{"label":"A"},{"label":"B"}]}`)); v.Progress != 100 {
		t.Errorf("最后一步进度应为 100，实际 %d", v.Progress)
	}
}

func TestEffectiveCurrentClamp(t *testing.T) {
	p := props(t, `{"current":9,"steps":[{"label":"A"},{"label":"B"}]}`)
	if got := effectiveCurrent(p); got != 2 {
		t.Errorf("越界当前步应夹到 2，实际 %d", got)
	}
	p0 := props(t, `{"steps":[{"label":"A"},{"label":"B"}]}`)
	if got := effectiveCurrent(p0); got != defaultCurrent {
		t.Errorf("空当前步应为默认 %d，实际 %d", defaultCurrent, got)
	}
}

func TestValidateCurrentOutOfRange(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"current":5,"steps":[{"label":"A"},{"label":"B"}]}`)}
	err := c.ValidateSelf(node, map[string]bool{})
	if err == nil {
		t.Fatal("当前步超出步骤数应报错")
	}
	if !strings.Contains(err.Error(), "超出范围") {
		t.Errorf("错误信息应说明超出范围，实际: %v", err)
	}
}

func TestValidateEmptyAndTooMany(t *testing.T) {
	c := &Component{}
	empty := &core.Node{ID: "n1", Type: Type, Props: []byte(`{}`)}
	if err := c.ValidateSelf(empty, map[string]bool{}); err == nil {
		t.Fatal("无步骤应报未完成")
	}
	var b strings.Builder
	b.WriteString(`{"current":1,"steps":[`)
	for i := 0; i < maxSteps+1; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"label":"S"}`)
	}
	b.WriteString(`]}`)
	tooMany := &core.Node{ID: "n1", Type: Type, Props: []byte(b.String())}
	if err := c.ValidateSelf(tooMany, map[string]bool{}); err == nil {
		t.Fatal("超过步骤上限应报错")
	}
}

func TestValidateEmptyLabel(t *testing.T) {
	c := &Component{}
	node := &core.Node{ID: "n1", Type: Type, Props: []byte(`{"steps":[{"label":"A"},{"label":"  "}]}`)}
	if err := c.ValidateSelf(node, map[string]bool{}); err == nil {
		t.Fatal("空步骤名应报错")
	}
}

func TestCompileCSSStatesAndTokens(t *testing.T) {
	var b core.CSSBuckets
	p := props(t, `{"current":2,"steps":[{"label":"A"},{"label":"B"},{"label":"C"}],"animate":true}`)
	compileCSS("t", p, &b)
	css := b.String()
	for _, want := range []string{
		".sky-c-t {",
		".sky-c-t .sky-step {",
		".sky-c-t .sky-step-dot {",
		"--sky-step-dot: 28px",
		"var(--sky-c-primary, #2563eb)", // done/active 兜底
		"var(--sky-c-border, #e5e7eb)",  // line 兜底
		".sky-c-t .sky-step.is-done .sky-step-dot",
		".sky-c-t .sky-step.is-current .sky-step-dot",
		"sky-stepper-grow",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("CSS 缺少 %q\n%s", want, css)
		}
	}
}

func TestCompileCSSVerticalAndHiddenLabels(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("v", props(t, `{"current":1,"orientation":"vertical","labelPosition":"hidden","steps":[{"label":"A"},{"label":"B"}]}`), &b)
	css := b.String()
	if !strings.Contains(css, "flex-direction: column") {
		t.Error("竖向应输出 flex-direction: column")
	}
	if !strings.Contains(css, "display: none") {
		t.Errorf("隐藏文字应输出 display:none\n%s", css)
	}
}

func TestDotSizeCustom(t *testing.T) {
	var b core.CSSBuckets
	compileCSS("d", props(t, `{"current":1,"dotSize":40,"steps":[{"label":"A"}]}`), &b)
	if !strings.Contains(b.String(), "--sky-step-dot: 40px") {
		t.Error("自定义圆点尺寸应写入变量")
	}
}
