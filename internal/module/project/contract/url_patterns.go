package projectcontract

import (
	"context"
	"strings"

	"go_wp/pkg/web/pathkit"
)

// 站点公开详情页的固定种类。种类是编译期常量：新增实体类型时同步加一行，
// 与实体注册表的对账由 public/test/architecture/url_kinds_contract_test.go 守着。
const (
	KindArticle         = "article"
	KindArticleCategory = "article_category"
	KindProduct         = "product"
	KindCategory        = "product_category"
	KindBrand           = "product_brand"
	KindTag             = "product_tag"
)

// DefaultURLPatterns 是各种类的默认详情页路径模式。
var DefaultURLPatterns = map[string]string{
	KindArticle:         "/blog/" + pathkit.PlaceholderSlug,
	KindArticleCategory: "/blog/category/" + pathkit.PlaceholderSlug,
	KindProduct:         "/products/" + pathkit.PlaceholderSlug,
	KindCategory:        "/category/" + pathkit.PlaceholderSlug,
	KindBrand:           "/brand/" + pathkit.PlaceholderSlug,
	KindTag:             "/tag/" + pathkit.PlaceholderSlug,
}

// KnownURLKinds 是站点设置里可配置的 URL 规则种类，顺序即后台展示顺序。
// 展示名不在这里：界面文案归 Jet 模板按 Kind 取词。
var KnownURLKinds = []string{KindArticle, KindArticleCategory, KindProduct, KindCategory, KindBrand, KindTag}

// URLPatternOf 取某种类的生效路径模式：工程配置优先，缺省回退默认模式。
func URLPatternOf(kind string, patterns map[string]string) string {
	if p := strings.TrimSpace(patterns[kind]); p != "" {
		return p
	}
	return DefaultURLPatterns[strings.TrimSpace(kind)]
}

// DetailPath 按路径模式生成详情页路径；slug 为空时退用 id。
func DetailPath(kind, slug, id string, patterns map[string]string) string {
	return pathkit.RenderPattern(URLPatternOf(kind, patterns), slug, id)
}

// URLPatternsOf 读工程站点设置里的 URL 规则；工程缺失或读失败时返回 nil（调用方回退默认模式）。
func URLPatternsOf(ctx context.Context, projects ProjectReader, projectID string) map[string]string {
	if projects == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	project, err := projects.Detail(ctx, &DetailReq{ID: projectID})
	if err != nil || project == nil {
		return nil
	}
	return ParseSiteSettings(project.Settings).URLPatterns
}

// DetailPathForProject 按工程站点设置生成详情页路径。
func DetailPathForProject(ctx context.Context, projects ProjectReader, projectID, kind, slug, id string) string {
	return DetailPath(kind, slug, id, URLPatternsOf(ctx, projects, projectID))
}
