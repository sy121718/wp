package templates

import (
	"strings"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	aidto "go_wp/internal/module/ai/dto"
	aiservice "go_wp/internal/module/ai/service"
	analyticscontract "go_wp/internal/module/analytics/contract"
	customerdto "go_wp/internal/module/customer/dto"
	funnelservice "go_wp/internal/module/funnel/service"
	fxcontract "go_wp/internal/module/fx/contract"
	fxdto "go_wp/internal/module/fx/dto"
	imbotdto "go_wp/internal/module/imbot/dto"
	inventorycontract "go_wp/internal/module/inventory/contract"
	livechatdto "go_wp/internal/module/livechat/dto"
	loyaltyservice "go_wp/internal/module/loyalty/service"
	maildto "go_wp/internal/module/mail/dto"
	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	orderdto "go_wp/internal/module/order/dto"
	overviewdto "go_wp/internal/module/overview/dto"
	projectdto "go_wp/internal/module/project/dto"
	publicationservice "go_wp/internal/module/publication/service"
	purchasecontract "go_wp/internal/module/purchase/contract"
	securityservice "go_wp/internal/module/security/service"
	skilldto "go_wp/internal/module/skill/dto"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	userdto "go_wp/internal/module/user/dto"
	"go_wp/pkg/editlog"
	"go_wp/pkg/pagination"
	"go_wp/pkg/view"
)

