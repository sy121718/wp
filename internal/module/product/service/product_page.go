package productservice

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	contenttemplatecontract "go_wp/internal/module/contenttemplate/contract"
	inventorycontract "go_wp/internal/module/inventory/contract"
	mailcontract "go_wp/internal/module/mail/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	productmodel "go_wp/internal/module/product/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/seo"
	"go_wp/pkg/utils"
	"gorm.io/gorm"
)

const warehouseSKUOptionSize = 100

var _ mailcontract.ProductCardPort = (*Service)(nil)

type warehouseCatalogPort interface {
	ListWarehouses(ctx context.Context, req *inventorycontract.ListWarehouseReq) ([]*inventorycontract.WarehouseResp, error)
	ListWarehouseSKUsByProject(ctx context.Context, projectID string, limitPerWarehouse int) (map[string][]*inventorycontract.WarehouseSKUResp, error)
}

func (s *Service) CatalogWarehouses(ctx context.Context, projectID string) ([]productdto.WarehouseOptionResp, error) {
	out := []productdto.WarehouseOptionResp{}
	wh, ok := s.invSvc.(warehouseCatalogPort)
	if !ok || wh == nil || strings.TrimSpace(projectID) == "" {
		return out, nil
	}
	rows, err := wh.ListWarehouses(ctx, &inventorycontract.ListWarehouseReq{ProjectID: projectID})
	if err != nil {
		return nil, err
	}
	for _, w := range rows {
		if w == nil {
			continue
		}
		out = append(out, productdto.WarehouseOptionResp{
			ID: w.ID, Code: w.Code, Name: w.Name, IsDefault: w.IsDefault,
		})
	}
	return out, nil
}

func (s *Service) CatalogWarehouseSKUs(ctx context.Context, projectID string, warehouses []productdto.WarehouseOptionResp) ([]productdto.WarehouseSKUGroupResp, error) {
	out := []productdto.WarehouseSKUGroupResp{}
	wh, ok := s.invSvc.(warehouseCatalogPort)
	if !ok || wh == nil || strings.TrimSpace(projectID) == "" || len(warehouses) == 0 {
		return out, nil
	}
	byWarehouse, err := wh.ListWarehouseSKUsByProject(ctx, projectID, warehouseSKUOptionSize)
	if err != nil {
		return nil, err
	}
	for _, w := range warehouses {
		if strings.TrimSpace(w.ID) == "" {
			continue
		}
		rows := byWarehouse[w.ID]
		if len(rows) == 0 {
			continue
		}
		items := make([]productdto.WarehouseSKUItemResp, 0, len(rows))
		warehouseCode := ""
		for _, r := range rows {
			code := StripWarehousePrefix(r.SKUCode, r.WarehouseCode)
			if warehouseCode == "" {
				warehouseCode = r.WarehouseCode
			}
			items = append(items, productdto.WarehouseSKUItemResp{
				SKUCode: code, ExternalSKU: r.ExternalSKU,
				StockID: r.ID, Name: r.Name, ImageURL: r.ImageURL,
				Quantity: r.Quantity, TrackQuantity: r.TrackQuantity,
			})
		}
		out = append(out, productdto.WarehouseSKUGroupResp{
			WarehouseID:   w.ID,
			WarehouseCode: warehouseCode,
			WarehouseName: w.Name,
			IsDefault:     w.IsDefault,
			Items:         items,
		})
	}
	return out, nil
}

func (s *Service) CatalogEntityTemplates(ctx context.Context, projectID string) (*productdto.EntityTemplateCatalogResp, error) {
	result := &productdto.EntityTemplateCatalogResp{Items: []productdto.EntityTemplateOptionResp{}}
	if s.settingsTemplates == nil || strings.TrimSpace(projectID) == "" {
		return result, nil
	}
	result.Available = true
	rows, err := s.settingsTemplates.List(ctx, &contenttemplatecontract.ListReq{
		EntityType: productcontract.EntityTypeProduct, ProjectID: projectID,
	})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row == nil {
			continue
		}
		result.Items = append(result.Items, productdto.EntityTemplateOptionResp{ID: row.ID, Name: row.Name})
		if result.DefaultID == "" && row.IsDefault {
			result.DefaultID = row.ID
		}
	}
	return result, nil
}

