package templates

import (
	"strings"
	"testing"

	blockdto "go_wp/internal/module/block/dto"
	commentdto "go_wp/internal/module/comment/dto"
	contentdto "go_wp/internal/module/content/dto"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	l10ndto "go_wp/internal/module/l10n/dto"
	mediacontract "go_wp/internal/module/media/contract"
	orderdto "go_wp/internal/module/order/dto"
	pagedto "go_wp/internal/module/page/dto"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productservice "go_wp/internal/module/product/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/view"
)

func adminCatalogAccessCases() map[string]accessCase {
	type data = map[string]any
	cases := map[string]accessCase{}
	put := func(path string, d data) { cases["admin/"+path+".html"] = accessCase{data: d} }
	block := func(path, call string, d data) {
		key := "admin/" + path + ".html"
		cases[key] = accessCase{data: d, caller: `{{import "/` + key + `"}}{{yield ` + call + `}}`}
	}
	guard := func(path string, markers ...string) {
		key := "admin/" + path + ".html"
		v := cases[key]
		v.check = func(t *testing.T, out string, allow bool) {
			t.Helper()
			for _, marker := range markers {
				if strings.Contains(out, marker) != allow {
					t.Errorf("授权 %v 时操作 %q 显隐错误", allow, marker)
				}
			}
		}
		cases[key] = v
	}

	put("block/components/block_created", data{"ID": "blk1", "Name": "页脚"})
	put("block/components/block_content_saved", data{"Name": "页脚"})
	block("block/components/block_row", `blockRow(b=.Row,
		canBulk=canAccess("/api/block/bulk-delete", "POST"),
		canUpdate=canAccess("/api/block/update", "POST") && canAccess("/workbench", "GET"),
		canDelete=canAccess("/api/block/delete", "POST"),
		canViewMeta=canAccess("/api/block/list"))`, data{"Row": blockdto.BlockRow{ID: "blk1", ProjectID: "pr1", Name: "页脚", Kind: "footer", ReuseMode: "global", RefCount: 1}})
	guard("block/components/block_row", `form="block-del-blk1"`, `/workbench?block=blk1`)
	put("navigation/components/panel_created", data{"Kind": "header", "MenuID": "m1", "ProjectID": "pr1", "BlockID": "blk1"})
	guard("navigation/components/panel_created", "data-nav-next")
	put("comment/components/comment_review_result", data{"Status": "approved", "Affected": 1})
	put("comment/comments", data{
		"SelectedProject": "pr1", "Projects": groupDProjects(), "Rows": []commentdto.ReviewRow{{AdminItem: commentdto.AdminItem{ID: 1, AuthorName: "访客", Body: "实测评论", Status: "pending", CanApprove: true}, EntityLabel: "文章", StatusFallb: "待审核"}},
		"NoProject": false, "FilterStatuses": []string{}, "FilterEntityTypes": []string{},
		"FilterEntityID": "", "FilterKeyword": "", "HasFilter": false, "EntityOptions": []commentdto.EntityType{},
		"StatusOptions": []commentdto.CommentOptionResp{},
	})
	guard("comment/comments", "/admin/comments/export")

	articleForm := contentdto.ArticleEditFormResp{ID: "a1", ProjectID: "pr1", Title: "夏季新品", Slug: "summer", Body: "<p>夏季新品即将上线。</p>", Revision: 4, UpdatedAt: "2026-12-29 12:00", BodyMode: "rich"}
	articleSites := []projectcontract.SiteResp{{ID: "s1", Name: "主站", ProjectID: "pr1", Code: "main", IsDefault: true}, {ID: "s2", Name: "分站", ProjectID: "pr1", Code: "west"}}
	articlePub := contentdto.ArticlePublishBlockResp{
		ProjectID: "pr1", PublishConfigured: true, Published: true, InstanceExists: true, InstanceID: "i1", TemplateID: "t1", CurrentTemplateID: "t1", RenderMode: "template", URLPath: "/blog/summer",
		Publications: []contentdto.ArticlePublicPath{{Lang: "zh-CN", Path: "/blog/summer"}}, HasTemplates: true, Templates: []contentdto.TemplateOptionResp{{ID: "t1", Name: "文章详情", Version: 2}},
	}
	put("content/article_new", data{"Form": &contentdto.ArticleFormResp{ProjectID: "pr1"}, "VisualBodyAvailable": true})
	guard("content/article_new", `type="submit" form="article-new-form"`, `name="openVisual"`)
	put("content/article_edit", view.ViewMap(&contentdto.ArticleEditPageResp{
		Form: articleForm, VisualBodyAvailable: true, Sites: articleSites, SelectedSiteID: "s1", TargetSites: map[string]bool{"s1": true}, Score: data{"OK": false}, ArticlePublishBlockResp: articlePub,
	}))
	guard("content/article_edit", `type="submit" form="article-form"`, `id="article-visual-body-form"`, "/workbench?instance=i1", "/workbench?template=t1", `href="#article-changes"`, `id="article-changes"`, "/admin/articles/changes?")
	articleDetail := view.ViewMap(&contentdto.ArticleDetailPageResp{Form: articleForm, Sites: articleSites, SelectedSiteID: "s1", ArticlePublishBlockResp: articlePub})
	put("content/article_detail", articleDetail)
	block("content/components/article_changes", `articleChanges(projectID=.Form.ProjectID,id=.Form.ID)`, articleDetail)
	guard("content/components/article_changes", "/admin/articles/changes?")
	block("content/components/article_layout", `articleLayout()`, articleDetail)
	guard("content/components/article_layout", "/workbench?instance=i1", "/workbench?template=t1")
	put("content/article_settings", view.ViewMap(&contentdto.ArticleSettingsPageResp{
		SelectedProject: "pr1", Settings: &contentdto.ContentSettingsResp{ArticlePageSize: 20},
		Binding: &contentdto.ArticleTemplateBindingResp{},
	}))
	put("content/drawers/article_category_form", view.ViewMap(&contentdto.ArticleCategoryDrawerResp{IsNew: true, Form: contentdto.ArticleCategoryDrawerForm{ProjectID: "pr1"}}))
	block("content/components/article_category_landing_card", `articleCategoryLandingCard(landing=.Landing,projectID="pr1",selectedSiteID="s1")`, data{"Landing": contentdto.ArticleCategoryLandingView{Available: true, EntityID: "c1", ArchivePath: "/blog/news"}})
	block("content/components/article_category_select", `articleCategorySelect(selectedID="c1")`, data{"CategoryOptions": []contentdto.ArticleCategoryOptionResp{{ID: "c1", Title: "资讯", Slug: "news"}}})
	put("content/components/article_category_visual", data{"EntityID": "c1", "ProjectID": "pr1", "InstanceID": "i1"})
	block("content/components/article_metadata_fields", `articleMetadataFields(form=.Form)`, data{"Form": &contentdto.ArticleFormResp{
		Author: "署名甲", PublishedAt: "2025-05-20", ModifiedAt: "2025-06-21",
	}})
	const metadataPath = "admin/content/components/article_metadata_fields.html"
	metadata := cases[metadataPath]
	metadata.check = func(t *testing.T, out string, allow bool) {
		t.Helper()
		for _, value := range []string{"署名甲", "2025-05-20", "2025-06-21"} {
			if !strings.Contains(out, `value="`+value+`"`) {
				t.Errorf("授权 %v 时未回填文章字段 %q", allow, value)
			}
		}
	}
	cases[metadataPath] = metadata
	put("content/components/article_visual_body", data{"ID": "art1", "ProjectID": "pr1", "BlockID": "blk1", "SiteID": "s1"})
	put("contenttemplate/drawers/content_template_conditions_form", view.ViewMap(&contenttemplatedto.TemplateConditionsDrawerResp{ID: "tpl1", ProjectID: "pr1", Priority: 1}))

	put("page/components/page_created", data{"Page": &pagedto.PageResp{ID: "pg1", ProjectID: "pr1", DraftPath: "/about"}})
	guard("page/components/page_created", "/workbench?id=pg1")
	page := data{"SelectedProject": "pr1", "Projects": groupDProjects(), "SelectedSiteID": "s1", "Sites": []data{{"ID": "s1", "Name": "主站", "Code": "main"}}, "Blueprints": []data{}}
	block("page/components/page_new_fields", `newPageFields()`, page)
	put("page/drawers/page_new", page)
	put("page/drawers/page_redirect_form", view.ViewMap(&pagedto.RedirectFormDrawerResp{IsNew: true, SelectedProject: "pr1", StatusCode: 301}))
	put("page/form_inbox", data{"Inbox": &presentationcontract.SiteFormInbox{ProjectID: "pr1", SiteID: "s1", Path: "/contact",
		Rows: []presentationcontract.SiteFormReceipt{{ID: 1, PagePath: "/contact", Instance: "contact", Status: "unread", StatusTargets: []string{"read", "handled"}, Fields: map[string]string{"name": "访客"}}}}})
	put("media/components/optimization_status", view.ViewMap(&mediacontract.OptimizationReport{
		Job:    mediacontract.OptimizationJobInfo{ID: "job1", State: "running"},
		Active: true, CanPause: true, CanCancel: true, Total: 1,
	}))

	editor := view.ViewMap(&l10ndto.EditorFacts{
		ProjectID: "pr1", EntityType: "article", EntityID: "a1", Lang: "en-US",
		Title: "夏季新品", DefaultLang: "zh-CN", TargetLangs: []string{"en-US"},
		Slots: l10nEditorFacts(true).Slots, AIReady: true, AILangEnabled: true,
		AIEligible: 1, AIEligibleAll: 1, AITargetLangs: []string{"en-US"}, AIRoles: []string{"market_us"},
		AIBatchLimit: 20,
	})
	put("l10n/translation_editor", editor)
	put("l10n/components/entity_ai", editor)
	put("l10n/components/slot_list", editor)
	guard("l10n/components/slot_list", `action="/api/translations/save-batch"`)
	put("l10n/translations", view.ViewMap(&l10ndto.ListPageView{
		ProjectID: "pr1", EntityType: "article", Lang: "en-US", Langs: []string{"en-US"},
		Rows: []l10ndto.EntityRowView{{ID: "a1", Title: "夏季新品", Path: "/summer", Slots: 1, Missing: 1}},
	}))
	put("l10n/components/ai_settings", view.ViewMap(&l10ndto.SettingView{ProjectID: "pr1", BatchLimit: 20, MaxConcurrency: 1}))
	put("l10n/components/ai_progress", data{"Total": 1, "Finished": 1, "Failed": []data{}, "Rows": []data{{"Status": "done", "Count": 1}}, "Percent": 100, "HasOldest": false})
	put("l10n/components/import_result", data{"Count": 1})
	put("l10n/components/op_result", data{"Count": 1, "Message": "已保存"})
	block("l10n/components/role_name", `marketRole(code="market_us")`, nil)
	put("l10n/components/role_preview", data{"Role": "market_us", "SlotPath": "title", "Lang": "en-US", "Source": "夏季新品", "Text": "Summer picks", "ExpertName": "美国市场编辑"})

	p := groupDProductRow()
	catalog := productCatalogData(nil)
	delete(catalog, "canAccess")
	delete(catalog, "resource")
	scope := catalog["Scope"]
	catalog["Sites"] = page["Sites"]
	catalog["DefaultProductStatus"] = "draft"
	catalog["TargetSites"] = map[string]bool{"s1": true}
	catalog["Canvas"] = productservice.ProductCanvas{SiteID: "s1", InstanceID: "inst1", TemplateID: "tpl1"}
	lang := l10nEditorFacts(false)
	lang.EntityType, lang.EntityID, lang.Lang = "product", p.ID, lang.DefaultLang
	catalog["L10n"] = lang
	catalog["Launch"] = productservice.ProductLaunch{Next: "publication", Steps: []productservice.LaunchStep{{Key: "publication", State: "unknown"}}}
	for _, name := range []string{"products", "product_edit", "product_detail", "products_new", "product_rating", "product_seo", "components/pricing_rule_fields"} {
		put("product/"+name, catalog)
	}
	put("product/product_detail_template", data{"Scope": scope, "Product": p, "Publication": &productcontract.DetailPublication{}})
	put("product/product_detail_template_new", data{"Scope": scope, "Product": p})
	put("product/product_publish_records", data{"Scope": scope, "Query": &productdto.ProductPublishRecordPageReq{}, "Records": &productcontract.PublishRecordList{}})
	put("product/product_pricing", data{"Scope": scope})
	put("product/product_pricing_history", data{"Scope": scope})
	put("product/components/pricing_preview_result", data{"Preview": &productdto.PricingPreviewResp{}})
	put("product/components/product_price_history_panel", data{"SelectedProject": "pr1", "PriceAdjustments": []*productdto.ProductPriceAdjustmentRowResp{}})
	put("product/components/product_launch_publication", view.ViewMap(&productcontract.LaunchPublication{Scope: "known", Rows: []productcontract.LaunchPublicationRow{{SiteName: "主站", SiteCode: "main", Lang: "zh-CN", State: "missing"}}}))
	put("product/components/product_created", data{"Name": p.Name, "ProjectID": p.ProjectID, "ID": p.ID})
	guard("product/components/product_created", "data-product-created-link")
	put("product/components/product_visual_description", data{"ProjectID": p.ProjectID, "ID": p.ID, "BlockID": "desc1", "SiteID": "s1"})
	guard("product/components/product_visual_description", "data-product-description-link")
	// 新建页将权限结果作为局部变量传入这两个 include。
	for _, name := range []string{"product_create_form", "product_launch_new"} {
		key := "admin/product/components/" + name + ".html"
		cases[key] = accessCase{data: catalog, caller: `{{canUpdate := canAccess("/api/product/update", "POST")}}{{include "/` + key + `"}}`}
	}
	guard("product/components/product_create_form", "data-product-created-link")
	put("product/product_settings", view.ViewMap(&productdto.ProductSettingsPageResp{
		SelectedProject: "pr1", Settings: &productdto.ProductSettingsResp{CatalogPageSize: 20, DefaultProductStatus: "draft"},
		Binding: &productdto.FrontTemplateBindingResp{},
	}))
	overview := view.ViewMap(&orderdto.ProductOverviewPageResp{
		SelectedProject: "pr1", From: "2026-12-01", To: "2026-12-28", NewDays: 7, Dim: "brand",
		TopProducts: []*orderdto.OverviewRankRow{{Rank: 1, Label: "示例商品", Sub: "p123", Value: 3, SharePct: 1.5}},
		DimGroups: []*orderdto.OverviewDimGroup{{Rows: []*orderdto.OverviewDimRow{
			{ID: "b123", Label: "示例品牌", Units: 5, SharePct: 2.5},
			{Label: "历史品牌", Units: 195, SharePct: 97.5},
		}}},
	})
	for _, name := range []string{"admin/product/product_overview.html", "admin/product/components/product_overview_split.html"} {
		cases[name] = accessCase{data: overview, check: func(t *testing.T, out string, allow bool) {
			t.Helper()
			for _, marker := range []string{"product=p123", "productId=p123", "brandId=b123"} {
				if strings.Contains(out, marker) != allow {
					t.Errorf("授权 %v 时 %s 跳转不符", allow, marker)
				}
			}
			if strings.Contains(out, ">历史品牌</a>") || !strings.Contains(out, "历史品牌") {
				t.Error("未匹配当前目录的历史品牌应显示纯文本")
			}
			if strings.Count(out, "<meter ") != 3 || !strings.Contains(out, "1.5%") || !strings.Contains(out, "2.5%") {
				t.Error("排行和维度应显示实际占比，不能以最小柱宽替代")
			}
		}}
	}
	purchase := view.ViewMap(&productdto.PurchaseOptionsResp{
		Currency: "CNY", ProjectID: p.ProjectID, ProductID: p.ID, MinimumQuantity: 1,
		Rules: []productdto.PurchaseRuleResp{{MinimumQuantity: 1}},
	})
	put("product/components/purchase_options", purchase)
	put("product/components/purchase_rules", purchase)
	variant := view.ViewMap(&productdto.VariantFormResp{ProjectID: p.ProjectID, ProductID: p.ID, Variant: p.Variants[0]})
	put("product/drawers/variant_bind", variant)
	put("product/drawers/variant_edit", variant)
	block("product/components/variant_stock", `stockMode(v=.Variant)`, variant)

	for name, result := range map[string]any{
		"product_categories": &productdto.CategorySearchResp{Items: p.Categories, Total: 1},
		"product_brands":     &productdto.TaxonomyListResp[*productdto.BrandResp]{Items: []*productdto.BrandResp{p.Brand}, Total: 1},
		"product_tags":       &productdto.TaxonomyListResp[*productdto.TagResp]{Items: p.Tags, Total: 2},
		"product_attributes": &productdto.TaxonomyListResp[*productdto.AttributeResp]{Items: p.Attributes, Total: 1},
	} {
		put("product/"+name, data{"Scope": scope, "Query": &productdto.CatalogTaxonomyReq{}, "Result": result})
	}
	for kind, item := range map[string]any{"Category": p.Categories[0], "Brand": p.Brand, "Tag": p.Tags[0], "Attribute": p.Attributes[0]} {
		name := "product_" + strings.ToLower(kind)
		put("product/"+name+"_new", data{"Scope": scope})
		put("product/"+name+"_edit", data{"Scope": scope, kind: item})
		put("product/drawers/"+name+"_form", data{
			"Scope": scope, kind: item, "Categories": p.Categories, "RuleTypes": []*productdto.TagRuleTypeResp{},
			"ProjectID": p.ProjectID,
		})
	}
	const brandDrawer = "admin/product/drawers/product_brand_form.html"
	brand := cases[brandDrawer]
	brand.permissionField = "FormAllowed"
	brand.check = func(t *testing.T, out string, allow bool) {
		t.Helper()
		if !strings.Contains(out, `type="submit"`) || strings.Contains(out, "disabled") == allow {
			t.Errorf("品牌保存按钮状态与授权 %v 不符", allow)
		}
	}
	cases[brandDrawer] = brand
	const components = "product/components/"
	block(components+"pricing_rule_name", `pricingRuleName(rt="fixed_price")}}{{yield pricingRuleArgs(rt="fixed_price")`, nil)
	block(components+"product_attribute_rows", `productAttributeRows(values=.Attribute.Values)`, data{"Attribute": p.Attributes[0]})
	block(components+"product_attribute_values_form", `productAttributeValuesForm(entity=.Attribute, project=.Scope.ProjectID)`, data{"Attribute": p.Attributes[0], "Scope": scope})
	block(components+"product_brand_form", `productBrandForm(entity=.Brand,create=false)`, data{"Brand": p.Brand})
	block(components+"product_brand_quick_fields", `productBrandQuickFields(item=.Brand,project=.Scope.ProjectID,allowed=canAccess("/api/product/brand/update","POST"))`, data{"Brand": p.Brand, "Scope": scope})
	block(components+"product_launch", `launchNotice(status=.DefaultProductStatus)`, catalog)
	block(components+"product_launch_edit", `launchEdit(
		canList=canAccess("/admin/products","GET"),
		canRead=canAccess("/api/product/get","GET"),
		canTranslate=canAccess("/admin/translations","GET"),
		canSEO=canAccess("/api/product/seo-score","POST"))`, catalog)
	block(components+"product_change_history", `productChangeHistory(projectID=.Scope.ProjectID,productID=.Product.ID)`, catalog)
	guard(components+"product_change_history", "pd-changes-widget", "/admin/products/changes?", "/admin/masterdata/changes?", "entityType=product")
	block(components+"product_price_history", `productPriceHistory(project=.Scope.ProjectID, product=.Product.ID)`, catalog)
	block(components+"product_canvas", `productCanvas(canvas=.Canvas,project=.Scope.ProjectID,product=.Product.ID)`, catalog)
	guard(components+"product_canvas", "instance=inst1", "template=tpl1")
	block(components+"product_rating_panel", `productRatingPanel(rating=.Product.Rating)`, catalog)
	guard(components+"product_rating_panel", `action="/api/product/rating/add"`, `action="/api/product/rating/delete"`)
	block(components+"product_seo_form", `productSeoForm(kind="product",id=.Product.ID)`, catalog)
	guard(components+"product_seo_form", `action="/api/product/seo-score"`)
	block(components+"product_seo_form_fields", `productSeoFormFields(projectID=.Scope.ProjectID,id=.Product.ID,sites=.Sites,selected="s1")`, catalog)
	block(components+"product_status", `productStatus(status=.Product.Status)`, catalog)
	block(components+"tag_rule_text", `tagRuleText(rt="new_arrival",rv=.RuleValues)`, data{"RuleValues": productdto.RuleValuesResp{Days: 7, HasDays: true}})
	block(components+"taxonomy_landing_card", `taxonomyLandingCard(editPath="/admin/product-categories/edit")`, data{"Scope": scope, "Sites": page["Sites"], "Landing": productdto.TaxonomyLandingResp{Available: true, Kind: "category", EntityID: "c1", SelectedSiteID: "s1"}})
	guard("media/components/optimization_status", "/admin/media/optimization/pause", "/admin/media/optimization/cancel")
	guard("page/form_inbox", "/admin/pages/form-inbox/export", "/admin/pages/form-inbox/bulk-status", "/admin/pages/form-inbox/bulk-delete", `form="inbox-st-1"`)
	guard("content/components/article_category_landing_card", "/admin/article-categories/apply-template", "/admin/article-categories/visual")
	guard("product/components/taxonomy_landing_card", "/admin/product-taxonomy/apply-template", "/admin/product-taxonomy/visual")
	article := cases["admin/content/article_detail.html"]
	article.check = func(t *testing.T, out string, allow bool) {
		if strings.Contains(out, "data-translate-entity") != allow {
			t.Errorf("授权 %v 时文章翻译入口错误", allow)
		}
		for _, marker := range []string{`src="/admin/articles/preview-frame?`, "/workbench?instance=i1", "/workbench?template=t1", `href="#article-changes"`, `id="article-changes"`, "/admin/articles/changes?"} {
			if strings.Contains(out, marker) != allow {
				t.Errorf("授权 %v 时文章入口 %q 显隐错误", allow, marker)
			}
		}
	}
	cases["admin/content/article_detail.html"] = article
	guard("l10n/components/ai_settings", `type="submit"`)
	guard("product/components/product_launch_edit", "/admin/products/template")
	guard("product/product_edit", "data-launch-panel")
	guard("product/components/purchase_rules", "/admin/products/purchase-rules/save")
	guard("contenttemplate/drawers/content_template_conditions_form", `type="submit"`)
	return cases
}
