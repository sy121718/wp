package contentservice

import (
	"context"
	"errors"
	"fmt"
	json "go_wp/pkg/jsonx"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	contentcontract "go_wp/internal/module/content/contract"
	contentenums "go_wp/internal/module/content/enums"
	contentmodel "go_wp/internal/module/content/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/builder/source"
	"go_wp/pkg/seo"
)

const collectionSourcePrefix = "content:"

var _ core.CollectionPager = (*Service)(nil)

func (s *Service) ResolveCollection(ctx context.Context, source string, filter map[string]string) ([]map[string]any, error) {
	page, err := s.ResolveCollectionPage(ctx, source, core.CollectionQuery{Filter: filter})
	return page.Items, err
}

// projectScope 取构建上下文里的工程作用域。contents 带 project_isolation，
// 没有工程就查不到任何行：宁可报参数错，也不静默返回空集合。
func projectScope(ctx context.Context) (string, error) {
	projectID := strings.TrimSpace(core.BuildProjectID(ctx))
	if projectID == "" {
		return "", contentenums.Err(contentenums.ErrInvalidParam)
	}
	return projectID, nil
}

func (s *Service) ResolveCollectionPage(ctx context.Context, source string, q core.CollectionQuery) (core.CollectionPage, error) {
	projectID, err := projectScope(ctx)
	if err != nil {
		return core.CollectionPage{}, err
	}
	entityType, ok := strings.CutPrefix(source, collectionSourcePrefix)
	if !ok || !contentcontract.IsValidType(entityType) {
		return core.CollectionPage{}, contentenums.ErrDetail(contentenums.ErrInvalidType, fmt.Sprintf("%q（期望 content:{product|article|category}）", source))
	}
	if siteID := core.BuildSiteID(ctx); siteID != "" && entityType == contentcontract.EntityTypeArticle {
		return s.siteArticlePage(ctx, projectID, siteID, q)
	}
	filter, offset, limit := q.Filter, q.Offset, q.Limit
	fields := contentcontract.CollectionFieldWhitelist(entityType)
	rows, err := s.m.ListForCollection(ctx, projectID, entityType, fields, filter, offset, limit)
	if err != nil {
		return core.CollectionPage{}, err
	}
	lang := core.BuildLang(ctx)
	ids := make([]string, 0, len(rows))
	slugs := make(map[string]string, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		slugs[r.ID] = r.Slug
	}
	urls, uerr := s.entityDetailURLs(ctx, projectID, entityType, ids, slugs, lang)
	if uerr != nil {
		return core.CollectionPage{}, uerr
	}

	items := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		item, err := collectionItem(entityType, filter, r, urls[r.ID])
		if err != nil {
			return core.CollectionPage{}, err
		}
		if item != nil {
			items = append(items, item)
		}
	}
	if limit > 0 && len(rows) < limit {
		return core.CollectionPage{Items: items, Total: offset + len(items)}, nil
	}
	n, err := s.m.CountForCollection(ctx, projectID, entityType, filter)
	if err != nil {
		return core.CollectionPage{}, err
	}
	return core.CollectionPage{Items: items, Total: int(n)}, nil
}

func collectionItem(entityType string, filter map[string]string, r *contentmodel.CollectionItem, url string) (map[string]any, error) {
	out := map[string]any{}
	if len(r.Fields) > 0 {
		if uerr := json.Unmarshal(r.Fields, &out); uerr != nil {
			return nil, contentenums.ErrDetail(contentenums.ErrDataInvalid, uerr.Error())
		}
	}

	if !matchFilter(out, filter) {
		return nil, nil
	}

	out["id"], out["slug"], out["revision"] = r.ID, r.Slug, r.Revision
	if url != "" {
		out["url"] = url
	}
	enrichArticleCollectionMeta(entityType, out, r.CreatedAt, r.UpdatedAt)

	normalizeMediaFields(entityType, out)
	return out, nil
}

// urlKindOfEntityType 把内容实体类型映射到站点 URL 规则种类。
// 没有对应种类的实体（如内容分类 category）不参与回退，链接只在发布后出现。
func urlKindOfEntityType(entityType string) string {
	switch entityType {
	case contentcontract.EntityTypeArticle:
		return projectcontract.KindArticle
	case "product":
		return projectcontract.KindProduct
	}
	return ""
}