func (s *Service) QueryDetailTemplatePanel(ctx context.Context, projectID, productID, siteID string) (productcontract.DetailTemplatePanelFacts, error) {
	out := productcontract.DetailTemplatePanelFacts{}
	if s.settingsTemplates == nil || s.presentations == nil || productID == "" {
		return out, nil
	}
	out.Available = true
	var err error
	out.Bound, err = boundDetailTemplate(ctx, s.presentations, projectID, productID, siteID)
	if err != nil {
		return out, err
	}
	if !out.Bound.Exists {
		return out, nil
	}
	if out.Bound.RenderMode == presentationcontract.RenderModeDocument && out.Bound.SourceTemplateVersionID != "" {
		tpl, rerr := s.settingsTemplates.ResolveTemplateScoped(ctx, projectID, productcontract.EntityTypeProduct)
		if status, ok := facing.StatusOf(rerr); ok && status == http.StatusNotFound {
			rerr = nil
		}
		if rerr != nil {
			return out, rerr
		}
		if tpl != nil {
			out.CurrentTemplateVersionID = tpl.VersionID
		}
	}
	if out.Bound.RenderMode == presentationcontract.RenderModeDocument {
		snaps, serr := s.presentations.ListSnapshots(ctx, &presentationcontract.ListSnapshotsReq{
			InstanceID: out.Bound.InstanceID, ProjectID: projectID, Limit: 8,
		})
		if serr != nil {
			return out, serr
		}
		out.Snapshots = make([]productcontract.DetailTemplateSnapshotFacts, 0, len(snaps))
		for _, snap := range snaps {
			if snap != nil {
				out.Snapshots = append(out.Snapshots, productcontract.DetailTemplateSnapshotFacts{
					ID: snap.ID, CreatedAt: snap.CreatedAt,
				})
			}
		}
	}
	count, cerr := s.presentations.CountByTemplate(ctx, &presentationcontract.CountByTemplateReq{
		TemplateID: out.Bound.TemplateID, ProjectID: projectID,
	})
	if cerr != nil {
		return out, cerr
	}
	if count != nil {
		out.HasAffectedTemplateCount = true
		out.AffectedTemplateCount = count.TemplateMode
	}
	return out, nil
}

