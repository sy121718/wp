package producthttp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	productdto "go_wp/internal/module/product/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/response"
	"go_wp/pkg/utils/export"
	"go_wp/pkg/web"
)

const productExportPageSize = 200

type productExportRow struct {
	Item       *productdto.ProductResp
	Categories string
	Brand      string
	Tags       string
	Images     []string
	MainImage  string
}

func productExportColumns() []export.Column[productExportRow] {
	return []export.Column[productExportRow]{
		{Key: "id", Label: "ID", Extract: func(r productExportRow) any { return r.Item.ID }},
		{Key: "name", Label: "商品名称", Extract: func(r productExportRow) any { return r.Item.Name }},
		{Key: "slug", Label: "路径", Extract: func(r productExportRow) any { return r.Item.Slug }},
		{Key: "status", Label: "状态", Extract: func(r productExportRow) any { return r.Item.Status }},
		{Key: "productType", Label: "类型", Extract: func(r productExportRow) any { return r.Item.ProductType }},
		{Key: "variantCount", Label: "变体数", Extract: func(r productExportRow) any { return r.Item.VariantCount }},
		{Key: "availableTotal", Label: "合计可售", Extract: func(r productExportRow) any { return r.Item.AvailableTotal }},
		{Key: "priceMin", Label: "最低价", Extract: func(r productExportRow) any { return r.Item.PriceMin }},
		{Key: "priceMax", Label: "最高价", Extract: func(r productExportRow) any { return r.Item.PriceMax }},
		{Key: "stockTotal", Label: "库存总数", Extract: func(r productExportRow) any { return r.Item.StockTotal }},
		{Key: "stockState", Label: "库存状态", Extract: func(r productExportRow) any { return r.Item.StockState }},
		{Key: "categories", Label: "分类", Extract: func(r productExportRow) any { return r.Categories }},
		{Key: "brand", Label: "品牌", Extract: func(r productExportRow) any { return r.Brand }},
		{Key: "tags", Label: "标签", Extract: func(r productExportRow) any { return r.Tags }},
		{Key: "rating", Label: "评分", Extract: func(r productExportRow) any {
			if r.Item.Rating != nil && r.Item.Rating.HasRating {
				return r.Item.Rating.Rating
			}
			return ""
		}},
		{Key: "ratingCount", Label: "评分数", Extract: func(r productExportRow) any {
			if r.Item.Rating != nil {
				return r.Item.Rating.RatingCount
			}
			return 0
		}},
		{Key: "pageViews", Label: "浏览（30 天）", Extract: func(r productExportRow) any { return r.Item.PageViews }},
		{Key: "mainImage", Label: "主图链接", Extract: func(r productExportRow) any { return r.MainImage }},
		{Key: "images", Label: "全部图片链接", Extract: func(r productExportRow) any { return r.Images }},
		{Key: "updatedAt", Label: "更新时间", Extract: func(r productExportRow) any { return r.Item.UpdatedAt.String() }},
	}
}

