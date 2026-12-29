package workbenchhttp

import (
	"bytes"
	"testing"

	_ "go_wp/pkg/builder/components/button"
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

func TestCanvasDocumentButtonMotion(t *testing.T) {
	raw := []byte(`{"settings":{"custom":"retained"},"root":[{"type":"core.container","children":[{"type":"core.button","props":{"text":"体验","magnetic":true,"hoverLift":"-3px","advanced":{"interaction":{"hoverEffect":"shadow"}}}}]}]}`)
	next, err := canvasDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"custom":"retained"`, `"pointerEffect":"magnet"`, `"hoverEffect":"shadow"`, `"hoverTranslateY":"-3px"`} {
		if !bytes.Contains(next, []byte(want)) {
			t.Fatalf("画布缺少 %s: %s", want, next)
		}
	}
	if bytes.Contains(next, []byte(`"magnetic"`)) || bytes.Contains(next, []byte(`"hoverLift"`)) {
		t.Fatalf("旧键未清理: %s", next)
	}
	// 编辑器选择“无”后即使删除空键，重新打开也不能复活旧磁吸。
	off := bytes.Replace(next, []byte(`,"pointerEffect":"magnet"`), nil, 1)
	reopened, err := canvasDocument(off)
	if err != nil || bytes.Contains(reopened, []byte("pointerEffect")) {
		t.Fatalf("重开画布未保持关闭: %s, %v", reopened, err)
	}
}
