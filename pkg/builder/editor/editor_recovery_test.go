package editor_test

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func editorRecoveryNode(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		if (os.Getenv("CI") != "" && os.Getenv("CI") != "false" && os.Getenv("CI") != "0") || os.Getenv("GOWP_REQUIRE_NODE") == "1" {
			t.Fatalf("编辑器回归需要 Node.js，CI 或 GOWP_REQUIRE_NODE=1 时缺失必须失败: %v", err)
		}
		t.Skip("本地未安装 Node.js；设置 GOWP_REQUIRE_NODE=1 将缺失视为失败")
	}
	return node
}

func runEditorRecoveryNode(t *testing.T, timeout time.Duration, files ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	args := append([]string{"--test"}, files...)
	cmd := exec.CommandContext(ctx, editorRecoveryNode(t), args...)
	output, err := cmd.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatalf("编辑器 Node 回归失败 (%s): %v", strings.Join(files, ", "), err)
	}
}

// 普通包测试自动守住几何日志和检查器的共享恢复链。
func TestEditorRecoveryNode(t *testing.T) {
	runEditorRecoveryNode(t, time.Minute, "geometry-journal.test.cjs", "geometry-inspector.test.cjs", "history-undo.test.cjs")
}

// W1-06：几何字段收窄与导航面板副本编辑。文本属性不再触发隐藏 iframe 测量，
// navPanel 改副本后提交必须标 dirty 并进入撤销栈。
func TestGeometryFieldAndNavPanelNode(t *testing.T) {
	runEditorRecoveryNode(t, time.Minute, "geometry-field.test.cjs", "nav-panel.test.cjs")
}

// 画布节点级热更新（revision 防乱序 + 节点样式生命周期）需要真实 Chromium：
// DOMParser 与 postMessage 的 targetOrigin 都是浏览器行为，桩不出来。
func TestCanvasNodePatchRealBrowser(t *testing.T) {
	if os.Getenv("GOWP_CANVAS_PATCH_BROWSER") != "1" {
		t.Skip("设置 GOWP_CANVAS_PATCH_BROWSER=1 运行画布节点热更新回归")
	}
	runEditorRecoveryNode(t, 2*time.Minute, "canvas_node_patch.test.cjs")
}

// 浏览器依赖由独立 CI 步骤安装，本地按需显式开启。
func TestFormOptionsRealBrowser(t *testing.T) {
	if os.Getenv("GOWP_FORM_OPTIONS_BROWSER") != "1" {
		t.Skip("设置 GOWP_FORM_OPTIONS_BROWSER=1 运行表单选项浏览器回归")
	}
	runEditorRecoveryNode(t, 2*time.Minute, "form-options.test.cjs")
}
