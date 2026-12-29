package templates

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"go_wp/pkg/i18n"
	"go_wp/pkg/pagination"
	"go_wp/public/lang"
)

// 公共块从真实调用点执行。纯展示块两种权限下均须输出正文，受保护入口须随授权切换。
func adminUIAccessCases() map[string]accessCase {
	type data = map[string]any
	cases := map[string]accessCase{}
	add := func(path string, vars data, caller string, fixed []string, protected ...string) {
		cases["admin/"+path+".html"] = accessCase{data: vars, caller: caller, check: func(t *testing.T, out string, allow bool) {
			t.Helper()
			for _, part := range fixed {
				if !strings.Contains(out, part) {
					t.Errorf("公共模板未输出 %q", part)
				}
			}
			for _, part := range protected {
				if strings.Contains(out, part) != allow {
					t.Errorf("受保护内容 %q 显隐与授权 %v 不符", part, allow)
				}
			}
		}}
	}
	block := func(name string, vars data, body string, fixed []string, protected ...string) {
		path := "partials/" + name
		add(path, vars, `{{import "/admin/`+path+`.html"}}`+body, fixed, protected...)
	}
	show := func(name, body string, fixed ...string) { block(name, nil, body, fixed) }
	failure := data{"Status": 422, "Message": "输入无效", "RequestID": "req-7", "Fields": []data{{"Name": "name", "Message": "不能为空"}}, "Items": []data{{"Name": "商品", "Message": "已停用"}}}
	for _, path := range []string{"errors/failure", "errors/page"} {
		add(path, failure, "", []string{`data-request-id="req-7"`, `data-error-field="name"`, "已停用"})
	}
	add("partials/ai_job_badge", nil, `{{include "/admin/partials/ai_job_badge.html" "running"}}`, []string{"运行中"})
	add("partials/task_status_badge", nil, `{{include "/admin/partials/task_status_badge.html" "partial"}}`, []string{"部分完成"})
	add("partials/severity_badge", nil, `{{include "/admin/partials/severity_badge.html" "high"}}`, []string{"badge-danger"})
	add("partials/created_link", data{"message": "已创建", "href": "/admin/products", "label": "查看商品", "link": "data-created-link"}, "", []string{"data-created-link", "查看商品"})
	add("partials/empty_state", data{"title": "暂无记录", "actionHref": "/admin/orders", "actionLabel": "订单列表"}, "", []string{`class="empty-state" role="status"`, "暂无记录", "订单列表"})
	add("partials/enum_badge", data{"Kind": "orderStatus", "Value": "completed", "Label": "已完成"}, "", []string{"badge-ok", "已完成"})
	add("partials/stat_spark", data{"Points": "1,2,3", "Tone": "up"}, "", []string{`data-points="1,2,3"`})
	add("partials/write_success", data{"HasSuccessMessage": false}, "", []string{`role="status"`, "操作成功"})
	nav := data{"NavItems": navAriaCurrentTree(), "NavCurrentPath": "/admin/pages"}
	add("partials/sidebar", nav, "", []string{"adminRail", `aria-current="page"`})
	block("nav-nodes", nav, `{{yield navNodes(nodes=.NavItems,depth=0,owner=navOwner(.NavItems,.NavCurrentPath),currentPath=.NavCurrentPath)}}`, []string{"回收站", `aria-current="page"`})
	page := data{"Present": true, "Page": pagination.NewPage(100, 2, 10), "ReqPath": "/admin/orders", "PageParam": "page", "LimitParam": "limit"}
	add("partials/pagination", page, "", []string{"page=1", "page=3"})
	block("pager_control", page, `{{yield paginationControl(page=.Page,path=.ReqPath)}}`, []string{"page=1", "page=3"})
	opt := []data{{"Key": "7", "Label": "运营", "Checked": true}}
	block("assign_fields", data{"ProjectID": 4, "RecordID": 9, "Admins": opt, "Roles": opt}, `{{yield projectAssignFields()}}`, []string{"projectId", "adminIds", "roleCodes", "checked"})
	show("alert_shell", `{{yield alertOpen(title="警告")}}请检查{{yield alertClose()}}`, "警告", "请检查")
	show("badge_shell", `{{yield badgeSelectionCount(label="已选")}}`, "badge-mute", "data-selected-count", `aria-live="polite"`, "已选")
	show("bulk_bar", `{{yield bulkBarOpen(count="已选 {n}")}}<button type="submit" class="btn btn-sm btn-danger" data-confirm="确认移除" data-confirm-danger>删除</button>{{yield bulkBarClose()}}`, "data-bulk-count", "确认移除", "删除")
	show("card_shell", `{{yield cardOpen(title="订单",hint="详情")}}{{yield cardClose()}}`, "订单", "详情")
	show("csrf_field", `{{yield csrfField()}}`, `name="csrf_token"`, `value="tok"`)
	show("data_list_shell", `<dl class="kv">{{yield dataListItem(label="订单",value="123")}}{{yield dataListItemOpen(label="备注")}}已支付{{yield dataListItemClose()}}</dl>`, "123", "备注", "已支付")
	show("work_area", `{{yield workNavHead()}}{{yield workPending()}}`, "data-work-toggle", "data-work-pending", "data-work-links", "未保存的改动")
	show("date_range", `{{yield dateRangeOpen()}}{{yield dateRangeClose()}}`, "data-wb-daterange", "data-wb-presets")
	show("dropdown_menu_shell", `{{yield dropdownOpen(id="more",label="更多")}}{{yield dropdownLink(label="链接",href="#more")}}{{yield dropdownSep()}}{{yield dropdownItem(label="选择")}}{{yield dropdownClose()}}`, "更多", "链接", "选择")
	show("enum_badge_class", `{{yield enumBadgeClass(statusKind="couponState",statusValue="expired")}}`, "badge-danger")
	show("filter_controls", `
        {{yield searchField(label="搜索")}}
        {{yield filterLinksOpen(ariaLabel="筛选")}}{{yield filterLink(url="/admin/orders",name="status",value="paid",current="paid",label="已付款")}}{{yield filterLinksClose()}}
        {{yield segmentedOpen(label="区域")}}{{yield segmentedOpt(name="region",value="cn",label="国内")}}{{yield segmentedClose()}}
        {{yield selectFilterOpen(id="site",name="site")}}{{yield selectFilterOpt(value="1",label="站点")}}{{yield selectFilterClose()}}
        {{yield multiFilterOpen(id="tags")}}{{yield multiFilterOpt(name="tag",value="2",label="标签")}}{{yield multiFilterClose()}}
        {{yield filterFieldOpen(id="note",label="备注")}}<input id="note">{{yield filterFieldClose()}}
        {{yield filterReset(href="/admin/orders",active=true)}}`, "搜索", "status=paid", "国内", "站点", "标签", "备注")
	show("form_field", `{{yield checkboxField(label="启用")}}{{yield fieldOpen(id="name",label="名称")}}<input id="name">{{yield fieldClose(id="name",error="不能为空")}}`, "启用", "名称", "不能为空")
	show("list_export", `{{yield listExport(url="/admin/orders/export") content}}{{yield exportColumn(name="id",label="编号")}}{{end}}`, "data-export-url", "编号")
	show("list_shell", `{{yield listFilterOpen()}}{{yield listFilterClose()}}{{yield listCardOpen(title="记录")}}{{yield listCardTools()}}{{yield listCardHeadClose()}}{{yield listCardClose()}}`, "filter-bar", "记录", "list-card")
	show("modal_shell", `{{yield modalOpen(id="confirm",title="确认")}}{{yield modalFoot()}}保存{{yield modalClose()}}`, "确认", "保存")
	show("popover_shell", `{{yield popoverOpen(id="info",label="说明")}}内容{{yield popoverClose()}}`, "说明", "内容")
	show("skeleton", `{{yield skeletonLine()}}{{yield skeletonBlock()}}{{yield skeletonCard()}}`, "skeleton-line", "skeleton-block", "skeleton-card")
	show("table_shell", `<table x-table :selectable="true" :actions="true"><template x-slot="head"><th>记录</th></template>
        <tr><td x-row-check value="9"></td><td>订单</td><td x-row-actions>操作</td></tr>
        <tr x-empty-row title="没有记录"></tr></table>`, "data-check-item", "col-actions", "没有记录")
	show("table_thumb", `{{yield tableThumb(src="/image.png",alt="封面")}}`, "/image.png", "封面")
	show("tabs_shell", `{{yield tabsOpen(id="views")}}{{yield tabListOpen()}}{{yield tabButton(panel="a",label="首页",active=true)}}{{yield tabButtonOpen(panel="b")}}其他{{yield tabButtonClose()}}{{yield tabListClose()}}
        {{yield tabPanelOpen(panel="a",active=true)}}详情{{yield tabPanelClose()}}{{yield tabsClose()}}`, "首页", "其他", "详情")
	show("time_range", `{{yield timeRange(from="2026-01-01T12:00",to="2026-01-02T12:00")}}`, "2026-01-01 12:00", "2026-01-02 12:00")
	block("drawer_shell", nil, `{{yield drawerOpen(id="edit",action="/admin/products/status")}}{{yield drawerClose(saveLabel="保存",cancelLabel="关闭",allowed=canAccess("/admin/products/status","POST"))}}`, []string{"csrf_token"}, `type="submit"`)
	block("form_shell", nil, `{{yield formOpen(id="edit",action="/admin/products/status")}}{{yield formClose(cancelHref="/admin/products",allowed=canAccess("/admin/products/status","POST"))}}`, []string{"csrf_token"}, `type="submit"`, `href="/admin/products"`)
	block("resource", nil, `<button x-drawer-trigger type="button" src="/admin/orders/dispatch-form">分包</button>
        <form x-action method="post" action="/admin/products/status" label="修改"></form>`, nil, "data-drawer-src", "/admin/orders/dispatch-form", "/admin/products/status", "csrf_token")
	block("stat_shell", nil, `
        {{yield statCard(label="订单",value="20",href="/admin/orders")}}
        {{yield statFrame(label="商品",iconName="settings",moreHref="/admin/products",moreLabel="更多") content}}
            {{yield statMain() content}}12{{end}}{{yield statInline(label="库存") content}}99{{end}}
        {{end}}`, []string{"订单", "商品", "库存"}, "/admin/orders", "/admin/products", "更多")
	block("widget_shell", nil, `{{yield widgetSlot(src="/admin/overview")}}`, nil, "data-widget-retry", "/admin/overview")
	template := data{"Name": "默认模板", "ID": 3, "IsDefault": true}
	binding := data{"DetailOptions": []data{template}, "DetailDefault": template, "ArchiveOptions": []data{template}, "ArchiveDefault": template}
	block("template_binding", data{"SelectedProject": 4, "Binding": binding}, `
        {{yield templateBinding(detailLabel="详情",archiveLabel="列表",bindURL="/admin/products/settings/template-bind",
          dispatchURL="/admin/content-templates",previewURL="/admin/products/settings/template-preview",allowed=canAccess("/admin/products/settings/template-bind","POST"))}}`,
		[]string{"默认模板", `value="detail"`, `value="archive"`}, `type="submit"`, `href="/admin/content-templates"`, "/admin/content-templates/edit?", "/admin/products/settings/template-preview")
	return cases
}

