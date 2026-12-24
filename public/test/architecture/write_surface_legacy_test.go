package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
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

// TestServiceNoModelDependencyConstructor 禁止 service 对外导出直接接收本模块 `*model.Model` 的构造。
// 跨模块读口与晚接端口一律走 `Link(Deps)`，构造在模块内部组合 Model（AGENTS.md 不变量 8）。
func TestServiceNoModelDependencyConstructor(t *testing.T) {
	root := repoRoot(t)
	pattern := regexp.MustCompile(`(?m)^func New[A-Za-z0-9_]+\([^)\n]*\*?\w*model\.Model\b`)
	base := filepath.Join(root, "internal", "module")
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if !strings.Contains(filepath.ToSlash(path), "/service/") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if pattern.Match(content) {
			rel, _ := filepath.Rel(root, path)
			t.Errorf("%s 导出了接收 *model.Model 的构造：跨模块依赖走 Link(Deps)，Model 在模块内部组合", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 %s 失败：%v", base, err)
	}
}

// TestControllerNoInfraImport 禁止控制器直接访问数据库、模块 model 与 casbin。
// 控制器只做「绑定 → service → 出口」，数据访问与鉴权判定都不在它这一层。
func TestControllerNoInfraImport(t *testing.T) {
	root := repoRoot(t)
	base := filepath.Join(root, "internal", "module")
	err := filepath.WalkDir(base, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		slash := filepath.ToSlash(path)
		if !strings.Contains(slash, "/inbound/http/") {
			return nil
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		file, parseErr := parser.ParseFile(token.NewFileSet(), path, content, parser.ImportsOnly)
		if parseErr != nil {
			return parseErr
		}
		rel, _ := filepath.Rel(root, path)
		for _, issue := range controllerInfraViolations(file) {
			t.Errorf("%s %s", rel, issue)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("扫描 %s 失败：%v", base, err)
	}
}

func controllerInfraViolations(file *ast.File) []string {
	var issues []string
	for _, spec := range file.Imports {
		target, _ := strconv.Unquote(spec.Path.Value)
		switch {
		case target == "go_wp/pkg/casbin" || strings.HasPrefix(target, "go_wp/pkg/casbin/"):
			issues = append(issues, "直接 import "+target+"：鉴权判定在路由中间件里")
		case strings.HasPrefix(target, "go_wp/internal/module/") && strings.Contains(target+"/", "/model/"):
			issues = append(issues, "直接 import 模块 model（"+target+"）：控制器只调用契约与 service")
		default:
			for _, api := range []string{"database/sql", "gorm.io/gorm", "gorm.io/driver", "github.com/jackc/pgx", "github.com/lib/pq", "go_wp/pkg/database", "go_wp/pkg/rls"} {
				if target == api || strings.HasPrefix(target, api+"/") {
					issues = append(issues, "直接 import "+target+"：数据库读写归 model，事务编排归 service")
					break
				}
			}
		}
	}
	return issues
}
