package templates

import (
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/pagination"
	"go_wp/pkg/uispec"
	"regexp"
	"strings"
	"testing"
	"time"
)

func renderSessionDetail(t *testing.T, data map[string]any) string {
	t.Helper()
	out, err := render(t, newAdminTitleSet(t), "admin/ai/session_detail.html", data)
	if err != nil {
		t.Fatalf("会话详情页渲染失败: %v", err)
	}
	return out
}

func renderSessionPage(t *testing.T, data map[string]any) string {
	t.Helper()
	out, err := render(t, newAdminTitleSet(t), "admin/ai/sessions", data)
	if err != nil {
		t.Fatalf("会话页渲染失败: %v", err)
	}
	return out
}

func sessionPageBase() map[string]any {
	data := adminShellData()
	data["Rows"] = []any{}
	data["Total"] = int64(0)
	data["Pagination"] = pagination.NewPage(0, 1, 20)
	data["HasFilter"] = false
	data["Tab"] = "sessions"
	data["IsModels"] = false
	data["canAccess"] = func(path string, methods ...string) bool { return path == "/admin/ai/sessions" }
	data["MineOnly"] = false

	data["Buttons"] = map[string]bool{}
	data["Filter"] = aidto.SessionQuery{Status: -1}
	data["Usage"] = aidto.SessionUsage{}
	data["Trend"] = aidto.SessionTrend{}
	data["FilterOptions"] = aidto.SessionFilterOptions{}
	return data
}

func detailSection(t *testing.T, body string) string {
	t.Helper()
	start := strings.Index(body, `class="event-list"`)
	if start < 0 {
		t.Fatalf("页面里没有详情区")
	}
	return body[start:]
}

func tableView() uispec.View {
	return uispec.View{Type: uispec.TypeTable, Title: "热销商品", Table: &uispec.TableView{
		Columns: []uispec.Column{{Label: "商品"}, {Label: "销量", Align: "num"}},
		Rows:    []uispec.TableRow{{Cells: []uispec.TableCell{{Text: "甲"}, {Text: "3", Num: true}}}},
	}}
}

func sessionEventRow(seq int64, kind, tone, content, tool, phase string, views []uispec.View) map[string]any {
	return map[string]any{
		"Seq": seq, "Kind": kind, "Tone": tone, "Content": content,
		"Views": views, "HasViews": len(views) > 0,
		"At": time.UnixMilli(1791135000000), "Tool": tool, "Phase": phase,
		"ViewsCtx": map[string]any{"Views": views},
	}
}

func TestSessionDetailRendersBlocks(t *testing.T) {
	data := sessionPageBase()
	detail := aidto.SessionDetail{}
	detail.ID = 7
	detail.ProviderKey = "sess-tools"
	detail.ModelID = "muse-spark-1.3"
	detail.EventCount = 4
	detail.VisibleTokens = 1234
	detail.CompactCount = 1
	data["DetailID"] = int64(7)
	data["Detail"] = detail
	data["Events"] = []any{
		sessionEventRow(4, "assistant", "ok", "见下表\n第二行", "", "", []uispec.View{tableView()}),
		sessionEventRow(3, "tool", "warn", "已接受", "ui_render", "result", []uispec.View{}),
	}

	body := renderSessionDetail(t, data)

	for _, want := range []string{`class="event-list"`, "#7", "sess-tools", "见下表", "ui_render"} {
		if !strings.Contains(body, want) {
			t.Errorf("详情区应含 %q", want)
		}
	}

	section := detailSection(t, body)
	if got := countTag(section, "th"); got != 2 {
		t.Errorf("表格应有 2 个表头，实际 %d", got)
	}
	if got := countTag(section, "td"); got != 2 {
		t.Errorf("表格应有 2 个单元格，实际 %d", got)
	}
	if !strings.Contains(section, "热销商品") {
		t.Error("表格标题应渲染出来")
	}

	if !strings.Contains(section, "见下表\n第二行") {
		t.Error("事件正文的换行应原样保留")
	}
}

func TestSessionDetailOmitsBlocksWhenNoRender(t *testing.T) {
	data := sessionPageBase()
	detail := aidto.SessionDetail{}
	detail.ID = 9
	data["DetailID"] = int64(9)
	data["Detail"] = detail
	data["Events"] = []any{
		sessionEventRow(2, "tool", "warn", "取到 2 行", "orders_top_products", "result", []uispec.View{}),
	}

	section := detailSection(t, renderSessionDetail(t, data))

	if got := countTag(section, "th"); got != 0 {
		t.Errorf("没有 render 结构时不该有表格，实际 %d 个表头", got)
	}
	if !strings.Contains(section, "orders_top_products") {
		t.Error("工具名仍应显示（它是「模型做了什么」的证据）")
	}
}

func TestSessionListNoLongerEmbedsDetail(t *testing.T) {
	body := renderSessionPage(t, sessionPageBase())
	if strings.Contains(body, `id="ai-session-detail"`) || strings.Contains(body, "事件时间线") {
		t.Error("会话列表不应再内嵌详情区")
	}
}

func TestSessionListPermissionBranchesBalanceContainers(t *testing.T) {
	div := regexp.MustCompile(`</?div(?:\s|>)`)
	for _, allowed := range []bool{true, false} {
		data := sessionPageBase()
		data["canAccess"] = func(path string, methods ...string) bool { return allowed && path == "/admin/ai/sessions" }
		body := renderSessionPage(t, data)
		if strings.Contains(body, `id="ai-sess-from"`) != allowed || strings.Contains(body, "你没有任何 AI 功能的访问权限") == allowed {
			t.Fatalf("会话页权限分支错误，会话权限=%t", allowed)
		}
		depth := 0
		for _, tag := range div.FindAllString(body, -1) {
			if strings.HasPrefix(tag, "</") {
				depth--
			} else {
				depth++
			}
			if depth < 0 {
				t.Fatalf("会话页存在多余的 </div>，会话权限=%t", allowed)
			}
		}
		if depth != 0 {
			t.Errorf("会话页 div 未配平，会话权限=%t，剩余 %d", allowed, depth)
		}
	}
}
