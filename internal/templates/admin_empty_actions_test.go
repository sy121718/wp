package templates

import (
	"go_wp/pkg/facing"
	"strings"
	"testing"
)

func TestAdminEmptyActionI18nKeysSeeded(t *testing.T) {

	wantKeys := map[string]string{
		"rolePermNilAct":  "grant_menu_tree.html",
		"trfGoOverview":   "seo.html",
		"trfGoPages":      "traffic/overview.html",
		"mlRunTimeTry":    "mail_automation_run.html",
		"mlCampEmptyAct":  "mail_campaign.html",
		"redirNilAction":  "page_redirects.html",
		"redirPickPrjTtl": "page_redirects.html",
		"redirPickPrjAct": "page_redirects.html",
		"mlCtsEmptyClear": "mail_contacts.html",
	}

	langs := seedLangPairs(t)

	for key, tpl := range wantKeys {
		got := langs[key]
		if got == nil {
			t.Errorf("词条 %q 不在 public/schema 里：英文界面上会一直显示中文", key)
			continue
		}
		if !got["zh-CN"] || !got["en-US"] {
			t.Errorf("词条 %q 语言不成对：zh-CN=%v en-US=%v", key, got["zh-CN"], got["en-US"])
		}

		body := adminTemplateSource(t, tpl)
		if !strings.Contains(body, `"`+key+`"`) {
			t.Errorf("词条 %q 在 %s 里没有取词点（词条与模板失去同步）", key, tpl)
		}
	}
}

func countEmptyActions(out string) int {
	return strings.Count(out, `class="empty-actions"`)
}

// emptyActionsRegion 取出空态动作区的 HTML 片段（从 .empty-actions 到它自己的 </div>），
// 让断言只作用于「空态那颗入口」，不会被同页列表卡头部的主行动误判。
func emptyActionsRegion(t *testing.T, label, out string) string {
	t.Helper()
	start := strings.Index(out, `class="empty-actions"`)
	if start < 0 {
		t.Fatalf("%s：没有空态动作区", label)
	}
	end := strings.Index(out[start:], "</div>")
	if end < 0 {
		t.Fatalf("%s：空态动作区未闭合", label)
	}
	return out[start : start+end]
}

func assertEmptyActions(t *testing.T, label, out string, n int, wantHref string) {
	t.Helper()
	if got := countEmptyActions(out); got != n {
		t.Errorf("%s：期望 %d 处 .empty-actions，实际 %d 处", label, n, got)
	}
	if wantHref != "" && !strings.Contains(out, wantHref) {
		t.Errorf("%s：空态动作没有指向 %q", label, wantHref)
	}
}

func withKeys(base, over map[string]any) map[string]any {
	for k, v := range over {
		base[k] = v
	}
	return base
}

func analyticsProbeData(over map[string]any) map[string]any {
	return withKeys(map[string]any{
		"Projects": []any{}, "SelectedProject": "", "FilterFrom": "", "FilterTo": "",
		"RangeFrom": "", "RangeTo": "", "Total": 0, "Visitors": 0,
		"Daily": []any{}, "Paths": []any{}, "PathTotal": 0,
		"Referrers": []any{}, "UAClasses": []any{}, "Langs": []any{},
		"RankLimit": 10, "BreakdownUnavailable": false,
	}, over)
}

func redirectProbeData(over map[string]any) map[string]any {
	return withKeys(map[string]any{
		"Title": "重定向管理", "PagePath": "/api/page/redirect",
		"OkKey": "", "ErrKey": "", "Done": "", "ErrText": "",
		"CreateSource": "", "CreateTarget": "", "CreateFailed": false,
		"Projects": []any{map[string]any{"ID": "pr1", "Name": "官网"}}, "SelectedProject": "pr1",
		"Items": []any{}, "Total": 0, "EffectiveCount": 0, "MultiHopCount": 0, "LoopCount": 0,
		"canAccess": func(string, ...string) bool { return true },
	}, over)
}

