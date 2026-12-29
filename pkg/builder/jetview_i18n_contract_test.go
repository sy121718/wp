package builder

import (
	"os"
	"strings"
	"testing"
)

// TestRenderViewInjectsTemplateText 锁定唯一的模板取词注入点。
//
// 组件模板只写 key 与中文兜底，译文由 pkg/builder/jetview.go 在 ExecuteContext 前注入的 t 提供。
// 一旦有人把手写执行路径改回 nil VarMap，模板里的 t 会在运行期报 identifier not available。
func TestRenderViewInjectsTemplateText(t *testing.T) {
	srcBytes, err := os.ReadFile("jetview.go")
	if err != nil {
		t.Fatalf("读取 jetview.go 失败: %v", err)
	}
	src := string(srcBytes)
	if !strings.Contains(src, `vars.Set("t", ctx.Text)`) {
		t.Error("renderView 必须把 RenderContext.Text 注入成模板变量 t")
	}
	if !strings.Contains(src, `tpl.ExecuteContext(ctx.Context, w, vars, root)`) {
		t.Error("renderView 必须传递当前请求上下文和注入后的 vars 执行包装模板")
	}
	if strings.Contains(src, `tpl.ExecuteContext(ctx.Context, w, nil`) {
		t.Error("renderView 不能再以 nil VarMap 执行：组件模板的 t 会失效")
	}
}
