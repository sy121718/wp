package contenttemplateservice

import (
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	json "go_wp/pkg/jsonx"
	"strings"
)

// DeleteRequestOf 统一单条和批量删除表单的目标，拒绝混用两种输入形态。
func DeleteRequestOf(form *contenttemplatedto.DeleteForm) (*contenttemplatedto.BulkDeleteReq, error) {
	id := strings.TrimSpace(form.ID)
	if (id == "") == (len(form.IDs) == 0) {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	if id != "" {
		return &contenttemplatedto.BulkDeleteReq{IDs: []string{id}}, nil
	}
	return &contenttemplatedto.BulkDeleteReq{IDs: form.IDs}, nil
}

// PresetRequestOf 用表单选择的实体和角色构造带初始文档的创建请求。
func PresetRequestOf(form *contenttemplatedto.TemplateCreateFormReq) (*contenttemplatedto.CreateReq, error) {
	name, entityType := strings.TrimSpace(form.Name), strings.TrimSpace(form.EntityType)
	if name == "" || entityType == "" {
		return nil, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam)
	}
	role := resolveDefaultTemplateRole(entityType, form.TemplateRole)
	return &contenttemplatedto.CreateReq{
		EntityType: entityType, Name: name, TemplateRole: role,
		ProjectID:     strings.TrimSpace(form.ProjectID),
		FromFields:    form.FromFields,
		DraftDocument: json.RawMessage(defaultTemplateDocument(entityType, role)),
	}, nil
}

// ArticleDetailPreset 返回新建文章详情模板的初始文档。
func ArticleDetailPreset() json.RawMessage { return json.RawMessage(defaultArticleDetailDocument) }

// ArticleCategoryArchivePreset 返回文章分类默认归档模板初始文档。
func ArticleCategoryArchivePreset() json.RawMessage {
	return json.RawMessage(defaultArticleCatArchiveDoc)
}

// ProductCategoryArchivePreset 返回商品分类默认归档模板初始文档。
func ProductCategoryArchivePreset() json.RawMessage {
	return json.RawMessage(defaultProductCatArchiveDoc)
}

// ProductBrandArchivePreset 返回商品品牌默认归档模板初始文档。
func ProductBrandArchivePreset() json.RawMessage {
	return json.RawMessage(defaultProductBrandArchiveDoc)
}

// ProductTagArchivePreset 返回商品标签默认归档模板初始文档。
func ProductTagArchivePreset() json.RawMessage {
	return json.RawMessage(defaultProductTagArchiveDoc)
}

