package templates

import (
	"io/fs"
	"testing"
)

// 两种模式都需要产物，实际入口的选择和缺省行为由工作台渲染测试核验。
func TestWorkbenchEditorEntrySupportsDevAndRelease(t *testing.T) {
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
