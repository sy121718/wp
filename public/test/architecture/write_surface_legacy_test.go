package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// T65 收敛后的写入口只有两条：pkg/web 的 Result 出口（`func(c *web.Ctx) (web.Result, error)`）
// 与 pkg/binding 的三个绑定入口（Form/JSON/Query）。下面这些是已删除的旧形状，
// 任何一处重新出现在生产代码里都表示架构回退，直接判失败。

// legacyWriteSurface 是「已删除、不得回潮」的符号与文件名。
var legacyWriteSurface = []struct {
	name string
	// pattern 命中即失败；matches 是给人看的判据说明。
	pattern *regexp.Regexp
	why     string
	// scope 为空表示扫 internal/pkg/cmd 全部 Go 文件；否则只扫给定目录前缀。
	scope []string
}{
	{
		name:    "OnScene",
		pattern: regexp.MustCompile(`\b(pageview|view)\.OnScene\b`),
		why:     "场景化泛型写入口已删除，控制器直接走 binding.Form/JSON/Query + Result 出口",
	},
	{
		name:    "SceneAction",
		pattern: regexp.MustCompile(`\bSceneAction\b`),
		why:     "SceneAction/RunForm/BindForm 已删除，写端点用 `(web.Result, error)` 返回值表达成功与失败",
	},
	{
		name:    "HTMLPage",
		pattern: regexp.MustCompile(`\b(pageview|view)\.HTMLPage\b`),
		why:     "HTMLPage 空中间件已删除，页面协议由路由 `.Page()` 声明",
	},
	{
		name:    "HTMLFragment",
		pattern: regexp.MustCompile(`\b(pageview|view)\.HTMLFragment\b`),
		why:     "HTMLFragment 空中间件已删除，片段协议由路由 `.Fragment()` 声明",
	},
	{
		name:    "web.H",
		pattern: regexp.MustCompile(`\bweb\.H\b`),
		why:     "web.H 适配器已删除，处理器直接写 `func(c *web.Ctx) web.Result`",
	},
	{
		name:    "routeGroup",
		pattern: regexp.MustCompile(`\bmw\.RouteGroup\b|middleware\.RouteGroup\b`),
		why:     "RouteGroup 已并入 *web.Router，协议由 `.Scene()/.Page()/.Fragment()/.JSON()` 链式声明",
	},
}

// TestLegacyWriteSurfaceGone 扫生产代码，确保旧写入口没有任何一处回潮。
func TestLegacyWriteSurfaceGone(t *testing.T) {
	root := repoRoot(t)
	dirs := []string{"internal", "pkg", "cmd"}
	for _, dir := range dirs {
		base := filepath.Join(root, dir)
		err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			content, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				rel = path
			}
			text := stripGoComments(string(content))
			for _, item := range legacyWriteSurface {
				if item.pattern.MatchString(text) {
					t.Errorf("%s 出现已删除的 %s：%s", rel, item.name, item.why)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("扫描 %s 失败：%v", dir, err)
		}
	}
}

// TestControllerPageHandleMerged 确保模块控制器不再按「页面 / JSON」拆出第二个 Handle。
func TestControllerPageHandleMerged(t *testing.T) {
	root := repoRoot(t)
	pageHandle := regexp.MustCompile(`type\s+\w*PageHandle\s+struct`)
	base := filepath.Join(root, "internal", "module")
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if !strings.Contains(filepath.ToSlash(path), "/inbound/http/") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if pageHandle.Match(content) {
			rel, _ := filepath.Rel(root, path)
			t.Errorf("%s 声明了 *PageHandle：同一模块只留主 Handle，页面与 JSON 端点共用同一份服务契约", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 %s 失败：%v", base, err)
	}
}

// TestControllerNoInterfaceURL 确保 Go 侧不再拼界面 URL：取消链接与写动作端点都归模板的 route()。
func TestControllerNoInterfaceURL(t *testing.T) {
	root := repoRoot(t)
	// 只认「把界面路径写进返回给模板的字段」这一种形状。
	patterns := map[string]*regexp.Regexp{
		"CancelHref": regexp.MustCompile(`CancelHref:\s*"/admin/`),
		"Action":     regexp.MustCompile(`\bAction:\s*"/admin/`),
	}
	base := filepath.Join(root, "internal", "module")
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if !strings.Contains(filepath.ToSlash(path), "/inbound/http/") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		rel, _ := filepath.Rel(root, path)
		for name, pattern := range patterns {
			if pattern.Match(content) {
				t.Errorf("%s 把界面路径写进 %s：界面 URL 归模板的 route(\"<路由名>\")，Go 只传业务事实", rel, name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 %s 失败：%v", base, err)
	}
}
