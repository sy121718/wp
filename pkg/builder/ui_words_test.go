package builder

import (
	"strings"
	"testing"

	"go_wp/pkg/builder/core"
)

type wordUsage map[string]bool

func (wordUsage) UseMenu(string)          {}
func (wordUsage) UseNavigation(string)    {}
func (wordUsage) UseBlock(string)         {}
func (w wordUsage) UseI18nKey(key string) { w[key] = true }

func TestSiteWordsFollowRuntimeAndPreview(t *testing.T) {
	for _, tc := range []struct {
		name, body, script string
		preview            bool
		want, skip         []string
	}{
		{"static", "<p>ok</p>", "", false, nil, []string{"uiSubmitFail", "chatSend", "demoBook"}},
		{"store", "<main data-site-cart data-site-read data-write></main>", "", false, []string{"payWidgetWait", "uiSubmitFail", "siteReadFailed"}, []string{"chatSend", "demoPaid", "demoBook"}},
		{"catalog", "<div data-site-catalog></div>", "site-chat-widget.js", true, []string{"demoNoProducts", "catalogInvalid"}, []string{"demoProducts", "demoStationery", "chatSend", "demoPaid", "uiSubmitFail"}},
		{"chat", "", "<script src=\"/static/js/ui/site-chat-widget.js\"></script>", false, []string{"chatSend"}, []string{"demoBook", "payWidgetWait"}},
		{"controls", "<div data-wb-token-search></div>", "", false, []string{"uiRemoveNamed"}, []string{"uiReset", "uiActualNo"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usage := wordUsage{}
			ctx := &core.RenderContext{Translate: func(key, _ string) string { return key + `"><img src=x>` }}
			ctx.SetUsageRecorder(usage)
			got, err := siteWords(ctx, &CompiledPage{HTML: tc.body, BodyScripts: tc.script, PreviewReadOnly: tc.preview})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, "t:data-") || strings.Contains(got, "<img") || (tc.name == "static" && got != "") {
				t.Fatalf("不应出现的输出 %s", got)
			}
			if tc.name == "controls" && !strings.Contains(got, `data-ui-remove-named="uiRemoveNamed&#34;&gt;&lt;img src=x&gt;"`) {
				t.Errorf("单项控件词条须展开为转义后的原生属性，实际为 %s", got)
			}
			for _, k := range tc.want {
				if !usage[k] || !strings.Contains(got, k) {
					t.Errorf("未取词或未记录依赖 %s", k)
				}
			}
			for _, k := range tc.skip {
				if usage[k] || strings.Contains(got, k) {
					t.Errorf("多余取词 %s", k)
				}
			}
		})
	}
}