func marketingProbeData(over map[string]any) map[string]any {
	return withKeys(map[string]any{
		"Contacts": []any{}, "ContactTotal": int64(0),
		"Campaigns": []any{}, "CampaignTotal": int64(0),
		"Accounts": []any{}, "Templates": []any{},
		"Page": 1, "Keyword": "", "Status": "",
		// 活动 / 模板列表新增了筛选与抽屉入口，页面会读这两个路径与语言清单。
		"BasePath": "/admin/mail/campaigns", "Locale": "", "LocaleOptions": []any{},

		"canAccess": func(path string, method ...string) bool {
			return path == "/api/mail/campaign/save"
		},
	}, over)
}

func TestAdminEmptyStateHasActions(t *testing.T) {
	t.Run("menus/有新建权限→空态抽屉新建入口", func(t *testing.T) {
		useResourceRoutes(t)
		out := renderAdminEmptyProbe(t, "admin/system/menus", map[string]any{
			"Rows": []any{}, "Parents": []any{}, "canAccess": func(path string, method ...string) bool { return path == "/api/menu/create" },
		})
		assertEmptyKeepsTableHead(t, "menus", out, "7", []string{"还没有资源"})
		assertEmptyActions(t, "menus", out, 1, "")
		// 新建入口是抽屉（GET 片段进 #admin-drawer-body），不再是整页跳转的 <a href>：
		// 空态里必须有一颗能用的抽屉按钮。
		for _, want := range []string{"data-drawer-open", `data-drawer-src="/admin/menus/new"`} {
			if !strings.Contains(emptyActionsRegion(t, "menus", out), want) {
				t.Errorf("menus：空态动作缺少 %q", want)
			}
		}
		// 列表卡头部的主行动与空态那颗是同一份抽屉按钮：两处入口都不能缺席。
		if got := strings.Count(out, `data-drawer-src="/admin/menus/new"`); got != 2 {
			t.Errorf("menus：列表卡头部 + 空态应各有一颗新建入口，实际 %d 处", got)
		}
		// 反向：形态回退成整页链接时判失败。
		if strings.Contains(out, `href="/admin/menus/new"`) {
			t.Error("menus：新建入口又变回整页跳转（应为抽屉按钮）")
		}
	})

	t.Run("menus/无新建权限→空态没有新建入口", func(t *testing.T) {
		useResourceRoutes(t)
		out := renderAdminEmptyProbe(t, "admin/system/menus", map[string]any{
			"Rows": []any{}, "Parents": []any{}, "Buttons": map[string]any{},
		})
		assertEmptyKeepsTableHead(t, "menus", out, "7", []string{"还没有资源"})
		if got := countEmptyActions(out); got != 0 {
			t.Errorf("menus：无菜单权限时空态不该有动作区，实际 %d 处", got)
		}
		if strings.Contains(out, `data-drawer-src="/admin/menus/new"`) {
			t.Error("menus：无菜单权限时仍渲染了新建入口")
		}
	})

	// 权限抽屉改为按需加载的片段（GET /admin/roles/permissions/drawer），
	// 空态动作必须跟着搬进 grant_menu_tree.html，否则「没有可分配菜单」时
	// 不再给出「去菜单管理」入口。
	t.Run("权限抽屉片段→空态仍指向菜单管理", func(t *testing.T) {
		out := adminTemplateSource(t, "grant_menu_tree.html")
		if !strings.Contains(out, `rolePermNilAct`) {
			t.Fatal("grant_menu_tree.html 里没有空态动作词条")
		}
		if !strings.Contains(out, `route("admin.system.menus")`) {
			t.Error("权限抽屉空态缺少「去菜单管理」入口")
		}
		if !strings.Contains(out, `"rolePermNilAct"`) {
			t.Error("权限抽屉空态缺少取词点")
		}
	})

	t.Run("seo/热门路径→去流量总览（带工程参数）", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/analytics/seo", map[string]any{
			"Projects":        []any{map[string]any{"ID": "pr1", "Name": "官网"}},
			"SelectedProject": "pr1", "Paths": []any{}, "HasPaths": false,
			"Buttons": map[string]any{"seo.audit": true},
		})

		assertEmptyActions(t, "seo", out, 1, `href="/admin/traffic?project=pr1"`)
	})

	t.Run("traffic/还没有工程→给去页面管理动作", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/traffic/overview.html", map[string]any{
			"Projects": []any{}, "Selected": "", "Days": 28,
			"TopQueries": []any{}, "Paths": []any{}, "Referrers": []any{},
			"UAClasses": []any{}, "Langs": []any{},
		})
		assertEmptyActions(t, "traffic/noProject", out, 1, `href="/admin/pages"`)
	})

	t.Run("traffic/明细被保留期清理→展示保留期清理说明", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/traffic/overview.html", map[string]any{
			"Projects":             []any{map[string]any{"ID": "pr1", "Name": "官网"}},
			"Selected":             "pr1",
			"Days":                 28,
			"TopQueries":           []any{},
			"Paths":                []any{},
			"Referrers":            []any{},
			"UAClasses":            []any{},
			"Langs":                []any{},
			"BreakdownUnavailable": true,
		})
		if !strings.Contains(out, "保留期") {
			t.Error("traffic/retention：保留期清理后应在维度榜空态说明原因")
		}
	})

	t.Run("mail_automation_run→刷新", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/mail/mail_automation_run", map[string]any{
			"Err": facing.Msg{},
			"D": map[string]any{
				"Explanation": facing.Msg{Fallback: "流程：欢迎邮件"}, "Explain": "流程：欢迎邮件", "Timeline": []any{}, "DoneNodes": 0, "TotalNodes": 3,
				"Run": map[string]any{"Status": "pending", "ErrorMessage": ""},
			},
		})

		assertEmptyKeepsTableHead(t, "mail_automation_run", out, "5", []string{"还没有执行记录"})
		assertEmptyActions(t, "mail_automation_run", out, 1, `href=""`)
	})

	t.Run("mail_campaign/链接与收件人都为空→回群发活动页", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/mail/mail_campaign", map[string]any{
			"Err": facing.Msg{},
			"R": map[string]any{
				"Campaign": map[string]any{"Name": "九月活动", "Status": "draft", "Subject": "上新"},
				"Links":    []any{}, "Recipients": []any{}, "Total": 0,
			},
		})

		assertEmptyKeepsTableHead(t, "mail_campaign", out, "3", []string{`colspan="7"`})
		assertEmptyActions(t, "mail_campaign", out, 2, `href="/admin/mail/campaigns"`)
	})

	t.Run("page_redirects/列表为空→去页面管理改 URL", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/page/page_redirects", redirectProbeData(map[string]any{"Items": []any{}}))
		assertEmptyKeepsTableHead(t, "page_redirects", out, "7", []string{"还没有重定向"})
		assertEmptyActions(t, "page_redirects", out, 1, `href="/admin/pages"`)
	})

	t.Run("page_redirects/没有工程→补 title 与建工程入口", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/page/page_redirects", redirectProbeData(map[string]any{
			"Projects": []any{}, "SelectedProject": "",
		}))
		assertEmptyActions(t, "page_redirects/noProject", out, 1, `href="/admin/pages"`)
		if !strings.Contains(out, "还没有可管理的站点工程") {
			t.Error("page_redirects：未选到工程档应补上 title（原先只有 desc）")
		}
	})

	t.Run("mail_contacts/联系人带筛选→清空筛选", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/mail/mail_contacts", marketingProbeData(map[string]any{
			"Contacts": []any{}, "Keyword": "nobody", "Status": "subscribed",
		}))

		assertEmptyActions(t, "mail_contacts/contacts", out, 1, `href="/admin/mail/contacts"`)
	})

	t.Run("mail_contacts/联系人无筛选→不给动作", func(t *testing.T) {
		out := renderAdminEmptyProbe(t, "admin/mail/mail_contacts", marketingProbeData(map[string]any{
			"Contacts": []any{},
		}))

		assertEmptyActions(t, "mail_contacts/noFilter", out, 0, "")
	})
}
