package contenthttp

import (
	"context"
	contentservice "go_wp/internal/module/content/service"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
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
	"go_wp/pkg/web"
)

type Handle struct {
	editor                      contentservice.ArticleWriter
	listing                     contentservice.ArticleListReader
	delete                      func(ctx context.Context, req *contentdto.DeleteReq) (err error)
	articlePublishInputs        func(ctx context.Context, req *contentdto.ArticleBulkDeleteReq) ([]*contentdto.ContentResp, error)
	bulkDeleteArticles          func(ctx context.Context, projectID string, rawIDs []string) error
	bulkUpdateArticleCategory   func(ctx context.Context, projectID string, rawIDs []string, categoryID string) error
	bulkDeleteArticleCategories func(ctx context.Context, projectID string, rawIDs []string) error
	service                     *contentservice.Service

	collections core.CollectionSchemaProvider

	// 后台文章页面用：工程读口、内容模板、发布实例、页面读口、区块服务、内链定位与翻译槽位。
	projects         ArticleProjectPort
	tpl              contenttemplatecontract.ContentTemplateService
	publishInstances ArticleInstances

	pages       ArticlePagePort
	blocks      blockcontract.BlockService
	linkLocator presentationcontract.PublishedEntityLocator
	l10n        l10ncontract.EditReader

	// publishedEntities 是「本工程某类型的全部已发布实体」索引：列表页的发布态
	// 与 Tab 计数一次取全，不再逐行问一次发布实例。
	publishedEntities presentationcontract.PublishedEntityIndex

	// 编辑页只读取站点和投放事实。
	sites   projectcontract.SiteReader
	targets presentationcontract.PublishTargetReader
}

// ArticlePagePorts 是文章后台页面所需的读口；只在装配页面路由时传。
type ArticlePagePorts struct {
	Projects         ArticleProjectPort
	Templates        contenttemplatecontract.ContentTemplateService
	PublishInstances ArticleInstances

	Pages             ArticlePagePort
	Blocks            blockcontract.BlockService
	LinkLocator       presentationcontract.PublishedEntityLocator
	L10n              l10ncontract.EditReader
	PublishedEntities presentationcontract.PublishedEntityIndex
	Sites             projectcontract.SiteReader
	Targets           presentationcontract.PublishTargetReader
}

// NewHandle 构造内容 Handle：集合 schema 提供方是构造型依赖（collections 接口要用它出选项）。
func NewHandle(svc *contentservice.Service, collections core.CollectionSchemaProvider,
	pages ...ArticlePagePorts) *Handle {
	h := &Handle{
		delete:                      svc.Delete,
		articlePublishInputs:        svc.ArticlePublishInputs,
		bulkDeleteArticles:          svc.BulkDeleteArticles,
		bulkUpdateArticleCategory:   svc.BulkUpdateArticleCategory,
		bulkDeleteArticleCategories: svc.BulkDeleteArticleCategories,
		editor:                      svc,
		listing:                     svc,
		service:                     svc,
		collections:                 collections,
	}
	if len(pages) > 0 {
		d := pages[0]
		h.projects, h.tpl, h.publishInstances = d.Projects, d.Templates, d.PublishInstances
		h.pages, h.blocks, h.linkLocator, h.l10n = d.Pages, d.Blocks, d.LinkLocator, d.L10n
		h.publishedEntities = d.PublishedEntities
		h.sites, h.targets = d.Sites, d.Targets

	}
	return h
}

func (h *Handle) Create(c *web.Ctx) (any, error) {
	req, err := binding.JSON[contentdto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.Create(c.Context(), req)
}

func (h *Handle) Update(c *web.Ctx) (any, error) {
	req, err := binding.JSON[contentdto.UpdateReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.Update(c.Context(), req)
}

// Get / List 是 GET 读端点：参数在查询串上。Form 只读 body，
// 用在 GET 上只会得到零值（带 required 的直接 400、列表静默返回空集）。
func (h *Handle) Get(c *web.Ctx) (any, error) {
	req, err := binding.Query[contentdto.GetReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.Get(c.Context(), req)
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[contentdto.ListReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.List(c.Context(), req)
}

func (h *Handle) Collections(c *web.Ctx) (any, error) {
	if h.collections != nil {
		items, err := h.collections.CollectionSchemas(c.Context())
		if err != nil {
			return nil, err
		}
		return contentdto.CollectionSchemasResp{Collections: collectionSchemasForJSON(c, items)}, nil
	}
	provider := h.service
	if provider == nil {
		return nil, contentenums.Err(contentenums.ErrCollectionUnsupported)
	}
	items, err := provider.CollectionSchemas(c.Context())
	if err != nil {
		return nil, err
	}
	return contentdto.CollectionSchemasResp{Collections: collectionSchemasForJSON(c, items)}, nil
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

func (h *Handle) Delete(c *web.Ctx) (any, error) {
	req, err := binding.Form[contentdto.DeleteReq](c)
	if err != nil {
		return nil, err
	}
	return nil, h.service.Delete(c.Context(), req)
}