// ProductEditPageResp 读取编辑页首屏事实。库存目录由变体抽屉按需加载。
func (s *Service) ProductEditPageResp(ctx context.Context, projectID, productID string, checkStock bool) (*productdto.EditPageResp, error) {
	product, err := s.Get(ctx, &productdto.GetReq{ProjectID: projectID, ID: productID})
	if err != nil {
		return nil, err
	}
	MarkBelowCostVariants(s.BelowCostWarning(ctx, projectID, product.Variants), product)
	facts := &productdto.EditPageResp{Product: product}
	if checkStock {
		facts.ActiveSKUCodes = s.activeVariantSKUs(ctx, product)
	}
	if facts.Categories, err = s.CategoryNodes(ctx, projectID); err != nil {
		return nil, err
	}
	if facts.Brands, err = s.CatalogBrands(ctx, projectID); err != nil {
		return nil, err
	}
	if facts.Tags, err = s.CatalogTags(ctx, projectID); err != nil {
		return nil, err
	}
	if facts.Attributes, err = s.CatalogAttributes(ctx, projectID); err != nil {
		return nil, err
	}
	if product.ProductType == "bundle" && s.purchaseReads(projectID, "").Bundles {
		if facts.BundleItems, err = s.BundleItems(ctx, projectID, product.ID); err != nil {
			return nil, err
		}
		candidates, err := s.BundleCandidates(ctx, projectID, product.ID)
		if err != nil {
			return nil, err
		}
		facts.BundleRows = mergeBundleRows(candidates, facts.BundleItems)
		facts.BundleLayout = s.bundleLayoutOf(ctx, projectID, product)
		var cfg struct {
			Pricing      string `json:"pricing"`
			Discount     int    `json:"discount_pct"`
			Minimum      int    `json:"min_total_qty"`
			Maximum      int    `json:"max_total_qty"`
			ShowThumb    bool   `json:"show_thumb"`
			ShowQuantity bool   `json:"show_qty"`
		}
		if len(product.BundleConfig) > 0 && json.Unmarshal(product.BundleConfig, &cfg) != nil {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
		facts.BundlePricing, facts.BundleDiscount, facts.BundleMinimum, facts.BundleMaximum = cfg.Pricing, cfg.Discount, cfg.Minimum, cfg.Maximum
		facts.BundleShowThumb, facts.BundleShowQuantity = cfg.ShowThumb, cfg.ShowQuantity
	}
	return facts, nil
}

// bundleLayoutOf 返回套装配置表单的展示样式初值：商品自身已存的 layout 优先，
// 否则取工程设置里的套装默认样式；都读不到时回空（界面回退 list）。
func (s *Service) bundleLayoutOf(ctx context.Context, projectID string, product *productdto.ProductResp) string {
	if product != nil && len(product.BundleConfig) > 0 {
		var cfg struct {
			Layout string `json:"layout"`
		}
		if err := json.Unmarshal(product.BundleConfig, &cfg); err == nil {
			switch layout := strings.TrimSpace(cfg.Layout); layout {
			case "list", "table", "grid":
				return layout
			}
		}
	}
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil || settings == nil {
		return ""
	}
	switch layout := strings.TrimSpace(settings.DefaultBundleLayout); layout {
	case "list", "table", "grid":
		return layout
	}
	return ""
}

// mergeBundleRows 把候选商品与现有明细合并成编辑表的行（已选行带出数量）。
func mergeBundleRows(cands []*productdto.BundleCandidateResp, items []*productdto.BundleItemResp) []*productdto.BundleRowResp {
	byProduct := map[string]*productdto.BundleItemResp{}
	for _, it := range items {
		byProduct[it.ItemProductID] = it
	}
	out := make([]*productdto.BundleRowResp, 0, len(cands))
	for _, c := range cands {
		row := &productdto.BundleRowResp{ProductID: c.ID, Name: c.Name, MinQty: 1, DefaultQty: 1}
		if cur, ok := byProduct[c.ID]; ok {
			row.Selected = true
			row.MinQty = cur.MinQty
			row.DefaultQty = cur.DefaultQty
			row.MaxQty = cur.MaxQty
			row.HasMaxQty = cur.HasMaxQty
		}
		out = append(out, row)
	}
	return out
}

func (s *Service) QueryProducts(ctx context.Context, req *productdto.ListReq) (*productdto.ProductListResp, error) {
	if req == nil {
		return nil, productenums.Err(productenums.ErrInvalidParam)
	}
	query := *req
	query.Keyword, query.Status = strings.TrimSpace(query.Keyword), strings.TrimSpace(query.Status)
	paging := pageArgs(&query)
	query.Page, query.Size = paging.Page, paging.Size
	result := &productdto.ProductListResp{Items: []*productdto.ProductResp{}, Page: query.Page, Size: query.Size}
	if query.ProjectID == "" {
		return result, nil
	}
	total, err := s.CountProducts(ctx, &query)
	if err != nil {
		return nil, err
	}
	result.Pagination = pagination.NewPage(total, query.Page, query.Size)
	query.Page = result.Pagination.Page
	result.Page, result.Total = query.Page, total
	result.Items, err = s.List(ctx, &query)
	if err != nil {
		return nil, err
	}
	if err := s.fillProductListFacts(ctx, query.ProjectID, result.Items); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) fillProductListFacts(ctx context.Context, projectID string, items []*productdto.ProductResp) error {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if item != nil && item.ID != "" {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	ratings, err := s.m.RatingSummariesByProducts(ctx, projectID, ids)
	if err != nil {
		return fmt.Errorf("读取商品评分汇总失败: %w", err)
	}
	for _, item := range items {
		if item == nil {
			continue
		}
		item.Rating = ratingRespOfAgg(ratings[item.ID])
	}
	if err := s.fillProductSkuFacts(ctx, projectID, ids, items); err != nil {
		return err
	}
	s.fillProductPageViews(ctx, projectID, items)
	return nil
}

func ratingRespOfAgg(agg productmodel.RatingAgg) *productdto.RatingResp {
	return &productdto.RatingResp{Rating: agg.Avg, RatingCount: agg.Count, HasRating: agg.Count > 0}
}

// fillProductSkuFacts 批量补列表页的「未配置 SKU」警示与合计可售。
func (s *Service) fillProductSkuFacts(ctx context.Context, projectID string, ids []string, items []*productdto.ProductResp) error {
	variants, err := s.m.ListVariantsByProductIDs(ctx, projectID, ids)
	if err != nil {
		return err
	}
	byProduct := map[string][]*productmodel.VariantEntity{}
	codes := make([]string, 0)
	seen := map[string]bool{}
	for _, v := range variants {
		if v == nil {
			continue
		}
		byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
		for _, l := range productmodel.DecodeSKULines(v.SKULines) {
			if !seen[strings.ToUpper(l.SKUCode)] {
				seen[strings.ToUpper(l.SKUCode)] = true
				codes = append(codes, l.SKUCode)
			}
		}
	}
	avail := map[string]int{}
	if s.invSvc != nil && len(codes) > 0 {
		if facts, ferr := s.invSvc.AvailableBySKU(ctx, projectID, codes); ferr == nil {
			for _, f := range facts {
				if f != nil {
					avail[strings.ToUpper(f.SKUCode)] = f.Available
				}
			}
		}
	}
	for _, item := range items {
		if item == nil {
			continue
		}
		total := 0
		vs := byProduct[item.ID]
		summaries := make([]*productdto.VariantResp, 0, len(vs))
		for _, v := range vs {
			lines := productmodel.DecodeSKULines(v.SKULines)
			if v.Enabled && len(lines) == 0 {
				item.SKUUnconfigured = true
			}
			whAvail := variantAvailable(lines, avail)
			vAvail := whAvail
			if v.StockLimit != nil && *v.StockLimit < vAvail {
				vAvail = *v.StockLimit
			}
			if v.Enabled {
				total += vAvail
			}
			vr := toVariantResp(v)
			vr.WarehouseAvailable = whAvail
			vr.Available = vAvail
			summaries = append(summaries, vr)
		}
		item.Variants = summaries
		item.AvailableTotal = total
	}
	return nil
}

// ProductInventoryTotals 交出概览页「商品与库存」KPI：在售数、总数、可售库存合计与缺货商品数。
// 总数与在售数由 SQL 聚合给出；库存与缺货按轻量投影 + 批量变体 + 单次 SKU 可售聚合计算（上限 2000 个商品）。
func (s *Service) ProductInventoryTotals(ctx context.Context, projectID string) (productcontract.ProductInventoryTotals, error) {
	out := productcontract.ProductInventoryTotals{}
	counts, err := s.m.CountByStatus(ctx, productmodel.ProductListFilter{ProjectID: projectID})
	if err != nil {
		return out, err
	}
	for status, n := range counts {
		out.Total += n
		if status == productenums.StatusPublished {
			out.Active += n
		}
	}
	const maxProducts = 2000
	rows, err := s.m.ListProductStatusIDs(ctx, projectID, maxProducts)
	if err != nil {
		return out, err
	}
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]string, 0, len(rows))
	published := make(map[string]bool, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.Status == productenums.StatusPublished {
			published[r.ID] = true
		}
	}
	variants, err := s.m.ListVariantsByProductIDs(ctx, projectID, ids)
	if err != nil {
		return out, err
	}
	byProduct := make(map[string][]*productmodel.VariantEntity, len(ids))
	codes := make([]string, 0)
	seen := make(map[string]bool)
	for _, v := range variants {
		if v == nil || !v.Enabled {
			continue
		}
		byProduct[v.ProductID] = append(byProduct[v.ProductID], v)
		for _, l := range productmodel.DecodeSKULines(v.SKULines) {
			upper := strings.ToUpper(l.SKUCode)
			if !seen[upper] {
				seen[upper] = true
				codes = append(codes, l.SKUCode)
			}
		}
	}
	avail := map[string]int{}
	if s.invSvc != nil && len(codes) > 0 {
		if facts, ferr := s.invSvc.AvailableBySKU(ctx, projectID, codes); ferr == nil {
			for _, f := range facts {
				if f != nil {
					avail[strings.ToUpper(f.SKUCode)] = f.Available
				}
			}
		}
	}
	for _, id := range ids {
		total := 0
		for _, v := range byProduct[id] {
			lines := productmodel.DecodeSKULines(v.SKULines)
			vAvail := variantAvailable(lines, avail)
			if v.StockLimit != nil && *v.StockLimit < vAvail {
				vAvail = *v.StockLimit
			}
			total += vAvail
		}
		out.StockTotal += int64(total)
		if published[id] && total <= 0 {
			out.OutOfStock++
		}
	}
	return out, nil
}

