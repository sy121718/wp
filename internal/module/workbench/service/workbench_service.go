package service

import (
	"context"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	pagecontract "go_wp/internal/module/page/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/utils"
)

// PagePreviewPort 是工作台编辑器所需的最小页面端口。
type PagePreviewPort interface {
	CompilePreview(ctx context.Context, docJSON []byte, projectID, currentPath, lang string, canvasFrames bool) (html []byte, err error)
	Detail(ctx context.Context, req *pagecontract.DetailReq) (res *pagecontract.PageResp, err error)
	ProjectOfPage(ctx context.Context, pageID string) (projectID string, err error)
}

type Service struct {
	slots            l10ncontract.SlotReader
	pages            PagePreviewPort
	projects         projectcontract.ProjectReader
	sites            projectcontract.SiteReader
	blocks           blockcontract.BlockService
	contentTemplates contenttemplatecontract.ContentTemplateService
	products         productcontract.ProductDataSource
	navigations      navigationcontract.Picker
	articles         contentcontract.ArticleOptionPort
}

// WorkbenchLinkDeps 是工作台的晚接依赖：导航选择器与文章选项读口。
type WorkbenchLinkDeps struct {
	Navigation navigationcontract.Picker
	// L10n 是翻译槽位读口：切到非主语言时检查器与编辑页只解锁可本地化字段。
	L10n l10ncontract.SlotReader
	// Articles 是检查器文章选择器的读口（content 模块交出的能力）。
	Articles contentcontract.ArticleOptionPort
}

// Link 接齐工作台的晚接端口；nil 字段不会覆盖已接好的端口。
func (s *Service) Link(d WorkbenchLinkDeps) {
	if s == nil {
		return
	}
	if d.Navigation != nil {
		s.navigations = d.Navigation
	}
	if d.L10n != nil {
		s.slots = d.L10n
	}
	if d.Articles != nil {
		s.articles = d.Articles
	}
}

// New 组合工作台的读取与渲染依赖：全部为别的模块交出的成品能力，
// 本模块没有自己的表，因此不接数据库句柄。
func New(pages PagePreviewPort, projects projectcontract.ProjectReader,
	blocks blockcontract.BlockService, contentTemplates contenttemplatecontract.ContentTemplateService,
	products productcontract.ProductDataSource, sites projectcontract.SiteReader) *Service {
	return &Service{
		pages: pages, projects: projects, sites: sites, blocks: blocks,
		contentTemplates: contentTemplates, products: products,
	}
}

func (s *Service) NavigationPicker() navigationcontract.Picker {
	if s == nil {
		return nil
	}
	return s.navigations
}

func (s *Service) ContentTemplatesReady() bool {
	return s != nil && s.contentTemplates != nil
}

// ArticlesReady 表示文章选择器的读口已接好；未接时调用方给 503，不静默回空列表。
func (s *Service) ArticlesReady() bool {
	return s != nil && s.articles != nil
}

// ArticleOptions 供检查器文章选择器查文章（关键词搜索或按 id 回填）。
func (s *Service) ArticleOptions(ctx context.Context, projectID, keyword string, ids []string,
	limit int) (options []*contentcontract.ArticleOption, err error) {
	if !s.ArticlesReady() {
		return nil, nil
	}
	return s.articles.ArticleOptions(ctx, projectID, keyword, ids, limit)
}

// ArticleSearchItems 交检查器文章搜索要的响应事实：把内容侧选项映射成选择器条目。
// 顺序原样保留（最近更新在前），nil 选项在此跳过，控制器不再逐条搬字段。
func (s *Service) ArticleSearchItems(ctx context.Context, projectID, keyword string, ids []string,
	limit int) ([]workbenchdto.ArticleSearchItem, error) {
	options, err := s.ArticleOptions(ctx, projectID, keyword, ids, limit)
	if err != nil {
		return nil, err
	}
	items := make([]workbenchdto.ArticleSearchItem, 0, len(options))
	for _, option := range options {
		if option == nil {
			continue
		}
		items = append(items, workbenchdto.ArticleSearchItem{
			ID: option.ID, Title: option.Title, Slug: option.Slug,
			UpdatedAt: utils.NewJSONTime(option.UpdatedAt),
		})
	}
	return items, nil
}

