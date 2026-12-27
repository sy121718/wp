package productservice

import (
	"context"
	"slices"
	"strings"

	l10ncontract "go_wp/internal/module/l10n/contract"
	presentationcontract "go_wp/internal/module/presentation/contract"
	productcontract "go_wp/internal/module/product/contract"
	productdto "go_wp/internal/module/product/dto"
	productenums "go_wp/internal/module/product/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/logger"
	"go_wp/pkg/utils"
)

type ProductTargetReader interface {
	ListTargetSiteIDs(context.Context, string, string, string) ([]string, error)
}

func ReadProductSites(ctx context.Context, sites projectcontract.SiteReader, targets ProductTargetReader, projectID, productID string) productcontract.ProductSites {
	if sites == nil || projectID == "" {
		return productcontract.ProductSites{}
	}
	rows, err := sites.ListSites(ctx, projectID)
	if err != nil {
		logger.SceneCtx("product", ctx).Error(err, "读取工程站点列表失败")
		return productcontract.ProductSites{}
	}
	out := productcontract.ProductSites{Sites: rows, Known: true, Targets: make(map[string]bool)}
	if len(rows) == 0 {
		return out
	}
	allowed := make(map[string]bool, len(rows))
	for _, site := range rows {
		if site.ProjectID != "" && site.ProjectID != projectID {
			return productcontract.ProductSites{}
		}
		allowed[site.ID] = true
		if productID == "" && site.IsDefault && strings.TrimSpace(site.ID) != "" {
			out.TargetIDs = append(out.TargetIDs, strings.TrimSpace(site.ID))
		}
	}
	if productID != "" {
		if targets == nil {
			return productcontract.ProductSites{}
		}
		ids, err := targets.ListTargetSiteIDs(ctx, projectID, productcontract.EntityTypeProduct, productID)
		if err != nil {
			logger.SceneCtx("product", ctx).Error(err, "读取商品投放站点失败")
			return productcontract.ProductSites{}
		}
		out.TargetIDs = utils.MergeTrimmed("", ids)
	}
	for _, id := range out.TargetIDs {
		if !allowed[id] {
			return productcontract.ProductSites{}
		}
		out.Targets[id] = true
	}
	return out
}

const (
	launchReady    = "ready"
	launchMissing  = "missing"
	launchReview   = "review"
	launchUnknown  = "unknown"
	launchOptional = "optional"
)

// NewProductStatus 仅提示当前设置，保存时仍由 Create 重新确定上架状态。
func NewProductStatus(ctx context.Context, svc productcontract.ProductService, projectID string) string {
	if strings.TrimSpace(projectID) == "" {
		return launchUnknown
	}
	settings, err := svc.GetProductSettings(ctx, projectID)
	if err != nil {
		logger.SceneCtx("product", ctx).Error(err, "读取新建商品默认状态失败")
		return launchUnknown
	}
	if settings == nil {
		return launchUnknown
	}
	return normalizeDefaultProductStatus(settings.DefaultProductStatus)
}

type LaunchStep struct {
	Key, State string
}

// ProductLaunch 是已保存数据的检查结果，不代替提交时的上架校验。
type ProductLaunch struct {
	Steps                []LaunchStep
	Next                 string
	EnabledVariants      int
	PricedVariants       int
	InStockVariants      int
	UnconfiguredVariants int
	ImageCount           int
	TargetCount          int
	ActiveTargetCount    int
	LanguageCount        int
}

func CheckProductLaunch(facts *productdto.EditPageResp, sites productcontract.ProductSites, langs l10ncontract.EditFacts) ProductLaunch {
	p := facts.Product
	out := ProductLaunch{
		ImageCount: len(utils.MergeTrimmed(p.DefaultImage, p.Images)),
	}
	languages := utils.MergeTrimmed(langs.DefaultLang, langs.Langs)
	for _, site := range sites.Sites {
		if sites.Targets[site.ID] {
			out.TargetCount++
			languages = append(languages, site.DefaultLang)
			languages = append(languages, site.EnabledLangs...)
			if site.Status == "active" {
				out.ActiveTargetCount++
			}
		}
	}
	out.LanguageCount = len(utils.MergeTrimmed("", languages))
	for _, v := range p.Variants {
		if v == nil || !v.Enabled {
			continue
		}
		out.EnabledVariants++
		if v.Price > 0 {
			out.PricedVariants++
		}
		if facts.ActiveSKUCodes == nil {
			continue
		}
		if !configuredVariant(v, facts.ActiveSKUCodes) {
			out.UnconfiguredVariants++
		} else if v.Available > 0 && !p.StockUnknown {
			out.InStockVariants++
		}
	}
	basic := launchReady
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Slug) == "" {
		basic = launchMissing
	}
	images := launchReady
	if out.ImageCount == 0 {
		images = launchOptional
	}
	price := launchReady
	if out.EnabledVariants == 0 {
		price = launchMissing
	} else if out.PricedVariants != out.EnabledVariants {
		// 零元商品允许存在，需运营确认。
		price = launchReview
	}
	stock := launchReady
	switch {
	case facts.ActiveSKUCodes == nil || p.StockUnknown:
		stock = launchUnknown
	case out.EnabledVariants == 0 || out.UnconfiguredVariants > 0:
		stock = launchMissing
	case p.StockState == productenums.StockStateInfinite || out.InStockVariants < out.EnabledVariants:
		// 未跟踪库存或只有部分变量可售，不能按总量判定全部缺货。
		stock = launchReview
	}
	seo := launchReady
	if strings.TrimSpace(p.SEOTitle) == "" || strings.TrimSpace(p.SEODescription) == "" {
		seo = launchOptional
	}
	language := launchUnknown
	if langs.DefaultLang != "" {
		switch {
		case out.LanguageCount == 1 && !langs.Localized:
			language = launchOptional
		case langs.Localized && langs.Slots.Todo > 0:
			language = launchMissing
		case langs.Localized && langs.Slots.Synced > 0 && out.LanguageCount == 2 && slices.Contains(langs.Langs, langs.Lang):
			language = launchReady
		default:
			language = launchReview
		}
	}
	targets := launchReady
	switch {
	case !sites.Known:
		targets = launchUnknown
	case out.TargetCount == 0:
		targets = launchMissing
	case out.ActiveTargetCount != out.TargetCount:
		targets = launchReview
	}
	status := launchReady
	if p.Status != productenums.StatusPublished {
		status = launchMissing
	}
	// 预览需人工核对。投放意愿和商品上架无法证明站点各语种的产物正在生效。
	out.Steps = []LaunchStep{
		{"basic", basic}, {"images", images}, {"price", price}, {"stock", stock},
		{"seo", seo}, {"language", language}, {"targets", targets},
		{"preview", launchReview}, {"status", status}, {"publication", launchUnknown},
	}
	for _, step := range out.Steps {
		if step.State == launchMissing {
			out.Next = step.Key
			break
		}
	}
	if out.Next == "" {
		out.Next = "publication"
	}
	return out
}

