//go:build uitest

package builder

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"go_wp/internal/templates"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/test/browser"
)

// themeCombinationDoc 同时包含带副标题与不带副标题的标题、正文链接、按钮和卡片。
func themeCombinationDoc() string {
	return `{"settings":{"layout":{"mode":"full"},"seo":{"title":"主题组合"}},"root":[
	{"id":"theme-body","type":"core.container","props":{"tag":"main","layout":{"engine":"flex","flex":{"direction":"column","gap":"20px"}},"advanced":{"padding":{"desktop":{"top":"32px","right":"32px","bottom":"32px","left":"32px"},"mobile":{"top":"16px","right":"12px","bottom":"16px","left":"12px"}}}},"children":[
		{"id":"theme-title","type":"core.heading","props":{"text":"主题组合验收","tag":"h1","subtitle":"标题与正文跟随站点主题"}},
		{"id":"theme-section","type":"core.heading","props":{"text":"不带副标题的二级标题","tag":"h2"}},
		{"id":"theme-copy","type":"core.text","props":{"mode":"richtext","text":"<p>正文段落用于检查站点主题的正文字号、行高与颜色。<a href=\"https://example.test/more\">了解详情</a>。第二段继续验证链接与正文的排版关系。</p><p>这是第二段正文，用于确认段间距与行高在主题下仍然协调。</p>"}},
		{"id":"theme-override","type":"core.heading","props":{"text":"作者覆盖字号","tag":"h2","advanced":{"color":{"desktop":"#b91c1c"},"fontWeight":{"desktop":"400"},"fontSize":{"desktop":"22px"}}}},
		{"id":"theme-actions","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","wrap":true,"gap":"12px"}}},"children":[
			{"id":"theme-primary","type":"core.button","props":{"text":"主要操作","action":"external","value":"https://example.test/go"}},
			{"id":"theme-secondary","type":"core.button","props":{"text":"次要操作","variant":"outline","action":"external","value":"https://example.test/more"}}
		]},
		{"id":"theme-card","type":"core.card","props":{"title":"主题卡片","text":"卡片正文跟随主题表面与圆角。"}}
	]}
]}`
}

// themeCombinationSettings 是一组可核对的站点主题值，覆盖颜色、排版、按钮与圆角。
func themeCombinationSettings() *ThemeSettings {
	return &ThemeSettings{
		ThemeID: "combo-theme",
		Colors: ThemeColors{
			Primary: "#1d4ed8", Secondary: "#0f766e", Text: "#1f2937", Heading: "#0b2545",
			Background: "#f6f4ef", Surface: "#ffffff", Border: "#c7c2b8",
		},
		Typography: ThemeTypography{
			Heading: ThemeHeadingStyle{Color: "#0b2545", FontWeight: "800", FontSize: "40px", Spacing: "12px"},
			Body:    ThemeBodyStyle{Color: "#374151", FontSize: "18px", LineHeight: "1.75"},
			Link:    ThemeLinkStyle{Color: "#1d4ed8", HoverColor: "#b91c1c", Underline: "none"},
		},
		Button: ThemeButton{
			Background: "#1d4ed8", Color: "#ffffff", Radius: "12px", FontWeight: "700",
			PaddingY: "12px", PaddingX: "20px", HoverBackground: "#1e40af", HoverColor: "#ffffff",
		},
		Surface: ThemeSurface{Radius: "12px", Density: "cozy"},
	}
}

type themeStyles struct {
	H1       []string `json:"h1"`
	Section  []string `json:"section"`
	Override []string `json:"override"`
	Copy     []string `json:"copy"`
	Primary  []string `json:"primary"`
	Card     []string `json:"card"`
	Body     []string `json:"body"`
	Link     []string `json:"link"`
}