// entityDetailURLs 生成一批实体的对外详情链接：已发布的按发布索引取真实产物路径，
// 未发布的按工程站点 URL 规则回退，避免再写死 "/articles/<slug>"。
func (s *Service) entityDetailURLs(ctx context.Context, projectID, entityType string, ids []string, slugs map[string]string, lang string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	if s.publishedLocator != nil && projectID != "" {
		paths, err := s.publishedLocator.PublishedEntityPaths(ctx, projectID, entityType, lang, ids)
		if err != nil {
			return nil, err
		}
		for id, p := range paths {
			if strings.TrimSpace(p) != "" {
				out[id] = seo.AbsoluteSiteURL(p)
			}
		}
	}
	kind := urlKindOfEntityType(entityType)
	if kind == "" || s.projects == nil {
		return out, nil
	}
	patterns := projectcontract.URLPatternsOf(ctx, s.projects, projectID)
	for _, id := range ids {
		if out[id] != "" {
			continue
		}
		if p := projectcontract.DetailPath(kind, slugs[id], id, patterns); p != "" {
			out[id] = seo.AbsoluteSiteURL(p)
		}
	}
	return out, nil
}

var pluralContentFilterFields = map[string]string{
	"categoryId":   "categoryIds",
	"categorySlug": "categorySlugs",
	"category":     "categories",
}

func matchFilter(data map[string]any, filter map[string]string) bool {
	for k, want := range filter {
		v, ok := data[k]
		if ok && filterValueMatches(v, want) {
			continue
		}
		if plural := pluralContentFilterFields[k]; plural != "" {
			if pv, pok := data[plural]; pok && filterValueMatches(pv, want) {
				continue
			}
		}
		return false
	}
	return true
}

// filterValueMatches 标量按等值匹配，数组值按「包含」判断 —— 与 model 层的
// jsonb 谓词（等值 OR 数组包含）保持同一语义，将来加多分类不必再改这里。
func filterValueMatches(v any, want string) bool {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if scalarString(item) == want {
				return true
			}
		}
		return false
	case []string:
		for _, item := range x {
			if item == want {
				return true
			}
		}
		return false
	default:
		return scalarString(v) == want
	}
}

func (s *Service) CollectionSchemas(_ context.Context) ([]core.CollectionSchema, error) {
	types := contentcontract.EntityTypes()
	out := make([]core.CollectionSchema, 0, len(types))
	for _, t := range types {

		key, fallback := contentenums.EntityTypeLabel(t)
		out = append(out, core.CollectionSchema{
			Source:   collectionSourcePrefix + t,
			Label:    fallback,
			LabelKey: key,

			Fields:  contentcontract.CollectionFieldWhitelist(t),
			Filters: contentcontract.CollectionFilters(t),
			OrderBy: contentcontract.CollectionOrderBy(t),
		})
	}
	return out, nil
}

var (
	_ core.CollectionResolver       = (*Service)(nil)
	_ core.CollectionSchemaProvider = (*Service)(nil)
)

func (s *Service) ResolverFor(ctx context.Context, entityType, entityID string) (r core.ContentResolver, err error) {
	if !contentcontract.IsValidType(entityType) {
		return nil, contentenums.Err(contentenums.ErrInvalidType)
	}
	projectID, err := projectScope(ctx)
	if err != nil {
		return nil, err
	}
	e, gerr := s.m.Get(ctx, projectID, entityID)
	if gerr != nil {
		if errors.Is(gerr, gorm.ErrRecordNotFound) {
			return nil, contentenums.Err(contentenums.ErrNotFound)
		}
		return nil, gerr
	}
	if e.EntityType != entityType {
		return nil, fmt.Errorf("实体 %s 类型 %s 与请求 %s 不符", entityID, e.EntityType, entityType)
	}
	var data map[string]any
	if err = json.Unmarshal(e.Data, &data); err != nil {
		return nil, contentenums.ErrDetail(contentenums.ErrDataInvalid, err.Error())
	}

	lang := core.BuildLang(ctx)
	data = s.translateData(ctx, lang, entityType, data)
	mergeSEOFields(entityType, data)
	resolver := &entityResolver{entityType: entityType, data: data}
	if entityType == contentcontract.EntityTypeArticle {
		// 在展示补值之前取原始字符串，避免把记录创建时间或数组首项当成文章声明。
		resolver.article.Author, _ = data["author"].(string)
		resolver.article.PublishedAt, _ = data["publishedAt"].(string)
		resolver.article.UpdatedAt, _ = data["updatedAt"].(string)
		enrichArticleEntityMeta(entityType, data, e.CreatedAt, e.UpdatedAt)
		if prev, next, nerr := s.m.FindNeighbors(ctx, projectID, entityType, e.ID, e.CreatedAt); nerr == nil {
			if scalarString(data["prevPost"]) == "" && prev != nil {
				if raw := s.articleNeighborJSON(ctx, projectID, prev, lang); raw != "" {
					data["prevPost"] = raw
				}
			}
			if scalarString(data["nextPost"]) == "" && next != nil {
				if raw := s.articleNeighborJSON(ctx, projectID, next, lang); raw != "" {
					data["nextPost"] = raw
				}
			}
		}
	}
	if scalarString(data["id"]) == "" && strings.TrimSpace(e.ID) != "" {
		data["id"] = e.ID
	}
	if scalarString(data["slug"]) == "" && strings.TrimSpace(e.Slug) != "" {
		data["slug"] = e.Slug
	}
	return resolver, nil
}

