package templates

import (
	"go_wp/pkg/publish/staticasset"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// materializeAssets 把复合静态资产写成临时目录（保留逻辑键）。
//
// Node 侧契约测试需要真实文件路径；写出后它们与 /static 读的是同一份
// 复合 FS（pkg 公共 + 应用专用），不再依赖源码头目录布局。
func materializeAssets(t *testing.T) string {
	t.Helper()
	assets, err := StaticAssets()
	if err != nil {
		t.Fatalf("构建静态资产复合 FS 失败：%v", err)
	}
	root := t.TempDir()
	for _, key := range assets.Keys() {
		b, err := fs.ReadFile(assets, key)
		if err != nil {
			t.Fatalf("读取资产 %s 失败：%v", key, err)
		}
		dst := filepath.Join(root, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatalf("建目录失败：%v", err)
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatalf("写资产 %s 失败：%v", key, err)
		}
	}
	return root
}

// sourceTextOf 返回一个静态资产用于**源码断言**的文本。
// 已迁 TS 的读 .ts 源；手写资产（vendor/生成契约）退回产物本身。
//
// 为什么必须分叉：产物由 esbuild 重新排版（引号统一成双引号、语句换行、注释按
// 压缩选项丢弃），断言作者代码里某句写的门禁在产物上会成片误报。映射表唯一来源
// 是 pkg/staticasset，新增/删除转译树时这里自动跟随。
//
// 测试工作目录是 internal/templates，仓库根在 ../../。
func sourceTextOf(t *testing.T, logicalKey string) string {
	t.Helper()
	if tsRel, ok := staticasset.SourceOf(logicalKey); ok {
		b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(tsRel)))
		switch {
		case err == nil:
			return string(b)
		case !os.IsNotExist(err):
			t.Fatalf("读取 TS 源 %s（逻辑键 %s）失败: %v", tsRel, logicalKey, err)
		}
		// 树下的非转译产物（如 editor-app/generated-contracts.js：由
		// go run ./cmd/workbench-contracts 生成的契约，只有 .d.ts）没有 .ts 源，
		// 退回产物本身。真源被误删时会由 assetbuild -check 的残留检测报出来。
	}
	b, err := AssetFile(logicalKey)
	if err != nil {
		t.Fatalf("读取静态资产 %s 失败: %v", logicalKey, err)
	}
	return string(b)
}