func adminOtherAccessCases() map[string]accessCase {
	reports := imbotdto.ReportsPageResp{}
	reportData := view.ViewMap(&reports)
	view.AttachPagination(reportData, &reports)
	activity := view.ViewMap(&orderdto.CustomerActivityResp{})
	activity["Range"] = map[string]string{"From": "2026-01-01", "To": "2026-01-31"}

	site := projectdto.SiteResp{ID: "site-1", ProjectID: "p-1", Name: "春季站", Code: "spring", ConfigVersion: 7}
	cases := map[string]accessCase{
		"admin/partials/edit_history.html":                          {caller: `{{import "/admin/partials/edit_history.html"}}{{yield editHistory(path="/admin/products/changes",target="#pd-changes-widget",label="变更",created="创建",updated="更新",visual="画布") content}}{{.}}{{end}}`, data: view.ViewMap(&editlog.History{})},
		"admin/masterdata/components/change_origin.html":            {caller: `{{import "/admin/masterdata/components/change_origin.html"}}{{yield changeOrigin(origin="product")}}`},
		"admin/dashboard.html":                                      {permissionField: "CanUseAI"},
		"admin/ai/components/replica.html":                          {caller: `{{import "/admin/ai/components/replica.html"}}{{if canAccess("/api/ai/chat","POST") && canAccess("/api/page/create","POST")}}{{yield replicaDraft()}}{{end}}`},
		"admin/ai/components/ai_models_appended.html":               {data: map[string]any{"Models": aidto.ProviderCardResp{}, "Provider": &aidto.Provider{}}},
		"admin/ai/components/ai_write_result.html":                  {data: map[string]any{"Key": "MsgAISaved"}},
		"admin/ai/components/capability_filter.html":                {caller: `{{import "/admin/ai/components/capability_filter.html"}}{{yield availabilityFilter(baseURL="/admin",selected="",state="",text="")}}`},
		"admin/ai/components/expert_edit.html":                      {caller: `{{import "/admin/ai/components/expert_edit.html"}}{{yield expertEditor(allowed=canAccess("/admin/ai/workbench/manage/experts/save","POST"))}}`, data: view.ViewMap(&aiservice.ExpertManager{})},
		"admin/ai/components/expert_match.html":                     {data: view.ViewMap(&aidto.RoleMatch{})},
		"admin/ai/components/expert_preview.html":                   {data: view.ViewMap(&aiservice.ExpertManager{})},
		"admin/ai/components/expert_roles.html":                     {caller: `{{import "/admin/ai/components/expert_roles.html"}}{{yield expertChoices(current="")}}`},
		"admin/ai/components/manager_controls.html":                 {caller: `{{import "/admin/ai/components/manager_controls.html"}}{{yield managerScope()}}`, data: view.ViewMap(&aiservice.WorkbenchManager{})},
		"admin/ai/components/mcp_token_created.html":                {data: map[string]any{"Token": "test", "Tokens": []aidto.TokenRow{}, "HasRevoked": false, "MineOnly": false, "HideRevoked": false}},
		"admin/ai/components/mcp_token_row.html":                    {data: map[string]any{"Token": aidto.TokenRow{}}},
		"admin/ai/components/mcp_tokens.html":                       {data: view.ViewMap(&aidto.McpPageResp{})},
		"admin/ai/components/operation_previews.html":               {caller: `{{import "/admin/ai/components/operation_previews.html"}}{{yield opIdentity(id="source",field="sourceId",options=.Options)}}`, data: map[string]any{"Options": []any{}}},
		"admin/ai/components/operation_review.html":                 {data: view.ViewMap(&aiservice.OperationReview{})},
		"admin/ai/components/operation_signals.html":                {caller: `{{import "/admin/ai/components/operation_signals.html"}}{{yield opMetric(code="orders")}}`},
		"admin/ai/components/provider_card.html":                    {data: view.ViewMap(&aidto.ProviderCardResp{})},
		"admin/ai/components/provider_models.html":                  {data: view.ViewMap(&aidto.ProviderCardResp{})},
		"admin/ai/components/provider_picker.html":                  {data: view.ViewMap(&aidto.ModelCandidates{Provider: &aidto.Provider{}})},
		"admin/ai/components/public_results.html":                   {data: map[string]any{"Provider": "test", "Degraded": false, "Articles": []any{}}},
		"admin/ai/components/skill_preview.html":                    {data: view.ViewMap(&skilldto.RepositoryPreview{})},
		"admin/ai/components/ui_blocks.html":                        {data: map[string]any{"Views": []map[string]any{{"Type": "stat", "Stats": []any{}}}}},
		"admin/ai/drawers/capabilities.html":                        {data: view.ViewMap(&aiservice.WorkbenchCapabilities{})},
		"admin/ai/drawers/experts.html":                             {data: view.ViewMap(&aiservice.ExpertManager{})},
		"admin/ai/drawers/manage.html":                              {data: view.ViewMap(&aiservice.WorkbenchManager{})},
		"admin/ai/drawers/operations.html":                          {data: view.ViewMap(&aiservice.OperationPanel{})},
		"admin/ai/drawers/tools.html":                               {data: view.ViewMap(&aiservice.ToolManager{})},
		"admin/ai/session_detail.html":                              {data: map[string]any{"Detail": &aidto.SessionDetail{}}},
		"admin/analytics/components/seo_published_reports.html":     {data: view.ViewMap(&publicationservice.AuditResult{})},
		"admin/funnel/index.html":                                   {data: view.ViewMap(&funnelservice.View{})},
		"admin/imbot/components/bind_code_result.html":              {data: view.ViewMap(&imbotdto.BindCodeResp{})},
		"admin/imbot/drawers/binding_picker.html":                   {data: view.ViewMap(&imbotdto.DirectBindDrawerResp{})},
		"admin/imbot/drawers/bot_capabilities.html":                 {data: view.ViewMap(&imbotdto.BotCapabilitiesPageResp{})},
		"admin/imbot/drawers/bot_form.html":                         {data: view.ViewMap(&imbotdto.BotFormPageResp{})},
		"admin/imbot/drawers/bot_test.html":                         {data: view.ViewMap(&imbotdto.BotTestPageResp{})},
		"admin/imbot/drawers/report_form.html":                      {data: view.ViewMap(&imbotdto.ReportFormPageResp{})},
		"admin/imbot/reports.html":                                  {data: reportData},
		"admin/knowledge/components/nav.html":                       {caller: `{{import "/admin/knowledge/components/nav.html"}}{{yield knowledgeNav(active="index",project="")}}`},
		"admin/livechat/components/conversation_status.html":        {caller: `{{import "/admin/livechat/components/conversation_status.html"}}{{yield conversationStatus(status="open")}}`},
		"admin/livechat/conversations.html":                         {data: view.ViewMap(&livechatdto.ConversationsPageResp{})},
		"admin/livechat/settings.html":                              {data: view.ViewMap(&livechatdto.SettingsPageResp{})},
		"admin/loyalty/loyalty.html":                                {data: view.ViewMap(&loyaltyservice.Workspace{})},
		"admin/mail/components/mail_segment_preview.html":           {data: map[string]any{"Total": 1}},
		"admin/mail/components/run_status.html":                     {caller: `{{import "/admin/mail/components/run_status.html"}}{{yield runStatus(status="completed")}}`},
		"admin/mail/drawers/mail_account_test.html":                 {data: map[string]any{"ID": "account"}},
		"admin/mail/drawers/mail_campaign_plan.html":                {data: view.ViewMap(&maildto.CampaignPlanDrawerResp{})},
		"admin/mail/drawers/mail_segment_form.html":                 {data: view.ViewMap(&maildto.SegmentFormDrawerResp{})},
		"admin/mail/mail_automation_canvas.html":                    {data: map[string]any{"A": &maildto.AutomationItem{}}},
		"admin/mail/mail_automation_run.html":                       {data: map[string]any{"D": &maildto.AutomationRunDetailResp{}}},
		"admin/mail/mail_campaign.html":                             {data: map[string]any{"R": &maildto.CampaignReport{}}},
		"admin/mail/mail_contact_edit.html":                         {data: map[string]any{"Contact": &maildto.ContactItem{}}},
		"admin/mail/mail_template_editor.html":                      {data: map[string]any{"T": &maildto.TemplateItem{}}},
		"admin/membership/components/membership_recalc_result.html": {data: view.ViewMap(&membershipdto.RecalcResult{})},
		"admin/membership/content.html":                             {data: map[string]any{"ProjectID": "1", "SiteID": "2", "Projects": []any{}, "Sites": []any{}, "Tiers": []any{}, "Products": []any{}, "Current": map[string]any{"Revision": 0, "Audience": "all", "Body": "", "DelayDays": 0, "Enabled": true, "ID": "", "Title": "", "ValidDays": 1}, "Contents": []any{}, "Pagination": pagination.NewPage(0, 1, 20)}},
		"admin/my/profile.html":                                     {data: map[string]any{"Profile": admindto.AdminProfileResp{}}},
		"admin/overview/components/purchase_overview_bills.html":    {data: view.ViewMap(&overviewdto.PurchaseOverviewBillsResp{})},
		"admin/overview/purchase_overview.html":                     {data: map[string]any{"SelectedProject": "1", "Projects": []any{}, "From": "", "To": "", "Stats": &purchasecontract.PurchaseOverviewStats{}}},
		"admin/overview/warehouse_overview.html":                    {data: map[string]any{"SelectedProject": "1", "Projects": []any{}, "From": "", "To": "", "Stats": &inventorycontract.WarehouseOverviewStats{}}},
		"admin/partials/hub_tab.html":                               {caller: `{{import "/admin/partials/hub_tab.html"}}{{yield hubTab(href="/admin",label="首页",active=true)}}`},
		"admin/partials/media_field.html":                           {caller: `{{import "/admin/partials/media_field.html"}}{{yield mediaField(field="cover",value="",pickLabel="选择",clearLabel="清除")}}`},
		"admin/partials/media_gallery.html":                         {caller: `{{import "/admin/partials/media_gallery.html"}}{{yield mediaGallery(field="images",altField="alts",values=.Images,alts=.Images,heading="图片",addLabel="添加",altPlaceholder="说明",emptyLabel="暂无")}}`, data: map[string]any{"Images": []string{}}},
		"admin/partials/project_filter.html":                        {caller: `{{import "/admin/partials/project_filter.html"}}{{yield projectFilter(id="project",projects=.Projects,selected="")}}`, data: map[string]any{"Projects": []any{}}},
		"admin/partials/publish_targets.html":                       {data: map[string]any{"Sites": []map[string]string{{"ID": "1", "Name": "站点", "Code": "site"}}, "TargetSites": map[string]bool{"1": true}}},
		"admin/partials/rich_editor.html":                           {caller: `{{import "/admin/partials/rich_editor.html"}}{{yield richEditorIn(formID="edit",field="body",key="content",value="",target="")}}`},
		"admin/partials/seo_dup_kind.html":                          {caller: `{{import "/admin/partials/seo_dup_kind.html"}}{{yield seoDupKind(kind="product")}}`},
		"admin/partials/seo_grade.html":                             {caller: `{{import "/admin/partials/seo_grade.html"}}{{yield seoGrade(color="green")}}`},
		"admin/partials/seo_issue_line.html":                        {caller: `{{import "/admin/partials/seo_issue_line.html"}}{{yield seoIssueLine(key="title_length")}}`},
		"admin/partials/seo_section_name.html":                      {caller: `{{import "/admin/partials/seo_section_name.html"}}{{yield seoSectionName(key="title")}}`},
		"admin/partials/stat_delta.html":                            {caller: `{{import "/admin/partials/stat_delta.html"}}{{yield statDelta(change=.Change,title="变化")}}`, data: map[string]any{"Change": map[string]any{"HasPrev": true, "Pct": 2.0}}},
		"admin/project/components/site_domain_check.html":           {data: map[string]any{"Check": projectdto.SiteDomainCheckResp{}}},
		"admin/project/components/sites_panel.html":                 {data: map[string]any{"SelectedProjectID": "1", "Sites": []any{}, "NoProjectEmpty": false}},
		"admin/project/drawers/site_domains.html":                   {data: map[string]any{"Site": projectdto.SiteResp{}, "CaddyBuiltIn": false}},
		"admin/project/drawers/site_new.html":                       {data: map[string]any{"SelectedProjectID": "1", "Themes": []any{}}},
		"admin/project/features.html":                               {data: map[string]any{"ProjectID": "1", "SiteID": "2", "Projects": []any{}, "Sites": []any{}, "Options": []any{}, "Revision": 1}},
		"admin/project/sites.html":                                  {data: map[string]any{"SelectedProjectID": "1", "Sites": []any{}, "NoProjectEmpty": false}},
		"admin/project/theme_settings.html":                         {data: view.ViewMap(&projectdto.ThemeSettingsPageResp{})},
		"admin/security/security.html":                              {data: view.ViewMap(&securityservice.State{Statistics: &securityservice.Statistics{}})},
		"admin/system/audit_logs.html":                              {data: view.ViewMap(&admindto.AuditReport{})},
		"admin/system/components/audit_labels.html":                 {caller: `{{import "/admin/system/components/audit_labels.html"}}{{yield auditModLabel(mod="admin")}}`},
		"admin/system/components/conn_test_result.html":             {data: map[string]any{"Failed": true, "ErrKey": "uiError", "Result": nil}},
		"admin/system/components/grant_menu_tree.html":              {caller: `{{import "/admin/system/components/grant_menu_tree.html"}}{{yield grantMenuTree(writable=false)}}`, data: map[string]any{"Groups": []any{}}},
		"admin/system/drawers/administrator_edit.html":              {data: map[string]any{"Account": &admindto.AdminDetailResp{}}},
		"admin/system/drawers/administrator_menus_drawer.html":      {data: map[string]any{"Account": &admindto.AdminDetailResp{}}},
		"admin/system/drawers/administrator_roles_drawer.html":      {data: map[string]any{"Account": &admindto.AdminDetailResp{}}},
		"admin/system/drawers/datarule_form.html":                   {data: map[string]any{"Detail": &admindto.RuleDetailResp{}}},
		"admin/system/drawers/fx_rate_form.html":                    {data: map[string]any{"Project": "1", "Base": "USD", "Quote": "EUR"}},
		"admin/system/drawers/role_permissions_drawer.html":         {data: map[string]any{"Role": &admindto.RolePermissionTreeResp{}}},
		"admin/system/fx_settings.html":                             {data: view.ViewMap(&fxdto.SettingsPageResp{Settings: &fxcontract.Settings{}})},
		"admin/system/settings.html":                                {data: view.ViewMap(&sysconfigdto.SystemSettingsPageResp{I18N: sysconfigdto.GroupViewResp{}, Trade: sysconfigdto.GroupViewResp{}, Appearance: sysconfigdto.GroupViewResp{}, CDN: sysconfigdto.GroupViewResp{}})},
		"admin/system/ui_kit.html":                                  {data: map[string]any{"StreamURL": "/test"}},
		"admin/traffic/components/report_output.html":               {caller: `{{import "/admin/traffic/components/report_output.html"}}{{yield reportOutput(output=.Output,emptyMessage="暂无")}}`, data: map[string]any{"Output": map[string]any{"Summary": []any{}, "Tables": []any{}, "Caveats": []map[string]string{{"Key": "rptCaveats", "Fallback": "口径与限制"}}}}},
		"admin/traffic/drawers/index_crawl.html":                    {data: map[string]any{"Project": "1"}},
		"admin/traffic/drawers/index_snapshot.html":                 {data: map[string]any{"Project": "1"}},
		"admin/user/components/customer_badges.html":                {caller: `{{import "/admin/user/components/customer_badges.html"}}{{yield customerStatusBadge(status=1,labelKey="uiOn",labelFallback="启用")}}`},
		"admin/user/components/customer_created.html":               {data: view.ViewMap(&userdto.CustomerCreateResp{})},
		"admin/user/customer_activity.html":                         {data: activity},
		"admin/user/customer_churn.html":                            {data: view.ViewMap(&customerdto.CustomerChurnMonitorView{})},
		"admin/user/drawers/customer_membership.html":               {data: map[string]any{"Customer": &userdto.CustomerResp{}, "Membership": &membershipcontract.Membership{}}},
		"admin/partials/site_theme.html": {
			caller: `{{import "/admin/partials/site_theme.html"}}{{if canAccess("/api/theme/create", "POST") && len(.Sites) > 0}}{{yield siteThemeDialog(project=.SelectedProject, sites=.Sites)}}{{end}}`,
			data:   view.ViewMap(&projectdto.ThemeManagePageResp{SelectedProjectID: site.ProjectID, Sites: []projectdto.SiteResp{site}}),
		},
		"admin/project/drawers/site_theme.html": {
			data: view.ViewMap(&projectdto.SiteThemeView{Site: &site, Themes: []projectdto.ThemeResp{{ID: "theme-1", Name: "暗色"}}}),
		},
		"admin/traffic/components/vitals.html": {
			caller: `{{import "/admin/traffic/components/vitals.html"}}{{yield vitalsReport(report=.Report, project="pr1", site="s1")}}`,
			data:   map[string]any{"Report": analyticscontract.VitalsSummary{Devices: []analyticscontract.VitalsRow{{Device: "mobile", LCP: analyticscontract.VitalsMetric{Samples: 4, P75: 1500, Rating: "good"}}}}},
			check: func(t *testing.T, out string, allow bool) {
				if !strings.Contains(out, "1500 ms") || !strings.Contains(out, `name="view" value="vitals"`) {
					t.Errorf("读取权限样本 %v 未呈现性能值或筛选范围", allow)
				}
			},
		},
	}

	// 页面可以读，独立的写入、抽屉与跳转入口分别按自己的路由授权。
	for path, target := range map[string]string{
		"dashboard":                     "wb-replica-form",
		"ai/components/replica":         "wb-replica-form",
		"ai/components/provider_card":   "/api/ai/provider/delete",
		"ai/components/provider_picker": "/api/ai/provider/models/append",
		"ai/components/skill_preview":   "/admin/ai/skills/install",
		"imbot/bots":                    "/admin/imbot/bots/new",
		"livechat/settings":             "/admin/livechat/conversations",
		"mail/mail":                     "/admin/mail/accounts/new",
		"mail/mail_automation":          "/admin/mail/automations/bulk-delete",
		"mail/mail_campaign":            "/admin/mail-campaigns/assign-form",
		"mail/mail_contacts":            "/admin/mail/contacts/bulk-status",
		"mail/mail_segments":            "/admin/mail/segments/new",
		"membership/membership":         "/admin/membership/tiers/new",
		"overview/warehouse_overview":   "/admin/inventory/alerts",
		"partials/site_theme":           `data-project="p-1"`,
		"project/drawers/site_theme":    `type="submit"`,
		"project/sites":                 "/admin/sites/new",
		"project/drawers/site_domains":  "/admin/sites/domains/bind",
		"system/roles":                  "/admin/roles/new",
		"system/datarules":              "/admin/datarules/new",
		"system/i18n":                   "/api/i18n/save",
		"traffic/components/sitemap":    "/admin/traffic/index/sitemap/sync",
		"user/customer_activity":        "/admin/customers/churn",
	} {
		name := "admin/" + path + ".html"
		sample := cases[name]
		sample.check = func(t *testing.T, out string, allow bool) {
			t.Helper()
			if strings.Contains(out, target) != allow {
				t.Errorf("授权 %v 时入口 %s 显隐错误", allow, target)
			}
		}
		cases[name] = sample
	}
	return cases
}