// ProductsReady 表示商品集合数据源或搜索读口已接好。
func (s *Service) ProductsReady() bool {
	return s != nil && s.products != nil
}

// ProductSearchItems 按关键词或显式 IDs 返回商品搜索条目，供检查器动态绑定与预览切换器使用。
func (s *Service) ProductSearchItems(ctx context.Context, projectID, keyword string, ids []string,
	limit int) ([]workbenchdto.ProductSearchItem, error) {
	if !s.ProductsReady() {
		return nil, nil
	}
	pid := strings.TrimSpace(projectID)
	if pid == "" || (core.BuildProjectID(ctx) != "" && core.BuildProjectID(ctx) != pid) {
		return []workbenchdto.ProductSearchItem{}, nil
	}
	ctx = core.WithBuildProjectID(ctx, pid)
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, productcontract.MaxPickedProducts)
	if kw := strings.TrimSpace(keyword); kw != "" && len(ids) == 0 {
		search, ok := s.products.(productcontract.SearchPort)
		if !ok {
			return []workbenchdto.ProductSearchItem{}, nil
		}
		hits, err := search.SearchPublishedProducts(ctx, pid, kw, limit)
		if err != nil {
			return nil, err
		}
		items := make([]workbenchdto.ProductSearchItem, 0, len(hits))
		for _, hit := range hits {
			if hit != nil {
				items = append(items, workbenchdto.ProductSearchItem{
					ID: hit.ID, Name: hit.Name, SKU: hit.SKU,
					Slug: hit.Slug, DefaultImage: hit.DefaultImage,
				})
			}
		}
		return s.completePickerSKUs(ctx, pid, items)
	}
	filter := map[string]string{productcontract.CollectionFilterStatus: "published"}
	if len(ids) > 0 {
		// 回填显式选择不受关键词搜索的默认页大小限制。
		filter[productcontract.CollectionFilterIDs] = strings.Join(ids, ",")
		limit = min(len(ids), productcontract.MaxPickedProducts)
	}
	var rows []map[string]any
	if pager, ok := s.products.(core.CollectionPager); ok {
		page, err := pager.ResolveCollectionPage(ctx, productcontract.CollectionSourceProduct, core.CollectionQuery{Filter: filter, Limit: limit})
		if err != nil {
			return nil, err
		}
		rows = page.Items
	} else {
		all, err := s.products.ResolveCollection(ctx, productcontract.CollectionSourceProduct, filter)
		if err != nil {
			return nil, err
		}
		rows = all[:min(len(all), limit)]
	}
	items := make([]workbenchdto.ProductSearchItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, workbenchdto.ProductSearchItem{
			ID: strVal(row["id"]), Name: strVal(row["name"]),
			Slug: strVal(row["slug"]), DefaultImage: strVal(row["defaultImage"]),
		})
	}
	return s.completePickerSKUs(ctx, pid, items)
}

// 公开集合的 sku 代表首个规格。选品器优先展示商品本身的编码，
// 仅对尚缺编码的本页商品批量取基础事实，不把商品内部编码添加到公开集合。
func (s *Service) completePickerSKUs(ctx context.Context, projectID string, items []workbenchdto.ProductSearchItem) ([]workbenchdto.ProductSearchItem, error) {
	reader, ok := s.products.(productcontract.BasicProductReader)
	if !ok {
		return items, nil
	}
	var ids []string
	for _, item := range items {
		if item.SKU == "" && item.ID != "" {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return items, nil
	}
	products, err := reader.ByIDs(ctx, projectID, ids)
	if err != nil {
		return nil, err
	}
	for i, item := range items {
		p := products[item.ID]
		if p == nil || p.ProjectID != projectID || p.Status != "published" {
			continue
		}
		sku := strings.TrimSpace(p.SKUCode)
		// 基础读口与集合都按 sort 排序，但同序时的次级排序不同。
		// 仅当首个规格已启用且优先级唯一时才回填，不能把任意命中规格误认为商品编码。
		v := p.Variants
		if sku == "" && len(v) > 0 && v[0].Enabled && (len(v) == 1 || v[0].Sort != v[1].Sort) {
			sku = strings.TrimSpace(v[0].SKUCode)
		}
		items[i].SKU = sku
	}
	return items, nil
}

func strVal(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
