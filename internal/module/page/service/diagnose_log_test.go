package pageservice

import (
	"context"
	"strings"
	"testing"

	json "go_wp/pkg/jsonx"

	"go_wp/pkg/builder"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/logger"
)

func invalidDiagnosticDocument(t *testing.T) []byte {
	t.Helper()
	page := &builder.Page{
		Settings: builder.PageSettings{Layout: builder.PageLayout{Mode: builder.LayoutFull}},
		Root: []*core.Node{{
			ID: "body", Type: "core.container",
			Props: json.RawMessage(`{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column"}}}`),
			Children: []*core.Node{
				{ID: "bad-list", Type: "core.list", Props: json.RawMessage(`{"style":"bad"}`)},
			},
		}},
	}
	raw, err := json.Marshal(page)
	if err != nil {
		t.Fatalf("构造测试文档失败: %v", err)
	}
	return raw
}

func TestDiagnosticLogConsumer(t *testing.T) {
	baseDir := initTempLogger(t)
	svc := &Service{}

	_, err := svc.CompilePreview(context.Background(), invalidDiagnosticDocument(t), "", "/diag", "zh-CN", false)
	if err == nil {
		t.Fatal("非法文档应被拒绝")
	}
	if errText := err.Error(); strings.Contains(errText, "root[0].children[0]") || strings.Contains(errText, "severity") {
		t.Fatalf("HTTP 对外错误文本不应包含诊断定位字段: %q", errText)
	}
	if err := logger.Close(); err != nil {
		t.Fatalf("关闭 logger 失败: %v", err)
	}

	// build 场景另有既有的“预览编译失败”汇总行；这里只取带 node_id 的诊断行。
	var entry map[string]any
	found := 0
	for _, line := range readSceneLog(t, baseDir, "build") {
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("日志行不是 JSON（%v）：%s", err, line)
		}
		if _, ok := row["node_id"]; ok {
			entry = row
			found++
		}
	}
	if found != 1 {
		t.Fatalf("应写入 1 行节点诊断，实际 %d 行", found)
	}
	if got := entry["node_id"]; got != "bad-list" {
		t.Fatalf("node_id 不符: %v", got)
	}
	if got := entry["node_type"]; got != "core.list" {
		t.Fatalf("node_type 不符: %v", got)
	}
	if got := entry["path"]; got != "root[0].children[0]" {
		t.Fatalf("path 不符: %v", got)
	}
	if got := entry["severity"]; got != builder.SeverityInvalid {
		t.Fatalf("severity 不符: %v", got)
	}
	if got := entry["mode"]; got != "preview" {
		t.Fatalf("mode 不符: %v", got)
	}
	if got := entry["total"]; got != float64(1) {
		t.Fatalf("total 不符: %v", got)
	}
	msg, _ := entry["message"].(string)
	if strings.TrimSpace(msg) == "" || !strings.Contains(msg, "列表样式") {
		t.Fatalf("message 应保留校验事实: %q", msg)
	}
}
