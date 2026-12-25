package templates

import (
	"io/fs"
	"strings"
	"testing"
)

// TestWorkbenchEditorEntrySupportsDevAndRelease 钉住工作台入口的双形态：
// 服务端给 release 产物时用它；给开发态源码时用它；缺键时回退产物。
func TestWorkbenchEditorEntrySupportsDevAndRelease(t *testing.T) {
	layout, err := readTemplateAsset("workbench/layout.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(layout, `isset(.editorEntry)`) {
		t.Fatal("工作台入口未消费 editorEntry：开发态会继续加载压缩产物，断点看不到源码")
	}
	if !strings.Contains(layout, `/static/js/editor-app/bundle.min.js`) {
		t.Error("缺键回退必须是单文件产物")
	}

	assets, err := StaticAssets()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"js/editor-app/index.js", "js/editor-app/bundle.min.js"} {
		if _, err := fs.Stat(assets, key); err != nil {
			t.Errorf("两种运行模式都需要 %s 存在：%v", key, err)
		}
	}
}
