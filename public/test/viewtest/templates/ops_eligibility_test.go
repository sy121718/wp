package templates

import (
	"strings"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	seodto "go_wp/internal/module/seo/dto"
)

func TestOpsActionsRequireServiceEligibility(t *testing.T) {
	set := reviewSet(t)
	scope := groupDRenderScopeFor("zh-CN")
	for _, state := range []string{"unexpected", "suggested", "enabled"} {
		tools := aiservice.ToolManager{ProjectName: "商城", Scope: aimodel.ToolScope{ProjectID: "p"}, Tools: []aiservice.ManagedTool{{ReusableTool: aimodel.ReusableTool{ToolKey: "my_traffic", State: state}, Allowed: true, Metric: "outOfStock"}}}
		out, err := render(t, set, "admin/ai/drawers/tools.html", tools, scope)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out, "aim-tool-form") || strings.Contains(out, "data-tool-review") {
			t.Errorf("未交付动作资格时 %s 仍展示操作", state)
		}
	}
	data := groupDData(map[string]any{
		"KeywordActions": []string{"volume", "ideas"}, "DeviceActions": []string{"volume"}, "TargetActions": []string{"ideas"},
		"DataForSEOReady": true, "Country": "US", "Language": "en", "Limit": 10, "Selected": "proj",
		"Actions": []seodto.ResearchActionCard{{ID: "volume", TitleKey: "kwMetrics", TitleFallback: "指标", NeedsKeywords: true}}, "Projects": []seodto.ProjectOption{}, "Runs": []seodto.ResearchRunRow{},
		"Result": &seodto.ResearchResultResp{ProjectID: "proj", RunID: 42, Status: "partial", TitleKey: "kwTitle", TitleFallback: "关键词"},
	})
	out, err := render(t, set, "admin/traffic/keywords.html", data, scope)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "data-kw-analyze") || strings.Contains(out, "research=42") {
		t.Error("无可读资格时不能仅凭状态显示分析入口")
	}
}

func TestAuditFilterResetPreservesScope(t *testing.T) {
	data := groupDData(map[string]any{
		"Summary": admindto.AuditSummaryResp{}, "OpsFilter": admindto.AuditLogQuery{},
		"SetsFilter":  admindto.SettingAuditQuery{ProjectID: "p+1", Keyword: "shop"},
		"OpsFiltered": false, "SetsFiltered": true, "RequestedTab": "",
		"InvalidProject": false, "InvalidIDs": false, "OpsFailed": false, "SetsFailed": false,
		"Sets": admindto.AuditEntries[admindto.SettingAuditItem]{},
		"Ops":  admindto.AuditEntries[admindto.AuditLogItem]{},
	})
	out, err := render(t, reviewSet(t), "admin/system/audit_logs.html", data, groupDRenderScopeFor("zh-CN"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `href="/admin/system/audit-logs?tab=settings&amp;project=p%2B1"`) || !strings.Contains(out, `name="setKeyword"`) {
		t.Error("重置设置变更筛选必须保留工程与当前标签")
	}
}