// defaultArticleDetailDocument 与 public/schema/defaults.sql 的文章默认详情模板一致
// （seed 159 等价物）：新建工程在下次 schema.Apply 之前没有默认模板，本入口用它作为起点。
const defaultArticleDetailDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"art-section","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"art-crumb","type":"core.breadcrumb","props":{"homeLabel":"首页","jsonLd":true}},{"id":"art-title","type":"core.heading","props":{"text":"文章标题","tag":"h1"},"bindings":{"text":{"field":"article.title"}}},{"id":"art-excerpt","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"","typography":{"size":"1.125rem"}},"bindings":{"text":{"field":"article.excerpt","hideWhenEmpty":true}}},{"id":"art-meta-row","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","gap":"1rem","wrap":true,"align":"center"}}},"children":[{"id":"art-author","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"article.author","before":"作者 ","hideWhenEmpty":true}}},{"id":"art-date","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"article.publishedAt","hideWhenEmpty":true}}},{"id":"art-reading","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"article.readingMinutes","before":"阅读 ","after":" 分钟","hideWhenEmpty":true}}}]},{"id":"art-cover","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"封面图"},"bindings":{"src":{"field":"article.featuredImage","hideWhenEmpty":true}}},{"id":"art-body-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":1,"mobile":1},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"art-content","type":"core.articleContent","props":{"dataMode":"current","showReadingBar":true}},{"id":"art-toc","type":"core.articleToc","props":{"dataMode":"current","sticky":true,"maxDepth":3}}]},{"id":"art-tags","type":"core.articleTags","props":{"dataMode":"current"}},{"id":"art-postnav","type":"core.postNav","props":{"dataMode":"current","showThumb":true}},{"id":"art-author-divider","type":"core.divider","props":{"kind":"text","text":"关于作者"}},{"id":"art-author-box","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.5rem"}}},"children":[{"id":"art-author-avatar","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"作者头像"},"bindings":{"src":{"field":"article.authorAvatar","hideWhenEmpty":true}}},{"id":"art-author-name","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"","typography":{"weight":"600"}},"bindings":{"text":{"field":"article.author","hideWhenEmpty":true}}},{"id":"art-author-bio","type":"core.text","props":{"mode":"richtext","text":""},"bindings":{"text":{"field":"article.authorBio","hideWhenEmpty":true}}}]},{"id":"art-related-title","type":"core.heading","props":{"text":"延伸阅读","tag":"h2"}},{"id":"art-related","type":"core.collectionLoop","props":{"source":"content:article","columns":3,"limit":3,"emptyMode":"hide","emptyText":"暂无相关文章","filter":{"category":"current"},"pageSize":0},"children":[{"id":"aa-card","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"aa-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"文章封面"},"bindings":{"src":{"field":"article.featuredImage","hideWhenEmpty":true}}},{"id":"aa-card-cat","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"分类"},"bindings":{"text":{"field":"article.category","hideWhenEmpty":true}}},{"id":"aa-card-title","type":"core.heading","props":{"text":"文章标题","tag":"h3"},"bindings":{"text":{"field":"article.title"}}},{"id":"aa-card-excerpt","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"摘要","lineClamp":3},"bindings":{"text":{"field":"article.excerpt","hideWhenEmpty":true}}}]}]},{"id":"art-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}`

const defaultProductDetailDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pd-section","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pd-crumb","type":"core.breadcrumb","props":{"homeLabel":"首页","jsonLd":true}},{"id":"pd-main-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":2,"mobile":1},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"pd-gallery","type":"core.productGallery","props":{"dataMode":"current","thumbPos":"bottom","mainRatio":"1:1","enableZoom":true,"enableLightbox":true}},{"id":"pd-buy-col","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.25rem"}}},"children":[{"id":"pd-title","type":"core.heading","props":{"text":"商品名称","tag":"h1"},"bindings":{"text":{"field":"product.name"}}},{"id":"pd-subtitle","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.subtitle","hideWhenEmpty":true}}},{"id":"pd-price-row","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","gap":"0.75rem","wrap":true,"align":"center"}}},"children":[{"id":"pd-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00","typography":{"size":"1.5rem"}},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}},{"id":"pd-compare","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.comparePrice","before":"原价 ¥","hideWhenEmpty":true}}}]},{"id":"pd-meta-row","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","gap":"1rem","wrap":true,"align":"center"}}},"children":[{"id":"pd-sku","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.sku","before":"SKU ","hideWhenEmpty":true}}},{"id":"pd-brand","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.brandName","before":"品牌 ","hideWhenEmpty":true}}},{"id":"pd-category","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.categoryName","before":"分类 ","hideWhenEmpty":true}}},{"id":"pd-rating","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"product.rating","before":"评分 ","hideWhenEmpty":true}}}]},{"id":"pd-selector","type":"core.productSelector","props":{"productSource":"current","swatchStyle":"pill","optionsField":"product.options","variantsField":"product.variants","currency":"¥"}},{"id":"pd-atc","type":"core.addToCart","props":{"showQuantity":true,"showBuyNow":true}}]}]},{"id":"pd-detail-title","type":"core.heading","props":{"text":"商品详情","tag":"h2"}},{"id":"pd-description","type":"core.text","props":{"mode":"richtext","text":""},"bindings":{"text":{"field":"product.description","hideWhenEmpty":true}}},{"id":"pd-specs","type":"core.productSpecs","props":{"dataMode":"current","layout":"table","emptyText":"暂无参数"}},{"id":"pd-extra","type":"core.entityExtraSlot","props":{}},{"id":"pd-related-title","type":"core.heading","props":{"text":"相关推荐","tag":"h2"}},{"id":"pd-related","type":"core.collectionLoop","props":{"source":"content:product","columns":4,"limit":4,"emptyMode":"hide","emptyText":"暂无相关商品","filter":{"relatedTo":"current"},"pageSize":0},"children":[{"id":"pd-card","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"pd-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"商品图"},"bindings":{"src":{"field":"product.defaultImage","hideWhenEmpty":true}}},{"id":"pd-card-title","type":"core.heading","props":{"text":"商品名称","tag":"h3"},"bindings":{"text":{"field":"product.name"}}},{"id":"pd-card-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00"},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}}]}]},{"id":"pd-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}`

const (
	defaultHeaderDocument         = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hdr-wrap","type":"core.container","props":{"tag":"header","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"between"}}},"children":[{"id":"hdr-brand","type":"core.heading","props":{"text":"站点名称","level":3}},{"id":"hdr-cta","type":"core.button","props":{"text":"立即选购","action":"internal","value":"/products"}}]}]}`
	defaultFooterDocument         = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ftr-wrap","type":"core.container","props":{"tag":"footer","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"between"}}},"children":[{"id":"ftr-copy","type":"core.text","props":{"text":"© 2026 版权所有"}}]}]}`
	defaultAnnouncementDocument   = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ann-wrap","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"center"}}},"children":[{"id":"ann-text","type":"core.text","props":{"text":"新品上线：全场满减优惠限时开启"}}]}]}`
	defaultPopupDocument          = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pop-wrap","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem"}}},"children":[{"id":"pop-title","type":"core.heading","props":{"text":"新客专属礼遇","level":2}},{"id":"pop-desc","type":"core.text","props":{"text":"立即订阅获取首单专属优惠。"}},{"id":"pop-btn","type":"core.button","props":{"text":"立即领取","action":"internal","value":"/products"}}]}]}`
	defaultProductArchiveDoc      = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pa-title","type":"core.heading","props":{"text":"商品列表","tag":"h1"}},{"id":"pa-intro","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"按分类浏览全部商品"}},{"id":"pa-loop","type":"core.collectionLoop","props":{"source":"content:product","columns":4,"limit":24,"pageSize":12,"emptyText":"暂无商品","emptyMode":"text","sortBy":"createdAt","sortDir":"desc"},"children":[{"id":"pd-card","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"pd-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"商品图"},"bindings":{"src":{"field":"product.defaultImage","hideWhenEmpty":true}}},{"id":"pd-card-title","type":"core.heading","props":{"text":"商品名称","tag":"h3"},"bindings":{"text":{"field":"product.name"}}},{"id":"pd-card-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00"},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}}]}]}]}]}`
	defaultArticleArchiveDoc      = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"aa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"aa-title","type":"core.heading","props":{"text":"文章列表","tag":"h1"}},{"id":"aa-intro","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"最新发布与深度长文"}},{"id":"aa-loop","type":"core.collectionLoop","props":{"source":"content:article","columns":3,"limit":18,"pageSize":9,"emptyText":"暂无文章","emptyMode":"text","sortBy":"publishedAt","sortDir":"desc"},"children":[{"id":"aa-card","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"aa-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"文章封面"},"bindings":{"src":{"field":"article.featuredImage","hideWhenEmpty":true}}},{"id":"aa-card-cat","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"分类"},"bindings":{"text":{"field":"article.category","hideWhenEmpty":true}}},{"id":"aa-card-title","type":"core.heading","props":{"text":"文章标题","tag":"h3"},"bindings":{"text":{"field":"article.title"}}},{"id":"aa-card-excerpt","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"摘要","lineClamp":3},"bindings":{"text":{"field":"article.excerpt","hideWhenEmpty":true}}}]}]},{"id":"aa-end","type":"core.divider","props":{"kind":"none"}}]}]}`
	defaultArticleCatArchiveDoc   = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ac-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"ac-crumb","type":"core.breadcrumb","props":{"homeLabel":"首页","jsonLd":true}},{"id":"ac-title","type":"core.heading","props":{"text":"文章分类","tag":"h1"},"bindings":{"text":{"field":"article_category.title"}}},{"id":"ac-desc","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":""},"bindings":{"text":{"field":"article_category.description","hideWhenEmpty":true}}},{"id":"ac-cover","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"分类封面"},"bindings":{"src":{"field":"article_category.featuredImage","hideWhenEmpty":true}}},{"id":"ac-loop","type":"core.collectionLoop","props":{"source":"content:article","columns":3,"limit":18,"pageSize":9,"emptyText":"该分类下暂无文章","emptyMode":"text","sortBy":"publishedAt","sortDir":"desc"},"children":[{"id":"ac-card","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"ac-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"文章封面"},"bindings":{"src":{"field":"article.featuredImage","hideWhenEmpty":true}}},{"id":"ac-card-title","type":"core.heading","props":{"text":"文章标题","tag":"h3"},"bindings":{"text":{"field":"article.title"}}},{"id":"ac-card-excerpt","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"摘要","lineClamp":3},"bindings":{"text":{"field":"article.excerpt","hideWhenEmpty":true}}}]}]}]}]}`
	defaultProductCatArchiveDoc   = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pc-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pc-crumb","type":"core.breadcrumb","props":{"homeLabel":"首页","jsonLd":true}},{"id":"pc-title","type":"core.heading","props":{"text":"商品分类","tag":"h1"},"bindings":{"text":{"field":"product_category.name"}}},{"id":"pc-desc","type":"core.text","props":{"mode":"richtext","text":""},"bindings":{"text":{"field":"product_category.description","hideWhenEmpty":true}}},{"id":"pc-cover","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"分类封面"},"bindings":{"src":{"field":"product_category.image","hideWhenEmpty":true}}},{"id":"pc-loop","type":"core.collectionLoop","props":{"source":"content:product","columns":4,"limit":24,"pageSize":12,"emptyText":"该分类下暂无商品","emptyMode":"text","sortBy":"createdAt","sortDir":"desc"},"children":[{"id":"pc-card","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"pc-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"商品图"},"bindings":{"src":{"field":"product.defaultImage","hideWhenEmpty":true}}},{"id":"pc-card-title","type":"core.heading","props":{"text":"商品名称","tag":"h3"},"bindings":{"text":{"field":"product.name"}}},{"id":"pc-card-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00"},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}}]}]}]}]}`
	defaultProductBrandArchiveDoc = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pb-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pb-crumb","type":"core.breadcrumb","props":{"homeLabel":"首页","jsonLd":true}},{"id":"pb-logo","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"品牌 Logo"},"bindings":{"src":{"field":"product_brand.logo","hideWhenEmpty":true}}},{"id":"pb-title","type":"core.heading","props":{"text":"商品品牌","tag":"h1"},"bindings":{"text":{"field":"product_brand.name"}}},{"id":"pb-desc","type":"core.text","props":{"mode":"richtext","text":""},"bindings":{"text":{"field":"product_brand.description","hideWhenEmpty":true}}},{"id":"pb-loop","type":"core.collectionLoop","props":{"source":"content:product","columns":4,"limit":24,"pageSize":12,"emptyText":"该品牌下暂无商品","emptyMode":"text","sortBy":"createdAt","sortDir":"desc"},"children":[{"id":"pb-card","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"pb-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"商品图"},"bindings":{"src":{"field":"product.defaultImage","hideWhenEmpty":true}}},{"id":"pb-card-title","type":"core.heading","props":{"text":"商品名称","tag":"h3"},"bindings":{"text":{"field":"product.name"}}},{"id":"pb-card-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00"},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}}]}]}]}]}`
	defaultProductTagArchiveDoc   = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pt-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pt-crumb","type":"core.breadcrumb","props":{"homeLabel":"首页","jsonLd":true}},{"id":"pt-title","type":"core.heading","props":{"text":"商品标签","tag":"h1"},"bindings":{"text":{"field":"product_tag.name"}}},{"id":"pt-loop","type":"core.collectionLoop","props":{"source":"content:product","columns":4,"limit":24,"pageSize":12,"emptyText":"该标签下暂无商品","emptyMode":"text","sortBy":"createdAt","sortDir":"desc"},"children":[{"id":"pt-card","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"0.75rem"}}},"children":[{"id":"pt-card-img","type":"core.image","props":{"src":{"desktop":"/static/brand/placeholder.png"},"alt":"商品图"},"bindings":{"src":{"field":"product.defaultImage","hideWhenEmpty":true}}},{"id":"pt-card-title","type":"core.heading","props":{"text":"商品名称","tag":"h3"},"bindings":{"text":{"field":"product.name"}}},{"id":"pt-card-price","type":"core.text","props":{"mode":"plaintext","plainTag":"p","text":"¥0.00"},"bindings":{"text":{"field":"product.priceRange","before":"¥"}}}]}]}]}]}`
	defaultCartDocument           = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"cart-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"cart-title","type":"core.heading","props":{"text":"购物车","level":1}},{"id":"cart-main","type":"core.cartSection","props":{}}]}]}`
	defaultCheckoutDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"chk-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"chk-title","type":"core.heading","props":{"text":"订单结算","level":1}},{"id":"chk-main","type":"core.checkoutForm","props":{}}]}]}`
	defaultOrdersDocument         = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ord-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"ord-title","type":"core.heading","props":{"text":"我的订单","level":1}},{"id":"ord-main","type":"core.orderList","props":{}}]}]}`
	defaultAccountDocument        = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"acc-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"acc-title","type":"core.heading","props":{"text":"会员中心","level":1}},{"id":"acc-main","type":"core.userForms","props":{"mode":"login"}}]}]}`
	defaultSearchDocument         = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"sch-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"sch-title","type":"core.heading","props":{"text":"搜索结果","level":1}},{"id":"sch-main","type":"core.searchResults","props":{}}]}]}`
	defaultNotFoundDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"nf-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem","align":"center"}}},"children":[{"id":"nf-title","type":"core.heading","props":{"text":"404 页面未找到","level":1}},{"id":"nf-desc","type":"core.text","props":{"text":"抱歉，您访问的页面已移动或不存在。"}},{"id":"nf-btn","type":"core.button","props":{"text":"返回首页","action":"internal","value":"/"}}]}]}`
)

func resolveDefaultTemplateRole(entityType, role string) string {
	r := strings.TrimSpace(role)
	if r != "" {
		return r
	}
	switch strings.TrimSpace(entityType) {
	case contenttemplatecontract.EntityTypeCommerce:
		return contenttemplatecontract.TemplateRoleCart
	case contenttemplatecontract.EntityTypeSystem:
		return contenttemplatecontract.TemplateRoleNotFound
	case "article_category", "product_category", "product_brand", "product_tag":
		return contenttemplatecontract.TemplateRoleArchive
	default:
		return contenttemplatecontract.TemplateRoleDetail
	}
}

func defaultTemplateDocument(entityType, role string) string {
	switch strings.TrimSpace(entityType) {
	case contenttemplatecontract.EntityTypeHeader:
		return defaultHeaderDocument
	case contenttemplatecontract.EntityTypeFooter:
		return defaultFooterDocument
	case contenttemplatecontract.EntityTypeAnnouncement:
		return defaultAnnouncementDocument
	case contenttemplatecontract.EntityTypePopup:
		return defaultPopupDocument
	case "product":
		if role == contenttemplatecontract.TemplateRoleArchive {
			return defaultProductArchiveDoc
		}
		return defaultProductDetailDocument
	case "article":
		if role == contenttemplatecontract.TemplateRoleArchive {
			return defaultArticleArchiveDoc
		}
		return defaultArticleDetailDocument
	case "article_category":
		return defaultArticleCatArchiveDoc
	case "product_category":
		return defaultProductCatArchiveDoc
	case "product_brand":
		return defaultProductBrandArchiveDoc
	case "product_tag":
		return defaultProductTagArchiveDoc
	case contenttemplatecontract.EntityTypeCommerce:
		switch role {
		case contenttemplatecontract.TemplateRoleCheckout:
			return defaultCheckoutDocument
		case contenttemplatecontract.TemplateRoleOrders:
			return defaultOrdersDocument
		case contenttemplatecontract.TemplateRoleAccount:
			return defaultAccountDocument
		default:
			return defaultCartDocument
		}
	case contenttemplatecontract.EntityTypeSystem:
		if role == contenttemplatecontract.TemplateRoleSearch {
			return defaultSearchDocument
		}
		return defaultNotFoundDocument
	default:
		return defaultArticleArchiveDoc
	}
}
