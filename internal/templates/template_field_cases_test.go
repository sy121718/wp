package templates_test

import (
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	publicationservice "go_wp/internal/module/publication/service"
	"testing"

	admindto "go_wp/internal/module/admin/dto"
	aidto "go_wp/internal/module/ai/dto"
	analyticsdto "go_wp/internal/module/analytics/dto"
	blockdto "go_wp/internal/module/block/dto"
	contentdto "go_wp/internal/module/content/dto"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	i18ndto "go_wp/internal/module/i18n/dto"
	inventorydto "go_wp/internal/module/inventory/dto"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	maildto "go_wp/internal/module/mail/dto"
	masterdatadto "go_wp/internal/module/masterdata/dto"
	mediadto "go_wp/internal/module/media/dto"
	membershipdto "go_wp/internal/module/membership/dto"
	navigationdto "go_wp/internal/module/navigation/dto"
	orderdto "go_wp/internal/module/order/dto"
	pagedto "go_wp/internal/module/page/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	purchasedto "go_wp/internal/module/purchase/dto"
	seodto "go_wp/internal/module/seo/dto"
	skilldto "go_wp/internal/module/skill/dto"
	sysconfigdto "go_wp/internal/module/sysconfig/dto"
	userdto "go_wp/internal/module/user/dto"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/internal/templates"
	assignment "go_wp/pkg/assignment"
)

// 库存页面的失败分支统一由 inventoryPageErrorData 提供这项；成功结构体不携带错误。
var inventoryFailureKeys = map[string]any{"LoadError": ""}

