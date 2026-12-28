package templates

import (
	"strings"
	"testing"

	seodto "go_wp/internal/module/seo/dto"
)

func TestSavedKeywordExpert(t *testing.T) {
	scope := groupDRenderScopeFor("zh-CN")
	result := &seodto.ResearchResultResp{CanView: true, RunID: 42, ProjectID: "proj", Status: "partial", Reused: true, TitleFallback: "关键词", TitleKey: "kwTitle", Country: "<script>alert(1)</script>"}
	page := groupDData(map[string]any{
		"KeywordActions": []string{}, "DeviceActions": []string{}, "TargetActions": []string{}, "DataForSEOReady": true, "Country": "US", "Language": "en", "Limit": 10, "Selected": result.ProjectID,
		"Result": result, "Actions": []seodto.ResearchActionCard{}, "Projects": []seodto.ProjectOption{},
		"Runs": []seodto.ResearchRunRow{
			{ID: 42, Status: "partial", CanView: true, TitleKey: "kwTitle", TitleFallback: "关键词"},
			{ID: 43, Status: "failed", TitleKey: "kwTitle", TitleFallback: "关键词"},
		},
	})
	for path, obj := range map[string]any{
		"traffic/components/research_result": result,
		"traffic/keywords":                   page,
	} {
		out, err := render(t, reviewSet(t), "admin/"+path+".html", obj, scope)
		if err != nil {
			t.Error(path, err)
			continue
		}
		wants := []string{"data-kw-report"}
		if path == "traffic/keywords" {
			wants = append(wants, "confirmPaid", "id=42", "data-kw-analyze", "research=42", "project=proj")
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s 缺少 %q", path, want)
			}
		}
		if strings.Contains(out, "<script>alert(1)</script>") || strings.Contains(out, "id=43") {
			t.Errorf("%s 未转义内容或显示失败报告链接", path)
		}
	}
	page["canAccess"] = func(string, ...string) bool { return false }
	out, err := render(t, reviewSet(t), "admin/traffic/keywords.html", page, scope)
	if err != nil || strings.Contains(out, "data-kw-analyze") || strings.Contains(out, "confirmPaid") {
		t.Errorf("无权限时不能拉取或提交分析 %v", err)
	}
}
func TestDataForSEOAdvice(t *testing.T) {
	for _, tc := range []struct{ reason, want string }{
		{"blocked", "网络安全策略"}, {"auth", "API 密码"}, {"rate", "频繁"}, {"network", "网络"}, {"balance", "不足"}, {"timeout", "超时"}, {"missing", "保存"}, {"invalid", "无法识别"}, {"provider", "暂时不可用"}, {"", "未提供余额"},
	} {
		body, err := render(t, reviewSet(t), "admin/system/components/conn_test_result.html", map[string]any{
			"Failed": tc.reason != "", "ErrKey": "",
			"Result": &seodto.ConnTestResp{Provider: "dataforseo", Reason: tc.reason},
		}, groupDRenderScopeFor("zh-CN"))
		if err != nil || !strings.Contains(body, tc.want) || strings.Contains(body, "USD0.00") {
			t.Errorf("%s 提示不符 %v %s", tc.reason, err, body)
		}
	}
}
