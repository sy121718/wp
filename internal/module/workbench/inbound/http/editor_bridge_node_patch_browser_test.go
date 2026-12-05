package workbenchhttp

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// 画布桥接的节点替换行为需要真实 Chromium（CustomEvent、replaceWith、滚动位置
// 都是浏览器行为）。本地按需显式开启，CI 由独立步骤装好 Chrome 后设置即可。
func TestEditorBridgeNodePatchRealBrowser(t *testing.T) {
	if os.Getenv("GOWP_EDITOR_BROWSER") != "1" {
		t.Skip("设置 GOWP_EDITOR_BROWSER=1 运行画布桥接浏览器回归")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("浏览器回归需要 Node.js: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, node, "--test", "editor_bridge_node_patch_browser.test.cjs").CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatalf("画布桥接浏览器回归失败: %v", err)
	}
}