var (
	htmlTagStripRe   = regexp.MustCompile(`<[^>]+>`)
	articleHeadingRe = regexp.MustCompile(`(?is)<(h[2-4])([^>]*)>(.*?)</h[2-4]>`)
	headingIDAttrRe  = regexp.MustCompile(`(?i)\bid\s*=\s*["']([^"']+)["']`)
)

type articleTocItem struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
	Text  string `json:"text"`
}

func enrichArticleCollectionMeta(entityType string, out map[string]any, createdAt, updatedAt time.Time) {
	if entityType != "article" || out == nil {
		return
	}
	if scalarString(out["publishedAt"]) == "" && !createdAt.IsZero() {
		out["publishedAt"] = createdAt.UTC().Format("2006-01-02")
	}
	if scalarString(out["updatedAt"]) == "" && !updatedAt.IsZero() {
		out["updatedAt"] = updatedAt.UTC().Format("2006-01-02")
	}
	if scalarString(out["readingMinutes"]) == "" {
		excerpt := stripHTMLText(scalarString(out["excerpt"]))
		if n := utf8.RuneCountInString(excerpt); n > 0 {
			mins := (n*4 + 299) / 300
			if mins < 1 {
				mins = 1
			}
			out["readingMinutes"] = strconv.Itoa(mins)
		}
	}
}

func enrichArticleEntityMeta(entityType string, data map[string]any, createdAt, updatedAt time.Time) {
	if entityType != "article" || data == nil {
		return
	}
	if scalarString(data["publishedAt"]) == "" && !createdAt.IsZero() {
		data["publishedAt"] = createdAt.UTC().Format("2006-01-02")
	}
	if scalarString(data["updatedAt"]) == "" && !updatedAt.IsZero() {
		data["updatedAt"] = updatedAt.UTC().Format("2006-01-02")
	}
	body, _ := data["body"].(string)
	plain := stripHTMLText(body)
	words := utf8.RuneCountInString(plain)
	if scalarString(data["wordCount"]) == "" {
		data["wordCount"] = strconv.Itoa(words)
	}
	if scalarString(data["readingMinutes"]) == "" {
		mins := (words + 299) / 300
		if mins < 1 {
			mins = 1
		}
		data["readingMinutes"] = strconv.Itoa(mins)
	}
	if strings.TrimSpace(body) != "" {
		withIDs, toc := extractAndInjectArticleTOC(body)
		data["body"] = withIDs
		if b, err := json.Marshal(toc); err == nil {
			data["toc"] = string(b)
		}
	}
	if scalarString(data["toc"]) == "" {
		data["toc"] = "[]"
	}
}

func stripHTMLText(raw string) string {
	if raw == "" {
		return ""
	}
	s := htmlTagStripRe.ReplaceAllString(raw, " ")
	return strings.Join(strings.Fields(s), " ")
}

func extractAndInjectArticleTOC(body string) (string, []articleTocItem) {
	toc := make([]articleTocItem, 0, 8)
	seq := 0
	out := articleHeadingRe.ReplaceAllStringFunc(body, func(match string) string {
		sub := articleHeadingRe.FindStringSubmatch(match)
		if len(sub) < 4 {
			return match
		}
		tag := strings.ToLower(sub[1])
		attrs := sub[2]
		inner := sub[3]
		text := stripHTMLText(inner)
		if text == "" {
			return match
		}
		seq++
		id := ""
		if m := headingIDAttrRe.FindStringSubmatch(attrs); len(m) >= 2 {
			id = strings.TrimSpace(m[1])
		}
		if id == "" {
			id = "sec-" + strconv.Itoa(seq)
			attrs = attrs + ` id="` + id + `"`
		}
		level := 2
		switch tag {
		case "h3":
			level = 3
		case "h4":
			level = 4
		}
		toc = append(toc, articleTocItem{ID: id, Level: level, Text: text})
		return "<" + tag + attrs + ">" + inner + "</" + tag + ">"
	})
	return out, toc
}

