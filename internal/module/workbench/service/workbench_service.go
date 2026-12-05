package service

import (
	"context"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	contentcontract "go_wp/internal/module/content/contract"
	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	l10ncontract "go_wp/internal/module/l10n/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	pagecontract "go_wp/internal/module/page/contract"
	productcontract "go_wp/internal/module/product/contract"
	projectcontract "go_wp/internal/module/project/contract"
	workbenchdto "go_wp/internal/module/workbench/dto"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/utils"
)

type Translate func(key string) string

type NavigationPickerPort interface {
	List(ctx context.Context, req *navigationdto.ListReq) (list []*navigationdto.NavigationResp, err error)
	Create(ctx context.Context, req *navigationdto.CreateReq) (res *navigationdto.NavigationResp, err error)
}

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
	blocks           blockcontract.BlockService
	contentTemplates contenttemplatecontract.ContentTemplateService
	products         productcontract.ProductDataSource
	searchProducts   productcontract.SearchPort
	navigations      NavigationPickerPort
	articles         contentcontract.ArticleOptionPort
}

// WorkbenchLinkDeps 是工作台的晚接依赖：导航选择器、文章选项与商品搜索读口。
type WorkbenchLinkDeps struct {
	Navigation NavigationPickerPort
	// L10n 是翻译槽位读口：切到非主语言时检查器与编辑页只解锁可本地化字段。
	L10n l10ncontract.SlotReader
	// Articles 是检查器文章选择器的读口（content 模块交出的能力）。
	Articles      contentcontract.ArticleOptionPort
	ProductSearch productcontract.SearchPort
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
	if d.ProductSearch != nil {
		s.searchProducts = d.ProductSearch
	}
}

// New 组合工作台的读取与渲染依赖：全部为别的模块交出的成品能力，
// 本模块没有自己的表，因此不接数据库句柄。
func New(pages PagePreviewPort, projects projectcontract.ProjectReader,
	blocks blockcontract.BlockService, contentTemplates contenttemplatecontract.ContentTemplateService,
	products productcontract.ProductDataSource) *Service {
	return &Service{
		pages: pages, projects: projects, blocks: blocks,
		contentTemplates: contentTemplates, products: products,
	}
}

func (s *Service) NavigationPicker() NavigationPickerPort {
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

// ProductsReady 表示商品搜索读口或集合数据源已接好。
func (s *Service) ProductsReady() bool {
	return s != nil && (s.searchProducts != nil || s.products != nil)
}

// ProductSearchItems 按关键词或显式 IDs 返回商品搜索条目，供检查器动态绑定与预览切换器使用。
func (s *Service) ProductSearchItems(ctx context.Context, projectID, keyword string, ids []string,
	limit int) ([]workbenchdto.ProductSearchItem, error) {
	if !s.ProductsReady() {
		return nil, nil
	}
	pid := strings.TrimSpace(projectID)
	if pid != "" {
		ctx = core.WithBuildProjectID(ctx, pid)
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if len(ids) > 0 && s.products != nil {
		rows, err := s.products.ResolveCollection(ctx, "product", map[string]string{
			"ids": strings.Join(ids, ","),
		})
		if err != nil {
			return nil, err
		}
		items := make([]workbenchdto.ProductSearchItem, 0, len(rows))
		for _, row := range rows {
			items = append(items, workbenchdto.ProductSearchItem{
				ID:           strVal(row["id"]),
				Name:         strVal(row["name"]),
				Slug:         strVal(row["slug"]),
				DefaultImage: strVal(row["defaultImage"]),
			})
		}
		return items, nil
	}
	if s.searchProducts != nil && pid != "" {
		hits, err := s.searchProducts.SearchPublishedProducts(ctx, pid, strings.TrimSpace(keyword), limit)
		if err != nil {
			return nil, err
		}
		items := make([]workbenchdto.ProductSearchItem, 0, len(hits))
		for _, h := range hits {
			if h == nil {
				continue
			}
			items = append(items, workbenchdto.ProductSearchItem{
				ID:           h.ID,
				Name:         h.Name,
				Slug:         h.Slug,
				DefaultImage: h.DefaultImage,
			})
		}
		return items, nil
	}
	if s.products != nil && pid != "" {
		var rows []map[string]any
		if pager, ok := s.products.(core.CollectionPager); ok {
			page, err := pager.ResolveCollectionPage(ctx, "product", core.CollectionQuery{Limit: limit})
			if err != nil {
				return nil, err
			}
			rows = page.Items
		} else {
			all, err := s.products.ResolveCollection(ctx, "product", nil)
			if err != nil {
				return nil, err
			}
			if len(all) > limit {
				all = all[:limit]
			}
			rows = all
		}
		items := make([]workbenchdto.ProductSearchItem, 0, len(rows))
		for _, row := range rows {
			items = append(items, workbenchdto.ProductSearchItem{
				ID:           strVal(row["id"]),
				Name:         strVal(row["name"]),
				Slug:         strVal(row["slug"]),
				DefaultImage: strVal(row["defaultImage"]),
			})
		}
		return items, nil
	}
	return []workbenchdto.ProductSearchItem{}, nil
}

func strVal(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
