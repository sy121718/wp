package mailhttp

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/internal/templates"
	"go_wp/pkg/i18n"
	"go_wp/pkg/jsonx"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
	"go_wp/pkg/web"
)

type mailRunStub struct{ mailcontract.MailService }

func (mailRunStub) AutomationRunDetail(_ context.Context, _ uint64) (*maildto.AutomationRunDetailResp, error) {
	reason := mailenums.EncodeRunText(mailenums.RunKeyNodeGone, map[string]string{"node": "<node>"})
	raw := mailenums.EncodeRunText(mailenums.RunKeyStoppedWhy, map[string]string{"reason": reason})
	return &maildto.AutomationRunDetailResp{
		Run:     maildto.AutomationRunItem{ID: 21, Status: "stopped", ErrorMessage: reason, Failure: mailenums.DecodeRunMessage(reason)},
		Explain: raw, Explanation: mailenums.DecodeRunMessage(raw),
		Timeline: []maildto.AutomationNodeLogItem{{Detail: reason, Message: mailenums.DecodeRunMessage(reason)}},
	}, nil
}
func TestMailAutomationRunNestedLanguageOutlets(t *testing.T) {
	text.InstallRenderScope()
	i18n.InjectForTest(map[string]map[string]string{
		mailenums.RunKeyNodeGone:   {"zh-CN": "缺失节点 {node}", "en-US": "Missing node {node}"},
		mailenums.RunKeyStoppedWhy: {"zh-CN": "已停止：{reason}", "en-US": "Stopped: {reason}"},
	}, nil)
	t.Cleanup(func() { i18n.InjectForTest(nil, nil) })
	h := NewHandle(mailRunStub{}, nil, nil)
	r := web.New(templates.NewJetHTMLRender("", false))
	pageview.InstallOnRouter(r)
	r.GET("/admin/run", h.MailAutomationRunDetail).Page("admin/mail/mail_automation_run.html")
	if err := r.Group("/admin/run").BindViews(); err != nil {
		t.Fatal(err)
	}
	r.JSON().GET("/api/run", h.AutomationRunDetail)
	for lang, want := range map[string]string{"en-US": "Stopped: Missing node <node>", "zh-CN": "已停止：缺失节点 <node>"} {
		for _, path := range []string{"/admin/run", "/api/run"} {
			req := httptest.NewRequest("GET", path+"?id=21", nil)
			req.Header.Set("Accept-Language", lang)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			body := rec.Body.String()
			if rec.Code != 200 || strings.Contains(body, mailenums.RunKeyStoppedWhy) || strings.Contains(body, mailenums.RunKeyNodeGone) {
				t.Fatalf("%s %s %d %s", path, lang, rec.Code, body)
			}
			if path == "/api/run" {
				var result struct {
					Data maildto.AutomationRunDetailResp `json:"data"`
				}
				if err := jsonx.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Data.Explain != want || len(result.Data.Timeline) != 1 || result.Data.Run.ErrorMessage != result.Data.Timeline[0].Detail || !strings.HasSuffix(want, result.Data.Run.ErrorMessage) {
					t.Fatalf("JSON 说明或时间线错误 %v %s", err, body)
				}
			} else if !strings.Contains(body, strings.ReplaceAll(want, "<node>", "&lt;node&gt;")) || strings.Contains(body, "<node>") || strings.Count(body, "&lt;node&gt;") != 3 {
				t.Errorf("HTML %s 缺少转义后的嵌套参数", lang)
			}
		}
	}
}
