package contenthttp

import (
	"net/http"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
)

type Handle struct {
	svc contentcontract.ContentService

	collections core.CollectionSchemaProvider

	// 后台文章页面用：工程读口、内容模板、发布实例、页面读口、区块服务、内链定位与翻译槽位。
	projects         ArticleProjectPort
	tpl              contenttemplatecontract.ContentTemplateService
	publishInstances articlePublishPort
	pages            ArticlePagePort
	blocks           blockcontract.BlockService
	linkLocator      presentationcontract.PublishedEntityLocator
	l10n             l10ncontract.EditReader

	// publishedEntities 是「本工程某类型的全部已发布实体」索引：列表页的发布态
	// 与 Tab 计数一次取全，不再逐行问一次发布实例。
	publishedEntities presentationcontract.PublishedEntityIndex

	// sites / targets 是可选的多站投放读口与写口；未装配时编辑页不显示投放勾选且保存不动投放表。
	sites   projectcontract.SiteReader
	targets ArticlePublishTargetPort
}

// ArticlePagePorts 是文章后台页面所需的读口；只在装配页面路由时传。
type ArticlePagePorts struct {
	Projects          ArticleProjectPort
	Templates         contenttemplatecontract.ContentTemplateService
	PublishInstances  articlePublishPort
	Pages             ArticlePagePort
	Blocks            blockcontract.BlockService
	LinkLocator       presentationcontract.PublishedEntityLocator
	L10n              l10ncontract.EditReader
	PublishedEntities presentationcontract.PublishedEntityIndex
	Sites             projectcontract.SiteReader
	Targets           ArticlePublishTargetPort
}

// NewHandle 构造内容 Handle：集合 schema 提供方是构造型依赖（collections 接口要用它出选项）。
func NewHandle(svc contentcontract.ContentService, collections core.CollectionSchemaProvider,
	pages ...ArticlePagePorts) *Handle {
	h := &Handle{svc: svc, collections: collections}
	if len(pages) > 0 {
		d := pages[0]
		h.projects, h.tpl, h.publishInstances = d.Projects, d.Templates, d.PublishInstances
		h.pages, h.blocks, h.linkLocator, h.l10n = d.Pages, d.Blocks, d.LinkLocator, d.L10n
		h.publishedEntities = d.PublishedEntities
		h.sites, h.targets = d.Sites, d.Targets
	}
	return h
}

func (h *Handle) Create(c *web.Ctx) {
	req, err := binding.ParseJSON[contentdto.CreateReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgCreateSuccess, res)
}

func (h *Handle) Update(c *web.Ctx) {
	req, err := binding.ParseJSON[contentdto.UpdateReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	res, err := h.svc.Update(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgUpdateSuccess, res)
}

// Get / List 是 GET 读端点：参数在查询串上。ParseForm 只读 body，
// 用在 GET 上只会得到零值（带 required 的直接 400、列表静默返回空集）。
func (h *Handle) Get(c *web.Ctx) {
	req, err := binding.ParseQuery[contentdto.GetReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	res, err := h.svc.Get(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgDetailSuccess, res)
}

func (h *Handle) List(c *web.Ctx) {
	req, err := binding.ParseQuery[contentdto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	list, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgListSuccess, list)
}

func (h *Handle) Collections(c *web.Ctx) {
	if h.collections != nil {
		items, err := h.collections.CollectionSchemas(c.Request().Context())
		if err != nil {
			pageview.FailStatus(c, http.StatusBadRequest, "content", err)
			return
		}
		response.SuccessWithMessage(c, contentenums.MsgCollectionsSuccess,
			contentdto.CollectionSchemasResp{Collections: collectionSchemasForJSON(c, items)})
		return
	}
	provider, ok := h.svc.(core.CollectionSchemaProvider)
	if !ok {
		pageview.FailStatus(c, http.StatusBadRequest, "content", facing.New(contentenums.ErrCollectionUnsupported))
		return
	}
	items, err := provider.CollectionSchemas(c.Request().Context())
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgCollectionsSuccess,
		contentdto.CollectionSchemasResp{Collections: collectionSchemasForJSON(c, items)})
}

// collectionSchemasForJSON 交编辑器 JSON 消费方的集合目录。
//
// 这里的 Label 是**给编辑器 JS 的显示名**，不是页面文案：/api/content/collections 是
// 明确 JSON 数据接口（编辑器按集合名渲染候选），没有模板渲染通道。因此按 JSON 出口
// 的取词口（response.MessageOf 同源的事实）构造 Label，而不是在控制器里翻成品句。
func collectionSchemasForJSON(c *web.Ctx, items []core.CollectionSchema) []core.CollectionSchema {
	out := make([]core.CollectionSchema, len(items))
	copy(out, items)
	for i := range out {
		if strings.TrimSpace(out[i].LabelKey) == "" {
			continue
		}
		out[i].Label = response.MsgText(c, facing.Msg{
			Key: out[i].LabelKey, Fallback: out[i].Label,
		})
	}
	return out
}

func (h *Handle) Delete(c *web.Ctx) {
	req, err := binding.ParseForm[contentdto.DeleteReq](c)
	if err != nil {
		pageview.FailParam(c, "content")
		return
	}
	if err := h.svc.Delete(c.Request().Context(), req); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "content", err)
		return
	}
	response.SuccessWithMessage(c, contentenums.MsgDeleteSuccess, nil)
}
