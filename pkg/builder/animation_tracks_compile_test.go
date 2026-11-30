package builder

import (
	"strings"
	"testing"

	"go_wp/internal/templates"
)

// animationTracksDoc 在真实 heading 节点上配三条关键帧轨道，走完整编译链：
// props 反序列化 → ValidateSpec/ValidateAdvanced → CompileAdvanced → 产物 CSS。
const animationTracksDoc = `{"settings":{"layout":{"mode":"full"},"base":{}},"root":[{"id":"h1","type":"core.heading","props":{"text":"动效标题","advanced":{"interaction":{"animationTracks":[{"name":"fade","durationMs":1000,"easing":"ease-out","frames":[{"offset":0,"opacity":"0"},{"offset":100,"opacity":"1"}]},{"name":"shift","durationMs":800,"frames":[{"offset":0,"transform":"translateY(30px)"},{"offset":100,"transform":"translateY(0px)"}]},{"name":"blur","durationMs":600,"frames":[{"offset":0,"filter":"blur(6px)"},{"offset":100,"filter":"none"}]}]}}},"children":[]}]}`

func TestAnimationTracksCompileEndToEnd(t *testing.T) {
	page, err := ParsePage([]byte(animationTracksDoc))
	if err != nil {
		t.Fatalf("ParsePage: %v", err)
	}
	set, err := templates.NewEmbeddedComponentSet()
	if err != nil {
		t.Fatalf("组件模板 Set: %v", err)
	}
	compiled, err := Compile(page, WithComponentSet(set))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	if n := strings.Count(compiled.CSS, "@keyframes sky-track-"); n != 3 {
		t.Errorf("应有 3 条 @keyframes，实际 %d:\n%s", n, compiled.CSS)
	}
	for _, want := range []string{
		"opacity: 0", "opacity: 1",
		"transform: translateY(30px)",
		"filter: blur(6px)", "filter: none",
		"animation: sky-track-",
	} {
		if !strings.Contains(compiled.CSS, want) {
			t.Errorf("产物缺少 %q:\n%s", want, compiled.CSS)
		}
	}
	// 完整编译链会跑 verifyAnimationRefs：轨道名必须由产物内的 @keyframes 定义，
	// 否则编译会直接失败。能走到断言说明引用校验已通过。
	if err := verifyAnimationRefs(compiled.CSS); err != nil {
		t.Errorf("关键帧引用校验失败: %v", err)
	}
}