func configuredVariant(v *productdto.VariantResp, active map[string]bool) bool {
	for _, line := range v.SKULines {
		code := strings.ToUpper(strings.TrimSpace(line.SKUCode))
		if line.Qty < 1 || code == "" || !active[code] {
			return false
		}
	}
	return len(v.SKULines) > 0
}

// activeVariantSKUs 不使用截断到 500 条的 SKU 候选列表判定停用状态。
func (s *Service) activeVariantSKUs(ctx context.Context, p *productdto.ProductResp) map[string]bool {
	if s.invSvc == nil {
		return nil
	}
	var codes []string
	for _, v := range p.Variants {
		if v != nil && v.Enabled {
			for _, line := range v.SKULines {
				codes = append(codes, line.SKUCode)
			}
		}
	}
	if len(codes) == 0 {
		return map[string]bool{}
	}
	active, err := s.invSvc.ActiveSKUCodes(ctx, p.ProjectID, utils.MergeTrimmed("", codes))
	if err != nil {
		logger.SceneCtx("product", ctx).Error(err, "核对商品 SKU 启用状态失败")
		return nil
	}
	return active
}

// QueryLaunchPublication 按已保存的投放范围核验各语言，绝不接受浏览器指定的站点或路径。
func (s *Service) QueryLaunchPublication(ctx context.Context, projectID, productID string, sites productcontract.ProductSites) (*productcontract.LaunchPublication, error) {
	products, err := s.m.ListStatusFactsByIDs(ctx, []string{productID}, projectID)
	if err != nil {
		return nil, err
	}
	if len(products) != 1 {
		return nil, productenums.Err(productenums.ErrNotFound)
	}
	result := &productcontract.LaunchPublication{OnSale: products[0].Status == productenums.StatusPublished}
	switch {
	case !sites.Known:
		result.Scope = "unknown"
	case len(sites.Sites) == 0:
		result.Scope = "no_sites"
	case len(sites.TargetIDs) == 0:
		result.Scope = "untargeted"
	}
	if result.Scope != "" {
		return result, nil
	}
	var targets []presentationcontract.PublicationTarget
	index := make(map[presentationcontract.PublicationTarget]int)
	for _, site := range sites.Sites {
		if !sites.Targets[site.ID] {
			continue
		}
		row := productcontract.LaunchPublicationRow{SiteName: site.Name, SiteCode: site.Code, State: presentationcontract.PublicationUnknown}
		if site.Status != "active" || site.DefaultLang == "" {
			if site.Status != "active" {
				row.State = "inactive"
			}
			result.Rows = append(result.Rows, row)
			continue
		}
		for _, lang := range utils.MergeTrimmed(site.DefaultLang, site.EnabledLangs) {
			target := presentationcontract.PublicationTarget{SiteID: site.ID, Lang: lang}
			index[target] = len(result.Rows)
			targets = append(targets, target)
			row.Lang = lang
			result.Rows = append(result.Rows, row)
			if len(targets) > presentationcontract.MaxPublicationTargets {
				result.Rows = nil
				result.Scope = "over_limit"
				return result, nil
			}
		}
	}
	if len(targets) == 0 || s.presentations == nil {
		return result, nil
	}
	checks, err := s.presentations.CheckEntityPublications(ctx, projectID, productcontract.EntityTypeProduct, productID, targets)
	if err != nil {
		return nil, err
	}
	for _, check := range checks {
		i, ok := index[presentationcontract.PublicationTarget{SiteID: check.SiteID, Lang: check.Lang}]
		if !ok {
			continue
		}
		row := &result.Rows[i]
		row.State = check.State
		row.Path = check.Path
	}
	return result, nil
}