// NewProductBadge 交出「新品标」口径：按商品设置的新品标天数，
// 圈出上架（缺省创建时间）在 N 天内的在售商品；未启用（天数 0）时返回空集合。
func (s *Service) NewProductBadge(ctx context.Context, projectID string) (productcontract.ProductNewBadge, error) {
	out := productcontract.ProductNewBadge{IDs: map[string]bool{}}
	settings, err := s.GetProductSettings(ctx, projectID)
	if err != nil {
		return out, err
	}
	days := normalizeNewBadgeDays(settings.NewBadgeDays)
	if days <= 0 {
		return out, nil
	}
	out.Days = days
	since := time.Now().UTC().AddDate(0, 0, -days)
	ids, err := s.m.PublishedSinceIDs(ctx, projectID, since)
	if err != nil {
		return out, err
	}
	for _, id := range ids {
		out.IDs[id] = true
	}
	return out, nil
}

// ProductTagRefs 按商品 ID 回读标签（id + 名字；概览页标签维度用，一个商品可命中多个标签）。
// 分页读取商品 tag_ids，再按标签 ID 批量取名字，避免逐商品回查。
func (s *Service) ProductTagRefs(ctx context.Context, projectID string, productIDs []string) (map[string][]productcontract.ProductTagRef, error) {
	out := map[string][]productcontract.ProductTagRef{}
	ids := utils.MergeTrimmed("", productIDs)
	if len(ids) == 0 {
		return out, nil
	}
	tagIDs := map[string][]string{}
	seen := map[string]bool{}
	for start := 0; start < len(ids); start += maxPageSize {
		end := min(start+maxPageSize, len(ids))
		products, err := s.m.ListByIDs(ctx, ids[start:end], projectID)
		if err != nil {
			return out, err
		}
		for _, p := range products {
			if p == nil {
				continue
			}
			tags := utils.MergeTrimmed("", decodeStrings(p.TagIDs))
			if len(tags) == 0 {
				continue
			}
			tagIDs[p.ID] = tags
			for _, id := range tags {
				seen[id] = true
			}
		}
	}
	if len(seen) == 0 {
		return out, nil
	}
	names := map[string]string{}
	list := make([]string, 0, len(seen))
	for id := range seen {
		list = append(list, id)
	}
	tags, err := s.m.ListTagsByIDs(ctx, list, projectID)
	if err != nil {
		return out, err
	}
	for _, tag := range tags {
		if tag != nil {
			names[tag.ID] = tag.Name
		}
	}
	for productID, tagIDsOfProduct := range tagIDs {
		refs := make([]productcontract.ProductTagRef, 0, len(tagIDsOfProduct))
		for _, id := range tagIDsOfProduct {
			if name := names[id]; name != "" {
				refs = append(refs, productcontract.ProductTagRef{ID: id, Name: name})
			}
		}
		if len(refs) > 0 {
			out[productID] = refs
		}
	}
	return out, nil
}