func requestOrigin(r *http.Request) string {
	if r == nil || strings.TrimSpace(r.Host) == "" {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func absImageURL(origin, raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || origin == "" {
		return u
	}
	if !strings.HasPrefix(u, "/") {
		u = "/" + u
	}
	return origin + u
}

// ProductsExport 按当前筛选条件或勾选 ID 导出商品列表（xlsx / json）。
func (h *ProductHandle) ProductsExport(c *web.Ctx) (web.Result, error) {
	req, err := binding.Query[productdto.ProductListPageReq](c)
	if err != nil {
		return nil, err
	}
	format, cols, projectID, rows, err := h.prepareProductsExport(c.Request().Context(), c.Request().URL.Query(), requestOrigin(c.Request()), req)
	if err != nil {
		return nil, err
	}
	if err := writeProductsExport(c.Writer(), projectID, format, cols, rows); err != nil {
		return nil, err
	}
	return nil, response.ErrHandled
}

func (h *ProductHandle) prepareProductsExport(ctx context.Context, qs url.Values, origin string, req *productdto.ProductListPageReq) (string, []export.Column[productExportRow], string, []productExportRow, error) {
	format, err := export.ParseFormat(qs.Get("format"))
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	cols, err := export.ResolveColumns(productExportColumns(), qs["fields"])
	if err != nil {
		return "", nil, "", nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	scope, err := h.svc.ResolveCatalogScope(ctx, req.ProjectID)
	if err != nil {
		return "", nil, "", nil, err
	}
	catMap, brandMap, tagMap, err := h.loadProductTaxonomyMaps(ctx, scope.ProjectID)
	if err != nil {
		return "", nil, "", nil, err
	}
	rows, err := h.collectProductExportRows(ctx, scope.ProjectID, req, cleanQueryIDs(qs["ids"]), origin, catMap, brandMap, tagMap)
	return format, cols, scope.ProjectID, rows, err
}

func (h *ProductHandle) loadProductTaxonomyMaps(ctx context.Context, projectID string) (map[string]string, map[string]string, map[string]string, error) {
	categories, err := h.svc.CategoryNodes(ctx, projectID)
	if err != nil {
		return nil, nil, nil, err
	}
	brands, err := h.svc.CatalogBrands(ctx, projectID)
	if err != nil {
		return nil, nil, nil, err
	}
	tags, err := h.svc.CatalogTags(ctx, projectID)
	if err != nil {
		return nil, nil, nil, err
	}
	catMap := make(map[string]string, len(categories))
	for _, cat := range categories {
		if cat != nil {
			catMap[cat.ID] = cat.Name
		}
	}
	brandMap := make(map[string]string, len(brands))
	for _, b := range brands {
		if b != nil {
			brandMap[b.ID] = b.Name
		}
	}
	tagMap := make(map[string]string, len(tags))
	for _, tg := range tags {
		if tg != nil {
			tagMap[tg.ID] = tg.Name
		}
	}
	return catMap, brandMap, tagMap, nil
}

func (h *ProductHandle) collectProductExportRows(
	ctx context.Context, projectID string, req *productdto.ProductListPageReq, selectedIDs []string,
	origin string, catMap, brandMap, tagMap map[string]string,
) ([]productExportRow, error) {
	rows := make([]productExportRow, 0)
	for page := 1; ; page++ {
		res, err := h.svc.QueryProducts(ctx, &productdto.ListReq{
			ProjectID: projectID, Keyword: req.Keyword, Statuses: req.Statuses,
			CategoryIDs: req.CategoryIDs, BrandIDs: req.BrandIDs, TagIDs: req.TagIDs,
			AttrKey: req.AttrKey, AttrValue: req.AttrValue, IDs: selectedIDs,
			Page: page, Size: productExportPageSize,
		})
		if err != nil {
			return nil, err
		}
		if res == nil || len(res.Items) == 0 {
			break
		}
		for _, item := range res.Items {
			if item == nil {
				continue
			}
			rows = append(rows, buildProductExportRow(item, origin, catMap, brandMap, tagMap))
			if len(rows) > export.MaxRows {
				return nil, facing.WithStatus(export.ErrTooManyRows, http.StatusBadRequest)
			}
		}
		if int64(page*productExportPageSize) >= res.Total || len(res.Items) < productExportPageSize {
			break
		}
	}
	return rows, nil
}

func buildProductExportRow(item *productdto.ProductResp, origin string, catMap, brandMap, tagMap map[string]string) productExportRow {
	cats := make([]string, 0, len(item.CategoryIDs))
	for _, id := range item.CategoryIDs {
		if name := catMap[id]; name != "" {
			cats = append(cats, name)
		}
	}
	tgs := make([]string, 0, len(item.TagIDs))
	for _, id := range item.TagIDs {
		if name := tagMap[id]; name != "" {
			tgs = append(tgs, name)
		}
	}
	imgs := make([]string, 0, len(item.Images))
	for _, img := range item.Images {
		if full := absImageURL(origin, img); full != "" {
			imgs = append(imgs, full)
		}
	}
	mainImg := absImageURL(origin, item.DefaultImage)
	if mainImg == "" && len(imgs) > 0 {
		mainImg = imgs[0]
	}
	return productExportRow{
		Item: item, Categories: strings.Join(cats, ", "), Brand: brandMap[item.BrandID],
		Tags: strings.Join(tgs, ", "), Images: imgs, MainImage: mainImg,
	}
}

func writeProductsExport(w http.ResponseWriter, projectID, format string, cols []export.Column[productExportRow], rows []productExportRow) error {
	export.SetDownloadHeaders(w, fmt.Sprintf("products-%s", projectID[:min(8, len(projectID))]), format)
	if format == export.FormatJSON {
		return export.WriteJSON(w, cols, rows)
	}
	return export.WriteXLSX(w, "商品", cols, rows)
}

func cleanQueryIDs(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, entry := range raw {
		for _, part := range strings.Split(entry, ",") {
			id := strings.TrimSpace(part)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