// TestBuilderThemeCombinationBrowser 对照主题与无主题两套发布页，确认主题值真正落在页面和组件上。
func TestBuilderThemeCombinationBrowser(t *testing.T) {
	doc := parseTestDocument(t, themeCombinationDoc())
	common := []CompileOption{WithComponentSet(frontendComponentSet(t)), WithUISources(realUISources(t)),
		WithUIStyle(templates.UICSS()), WithEnhanceSource(crosscheckEnhanceSource(t))}
	pages := map[string][]byte{}
	var mu sync.Mutex
	compileTo := func(name string, theme *ThemeSettings) {
		ctx := fieldContractContext()
		opts := append(common, WithCompileMode(CompileModePublish), WithThemeSettings(theme), WithContext(t.Context()),
			WithProjectID(ctx.ProjectID), WithLanguage(ctx.Lang), WithLocaleLinks(ctx.Locales), WithCurrentPath("/theme"))
		cp, err := Compile(doc, opts...)
		if err != nil {
			t.Fatalf("%s 编译失败: %v", name, err)
		}
		mu.Lock()
		pages["/"+name+".html"] = []byte(renderOrFatal(t, cp))
		mu.Unlock()
	}
	compileTo("theme-page", themeCombinationSettings())
	compileTo("plain-page", &ThemeSettings{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/favicon.ico" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		mu.Lock()
		body, ok := pages[r.URL.Path]
		mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(body)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	s, err := browser.Open(ctx, browser.Options{Base: server.URL, Headless: true, Hover: true})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	evidence := os.Getenv("GOWP_TEST_EVIDENCE")
	cases := []struct {
		name  string
		width int64
		theme bool
	}{
		{"theme-page", 1440, true},
		{"theme-page", 375, true},
		{"plain-page", 1440, false},
	}
	metrics := map[string]any{}
	type themeSample struct {
		name  string
		width int64
		audit browser.QualityReport
	}
	var themeSamples []themeSample
	for _, tc := range cases {
		tc := tc
		t.Run(fmt.Sprintf("%s-%d", tc.name, tc.width), func(t *testing.T) {
			defer s.CaptureFailure(t)
			if err := s.Do(chromedp.EmulateViewport(tc.width, 960)); err != nil {
				t.Fatal(err)
			}
			if err := s.Navigate(server.URL + "/" + tc.name + ".html"); err != nil {
				t.Fatal(err)
			}
			if err := s.WaitFor(`document.fonts.status==='loaded' && !document.getAnimations().some(a=>a.timeline===document.timeline && a.playState==='running' && a.effect.getTiming().iterations!==Infinity)`, 4*time.Second); err != nil {
				t.Fatal(err)
			}
			if overflow, err := browser.Eval[bool](s, `document.documentElement.scrollWidth <= innerWidth + 1`); err != nil || !overflow {
				t.Fatalf("整页横向溢出: %v", err)
			}
			styles, err := browser.Eval[themeStyles](s, `(() => {
				const grab = (selector, props) => {
					const cs = getComputedStyle(document.querySelector(selector));
					return props.map(p => cs.getPropertyValue(p));
				};
				return {
					h1: grab('.sky-c-theme-title .sky-heading-main', ['font-size','font-weight','color']),
					section: grab('.sky-c-theme-section', ['font-size','font-weight','color']),
					override: grab('.sky-c-theme-override', ['font-size','font-weight','color']),
					copy: grab('.sky-c-theme-copy p', ['font-size','line-height','color']),
					primary: grab('.sky-c-theme-primary', ['background-color','color','border-radius']),
					card: grab('.sky-c-theme-card', ['border-radius']),
					body: grab('body', ['background-color']),
					link: grab('.sky-c-theme-copy p a', ['color','text-decoration-line']),
				};
			})()`)
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []struct{ selector, role string }{
				{".sky-c-theme-title .sky-heading-main", "headline"},
				{".sky-c-theme-copy p", "body"},
				{".sky-c-theme-primary", "label"},
			} {
				report, err := s.InspectVisual(target.selector, target.role, false)
				if err != nil || len(report.Errors) > 0 || report.Measured == 0 {
					t.Errorf("%s 对比度复核失败: %+v %v", target.selector, report, err)
				}
			}
			if tc.theme {
				vars, err := browser.Eval[[]string](s, `(() => {
					const cs = getComputedStyle(document.documentElement);
					return [cs.getPropertyValue('--sky-heading-size').trim(), cs.getPropertyValue('--sky-body-size').trim(),
						cs.getPropertyValue('--sky-radius-xl').trim(), cs.getPropertyValue('--sky-btn-radius').trim()];
				})()`)
				if err != nil {
					t.Fatal(err)
				}
				if vars[0] != "40px" || vars[1] != "18px" || vars[3] != "12px" {
					t.Fatalf("主题变量未生效: %v", vars)
				}
				checks := []struct {
					name string
					got  []string
					want []string
				}{
					{"带副标题标题", styles.H1, []string{"40px", "800", "rgb(11, 37, 69)"}},
					{"无副标题标题", styles.Section, []string{"30px", "800", "rgb(11, 37, 69)"}},
					{"作者排版覆盖", styles.Override, []string{"22px", "400", "rgb(185, 28, 28)"}},
					{"正文", styles.Copy, []string{"18px", "31.5px", "rgb(55, 65, 81)"}},
					{"按钮", styles.Primary, []string{"rgb(29, 78, 216)", "rgb(255, 255, 255)", "12px"}},
					{"页面底色", styles.Body, []string{"rgb(246, 244, 239)"}},
					{"链接", styles.Link, []string{"rgb(29, 78, 216)", "none"}},
				}
				for _, c := range checks {
					if strings.Join(c.got, "|") != strings.Join(c.want, "|") {
						t.Errorf("%s 未跟随主题：%v，期望 %v", c.name, c.got, c.want)
					}
				}
				if styles.Card[0] != vars[2] {
					t.Errorf("卡片圆角未使用主题圆角：%v，--sky-radius-xl=%s", styles.Card, vars[2])
				}
				if err := s.Hover(".sky-c-theme-copy p a", 2*time.Second); err != nil {
					t.Fatal(err)
				}
				if err := s.WaitFor(`getComputedStyle(document.querySelector('.sky-c-theme-copy p a')).color==='rgb(185, 28, 28)'`, 2*time.Second); err != nil {
					t.Errorf("链接悬停色未跟随主题: %v", err)
				}
				metrics["theme"] = styles
			} else {
				checks := []struct {
					name string
					got  []string
					want []string
				}{
					{"无主题一级标题", styles.H1[:2], []string{"32px", "700"}},
					{"无主题正文", styles.Copy[:1], []string{"16px"}},
					{"无主题按钮", styles.Primary[:1], []string{"rgb(37, 99, 235)"}},
				}
				for _, c := range checks {
					if strings.Join(c.got, "|") != strings.Join(c.want, "|") {
						t.Errorf("%s 未回落默认：%v，期望 %v", c.name, c.got, c.want)
					}
				}
				if styles.Link[0] == "rgb(29, 78, 216)" || styles.Link[1] == "none" {
					t.Errorf("无主题时链接被主题值污染：%v", styles.Link)
				}
				metrics["plain"] = styles
			}
			quality, err := s.InspectQuality(".sky-page", ".sky-page > *", "")
			if err != nil || quality.Coverage["space"] < 1 || quality.Coverage["content"] == 0 {
				t.Fatalf("主题页面视觉采样为空: %+v %v", quality, err)
			}
			themeSamples = append(themeSamples, themeSample{name: fmt.Sprintf("%s-%d", tc.name, tc.width), width: tc.width, audit: quality})
			if evidence != "" {
				if png, err := s.Screenshot(); err == nil {
					browser.SavePNG(t, filepath.Join(evidence, "current", "theme"), fmt.Sprintf("%s-%d", tc.name, tc.width), png)
				}
			}
		})
	}
	// 样本记录挂在父用例上，报告按父用例汇总主题组合的视口数量。
	for _, sample := range themeSamples {
		sample.audit.LogQuality(t, "/theme", sample.width, "site", "theme/"+sample.name+".png")
	}
	stats, err := json.Marshal(metrics)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("THEME-SWEEP %s", stats)
}