// ProductCardFacts 按商品 ID 返回邮件商品卡片所需的只读事实（名称/默认价格/币种/图片/站点绝对链接）。
func (s *Service) ProductCardFacts(ctx context.Context, projectID, productID string) (mailcontract.ProductCardFacts, bool, error) {
	if s == nil || s.m == nil || strings.TrimSpace(projectID) == "" || strings.TrimSpace(productID) == "" {
		return mailcontract.ProductCardFacts{}, false, nil
	}
	e, err := s.m.Get(ctx, productID, projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return mailcontract.ProductCardFacts{}, false, nil
		}
		return mailcontract.ProductCardFacts{}, false, err
	}
	facts := mailcontract.ProductCardFacts{
		Title:    strings.TrimSpace(e.Name),
		ImageURL: strings.TrimSpace(e.DefaultImage),
	}
	if e.DefaultPrice != nil {
		facts.Price = *e.DefaultPrice
	}
	if slug := strings.TrimSpace(e.Slug); slug != "" {
		facts.URL = seo.SiteBaseURL() + "/p/" + slug
	}
	if s.fx != nil {
		if cur, cerr := s.fx.BaseCurrency(ctx, projectID); cerr == nil {
			facts.Currency = strings.TrimSpace(cur)
		}
	}
	return facts, true, nil
}

