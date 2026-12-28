package templates

import (
	"strings"
	"testing"

	livechatdto "go_wp/internal/module/livechat/dto"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
	"golang.org/x/net/html"
)

func TestLivechatPresenceAndConversationStatus(t *testing.T) {
	states := map[string]string{"online": "lcAgentOn", "busy": "lcAgentBusy", "offline": "lcAgentOff"}
	statuses := []struct{ value, tone, key string }{
		{"human_handoff", "success", "lcHuman"},
		{"pending_agent", "warn", "lcPending"},
		{"closed", "mute", "lcCloseBtn"},
		{"bot_auto", "info", "lcBotAuto"},
		{"unknown", "info", "lcBotAuto"},
	}
	var rows []livechatdto.ConversationResp
	for i, status := range statuses {
		rows = append(rows, livechatdto.ConversationResp{ID: status.value, Status: status.value, ShortCode: i + 1})
	}
	for _, tc := range []struct {
		name, current string
		canPresence   bool
		total         int64
	}{
		{"在线", "online", true, 5},
		{"忙碌", "busy", true, 11},
		{"下线", "offline", true, 5},
		{"无权限", "online", false, 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := adminShellData()
			data["ProjectID"] = "p1"
			data["Projects"] = []livechatdto.ProjectOption{}
			data["StatusFilter"] = "all"
			// Result.Items 是业务行，内嵌 PageFacts.Items 是页码。单页与多页都应按业务行渲染。
			data["Conversations"] = pagination.NewResult(rows, tc.total, 1, len(rows))
			data["Selected"] = (*livechatdto.ConversationDetailResp)(nil)
			data["AgentPresence"] = tc.current
			data["CanPresence"] = tc.canPresence
			data["CanDetail"] = tc.current == "busy"
			data["resource"] = func(path, method string) *view.Resource {
				if path == "/api/livechat/presence" && method == "POST" && tc.canPresence {
					return &view.Resource{URL: path}
				}
				return nil
			}
			data["csrf_token"] = "请求令牌<&"
			// 让译文与兜底不同，确保共享块使用本次渲染的取词作用域。
			data["t"] = func(key, fallback string) string { return "词条-" + key }
			out, err := render(t, newAdminTestSet(), "admin/livechat/conversations.html", data)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out, "/api/livechat/conversations/detail?") != (tc.current == "busy") {
				t.Fatal("会话详情入口未按独立权限显示")
			}
			doc, err := html.Parse(strings.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			grids := peAll(doc, func(n *html.Node) bool { return peClass(n, "livechat-grid") })
			if len(grids) != 1 {
				t.Fatalf("会话区数量错误，实际为 %d", len(grids))
			}
			badges := peAll(grids[0], func(n *html.Node) bool { return peEl(n, "span") && peClass(n, "badge") })
			if len(badges) != len(statuses) {
				t.Fatalf("需要 %d 个会话徽标，实际为 %d", len(statuses), len(badges))
			}
			for i, b := range badges {
				status := statuses[i]
				if !peClass(b, "badge-"+status.tone) || peText(b) != "词条-"+status.key {
					t.Errorf("会话状态 %s 的徽标错误，实际为 %s %q", status.value, peAttr(b, "class"), peText(b))
				}
			}

			forms := peAll(doc, func(n *html.Node) bool { return peEl(n, "form") && peAttr(n, "action") == "/api/livechat/presence" })
			if !tc.canPresence {
				if len(forms) != 0 || strings.Contains(out, `name="presence"`) || strings.Contains(out, "词条-lcMyStatus") {
					t.Fatal("无权切换坐席状态时仍输出了入口或表单")
				}
				return
			}
			if len(forms) != len(states) {
				t.Fatalf("坐席状态表单数量错误，实际为 %d", len(forms))
			}
			seen := map[string]bool{}
			for _, form := range forms {
				if peAttr(form, "method") != "post" {
					t.Fatal("切换坐席状态应使用 POST")
				}
				inputs := peAll(form, func(n *html.Node) bool { return peEl(n, "input") })
				if len(inputs) != 2 {
					t.Fatalf("隐藏字段数量错误，实际为 %d", len(inputs))
				}
				values := map[string]string{}
				for _, input := range inputs {
					if peAttr(input, "type") != "hidden" {
						t.Fatal("表单应只包含隐藏输入")
					}
					values[peAttr(input, "name")] = peAttr(input, "value")
				}
				value := values["presence"]
				if states[value] == "" || seen[value] || values["csrf_token"] != data["csrf_token"] {
					t.Fatalf("坐席状态 %q 重复、无效或令牌错误", value)
				}
				seen[value] = true
				buttons := peAll(form, func(n *html.Node) bool { return peEl(n, "button") })
				if len(buttons) != 1 || peAttr(buttons[0], "type") != "submit" || peText(buttons[0]) != "词条-"+states[value] {
					t.Fatalf("坐席状态 %s 提交按钮错误", value)
				}
				button := buttons[0]
				if peClass(button, "btn-primary") != (tc.current == value && value != "offline") || peClass(button, "btn-danger") != (tc.current == value && value == "offline") {
					t.Errorf("当前为 %s，按钮 %s 的样式错误，实际为 %s", tc.current, value, peAttr(button, "class"))
				}
			}
		})
	}
}

func TestLivechatSettingsSaveRequiresPost(t *testing.T) {
	for _, writable := range []bool{false, true} {
		data := adminShellData()
		data["ProjectID"] = "p1"
		data["Projects"] = []livechatdto.ProjectOption{}
		data["Settings"] = livechatdto.SettingsResp{}
		data["canAccess"] = func(path string, method ...string) bool {
			return path == "/api/livechat/settings" && len(method) == 1 && (method[0] == "GET" || writable && method[0] == "POST")
		}
		out, err := render(t, newAdminTestSet(), "admin/livechat/settings.html", data)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := html.Parse(strings.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		forms := peAll(doc, func(n *html.Node) bool {
			return peEl(n, "form") && peAttr(n, "action") == "/api/livechat/settings" && peAttr(n, "method") == "post"
		})
		if len(forms) != 1 {
			t.Fatalf("预期客服设置表单可读，实际 %d 个", len(forms))
		}
		submits := peAll(forms[0], func(n *html.Node) bool { return peEl(n, "button") && peAttr(n, "type") == "submit" })
		if len(submits) > 1 || (len(submits) == 1) != writable {
			t.Fatalf("客服设置写权限 %v 时提交按钮有 %d 个", writable, len(submits))
		}
	}
}
