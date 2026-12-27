package builder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestComponentNativeBaseline 固化 T55-B 的「已达标」四项，防止后续改动退回手写实现。
//
// 本轮瘦身只有弹窗需要动手改（details → dialog）；另外三项在动手前就已经是原生形态，
// 但当时没有任何判据守着，改回去也不会有人发现。这里把事实写成断言。
func TestComponentNativeBaseline(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join("components", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("读取 %s: %v", rel, err)
		}
		return string(content)
	}

	t.Run("accordion 用原生 details name 做组内互斥", func(t *testing.T) {
		jet := read("accordion/accordion.html")
		if !strings.Contains(jet, "<details") || !strings.Contains(jet, "<summary") {
			t.Fatal("手风琴应使用原生 details/summary")
		}
		// name 必须随节点变化：同一个 name 会让页面上所有手风琴互相排他。
		if !strings.Contains(jet, `name="sky-acc-{{ .NodeID }}"`) {
			t.Fatal("手风琴的 details name 应绑定到节点 ID（同页多实例互不干扰）")
		}
	})

	t.Run("容器查询由 container-type 声明", func(t *testing.T) {
		css := read("container/container.css")
		if !strings.Contains(css, "container-type: inline-size") {
			t.Fatal("container 组件应声明 container-type: inline-size")
		}
		card := read("card/card.css")
		if !strings.Contains(card, "@container") {
			t.Fatal("card 应使用 @container 响应自身宽度，而不是媒体查询")
		}
	})

	t.Run("入场动效走 scroll-driven timeline", func(t *testing.T) {
		css := read("timeline/timeline.css")
		if !strings.Contains(css, "animation-timeline") {
			t.Fatal("timeline 组件应使用 animation-timeline")
		}
		groups, err := os.ReadFile("core/groups.go")
		if err != nil {
			t.Fatalf("读取 core/groups.go: %v", err)
		}
		if !strings.Contains(string(groups), `"view()"`) {
			t.Fatal("入场动效应以 view() 时间线驱动（滚动联动），而不是 JS 观察器")
		}
	})

	t.Run("弹窗已是原生 dialog 且不再自绘遮罩", func(t *testing.T) {
		for _, rel := range []string{"dialog/dialog.html", "bottomsheet/bottomsheet.html"} {
			jet := read(rel)
			if strings.Contains(jet, "<details") || strings.Contains(jet, "-backdrop") {
				t.Fatalf("%s 不应再有 details 与手写遮罩元素", rel)
			}
			if !strings.Contains(jet, "<dialog") {
				t.Fatalf("%s 应使用原生 <dialog>", rel)
			}
		}
	})
}