func (s *Service) ResolveCatalogScope(ctx context.Context, projectID string) (*productcontract.CatalogScope, error) {
	projects, err := s.project.List(ctx)
	if err != nil {
		return nil, err
	}
	if projects == nil {
		projects = []projectcontract.ProjectResp{}
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" && len(projects) > 0 {
		projectID = projects[0].ID
	}
	if projectID != "" {
		found := false
		for _, project := range projects {
			if project.ID == projectID {
				found = true
				break
			}
		}
		if !found {
			return nil, productenums.Err(productenums.ErrInvalidParam)
		}
	}
	reads := s.purchaseReads(projectID, "")
	return &productcontract.CatalogScope{PricingEnabled: reads.Pricing, BundleEnabled: reads.Bundles, Projects: projects, ProjectID: projectID}, nil
}

func (s *Service) CatalogBrands(ctx context.Context, projectID string) ([]*productdto.BrandResp, error) {
	if projectID == "" {
		return []*productdto.BrandResp{}, nil
	}
	return s.ListBrands(ctx, &productdto.ListBrandReq{ProjectID: projectID})
}

func (s *Service) CatalogTags(ctx context.Context, projectID string) ([]*productdto.TagResp, error) {
	if projectID == "" {
		return []*productdto.TagResp{}, nil
	}
	return s.ListTags(ctx, &productdto.ListTagReq{ProjectID: projectID})
}

func (s *Service) CatalogAttributes(ctx context.Context, projectID string) ([]*productdto.AttributeResp, error) {
	if projectID == "" {
		return []*productdto.AttributeResp{}, nil
	}
	rows, err := s.m.ListAttributesByProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	list := make([]*productdto.AttributeResp, 0, len(rows))
	for _, r := range rows {
		list = append(list, toAttributeResp(r))
	}
	return list, nil
}

// MarkBelowCostVariants 把低于成本的 SKU 命中事实写回变体对象，供模板显示提示。
func MarkBelowCostVariants(hits []string, product *productdto.ProductResp) {
	if product == nil || len(hits) == 0 {
		return
	}
	hit := make(map[string]bool, len(hits))
	for _, code := range hits {
		hit[code] = true
	}
	for _, v := range product.Variants {
		if v != nil && hit[v.SKUCode] {
			v.BelowCost = true
		}
	}
}

// CatalogQuery 沿用列表筛选条件，保留我的商品中空 ID 集合的限制。
func CatalogQuery(projectID string, req *productdto.ProductListPageReq, ids []string) *productdto.ListReq {
	return &productdto.ListReq{ProjectID: projectID, Sort: req.Sort, Keyword: req.Keyword, Statuses: req.Statuses,
		CategoryIDs: req.CategoryIDs, BrandIDs: req.BrandIDs, TagIDs: req.TagIDs,
		AttrKey: req.AttrKey, AttrValue: req.AttrValue, Page: req.Page, Size: 20, IDs: ids}
}

type CatalogListing struct {
	Items                    []CatalogItem
	Pagination               pagination.Page
	HasAttrFilter, HasFilter bool
}

type CatalogItem struct {
	NextStatus string
	*productdto.ProductResp
	CategoryName, BrandName string
	AdditionalCategories    int
	TagNames                []string
	Warehouses              []CatalogStock
}

type CatalogStock struct {
	*productdto.WarehouseOptionResp
	State    string
	Quantity int
}

