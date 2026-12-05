package projecthttp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"go_wp/public/lang"
)

// 词条真源在 public/lang：key 没进词库时，页面上会直接显示这个裸 key。
func TestProjectWriteTextKeysAreRegisteredInLang(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatalf("装载词条失败: %v", err)
	}
	for _, key := range projectWriteTextKeys {
		if _, ok := seed.Lookup(lang.LangZhCN, key); !ok {
			t.Errorf("文案 key %q 没有出现在 public/lang/zh-CN 里 —— 页面会直接显示这个裸 key", key)
		}
	}
}

func TestProjectJumpBackPathsKeepFilterContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name string
		url  string
		got  func(*gin.Context) string
		want string
	}{
		{"主题列表保留工程筛选", "/admin/themes/delete?project=p1&id=t1", themesBack, "/admin/themes?project=p1"},
		{"主题列表无工程时只回路径", "/admin/themes/create", themesBack, "/admin/themes"},
		{"站点设置保留工程", "/admin/settings/save?project=p1", siteSettingsBack, "/admin/settings?project=p1"},
		{"主题设置保留 id", "/admin/themes/settings/save?id=t1", themeSettingsBack, "/admin/themes/settings?id=t1"},
		{"主题设置缺 id 时只回路径", "/admin/themes/settings/save", themeSettingsBack, "/admin/themes/settings"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, tc.url, nil)
			if got := tc.got(c); got != tc.want {
				t.Fatalf("回跳地址 = %q，期望 %q", got, tc.want)
			}
		})
	}
}
