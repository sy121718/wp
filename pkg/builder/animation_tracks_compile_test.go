package builder

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"go_wp/internal/templates"
	"go_wp/pkg/builder/core"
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

func TestStaggerTracksFollowSiblingOrderAndCache(t *testing.T) {
	set := frontendComponentSet(t)
	cache := NewMemoryNodeCache(32)
	heading := func(id string) string {
		return fmt.Sprintf(`{"id":%q,"type":"core.heading","props":{"text":"标题","advanced":{"interaction":{"animationTracks":[{"name":"rise","staggerMs":90,"frames":[{"offset":0,"opacity":"0"},{"offset":100,"opacity":"1"}]}]}}}}`, id)
	}
	group := `{"id":"group","type":"core.container","props":{},"children":[` + heading("nested") + "," + heading("nested2") + "]}"
	for _, root := range []string{heading("first") + "," + group + "," + heading("last"), heading("last") + "," + group + "," + heading("first")} {
		doc := rootDoc("[" + root + "]")
		got := compileDoc(t, set, doc, WithNodeCache(cache)).CSS
		if got != compileDoc(t, set, doc).CSS {
			t.Fatal("重排后缓存返回旧交错延迟")
		}
		for index, n := range []int{2, 1, 1} {
			if strings.Count(got, fmt.Sprintf("--sky-track-index: %d", index)) != n {
				t.Fatalf("交错序号 %d 未按层重置，期望 %d 次", index, n)
			}
		}
	}
}

func TestPublishedEntrancesShareCSSWithoutScripts(t *testing.T) {
	opts := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithUISources(realUISources(t)), WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t)), WithCompileMode(CompileModePublish), WithContext(t.Context())}
	for _, name := range core.MotionChoices()["entrance"] {
		node := func(id string) string {
			return fmt.Sprintf(`{"id":%q,"type":"core.heading","props":{"text":"标题","advanced":{"interaction":{"entrance":%q}}}}`, id, name)
		}
		c, err := Compile(frontendPage(t, "["+node("item1")+","+node("item2")+"]"), opts...)
		if err != nil {
			t.Fatal(name, err)
		}
		if strings.Contains(renderOrFatal(t, c), "<script") || strings.Count(c.CSS, "@keyframes sky-"+name+" ") != 1 {
			t.Fatalf("%s 重复或缺少关键帧，或引入了脚本，CSS %v", name, regexp.MustCompile(`@keyframes [\w-]+`).FindAllString(c.CSS, 5))
		}
	}
}