func mergeSEOFields(entityType string, data map[string]any) {
	if entityType != "article" || data == nil {
		return
	}
	if v, ok := data["title"]; ok && strings.TrimSpace(scalarString(data["seoTitle"])) == "" {
		data["seoTitle"] = v
	}
	if v, ok := data["excerpt"]; ok && strings.TrimSpace(scalarString(data["seoDescription"])) == "" {
		data["seoDescription"] = v
	}
}

type entityResolver struct {
	entityType string
	data       map[string]any
	article    source.ArticleMetadata
}

func (r *entityResolver) ArticleMetadata() source.ArticleMetadata { return r.article }

func (r *entityResolver) ResolveString(field string) (string, error) {
	parts := strings.SplitN(field, ".", 2)
	if len(parts) != 2 {
		return "", contentenums.ErrDetail(contentenums.ErrInvalidField, fmt.Sprintf("%q（期望 entityType.field）", field))
	}
	entityType, fieldName := parts[0], parts[1]
	if entityType != r.entityType {
		return "", fmt.Errorf("绑定字段 %q 类型 %q 与当前实体 %q 不符", field, entityType, r.entityType)
	}
	if !contentcontract.IsValidField(entityType, fieldName) {
		return "", contentenums.ErrDetail(contentenums.ErrInvalidField, fmt.Sprintf("%q", fieldName))
	}
	v, ok := r.data[fieldName]
	if !ok || v == nil {
		return "", nil
	}
	return scalarString(v), nil
}

func scalarString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case []any:
		if len(x) > 0 {
			return scalarString(x[0])
		}
		return ""
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

var _ core.ContentResolver = (*entityResolver)(nil)

type entityFieldSource struct {
	svc        *Service
	entityType string
}

func (e *entityFieldSource) EntityType() string { return e.entityType }

func (e *entityFieldSource) FieldWhitelist() []string {
	return contentcontract.FieldWhitelist(e.entityType)
}

func (e *entityFieldSource) ResolverFor(ctx context.Context, entityID string) (core.ContentResolver, error) {
	return e.svc.ResolverFor(ctx, e.entityType, entityID)
}

func (s *Service) RegisterEntityTypes(reg core.EntitySourceRegistry) error {
	if reg == nil {
		return errors.New("实体类型注册表为空")
	}
	for _, t := range contentcontract.EntityTypes() {
		if err := reg.Register(&entityFieldSource{svc: s, entityType: t}); err != nil {
			return err
		}
	}
	return nil
}

var _ core.EntityFieldSource = (*entityFieldSource)(nil)

var _ contentcontract.SearchPort = (*Service)(nil)

func (s *Service) SearchArticles(ctx context.Context, projectID, keyword string, allowedIDs []string, limit int) (hits []*contentcontract.ArticleSearchHit, err error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}
	rows, err := s.m.SearchArticles(ctx, projectID, contentcontract.EntityTypeArticle, keyword, allowedIDs, limit)
	if err != nil {
		return nil, err
	}
	hits = make([]*contentcontract.ArticleSearchHit, 0, len(rows))
	for _, row := range rows {
		if row == nil || strings.TrimSpace(row.ID) == "" {
			continue
		}
		title, excerpt := articleSearchText(row.Data)
		hits = append(hits, &contentcontract.ArticleSearchHit{
			ID: row.ID, Slug: row.Slug, Title: title, Excerpt: excerpt,
		})
	}
	return hits, nil
}

func articleSearchText(raw json.RawMessage) (title, excerpt string) {
	if len(raw) == 0 {
		return "", ""
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return "", ""
	}
	title, _ = fields["title"].(string)
	excerpt, _ = fields["excerpt"].(string)
	return strings.TrimSpace(title), strings.TrimSpace(excerpt)
}

// articleNeighborJSON 交上一篇/下一篇卡片需要的标题、链接与缩略图；
// 链接与集合走同一套解析（发布索引优先、URL 规则回退），不再写死 /articles/。
func (s *Service) articleNeighborJSON(ctx context.Context, projectID string, e *contentmodel.Entity, lang string) string {
	if e == nil || strings.TrimSpace(e.Slug) == "" {
		return ""
	}
	var fields map[string]any
	if len(e.Data) > 0 {
		_ = json.Unmarshal(e.Data, &fields)
	}
	title := strings.TrimSpace(scalarString(fields["title"]))
	if title == "" {
		title = strings.TrimSpace(e.Slug)
	}
	thumb := strings.TrimSpace(scalarString(fields["featuredImage"]))
	url := ""
	if urls, err := s.entityDetailURLs(ctx, projectID, contentcontract.EntityTypeArticle,
		[]string{e.ID}, map[string]string{e.ID: e.Slug}, lang); err == nil {
		url = urls[e.ID]
	}
	payload := map[string]string{
		"title": title,
		"url":   url,
		"thumb": thumb,
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return string(b)
}
