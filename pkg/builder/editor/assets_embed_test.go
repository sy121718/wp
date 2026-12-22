package editor

import (
	"io/fs"
	"strings"
	"testing"
)

func TestAssetsFSExcludesTestFiles(t *testing.T) {
	err := fs.WalkDir(AssetsFS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".test.cjs") {
			t.Errorf("编辑器生产静态资产源不应包含测试文件：%s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍历 editor.AssetsFS 失败：%v", err)
	}
}
