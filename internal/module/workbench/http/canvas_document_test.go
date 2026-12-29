package workbenchhttp

import (
	"bytes"
	"testing"

	_ "go_wp/pkg/builder/components/video"
)

func TestCanvasDocumentFillsComponentDefaults(t *testing.T) {
	raw := []byte(`{"settings":{},"root":[{"type":"core.video","props":{"url":"/media/a.mp4"}}]}`)
	got, err := canvasDocument(raw)
	if err != nil {
		t.Fatalf("canvasDocument: %v", err)
	}
	if !bytes.Contains(got, []byte(`"controls":true`)) {
		t.Fatalf("历史文档缺 controls 时应补默认开，got %s", got)
	}

	explicitOff := []byte(`{"root":[{"type":"core.video","props":{"controls":false}}]}`)
	got, err = canvasDocument(explicitOff)
	if err != nil {
		t.Fatalf("canvasDocument: %v", err)
	}
	if !bytes.Contains(got, []byte(`"controls":false`)) {
		t.Fatalf("显式 false 必须保留，got %s", got)
	}

	noRoot := []byte(`{"settings":{}}`)
	got, err = canvasDocument(noRoot)
	if err != nil {
		t.Fatalf("canvasDocument: %v", err)
	}
	if !bytes.Equal(got, noRoot) {
		t.Fatalf("没有 root 时应原样返回，got %s", got)
	}

	if got, err = canvasDocument(nil); err != nil || len(got) != 0 {
		t.Fatalf("空载荷应原样返回，got %s err %v", got, err)
	}
}
