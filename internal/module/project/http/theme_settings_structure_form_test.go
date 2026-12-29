package projecthttp

import (
	"go_wp/pkg/binding"
	"go_wp/pkg/web/webtest"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	projectdto "go_wp/internal/module/project/dto"
)

// 验证原生表单绑定保留缺失与显式清空的区别。
func TestThemeSettingsFormReqBindsDotKeys(t *testing.T) {
	values := url.Values{
		"id":                      {"theme-1"},
		"headerTemplateId":        {""},
		"announcementTemplateId":  {"tpl-a"},
		"popupTemplateId":         {"tpl-p"},
		"images.lazyLoad":         {"off"},
		"images.skeleton":         {"true"},
		"colors.primary":          {"#3d444f"},
		"typography.heading.font": {"Inter, system-ui, sans-serif"},
		"typography.body.line":    {"1.7"},
		"button.hoverBg":          {"#222222"},
		"surface.borderWidth":     {"0"},
		"motion.duration":         {"300ms"},
	}
	rec := httptest.NewRecorder()
	c := webtest.Context(nil, rec)
	req := httptest.NewRequest(http.MethodPost, "/admin/themes/settings/save", strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c.SetRequest(req)
	var form projectdto.ThemeSettingsFormReq
	if err := c.BindFormInto(&form); err != nil {
		t.Fatalf("点号 form tag 绑定失败: %v", err)
	}
	if form.HeaderTemplateID == nil || form.FooterTemplateID != nil || form.AnnouncementTemplateID == nil || form.PopupTemplateID == nil {
		t.Fatal("结构模板绑定未区分缺失与提交空值")
	}
	cases := []struct{ key, got, want string }{
		{"id", form.ID, values.Get("id")},
		{"announcementTemplateId", *form.AnnouncementTemplateID, values.Get("announcementTemplateId")},
		{"popupTemplateId", *form.PopupTemplateID, values.Get("popupTemplateId")},
		{"headerTemplateId", *form.HeaderTemplateID, values.Get("headerTemplateId")},
		{"images.lazyLoad", form.ImagesLazyLoad, values.Get("images.lazyLoad")},
		{"images.skeleton", form.ImagesSkeleton, values.Get("images.skeleton")},
		{"colors.primary", form.ColorPrimary, values.Get("colors.primary")},
		{"typography.heading.font", form.HeadingFontFamily, values.Get("typography.heading.font")},
		{"typography.body.line", form.BodyLineHeight, values.Get("typography.body.line")},
		{"button.hoverBg", form.ButtonHoverBackground, values.Get("button.hoverBg")},
		{"surface.borderWidth", form.SurfaceBorderWidth, values.Get("surface.borderWidth")},
		{"motion.duration", form.MotionTransitionDuration, values.Get("motion.duration")},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Fatalf("字段 %s 绑定为 %q，期望 %q", tc.key, tc.got, tc.want)
		}
	}
}

func TestSiteThemeFormRequiresExplicitSelectionAndVersion(t *testing.T) {
	for _, tc := range []struct {
		key, value string
	}{
		{"", ""}, {"projectId", ""}, {"siteId", "invalid"}, {"themeId", ""}, {"themeId", "invalid"},
		{"expectedVersion", ""}, {"expectedVersion", "0"}, {"expectedVersion", "-1"},
	} {
		values := url.Values{
			"projectId":       {"b1fc3d43-4ca0-4879-bbd6-ab59e9115686"},
			"siteId":          {"2565b237-77a4-4f96-b956-21b7dbb23c42"},
			"themeId":         {"7414fd21-b3fb-4376-8f37-d926aab280a5"},
			"expectedVersion": {"3"},
		}
		if tc.key != "" {
			values.Set(tc.key, tc.value)
		}
		c := webtest.Context(nil, httptest.NewRecorder())
		req := httptest.NewRequest(http.MethodPost, "/admin/sites/appearance", strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c.SetRequest(req)
		form, err := binding.Form[projectdto.SiteThemeForm](c)
		if tc.key == "" {
			if err != nil || form.ExpectedVersion != 3 || form.ThemeID != values.Get("themeId") {
				t.Fatalf("有效主题表单绑定失败 %#v %v", form, err)
			}
		} else if err == nil {
			t.Errorf("错误接受 %s=%q", tc.key, tc.value)
		}
	}
}