// releaseViews 对照渲染调用使用生产 Go 视图；零值也能检查空列表中元素的字段。
var releaseViews = []templates.ReleaseFieldViewForTest{
	{Name: "admin/ai/audit", Data: &aidto.ToolCallAuditView{}},
	{Name: "admin/ai/mcp", Data: &aidto.McpPageResp{}, Optional: map[string]any{"oob": true}},
	{Name: "admin/ai/overview", Data: &aidto.SessionListPageResp{}},
	{Name: "admin/ai/providers", Data: &aidto.SessionListPageResp{}},
	{Name: "admin/ai/review.html", Data: &seodto.ReviewPageResp{}},
	{Name: "admin/ai/session_detail.html", Data: &aidto.SessionDetailPageResp{}},
	{Name: "admin/ai/sessions", Data: &aidto.SessionListPageResp{}},
	{Name: "admin/ai/components/skill_result.html", Data: &skilldto.SkillRunResp{}},
	{Name: "admin/ai/skills.html", Data: &skilldto.SkillPageResp{}},
	{Name: "admin/ai/task_detail.html", Data: &seodto.JobDetailResp{}},
	{Name: "admin/ai/tasks.html", Data: &seodto.TasksPageResp{}},
	{Name: "admin/analytics/seo.html", Data: &analyticsdto.SEOPageResp{}},
	{Name: "admin/block/block_edit", Data: &blockdto.BlockEditPageData{}},
	{Name: "admin/block/block_new", Data: &blockdto.BlockNewPageData{}},
	{Name: "admin/block/blocks", Data: &blockdto.BlocksPageData{}},
	{Name: "admin/content/article_categories.html", Data: &contentdto.ArticleCategoryListPageResp{}},
	{Name: "admin/content/article_category_edit.html", Data: &contentdto.ArticleCategoryEditPageResp{}},
	{Name: "admin/content/components/article_created.html", Data: &contentdto.ArticleCreatedView{}},
	{Name: "admin/content/article_detail.html", Data: &contentdto.ArticleDetailPageResp{}},
	{Name: "admin/content/article_edit.html", Data: &contentdto.ArticleEditPageResp{}},
	{Name: "admin/content/components/article_imported.html", Data: &contentdto.ArticleImportedView{}},
	{Name: "admin/content/article_new.html", Data: &contentdto.ArticleNewPageResp{}},
	{Name: "admin/content/drawers/article_seo_drawer.html", Data: &contentdto.ArticleSeoDrawerResp{}, Bare: true},
	{Name: "admin/content/articles.html", Data: &contentdto.ArticleListPageResp{}},
	{Name: "admin/contenttemplate/drawers/content_template_assign_form.html", Data: &assignment.FormView{}},
	{Name: "admin/contenttemplate/content_template_new.html", Data: &contenttemplatedto.ContentTemplateFormPageResp{}},
	{Name: "admin/contenttemplate/content_templates.html", Data: &contenttemplatedto.ContentTemplatesPageResp{}},
	{Name: "admin/dashboard", Data: &workbenchdto.DashboardPageResp{}},
	{Name: "admin/inventory/drawers/inventory_adjust.html", Data: &inventorydto.InventoryAdjustPageResp{}},
	{Name: "admin/inventory/inventory_movements.html", Data: &inventorydto.InventoryPageResp{}, Optional: inventoryFailureKeys},
	{Name: "admin/inventory/drawers/inventory_reason_edit.html", Data: &inventorydto.ReasonFormPageResp{}},
	{Name: "admin/inventory/drawers/inventory_reason_new.html", Data: &inventorydto.ReasonFormPageResp{}},
	{Name: "admin/inventory/inventory_reasons.html", Data: &inventorydto.InventoryPageResp{}, Optional: inventoryFailureKeys},
	{Name: "admin/inventory/inventory_stock_detail.html", Data: &inventorydto.InventoryPageResp{}},
	{Name: "admin/inventory/drawers/inventory_stock_sku_edit.html", Data: &inventorydto.StockSKUFormPageResp{}},
	{Name: "admin/inventory/drawers/inventory_stock_sku_new.html", Data: &inventorydto.StockSKUFormPageResp{}},
	{Name: "admin/inventory/inventory_stock_skus.html", Data: &inventorydto.StockSKUListPageResp{}, Optional: inventoryFailureKeys},
	{Name: "admin/inventory/drawers/inventory_transfer_action.html", Data: &inventorydto.TransferActionPageResp{}},
	{Name: "admin/inventory/inventory_transfer_detail.html", Data: &inventorydto.TransferDetailPageResp{}},
	{Name: "admin/inventory/drawers/inventory_transfer_new.html", Data: &inventorydto.TransferCreatePageResp{}},
	{Name: "admin/inventory/inventory_transfers.html", Data: &inventorydto.TransferListPageResp{}, Optional: inventoryFailureKeys},
	{Name: "admin/inventory/drawers/inventory_warehouse_edit.html", Data: &inventorydto.WarehouseFormPageResp{}},
	{Name: "admin/inventory/drawers/inventory_warehouse_new.html", Data: &inventorydto.WarehouseFormPageResp{}},
	{Name: "admin/inventory/inventory_warehouses.html", Data: &inventorydto.WarehousesPageResp{}, Optional: inventoryFailureKeys},
	{Name: "admin/knowledge/index.html", Data: &knowledgedto.KnowledgePageResp{}},
	{Name: "admin/knowledge/retrieval.html", Data: &knowledgedto.KnowledgeRetrievalPageResp{}},
	{Name: "admin/knowledge/components/search.html", Data: &knowledgedto.KnowledgeSearchResp{}},
	{Name: "admin/knowledge/vectors.html", Data: &knowledgedto.KnowledgeVectorsPageResp{}},
	{Name: "admin/login", Data: &admindto.LoginPageResp{}},
	{Name: "admin/mail/mail.html", Data: &maildto.AccountsPageResp{}},
	{Name: "admin/mail/mail_account_form.html", Data: &maildto.MailAccountFormPageResp{}},
	{Name: "admin/mail/mail_automation.html", Data: &maildto.AutomationListPageResp{}},
	{Name: "admin/mail/mail_automation_canvas.html", Data: &maildto.AutomationCanvasPageResp{}},
	{Name: "admin/mail/mail_automation_run.html", Data: &maildto.AutomationRunPageResp{}},
	{Name: "admin/mail/mail_automation_runs.html", Data: &maildto.AutomationRunsPageResp{}},
	{Name: "admin/mail/mail_campaign.html", Data: &maildto.CampaignReportPageResp{}},
	{Name: "admin/mail/drawers/mail_campaign_assign_form.html", Data: &assignment.FormView{}},
	{Name: "admin/mail/mail_campaign_form.html", Data: &maildto.MailCampaignFormPageResp{}},
	{Name: "admin/mail/mail_campaigns.html", Data: &maildto.CampaignsPageResp{}},
	{Name: "admin/mail/mail_contact_edit.html", Data: &maildto.ContactFormPageResp{}},
	{Name: "admin/mail/mail_contact_import.html", Data: &maildto.ContactFormPageResp{}},
	{Name: "admin/mail/mail_contact_new.html", Data: &maildto.ContactFormPageResp{}},
	{Name: "admin/mail/mail_contacts.html", Data: &maildto.ContactsPageResp{}},
	{Name: "admin/mail/mail_template_editor.html", Data: &maildto.TemplateEditorPageResp{}},
	{Name: "admin/mail/mail_templates.html", Data: &maildto.TemplatesPageResp{}},
	{Name: "admin/masterdata/masterdata_changes.html", Data: &masterdatadto.MasterDataChangesPageResp{}},
	{Name: "admin/media/media", Data: &mediadto.MediaPageResp{}},
	{Name: "admin/media/media_edit", Data: &mediadto.MediaEditPageResp{}},
	{Name: "admin/media/media_upload", Data: &mediadto.MediaPageResp{}},
	{Name: "admin/membership/membership.html", Data: &membershipdto.MembershipTiersPageResp{}},
	{Name: "admin/membership/membership_assignments.html", Data: &membershipdto.MembershipAssignmentsPageResp{}},
	{Name: "admin/membership/drawers/membership_tier_form.html", Data: &membershipdto.MembershipTierFormDrawerResp{}},
	{Name: "admin/my/password.html", Data: &admindto.MyPasswordPageResp{}},
	{Name: "admin/navigation/navigation_edit", Data: &navigationdto.NavigationEditPageResp{}},
	{Name: "admin/navigation/navigation_new", Data: &navigationdto.NavigationsNewPageResp{}},
	{Name: "admin/navigation/navigations", Data: &navigationdto.NavigationsPageResp{}},
	{Name: "admin/order/drawers/coupon_assign_form.html", Data: &assignment.FormView{}},
	{Name: "admin/order/coupon_detail.html", Data: &orderdto.CouponDetailPageResp{}},
	{Name: "admin/order/drawers/coupon_form.html", Data: &orderdto.CouponFormPageResp{}},
	{Name: "admin/order/coupons.html", Data: &orderdto.CouponListPageResp{}},
	{Name: "admin/order/drawers/order_assign_form.html", Data: &assignment.FormView{}},
	{Name: "admin/order/drawers/carrier_form.html", Data: &orderdto.CarrierFormPageResp{}},
	{Name: "admin/order/order_carriers.html", Data: &orderdto.CarrierListPageResp{}},
	{Name: "admin/order/order_detail.html", Data: &orderdto.OrderDetailPageResp{}},
	{Name: "admin/order/order_new.html", Data: &orderdto.OrderNewPageResp{}},
	{Name: "admin/order/drawers/order_ship_form.html", Data: &orderdto.ShipFormFragmentResp{}, Bare: true},
	{Name: "admin/order/orders.html", Data: &orderdto.OrderListPageResp{}},
	{Name: "admin/order/return_action.html", Data: &orderdto.ReturnActionPageResp{}},
	{Name: "admin/order/return_detail.html", Data: &orderdto.ReturnDetailPageResp{}},
	{Name: "admin/order/returns.html", Data: &orderdto.ReturnListPageResp{}},
	{Name: "admin/page/components/page_created.html", Data: &pagedto.PageCreatedResp{}},
	{Name: "admin/page/page_detail", Data: &pagedto.PageDetailPageResp{}},
	{Name: "admin/page/page_new", Data: &pagedto.PageNewPageResp{}},
	{Name: "admin/page/page_redirect_form.html", Data: &pagedto.RedirectNewPageResp{}},
	{Name: "admin/page/page_redirects.html", Data: &pagedto.RedirectPageResp{}},
	{Name: "admin/page/page_translation_misses.html", Data: &pagedto.TranslationMissPageResp{}},
	{Name: "admin/page/pages", Data: &pagedto.PagesPageResp{}},
	{Name: "admin/page/pages_stale", Data: &pagedto.PagesStalePageResp{}},
	{Name: "admin/page/components/project_created.html", Data: &pagedto.ProjectCreatedResp{}},
	{Name: "admin/page/project_new", Data: &pagedto.ProjectNewPageResp{}},
	{Name: "admin/partials/locale_rows", Data: &projectdto.LocaleRowsView{}, Bare: true},
	{Name: "admin/partials/stale_pages_drawer.html", Data: &blockdto.StalePagesDrawerView{}, Bare: true},
	{Name: "admin/partials/stale_pages_drawer.html", Data: &contentdto.StalePagesDrawerResp{}, Bare: true},
	{Name: "admin/preview_notice.html", Data: &contentdto.PreviewNoticeResp{}, Bare: true},
	{Name: "admin/product/drawers/product_assign_form.html", Data: &assignment.FormView{}},
	{Name: "admin/product/components/product_seo_panel.html", Data: &productservice.SeoScoreFacts{}},
	{Name: "admin/project/settings", Data: &projectdto.SiteSettingsPageResp{}},
	{Name: "admin/project/theme", Data: &projectdto.ThemeManagePageResp{}},
	{Name: "admin/purchase/drawers/purchase_assign_form.html", Data: &assignment.FormView{}},
	{Name: "admin/purchase/purchase_detail.html", Data: &purchasedto.PurchaseDetailPageResp{}},
	{Name: "admin/purchase/purchase_new.html", Data: &purchasedto.PurchaseCreatePageResp{}},
	{Name: "admin/purchase/purchase_production.html", Data: &purchasedto.PurchaseProductionPageResp{}},
	{Name: "admin/purchase/drawers/purchase_receipt.html", Data: &purchasedto.PurchaseReceiptPageResp{}},
	{Name: "admin/purchase/purchases.html", Data: &purchasedto.PurchasesPageResp{}},
	{Name: "admin/purchase/drawers/source_edit.html", Data: &purchasedto.SourceFormPageResp{}},
	{Name: "admin/purchase/drawers/source_new.html", Data: &purchasedto.SourceFormPageResp{}},
	{Name: "admin/purchase/sources.html", Data: &purchasedto.SourcesPageResp{}},
	{Name: "admin/system/drawers/administrator_edit.html", Data: &admindto.AdministratorFormPageResp{}},
	{Name: "admin/system/drawers/administrator_menus_drawer.html", Data: &admindto.AdministratorMenusDrawerView{}},
	{Name: "admin/system/drawers/administrator_new.html", Data: &admindto.AdministratorFormPageResp{}},
	{Name: "admin/system/drawers/administrator_roles_drawer.html", Data: &admindto.AdministratorRolesDrawerView{}},
	{Name: "admin/system/administrators", Data: &admindto.AdminListPageResp{}},
	{Name: "admin/system/dataforseo.html", Data: &seodto.DataForSEOSettingsPageResp{}},
	{Name: "admin/system/drawers/datarule_form.html", Data: &admindto.DataruleEditPageResp{}},
	{Name: "admin/system/datarules", Data: &admindto.RuleListPageResp{}},
	{Name: "admin/system/extensions.html", Data: &seodto.ExtensionsPageResp{}},
	{Name: "admin/system/google.html", Data: &seodto.GoogleSettingsPageResp{}},
	{Name: "admin/system/i18n", Data: &i18ndto.I18nListView{}},
	{Name: "admin/system/i18n_form.html", Data: &i18ndto.I18nFormPageView{}},
	{Name: "admin/system/drawers/menu_form.html", Data: &admindto.MenuFormPageResp{}},
	{Name: "admin/system/menus", Data: &admindto.MenuListPageResp{}},
	{Name: "admin/system/drawers/permission_form.html", Data: &admindto.PermFormPageResp{}},
	{Name: "admin/system/permissions", Data: &admindto.PermListPageResp{}},
	{Name: "admin/system/drawers/role_form.html", Data: &admindto.RoleFormPageResp{}},
	{Name: "admin/system/drawers/role_permissions_drawer.html", Data: &admindto.RolePermissionsDrawerView{}},
	{Name: "admin/system/roles", Data: &admindto.RoleListPageResp{}},
	{Name: "admin/system/settings", Data: &sysconfigdto.SystemSettingsPageResp{}},
	{Name: "admin/system/components/traffic_bindings.html", Data: &seodto.TrafficBindingsFacts{}},
	{Name: "admin/traffic/components/crawl.html", Data: &seodto.CrawlPanelResp{}},
	{Name: "admin/traffic/components/crawl_evidence.html", Data: &seodto.CrawlPanelResp{}},
	{Name: "admin/traffic/components/index_reasons.html", Data: &seodto.IndexReasonsResp{}},
	{Name: "admin/traffic/components/index_summary.html", Data: &seodto.IndexSummaryResp{}},
	{Name: "admin/traffic/components/index_urls.html", Data: &seodto.IndexURLsResp{}},
	{Name: "admin/traffic/indexing.html", Data: &seodto.IndexingPageResp{}},
	{Name: "admin/traffic/keywords.html", Data: &seodto.ResearchPageResp{}},
	{Name: "admin/traffic/components/kpis.html", Data: &seodto.TrafficKPIResp{}},
	{Name: "admin/traffic/components/landing.html", Data: &seodto.TrafficLandingResp{}},
	{Name: "admin/traffic/overview.html", Data: &seodto.TrafficPageResp{}},
	{Name: "admin/traffic/components/pages_compare.html", Data: &seodto.TrafficPageCompareResp{}},
	{Name: "admin/traffic/components/report_run.html", Data: &seodto.ReportRunDetailResp{}},
	{Name: "admin/traffic/reports.html", Data: &seodto.ReportsPageResp{}},
	{Name: "admin/traffic/components/research_result.html", Data: &seodto.ResearchResultResp{}},
	{Name: "admin/traffic/search.html", Data: &seodto.TrafficPageResp{}},
	{Name: "admin/traffic/components/sitemap.html", Data: &seodto.SitemapPanelResp{}},
	{Name: "admin/traffic/components/top.html", Data: &seodto.TrafficTopResp{}},
	{Name: "admin/traffic/components/trend.html", Data: &seodto.TrafficTrendResp{}},
	{Name: "admin/user/customer_cohort", Data: &userdto.CustomerCohortPageResp{}},
	{Name: "admin/user/customer_detail.html", Data: &userdto.CustomerDetailPageResp{}},
	{Name: "admin/user/customer_overview", Data: &userdto.CustomerCohortPageResp{}},
	{Name: "admin/user/customer_rfm", Data: &userdto.CustomerRfmPageResp{}},
	{Name: "admin/user/customers.html", Data: &userdto.CustomersListPageResp{}},
	{Name: "fragments/article_import", Data: &contentdto.ArticleImportFragmentView{}, Bare: true},
	{Name: "fragments/diagnostics_list", Data: &workbenchdto.DiagnosticsResp{}, Bare: true},
	{Name: "fragments/global_panel", Data: &projectdto.GlobalPanelView{}, Bare: true},
	{Name: "fragments/history_list", Data: &pagedto.PageHistoryListResp{}, Bare: true},
	{Name: "fragments/inspector_panel", Data: &workbenchdto.InspectorPanelResp{}, Bare: true},
	{Name: "fragments/outline_tree", Data: &workbenchdto.OutlineTreeResp{}, Bare: true},
	{Name: "fragments/seo_score", Data: &contentdto.SeoScoreFragmentView{}, Bare: true},
	{Name: "fragments/seo_score", Data: &projectdto.SeoScorePanelView{}, Bare: true},
	{Name: "fragments/settings_panel", Data: &projectdto.SettingsPanelView{}, Bare: true},
	{Name: "workbench/layout", Data: &workbenchdto.CanvasPageResp{}},
	{Name: "admin/analytics/components/seo_audit_result.html", Data: map[string]any{"Result": viewZero[publicationservice.AuditResult]()}},
	{Name: "admin/product/components/pricing_preview_result.html", Data: map[string]any{"Preview": viewZero[*productdto.PricingPreviewResp]()}},
	{Name: "admin/product/product_attribute_edit.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Attribute": viewZero[*productdto.AttributeResp](), "CancelHref": ""}},
	{Name: "admin/product/product_attribute_new.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "CancelHref": ""}},
	{Name: "admin/product/product_attributes.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Query": viewZero[*productdto.CatalogTaxonomyReq](), "Result": viewZero[*productdto.TaxonomyListResp[*productdto.AttributeResp]](), "EditItem": &productdto.AttributeResp{}}},
	{Name: "admin/product/product_brand_edit.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Brand": viewZero[*productdto.BrandResp](), "Landing": viewZero[productdto.TaxonomyLandingResp](), "CancelHref": ""}},
	{Name: "admin/product/product_brand_new.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "CancelHref": ""}},
	{Name: "admin/product/product_brands.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Query": viewZero[*productdto.CatalogTaxonomyReq](), "Result": viewZero[*productdto.TaxonomyListResp[*productdto.BrandResp]](), "EditItem": &productdto.BrandResp{}}},
	{Name: "admin/product/product_categories.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Query": viewZero[*productdto.CatalogTaxonomyReq](), "Result": viewZero[*productdto.CategorySearchResp](), "Categories": viewZero[[]*productdto.CategoryResp](), "EditItem": &productdto.CategoryResp{}}},
	{Name: "admin/product/product_category_edit.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Category": viewZero[*productdto.CategoryResp](), "Categories": viewZero[[]*productdto.CategoryResp](), "Landing": viewZero[productdto.TaxonomyLandingResp](), "CancelHref": ""}},
	{Name: "admin/product/product_category_new.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Categories": viewZero[[]*productdto.CategoryResp](), "CancelHref": ""}},
	{Name: "admin/product/product_detail.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Product": viewZero[*productdto.ProductResp](), "TplPanel": viewZero[productcontract.DetailTemplatePanelFacts](), "Templates": viewZero[[]productcontract.DetailTemplateCandidateView](), "DefaultTemplateID": "", "DetailPath": "", "PriceAdjustments": viewZero[[]*productdto.ProductPriceAdjustmentRowResp]()}},
	{Name: "admin/product/product_detail_template.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Product": viewZero[*productdto.ProductResp](), "Templates": viewZero[[]productcontract.DetailTemplateCandidateView](), "DefaultTemplateID": "", "Bound": viewZero[productcontract.BoundTemplateView](), "DetailPath": "", "Available": false, "Sites": viewZero[[]projectcontract.SiteResp](), "SelectedSiteID": "", "SiteID": ""}},
	{Name: "admin/product/product_detail_template_new.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Product": viewZero[*productdto.ProductResp](), "Templates": viewZero[[]productcontract.DetailTemplateCandidateView](), "DefaultTemplateID": ""}},
	{Name: "admin/product/product_edit.html", Data: map[string]any{"L10n": map[string]any{}, "Scope": viewZero[*productcontract.CatalogScope](), "Product": viewZero[*productdto.ProductResp](), "Categories": viewZero[[]*productdto.CategoryResp](), "Brands": viewZero[[]*productdto.BrandResp](), "Tags": viewZero[[]*productdto.TagResp](), "Attributes": viewZero[[]*productdto.AttributeResp](), "WarehouseOptions": viewZero[[]productdto.WarehouseOptionResp](), "WarehouseSKUOptions": viewZero[[]productdto.WarehouseSKUGroupResp](), "SKUCatalog": viewZero[[]*productdto.SKUCatalogEntryResp](), "BundleItems": viewZero[[]*productdto.BundleItemResp](), "BundleCandidates": viewZero[[]*productdto.BundleCandidateResp](), "BundleRows": viewZero[[]*productdto.BundleRowResp](), "BundleLayout": "", "TplPanel": viewZero[productcontract.DetailTemplatePanelFacts](), "Sites": viewZero[[]projectcontract.SiteResp](), "TargetSiteIDs": viewZero[[]string](), "TargetSites": viewZero[map[string]bool]()}},
	{Name: "admin/product/product_pricing.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Rules": viewZero[[]*productdto.PricingRuleTypeResp](), "Roundings": viewZero[[]*productdto.PricingRoundingOptionResp](), "Categories": viewZero[[]*productdto.CategoryResp](), "Brands": viewZero[[]*productdto.BrandResp](), "Tags": viewZero[[]*productdto.TagResp]()}},
	{Name: "admin/product/product_pricing_history.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "History": viewZero[[]*productdto.PriceAdjustmentResp]()}},
	{Name: "admin/product/product_publish_records.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Query": viewZero[*productdto.ProductPublishRecordPageReq](), "Records": viewZero[*productcontract.PublishRecordList]()}},
	{Name: "admin/product/product_rating.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Product": viewZero[*productdto.ProductResp]()}},
	{Name: "admin/product/product_seo.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Product": viewZero[*productdto.ProductResp]()}},
	{Name: "admin/product/product_tag_edit.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Tag": viewZero[*productdto.TagResp](), "RuleTypes": viewZero[[]*productdto.TagRuleTypeResp](), "Landing": viewZero[productdto.TaxonomyLandingResp](), "CancelHref": ""}},
	{Name: "admin/product/product_tag_new.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "RuleTypes": viewZero[[]*productdto.TagRuleTypeResp](), "CancelHref": ""}},
	{Name: "admin/product/product_tags.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Query": viewZero[*productdto.CatalogTaxonomyReq](), "Result": viewZero[*productdto.TaxonomyListResp[*productdto.TagResp]](), "RuleTypes": viewZero[[]*productdto.TagRuleTypeResp](), "EditItem": &productdto.TagResp{}}},
	{Name: "admin/product/components/taxonomy_visual_link.html", Data: &productdto.TaxonomyVisualResp{}},
	{Name: "admin/product/products.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "Query": viewZero[*productdto.ProductListPageReq](), "Result": viewZero[*productdto.ProductListResp](), "Categories": viewZero[[]*productdto.CategoryResp](), "Brands": viewZero[[]*productdto.BrandResp](), "Tags": viewZero[[]*productdto.TagResp](), "WarehouseOptions": viewZero[[]productdto.WarehouseOptionResp](), "Rules": viewZero[[]*productdto.PricingRuleTypeResp](), "Roundings": viewZero[[]*productdto.PricingRoundingOptionResp](), "MineOnly": false, "BasePath": "", "CommentCounts": viewZero[map[string]int64](), "CategoryOptions": viewZero[[]*productdto.CategoryResp]()}},
	{Name: "admin/product/products_new.html", Data: map[string]any{"Scope": viewZero[*productcontract.CatalogScope](), "WarehouseOptions": viewZero[[]productdto.WarehouseOptionResp](), "Attributes": viewZero[[]*productdto.AttributeResp](), "WarehouseSKUOptions": viewZero[[]productdto.WarehouseSKUGroupResp](), "TemplateCatalog": viewZero[*productdto.EntityTemplateCatalogResp](), "Sites": viewZero[[]projectcontract.SiteResp](), "TargetSiteIDs": viewZero[[]string](), "TargetSites": viewZero[map[string]bool]()}},
	{Name: "admin/product/components/publish_attempt_rows.html", Data: map[string]any{"Attempts": viewZero[*productdto.PublishAttemptListResp](), "ProjectID": "", "ProductID": "", "NextPage": 0}},
}

func viewZero[T any]() T { var zero T; return zero }

func TestReleaseTemplateFieldsForKnownViews(t *testing.T) {
	templates.CheckReleaseTemplateFieldsForKnownViews(t, releaseViews)
}
