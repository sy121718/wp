package contenttemplatehttp

import (
	"go_wp/pkg/binding"
	json "go_wp/pkg/jsonx"
	"net/http"
	"strings"

	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	contenttemplatedto "go_wp/internal/module/contenttemplate/dto"
	contenttemplateenums "go_wp/internal/module/contenttemplate/enums"
	"go_wp/pkg/response"
)

type Handle struct {
	svc contenttemplatecontract.ContentTemplateService
}

func NewHandle(svc contenttemplatecontract.ContentTemplateService) *Handle {
	return &Handle{svc: svc}
}

func (h *Handle) Create(c *gin.Context) {
	req, err := binding.ParseJSON[contenttemplatedto.CreateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgCreateSuccess, res)
}

// Activate 接收标准表单，成功后由 Jet 返回统一成功片段。
func (h *Handle) Activate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[contenttemplatedto.ActivateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	if _, err := h.svc.Activate(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, "contenttemplate", err)
		return
	}
	pageview.Success(c)
}

// UpdateConditionsForm 更新模板的条件分发规则与优先级，复用模板修改权限点。
func (h *Handle) UpdateConditionsForm(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	req, err := binding.ParseForm[contenttemplatedto.UpdateConditionsReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	if _, err := h.svc.UpdateConditions(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) Update(c *gin.Context) {
	req, err := binding.ParseJSON[contenttemplatedto.UpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Update(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgUpdateSuccess, res)
}

// Delete 接收标准表单：id 表示单条，ids 表示批量，两种形态互斥；
// 同一次 BulkDelete 事务完成整批删除，成功走统一成功出口，失败走共享失败出口。
func (h *Handle) Delete(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[contenttemplatedto.DeleteForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	id := strings.TrimSpace(form.ID)
	if (id == "") == (len(form.IDs) == 0) {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene, contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	req := &contenttemplatedto.BulkDeleteReq{IDs: form.IDs}
	if id != "" {
		req.IDs = []string{id}
	}
	if err := h.svc.BulkDelete(c.Request.Context(), req); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

// defaultArticleDetailDocument 与 public/schema/defaults.sql 的文章默认详情模板一致
// （seed 159 等价物）：新建工程在下次 schema.Apply 之前没有默认模板，本入口用它作为起点。
const defaultArticleDetailDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"art-section","type":"core.container","props":{"tag":"article","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"art-header","type":"core.articleHeader","props":{"dataMode":"current","layout":"stacked","titleTag":"h1","showCategory":true,"showExcerpt":true,"showAuthor":true,"showDate":true,"showReadTime":true,"showImage":true,"showShare":true}},{"id":"art-body-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":1,"mobile":1},"preset":{"desktop":"2-1"},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"art-content","type":"core.articleContent","props":{"dataMode":"current","showReadingBar":true}},{"id":"art-toc","type":"core.articleToc","props":{"dataMode":"current","sticky":true,"maxDepth":3}}]},{"id":"art-author","type":"core.authorBox","props":{"dataMode":"current"}},{"id":"art-postnav","type":"core.postNav","props":{"dataMode":"current","showThumb":true}},{"id":"art-comments","type":"core.entityComments","props":{"dataMode":"current"}}]}]}`

const defaultProductDetailDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pd-section","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"2rem"}}},"children":[{"id":"pd-main-grid","type":"core.container","props":{"tag":"div","layout":{"engine":"grid","grid":{"columns":{"desktop":2,"tablet":2,"mobile":1},"columnGap":"2rem","rowGap":"2rem"}}},"children":[{"id":"pd-gallery","type":"core.productGallery","props":{"dataMode":"current","thumbPos":"bottom","mainRatio":"1:1","enableZoom":true,"enableLightbox":true}},{"id":"pd-buy-col","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.25rem"}}},"children":[{"id":"pd-summary","type":"core.productSummary","props":{"dataMode":"current","titleTag":"h1","currency":"¥","showCategory":true,"showBrand":true,"showRating":true,"showSku":true,"showExcerpt":true,"showShare":true,"showGuarantees":true}},{"id":"pd-selector","type":"core.productSelector","props":{"swatchStyle":"pill","optionsField":"product.options","variantsField":"product.variants","currency":"¥"}},{"id":"pd-atc","type":"core.addToCart","props":{"showQuantity":true,"showBuyNow":true}}]}]},{"id":"pd-tabs","type":"core.productTabsSection","props":{"dataMode":"current","navStyle":"underline"}}]}]}`

const (
	defaultHeaderDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"hdr-wrap","type":"core.container","props":{"tag":"header","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"between"}}},"children":[{"id":"hdr-brand","type":"core.heading","props":{"text":"站点名称","level":3}},{"id":"hdr-cta","type":"core.button","props":{"text":"立即选购","action":"internal","value":"/products"}}]}]}`
	defaultFooterDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ftr-wrap","type":"core.container","props":{"tag":"footer","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"between"}}},"children":[{"id":"ftr-copy","type":"core.text","props":{"text":"© 2026 版权所有"}}]}]}`
	defaultAnnouncementDocument = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ann-wrap","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"row","align":"center","justify":"center"}}},"children":[{"id":"ann-text","type":"core.text","props":{"text":"新品上线：全场满减优惠限时开启"}}]}]}`
	defaultPopupDocument        = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pop-wrap","type":"core.container","props":{"tag":"div","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem"}}},"children":[{"id":"pop-title","type":"core.heading","props":{"text":"新客专属礼遇","level":2}},{"id":"pop-desc","type":"core.text","props":{"text":"立即订阅获取首单专属优惠。"}},{"id":"pop-btn","type":"core.button","props":{"text":"立即领取","action":"internal","value":"/products"}}]}]}`
	defaultProductArchiveDoc    = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"pa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"pa-title","type":"core.heading","props":{"text":"全部商品","level":1}},{"id":"pa-list","type":"core.productList","props":{"collectionSource":"content:product","limit":12,"columns":4,"showPrice":true,"showBadge":true}}]}]}`
	defaultArticleArchiveDoc    = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"aa-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"aa-title","type":"core.heading","props":{"text":"资讯专栏","level":1}},{"id":"aa-list","type":"core.articleList","props":{"collectionSource":"content:article","limit":12,"columns":3,"showExcerpt":true,"showDate":true}}]}]}`
	defaultCartDocument         = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"cart-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"cart-title","type":"core.heading","props":{"text":"购物车","level":1}},{"id":"cart-main","type":"core.cartSection","props":{}}]}]}`
	defaultCheckoutDocument     = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"chk-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"chk-title","type":"core.heading","props":{"text":"订单结算","level":1}},{"id":"chk-main","type":"core.checkoutForm","props":{}}]}]}`
	defaultOrdersDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"ord-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"ord-title","type":"core.heading","props":{"text":"我的订单","level":1}},{"id":"ord-main","type":"core.orderList","props":{}}]}]}`
	defaultAccountDocument      = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"acc-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"acc-title","type":"core.heading","props":{"text":"会员中心","level":1}},{"id":"acc-main","type":"core.userForms","props":{"mode":"login"}}]}]}`
	defaultSearchDocument       = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"sch-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1.5rem"}}},"children":[{"id":"sch-title","type":"core.heading","props":{"text":"搜索结果","level":1}},{"id":"sch-main","type":"core.searchResults","props":{}}]}]}`
	defaultNotFoundDocument     = `{"settings":{"layout":{"mode":"full"}},"root":[{"id":"nf-wrap","type":"core.container","props":{"tag":"section","layout":{"engine":"flex","flex":{"direction":"column","gap":"1rem","align":"center"}}},"children":[{"id":"nf-title","type":"core.heading","props":{"text":"404 页面未找到","level":1}},{"id":"nf-desc","type":"core.text","props":{"text":"抱歉，您访问的页面已移动或不存在。"}},{"id":"nf-btn","type":"core.button","props":{"text":"返回首页","action":"internal","value":"/"}}]}]}`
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

// CreateTemplate 是统一模板中心「新建模板」的页面写端点：
// 根据类型与角色填充预设骨架文档并创建模板。
func (h *Handle) CreateTemplate(c *gin.Context) {
	req, err := binding.ParseForm[contenttemplatedto.TemplateCreateFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	name := strings.TrimSpace(req.Name)
	entityType := strings.TrimSpace(req.EntityType)
	if name == "" || entityType == "" {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	role := resolveDefaultTemplateRole(entityType, req.TemplateRole)
	if _, err := h.svc.Create(c.Request.Context(), &contenttemplatedto.CreateReq{
		EntityType:    entityType,
		Name:          name,
		TemplateRole:  role,
		ProjectID:     strings.TrimSpace(req.ProjectID),
		DraftDocument: json.RawMessage(defaultTemplateDocument(entityType, role)),
	}); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

// CreateArticleTemplate 是内容模板页「新建文章详情模板」的页面写端点：
// 用默认文章结构建一套 detail 模板，成功后回到列表进入编辑入口。
func (h *Handle) CreateArticleTemplate(c *gin.Context) {
	req, err := binding.ParseForm[contenttemplatedto.ArticleTemplateCreateReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		pageview.FailStatus(c, http.StatusBadRequest, contentTemplateErrScene,
			contenttemplateenums.Err(contenttemplateenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(req.ProjectID)
	if _, err := h.svc.Create(c.Request.Context(), &contenttemplatedto.CreateReq{
		EntityType:    "article",
		Name:          name,
		TemplateRole:  "detail",
		ProjectID:     projectID,
		DraftDocument: json.RawMessage(defaultArticleDetailDocument),
	}); err != nil {
		pageview.FailScene(c, contentTemplateErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *Handle) Get(c *gin.Context) {
	req, err := binding.ParseQuery[contenttemplatedto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	res, err := h.svc.Get(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgDetailSuccess, res)
}

func (h *Handle) List(c *gin.Context) {
	req, err := binding.ParseQuery[contenttemplatedto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "contenttemplate")
		return
	}
	list, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "contenttemplate", err)
		return
	}
	response.SuccessWithMessage(c, contenttemplateenums.MsgListSuccess, list)
}