// MatchCatalog 按目录顺序匹配本页关联。主分类缺失时使用第一个有效分类。
func MatchCatalog(result *productdto.ProductListResp, q *productdto.ListReq, categories []*productdto.CategoryResp, brands []*productdto.BrandResp, tags []*productdto.TagResp, warehouses []productdto.WarehouseOptionResp) CatalogListing {
	attr := q.AttrKey != "" && q.AttrValue != ""
	out := CatalogListing{Pagination: result.Pagination, Items: make([]CatalogItem, 0, len(result.Items)), HasAttrFilter: attr,
		HasFilter: attr || q.Keyword != "" || len(q.Statuses)+len(q.CategoryIDs)+len(q.BrandIDs)+len(q.TagIDs) > 0}
	catOrder := make(map[string]int, len(categories))
	for i, c := range categories {
		if c != nil {
			catOrder[c.ID] = i
		}
	}
	brandNames := make(map[string]string, len(brands))
	for _, b := range brands {
		if b != nil {
			brandNames[b.ID] = b.Name
		}
	}
	tagOrder := make(map[string]int, len(tags))
	for i, t := range tags {
		if t != nil {
			tagOrder[t.ID] = i
		}
	}
	for _, p := range result.Items {
		if p == nil {
			continue
		}
		item := CatalogItem{ProductResp: p, BrandName: brandNames[p.BrandID]}
		switch p.Status {
		case productenums.StatusPublished:
			item.NextStatus = productenums.StatusArchived
		case productenums.StatusDraft, productenums.StatusArchived:
			item.NextStatus = productenums.StatusPublished
		}
		first := len(categories)
		for _, id := range p.CategoryIDs {
			i, ok := catOrder[id]
			if !ok {
				continue
			}
			if first < len(categories) {
				item.AdditionalCategories++
			}
			if i < first {
				first = i
			}
			if id == p.PrimaryCategoryID {
				item.CategoryName = categories[i].Name
			}
		}
		if item.CategoryName == "" && first < len(categories) {
			item.CategoryName = categories[first].Name
		}
		if !p.StockUnknown {
			stocks := make(map[string]*productdto.ProductWarehouseStockResp, len(p.StockWarehouses))
			for _, stock := range p.StockWarehouses {
				if stock != nil {
					stocks[stock.WarehouseID] = stock
				}
			}
			item.Warehouses = make([]CatalogStock, len(warehouses))
			for i, w := range warehouses {
				row := CatalogStock{WarehouseOptionResp: &warehouses[i], State: productenums.StockStateNone}
				if stock := stocks[w.ID]; stock != nil {
					row.State, row.Quantity = stock.State, stock.Quantity
				}
				item.Warehouses[i] = row
			}
		}
		order := make([]int, 0, len(p.TagIDs))
		for _, id := range p.TagIDs {
			if i, ok := tagOrder[id]; ok {
				order = append(order, i)
			}
		}
		sort.Ints(order)
		for _, i := range order {
			item.TagNames = append(item.TagNames, tags[i].Name)
		}
		out.Items = append(out.Items, item)
	}
	return out
}

type ProductDetailFacts struct {
	BoundName, DefaultName string
	ManualTags, RuleTags   []*productdto.TagResp
}

// MatchProductDetail 按绑定和类型默认模板分别匹配名称，保留同类标签的原顺序。
func MatchProductDetail(product *productdto.ProductResp, boundID, defaultID string, candidates []productcontract.DetailTemplateCandidateView) ProductDetailFacts {
	var out ProductDetailFacts
	for _, t := range candidates {
		if t.ID == boundID {
			out.BoundName = t.Name
		}
		if t.ID == defaultID {
			out.DefaultName = t.Name
		}
	}
	for _, tag := range product.Tags {
		if tag == nil {
			continue
		}
		switch tag.Kind {
		case "manual":
			out.ManualTags = append(out.ManualTags, tag)
		case "rule":
			out.RuleTags = append(out.RuleTags, tag)
		}
	}
	return out
}

// VariantForm 按需读取编辑、绑定所需的单行或导入目标。组合扣减不可改绑，不加载目录。
func (s *Service) VariantForm(ctx context.Context, projectID, productID, variantID string) (*productdto.VariantFormResp, error) {
	projectID, err := s.resolveProjectID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	result := &productdto.VariantFormResp{ProjectID: projectID, ProductID: productID}
	if variantID == "" {
		if _, err = s.m.GetRefFacts(ctx, productID, projectID); err != nil {
			return nil, mapNotFound(err)
		}
	} else {
		variant, err := s.m.GetVariantScoped(ctx, variantID, projectID)
		if err != nil {
			return nil, mapNotFound(err)
		}
		if variant.ProductID != productID {
			return nil, productenums.Err(productenums.ErrNotFound)
		}
		result.Variant = toVariantResp(variant)
		if result.Variant.StockBinding.Composite {
			return result, nil
		}
		result.BoundOutsideCatalog = result.Variant.StockBinding.SKUCode
	}
	if s.invSvc == nil {
		return nil, fmt.Errorf("读取仓库 SKU 目录失败，库存服务未装配")
	}
	entries, err := s.invSvc.SKUCatalogEntries(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("读取仓库 SKU 目录失败: %w", err)
	}
	for _, e := range entries {
		if e.SKUCode == result.BoundOutsideCatalog {
			result.BoundOutsideCatalog = ""
		}
		result.SKUCatalog = append(result.SKUCatalog, &productdto.SKUCatalogEntryResp{
			SKUCode: e.SKUCode, Name: e.Name, SpecValue: e.SpecValue, Available: e.Available,
		})
	}
	return result, nil
}
