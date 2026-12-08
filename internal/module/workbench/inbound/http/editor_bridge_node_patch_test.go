package workbenchhttp

import (
	"strings"
	"testing"
)

// 画布节点级热更新的桥接契约：替换前后必须给旧控件收尾机会、给新控件重新增强，
// 节点样式按 data-node-style 逐节点同步。行为用例在 canvas_node_patch.test.cjs，
// 这里守的是「桥接层不许被改回只换 DOM、不管样式与生命周期」。
func TestEditorBridgeCarriesNodePatchLifecycle(t *testing.T) {
	src := editorBridgeJSSource
	for _, want := range []struct {
		snippet string
		why     string
	}{
		{"wb:node-dispose", "替换前要派发销毁事件，旧控件才有机会释放定时器与观察者"},
		{"wb:node-ready", "替换后要派发就绪事件"},
		{"syncNodeStyles", "节点样式要按 data-node-style 同步"},
		{"data-node-style", "样式块靠这个属性定位，改名会让同步落空"},
		{"WBUI", "新节点子树要重扫一遍才有控件绑定"},
	} {
		if !strings.Contains(src, want.snippet) {
			t.Errorf("桥接脚本缺少 %q：%s", want.snippet, want.why)
		}
	}
	if !strings.Contains(src, "bubbles: true") && !strings.Contains(src, "bubbles:!0") {
		t.Error(`桥接脚本缺少 "bubbles: true"（或压缩等价形式 "bubbles:!0"）：生命周期事件必须冒泡，页面级监听才收得到`)
	}
	// 画布内的替换行为（选中态/滚动保留、样式同步、删除分支）在真实 Chromium 里跑。
	if !strings.Contains(src, "wb:node-ready") {
		t.Error("桥接脚本缺少 wb:node-ready")
	}

	// 删除节点时只同步样式、不换 DOM：随后的整页刷新负责收敛结构。
	if !strings.Contains(src, "ev.data.removed") {
		t.Error("桥接脚本缺少 removed 分支：节点已删除时会去替换一个不存在的元素")
	}
}
