package viewtest

import (
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go_wp/pkg/web"

	"go_wp/internal/middleware/builtin"
	mw "go_wp/pkg/middleware"
	"go_wp/internal/templates"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	"go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
)

// 浏览器夹具使用固定测试令牌；不装配生产会话、数据库或外部服务。
type browserCSRFStore struct{}

func (browserCSRFStore) Get(*web.Ctx) string         { return "browser-csrf" }
func (browserCSRFStore) Save(*web.Ctx, string) error { return nil }

type browserInput struct {
	Title         string                `form:"title" json:"title" binding:"required"`
	Tags          []string              `form:"tags" json:"tags"`
	Enabled       bool                  `form:"enabled" json:"enabled"`
	Unchecked     bool                  `form:"unchecked" json:"unchecked"`
	DisabledValue string                `form:"disabled_value" json:"disabled_value"`
	Quantity      int                   `form:"quantity" json:"quantity"`
	Intent        string                `form:"intent" json:"intent"`
	External      string                `form:"external" json:"external"`
	File          *multipart.FileHeader `form:"file" json:"-"`
	Rows          []struct {
		ID       string `json:"id"`
		Quantity int    `json:"quantity"`
	} `json:"rows"`
}

type browserSaved struct {
	browserInput
	ID       string
	FileName string
	FileBody string
}

func htmlBrowserEngine() *web.Router {
	engine := failureEngine()
	engine.GET("/static/js/*name", func(c *web.Ctx) {
		source, err := templates.StaticJS(c.Param("name")[1:])
		if err != nil {
			c.WriteHeader(http.StatusNotFound)
			return
		}
		c.Bytes(http.StatusOK, "text/javascript; charset=utf-8", []byte(source))
	})
	engine.GET("/static/css/ui.min.css", func(c *web.Ctx) {
		c.Bytes(http.StatusOK, "text/css; charset=utf-8", []byte(templates.UICSS()))
	})
	engine.Group("").Page().GET("/", func(c *web.Ctx) {
		text.AttachScope(c)
		c.HTML(http.StatusOK, "testdata/html-ui/page.html", nil)
	})
	engine.Group("").Fragment().GET("/fragment", func(c *web.Ctx) {
		text.AttachScope(c)
		c.HTML(http.StatusOK, "testdata/html-ui/saved.html", browserSaved{browserInput: browserInput{Title: "read"}})
	})
	engine.Group("").Fragment().GET("/drawer", func(c *web.Ctx) {
		text.AttachScope(c)
		c.HTML(http.StatusOK, "testdata/html-ui/drawer.html", nil)
	})
	bindInput := func(c *web.Ctx, dst any, encoding string) error {
		switch encoding {
		case "upload":
			return c.FormMultipart(dst)
		case "document":
			return c.BindJSONInto(dst)
		default:
			return c.BindFormInto(dst)
		}
	}

	engine.Group("").Fragment().GET("/denied", mw.SessionAuthMiddleware(), func(c *web.Ctx) {
		c.WriteHeader(http.StatusNoContent)
	})
	write := engine.Group("/write", mw.RequestBodyLimitMiddleware(1024, 4096), builtin.CSRFMiddlewareWith(browserCSRFStore{})).Page()
	for _, encoding := range []string{"form", "upload", "document"} {
		write.Group("").Fragment().POST("/"+encoding, func(c *web.Ctx) {
			var input browserInput
			if err := bindInput(c, &input, encoding); err != nil {
				view.FailStatus(c, http.StatusUnprocessableEntity, "browser-bind", err)
				return
			}
			saved := browserSaved{browserInput: input}
			if encoding == "upload" {
				if input.File == nil {
					view.FailStatus(c, http.StatusUnprocessableEntity, "browser-upload", facing.New("fixture.err.invalid"))
					return
				}
				file, err := input.File.Open()
				if err != nil {
					view.FailScene(c, "browser-upload", err)
					return
				}
				defer file.Close()
				content, err := io.ReadAll(file)
				if err != nil {
					view.FailScene(c, "browser-upload", err)
					return
				}
				saved.FileName, saved.FileBody = input.File.Filename, string(content)
			} else if encoding == "document" {
				if len(input.Rows) != 1 {
					view.FailStatus(c, http.StatusUnprocessableEntity, "browser-document", facing.New("fixture.err.invalid"))
					return
				}
				saved.ID, saved.Quantity = input.Rows[0].ID, input.Rows[0].Quantity
			}
			text.AttachScope(c)
			c.HTML(http.StatusOK, "testdata/html-ui/saved.html", saved)
		})
	}
	write.Group("").Fragment().POST("/reject", func(c *web.Ctx) {
		view.FailStatus(c, http.StatusUnprocessableEntity, "browser-reject", facing.New("fixture.err.invalid"))
	})
	write.Group("").Fragment().POST("/broken", func(c *web.Ctx) {
		text.AttachScope(c)
		c.HTML(http.StatusOK, "testdata/html-ui/broken.html", struct{}{})
	})
	return engine
}

func TestHTMLUIRealBrowser(t *testing.T) {
	if os.Getenv("GOWP_HTML_UI_BROWSER") != "1" {
		t.Skip("设置 GOWP_HTML_UI_BROWSER=1 运行真实 Gin/Jet/Chrome 组合验收")
	}
	i18n.InjectForTest(map[string]map[string]string{
		"fxTtl":                        {"zh-CN": "HTML 交互验收", "en-US": "HTML interaction check"},
		"fxSave":                       {"zh-CN": "保存", "en-US": "Save"},
		"fxClose":                      {"zh-CN": "关闭", "en-US": "Close"},
		"fxDisabled":                   {"zh-CN": "不可用", "en-US": "Unavailable"},
		"fxEdit":                       {"zh-CN": "编辑", "en-US": "Edit"},
		"fxOpen":                       {"zh-CN": "打开抽屉", "en-US": "Open drawer"},
		"fxRead":                       {"zh-CN": "查询", "en-US": "Search"},
		"fixture.err.invalid":          {"zh-CN": "输入需要修正", "en-US": "Correct the input"},
		enums.ErrRequestEntityTooLarge: {"zh-CN": "请求内容超过大小限制", "en-US": "Request body is too large"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	server := httptest.NewServer(htmlBrowserEngine())
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--test", "../../../internal/templates/testdata/html-ui/browser.cjs")
	cmd.Env = append(os.Environ(), "GOWP_HTML_UI_BASE_URL="+server.URL, "GOWP_PUPPETEER_MODULE="+browserPuppeteerModule())
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("真实浏览器组合验收失败：%v\n%s", err, output)
	}
	t.Logf("%s", output)
}

// browserPuppeteerModule 让 browser.cjs 解析到本机安装的 puppeteer-core：
// 优先 GOWP_PUPPETEER_MODULE，否则回落到桌面端 profile 下的依赖。
func browserPuppeteerModule() string {
	if v := os.Getenv("GOWP_PUPPETEER_MODULE"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "puppeteer-core"
	}
	return filepath.Join(home, ".dsh", "profiles", "desktop", "node_modules", "puppeteer-core")
}
