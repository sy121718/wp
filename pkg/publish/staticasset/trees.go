// Package staticasset 描述 /static 复合资产里哪些文件由 TypeScript 转译而来。
//
// 这张表有两个消费者，必须是同一份：
//
//	cmd/assetbuild        按它把 .ts 转译回 .js 产物
//	各包的门禁测试        按它把「逻辑键」映射回 .ts 源码
//
// 为什么测试要读源码：产物是 esbuild 重新排版过的（引号统一、语句换行），
// 断言源码字符串的门禁在产物上会成片误报。任务书的判据是「检查作者代码的门禁
// 读 TS，检查发布行为的门禁读 JS」—— 后者读 AssetFile（产物），前者读这里。
//
// 本包只装路径映射，不读文件、不依赖 embed，因此 pkg 与 internal 都能引用。
package staticasset

import (
	"path"
	"path/filepath"
	"strings"
)

// Tree 是一组「TS 源目录 → JS 产物目录」。
//
// Src 与 Out 都是仓库相对路径；Key 是该树在 /static 下的逻辑前缀
// （与打包临时目录的布局一致）。Exclude 是本树下不归它管的子目录，
// 用相对 Src 的路径表示：源码里同源嵌套、产物却属于不同装载单元时用它分开。
type Tree struct {
	Src     string
	Out     string
	Key     string
	Exclude []string

	// BundleFiles 是本树里**要打包而不是逐文件转译**的入口（相对 Src）。
	//
	// 逐文件转译的前提是「源文件与产物一一对应」，而打包入口是多对一：
	// 它 import 的数据模块被内联进同一个产物，那些模块本身不应出现在 /static。
	// 这类入口由 cmd/assetbuild 的 buildInlineBundle 单独处理。
	BundleFiles []string

	// ProductSubdir 非空时，产物落到每个源文件所在目录的同级子目录：
	//
	//	<Src>/<相对目录>/<ProductSubdir>/<文件名>.js
	//
	// 给「源与产物同目录、产物靠 go:embed 精确文件名读取」的内联脚本用：
	// 源目录里不再出现同名 .js，文件树里一眼能分清哪些是源码。
	ProductSubdir string
}

// ProductPath 把一个相对 Src 的 .ts 路径映射成仓库相对的 .js 产物路径。
//
// assetbuild 与等价门都从这里取产物位置，两个消费者不会再各算一份。
func (t Tree) ProductPath(srcRel string) string {
	jsRel := strings.TrimSuffix(filepath.ToSlash(srcRel), ".ts") + ".js"
	if t.ProductSubdir == "" {
		return path.Join(t.Out, jsRel)
	}
	dir, name := path.Split(jsRel)
	return path.Join(t.Out, dir, t.ProductSubdir, name)
}

// Trees 是全部转译树。增删属主只改这里，assetbuild 与门禁自动跟随。
var Trees = []Tree{
	{
		Src: "pkg/builder/editor/src/js/editor",
		Out: "pkg/builder/editor/assets/js/editor",
		Key: "js/editor",
	},
	{
		Src: "pkg/view/ui/src/js/ui",
		Out: "pkg/view/ui/assets/js/ui",
		Key: "js/ui",
	},
	{
		Src: "internal/templates/src/js/editor-app",
		Out: "internal/templates/static/js/editor-app",
		Key: "js/editor-app",
	},
	{
		Src: "internal/templates/src/js",
		Out: "internal/templates/static/js",
		Key: "js",
		// editor-app 自成装载单元；icons/ 只装生成的数据模块，由 Bundle 内联进
		// icons.js，不能作为独立文件出现在 /static 上。
		Exclude:     []string{"editor-app", "icons", "home-workbench"},
		BundleFiles: []string{"icons.ts", "admin-ui-bundle.ts", "track.ts"},
	},

	// 以下三组不进 /static，而是各自被 go:embed 读成字符串、在构建期内联进
	// 发布产物。产物放在每个源文件旁的 assets/ 子目录（ProductSubdir）：
	// 源目录里不再出现同名 .js，文件树里源码与产物一眼可分。
	//
	// Key 只用于编辑器打包的覆盖层，这三组不参与打包，取值不会与 /static 撞键。
	{Src: "pkg/builder/components", Out: "pkg/builder/components", Key: "inline/components", ProductSubdir: "assets"},
	{Src: "pkg/builder/workflow", Out: "pkg/builder/workflow", Key: "inline/workflow", ProductSubdir: "assets"},
	{Src: "pkg/builder/sync", Out: "pkg/builder/sync", Key: "inline/sync", ProductSubdir: "assets"},
	{Src: "internal/builder/extensions", Out: "internal/builder/extensions", Key: "inline/extensions", ProductSubdir: "assets"},
	// 编辑器画布桥脚本是预览 iframe（sandbox 不透明源）里的外链脚本：
	// 它必须是 /static 下的同源公开静态资产，不能靠父页内联注入。
	// 桥脚本 import 编辑器几何模块，必须整包打包（不能逐文件转译）：
	// BundleFiles 让它跳过逐文件转译，由 assetbuild 的 buildBridgeBundle 用
	// TS 解析插件打成经典 IIFE 脚本。
	{
		Src:         "internal/module/workbench/http/scripts",
		Out:         "internal/templates/static/js/workbench",
		Key:         "js/workbench",
		Exclude:     []string{"bridge"},
		BundleFiles: []string{"editor_bridge.ts"},
	},
}

// SourceOf 把一个 /static 逻辑键（如 "js/admin.js"）映射回它的 TS 源仓库路径。
//
// 逻辑键不在任何转译树下（手写资产、vendor、生成的契约）时返回 ok=false ——
// 调用方应当退回读产物本身。
func SourceOf(logicalKey string) (repoRel string, ok bool) {
	logicalKey = path.Clean(strings.TrimPrefix(logicalKey, "/"))
	for _, tree := range Trees {
		if !strings.HasPrefix(logicalKey, tree.Key+"/") {
			continue
		}
		rel := strings.TrimPrefix(logicalKey, tree.Key+"/")
		if excluded(tree, rel) {
			return "", false
		}
		if !strings.HasSuffix(rel, ".js") {
			return "", false
		}
		return path.Join(tree.Src, strings.TrimSuffix(rel, ".js")+".ts"), true
	}
	return "", false
}

func excluded(tree Tree, rel string) bool {
	for _, skip := range tree.Exclude {
		if strings.HasPrefix(rel, skip+"/") {
			return true
		}
	}
	return false
}
