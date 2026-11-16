package adminhttp

import (
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	mw "go_wp/pkg/middleware"
	"go_wp/pkg/wiring"
)

var (
	adminPageRouteRe = regexp.MustCompile(`adminPages\.(GET|POST)\("([^"]+)"`)
	adminBorrowObjRe = regexp.MustCompile(`(?:builtin\.)?CasbinMiddlewareForPath(?:As)?\("(/api/[^"]+)"(?:,\s*"([A-Z]+)")?`)
	adminPageAuthzRe = regexp.MustCompile(`(?:adminui|mw)\.PageAuthz\("(/api/[^"]+)"\)`)
)

type adminPageBorrow struct {
	PageMethod string
	PagePath   string
	Act        string
	Obj        string
}

// adminPageBorrows 扫 admin_pages_router.go 里「页面 GET 复用某个 API 鉴权对象」的写法。
//
// 这些页面 GET 自己没有权限码：它们把 CasbinMiddlewareForPath 指向另一条 API 的
// (路径, 方法) 去 enforce。因此那对 (obj, act) 必须是真实存在的 API 路由，
// 否则页面一访问就 403。
func adminPageBorrows(t *testing.T) []adminPageBorrow {
	t.Helper()
	raw, err := os.ReadFile("admin_pages_router.go")
	if err != nil {
		t.Fatalf("读 admin_pages_router.go 失败：%v", err)
	}
	var out []adminPageBorrow
	for _, line := range strings.Split(string(raw), "\n") {
		page := adminPageRouteRe.FindStringSubmatch(line)
		if page == nil {
			continue
		}
		if m := adminBorrowObjRe.FindStringSubmatch(line); m != nil {
			act := m[2]
			if act == "" {
				act = page[1]
			}
			out = append(out, adminPageBorrow{PageMethod: page[1], PagePath: page[2], Act: act, Obj: m[1]})
			continue
		}
		if m := adminPageAuthzRe.FindStringSubmatch(line); m != nil {
			out = append(out, adminPageBorrow{PageMethod: page[1], PagePath: page[2], Act: "GET", Obj: m[1]})
		}
	}
	if len(out) == 0 {
		t.Fatal("没有扫到任何页面鉴权对象 —— 正则与注册写法脱节，本用例会静默变成空转")
	}
	return out
}

func setupAdminI18nBothSides(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	SetupAdminPages(mw.NewRegistry(), gin.New().Group("/admin"), nil, nil, nil, nil, nil, nil, nil, nil)
	engine := gin.New()
	caps := wiring.New()
	caps.Provide(wiring.KeyDB, (*gorm.DB)(nil))
	caps.Provide(wiring.KeyRouter, engine)
	caps.Provide(wiring.KeyAPI, engine.Group("/api"))
	caps.Provide(wiring.KeyRouteRegistry, mw.NewRegistry())
	SetupAdminRoutes(caps)
	return engine
}

// 页面只借 i18n 的两条 API 鉴权对象：借用面扩大意味着页面在悄悄检查新的权限对象，
// 那条对象一旦改名/下线，页面就整片 403，而权限目录里看不出关联。
func TestAdminI18nPageBorrowsStayNarrow(t *testing.T) {
	setupAdminI18nBothSides(t)

	seen := map[string]bool{}
	for _, b := range adminPageBorrows(t) {
		if !strings.HasPrefix(b.Obj, "/api/i18n") {
			continue
		}
		seen[b.PageMethod+" "+b.PagePath+" → "+b.Act+" "+b.Obj] = true
	}

	want := map[string]bool{
		"GET /i18n → GET /api/i18n/list":       true,
		"GET /i18n/edit → POST /api/i18n/save": true,
	}
	for key := range want {
		if !seen[key] {
			t.Errorf("页面借用集合里少了 %q（实际：%v）", key, sortedKeys(seen))
		}
	}
	for key := range seen {
		if !want[key] {
			t.Errorf("页面借用集合里多了 %q —— 写动作已全部收敛到 JSON 端点，页面不该再借新的对象", key)
		}
	}
}

func TestAdminI18nWriteEndpointIsRealRoute(t *testing.T) {
	engine := setupAdminI18nBothSides(t)

	registered := map[string]bool{}
	for _, route := range engine.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	if !registered[http.MethodPost+" /api/i18n/save"] {
		t.Fatalf("POST /api/i18n/save 没有注册成真实路由（现有 /api 路由：%v）—— 页面写动作与 AI 工具侧的写权限点都会失去宿主", apiRoutesOf(engine))
	}
}

func TestAdminPageBorrowRoutesAreRegistered(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupAdminPages(mw.NewRegistry(), r.Group("/admin"), nil, nil, nil, nil, nil, nil, nil, nil)

	registered := map[string]bool{}
	for _, route := range r.Routes() {
		registered[route.Method+" "+route.Path] = true
	}
	for _, b := range adminPageBorrows(t) {
		if !registered[b.PageMethod+" /admin"+b.PagePath] {
			t.Errorf("页面 %s /admin%s 没有注册（扫到的借用集合里有它）", b.PageMethod, b.PagePath)
		}
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func apiRoutesOf(engine *gin.Engine) []string {
	var out []string
	for _, route := range engine.Routes() {
		if strings.HasPrefix(route.Path, "/api/") {
			out = append(out, route.Method+" "+route.Path)
		}
	}
	return out
}