// 只有预览权限时仍可查看非默认候选，不能绑定、编辑或进入分发页。
func TestTemplateBindingPreviewOnly(t *testing.T) {
	seed, err := lang.Load()
	if err != nil {
		t.Fatal(err)
	}
	sample := adminUIAccessCases()["admin/partials/template_binding.html"]
	tmpl, err := groupDSet(t).Parse("admin/binding_probe.html", sample.caller)
	if err != nil {
		t.Fatal(err)
	}
	type data = map[string]any
	var options []data
	for i := 1; i <= 9; i++ {
		options = append(options, data{"ID": strconv.Itoa(i), "Name": "模板 " + strconv.Itoa(i), "IsDefault": false})
	}
	sample.data["Binding"] = data{"DetailDefault": nil, "DetailOptions": options, "ArchiveDefault": nil, "ArchiveOptions": []data{}}
	for _, tc := range []struct{ lang, hint, overflow string }{
		{"zh-CN", "此处不显示缩略图", "最后 1 个候选项只显示名称"},
		{"en-US", "No thumbnail shown here", "remaining options show names only (1)"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			scope := groupDRenderScopeFor(tc.lang)
			scope.Translate = func(key, fallback string) string {
				if entry, ok := seed.Lookup(tc.lang, key); ok {
					return entry.Value
				}
				t.Errorf("缺少 %s 词条 %s", tc.lang, key)
				return fallback
			}
			scope.TranslateNamed = func(key, fallback string, args map[string]any) string {
				params := map[string]string{}
				for name, value := range args {
					params[name] = fmt.Sprint(value)
				}
				return i18n.FillTranslate(scope.Translate, key, fallback, params)
			}
			vars := scope.VarMap()
			vars.Set("canAccess", func(path string, method ...string) bool {
				return path == "/admin/products/settings/template-preview" && len(method) == 1 && method[0] == "GET"
			})
			var buf bytes.Buffer
			if err := tmpl.Execute(&buf, vars, sample.data); err != nil {
				t.Fatal(err)
			}
			out := buf.String()
			if strings.Count(out, `<iframe src="`) != 8 || strings.Contains(out, "template=9") || !strings.Contains(out, tc.hint) || !strings.Contains(out, tc.overflow) {
				t.Errorf("应只加载前八个候选并显示本地化的预览上限提示，实际加载 %d 帧", strings.Count(out, `<iframe src="`))
			}
			if strings.Contains(out, `type="submit"`) || strings.Contains(out, "/admin/content-templates") || strings.Count(out, "disabled") < 9 {
				t.Error("只读预览不得启用绑定或显示管理链接")
			}
		})
	}
}
