package workbenchhttp

import (
	"os"
	"strings"
	"testing"
)

// TestAddSlideSelectsNewSlide 守「＋加一屏」的选中落点：
//
// 追加空 core.container 后必须选中**新屏**。选中停在轮播本身时，父窗口收到的
// wb-insert-here 只会把组件插到轮播之后（shortcuts.ts 只对 core.container 判
// inside），用户点「插入组件」看着像没反应；选中新屏还会触发桥接层 revealSelected
// 把这屏滚进视口，加完就能直接往里拖。
func TestAddSlideSelectsNewSlide(t *testing.T) {
	const src = "../../../../../pkg/builder/editor/src/js/editor/methods/controls/misc.ts"
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("读取 %s: %v", src, err)
	}
	text := string(data)
	at := strings.Index(text, "function addSlide(")
	if at < 0 {
		t.Fatalf("misc.ts 里找不到 addSlide")
	}
	end := strings.Index(text[at:], "\n}\n")
	if end < 0 {
		t.Fatalf("addSlide 函数体没有闭合")
	}
	body := text[at : at+end]

	if !strings.Contains(body, "self.selectedId = node.id;") {
		t.Errorf("addSlide 没有选中新屏：\n%s", body)
	}
	if strings.Contains(body, "self.selectedId = parent.id;") {
		t.Errorf("addSlide 仍把选中留在轮播本身（组件会插到轮播外）：\n%s", body)
	}
}
