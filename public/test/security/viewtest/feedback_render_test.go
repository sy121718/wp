package viewtest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	securityservice "go_wp/internal/module/security/service"
	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
	"go_wp/pkg/view/jet"
)

func TestFeedbackRequiresWriteResource(t *testing.T) {
	tmpl, vars := securityTemplate(t)
	vars["t"] = (jet.RenderScope{TranslateNamed: func(_ string, fallback string, args map[string]any) string {
		values := make(map[string]string)
		for k, v := range args {
			values[k] = fmt.Sprint(v)
		}
		out, ok := i18n.FillNamedPlaceholders(fallback, values)
		if !ok {
			t.Errorf("未填充占位参数 %s", fallback)
		}
		return out
	}}).VarMap()["t"]
	data := securityData("/admin/security/traffic")
	state := data["Risk"].(securityservice.RiskState)
	e := &state.Recent[0]
	e.ID = strings.Repeat("a", 32)
	e.Version = 2
	e.Verdict = "false_positive"
	e.ReviewedBy = 77
	e.ReviewedAt = time.Now()
	e.Score = 57
	e.Denied = false
	e.ChallengeRequired = true
	for _, tc := range []struct{ enabled, allowed bool }{{false, true}, {true, false}, {true, true}} {
		state.Scoring, state.FeedbackEnabled = tc.enabled, tc.enabled
		e.ChallengeRequired = tc.enabled
		data["Risk"] = state
		vars.Set("resource", func(path, method string) *view.Resource {
			if !tc.allowed || path != "/admin/security/feedback" || method != "POST" {
				return nil
			}
			return &view.Resource{URL: path}
		})
		markup := renderSecurity(t, tmpl, vars, data)

		for _, s := range []string{"/admin/security/feedback", e.ID, `name="verdict" value="clear"`, `name="verdict" value="malicious"`} {
			if strings.Contains(markup, s) != (tc.enabled && tc.allowed) {
				t.Errorf("反馈授权异常 %v %q", tc, s)
			}
		}
		for _, s := range []string{"人工复核", "实际要求追加验证", "风险分", ">57<", "操作人 #77"} {
			if strings.Contains(markup, s) != tc.enabled {
				t.Errorf("反馈显示异常 %v %q", tc, s)
			}
		}
		if strings.Contains(markup, `name="verdict" value="false_positive"`) {
			t.Error("重复标记按钮未隐藏")
		}
	}
	state.ReviewDays = 7
	state.ReviewPaging = pagination.NewPage(71, 4, 20)
	data["Risk"] = state
	markup := renderSecurity(t, tmpl, vars, data)
	for _, text := range []string{"共享异常总数", "新增记录保留 7 天", "事件 ID", "page=3", "本机待写入", e.ID} {
		if !strings.Contains(markup, text) {
			t.Errorf("缺少持久化展示 %q", text)
		}
	}
	for _, text := range []string{"最近 64 条", "随事件淘汰", "边缘来源与追踪 ID"} {
		if strings.Contains(markup, text) {
			t.Errorf("包含旧文案 %q", text)
		}
	}
}
