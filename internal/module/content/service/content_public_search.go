package contentservice

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	contentcontract "go_wp/internal/module/content/contract"
	contentdto "go_wp/internal/module/content/dto"
	contentenums "go_wp/internal/module/content/enums"
	presentationcontract "go_wp/internal/module/presentation/contract"
	"go_wp/pkg/seo"

	"github.com/google/uuid"
)

type PublicSearchService struct {
	searchArticles func(context.Context, string, string, []string, int) ([]*contentcontract.ArticleSearchHit, error)
	entitySource   contentcontract.EntitySearchSource
	publications   presentationcontract.PublishedEntityIndex
}

func NewPublicSearchService(articles *Service, entitySource contentcontract.EntitySearchSource, publications presentationcontract.PublishedEntityIndex) *PublicSearchService {
	s := &PublicSearchService{entitySource: entitySource, publications: publications}
	if articles != nil {
		s.searchArticles = articles.SearchArticles
	}
	return s
}
func (s *PublicSearchService) PublicSearch(ctx context.Context, req *contentdto.PublicSearchReq) (*contentcontract.PublicSearchData, error) {
	if req == nil || uuid.Validate(req.ProjectID) != nil || uuid.Validate(req.SiteID) != nil || utf8.RuneCountInString(req.Query) > 64 || req.Limit < 0 || req.Limit > 20 {
		return nil, contentenums.Err(contentenums.ErrInvalidParam)
	}
	out := &contentcontract.PublicSearchData{Articles: []contentcontract.PublicArticleHit{}, Products: []contentcontract.PublicProductHit{}}
	query := strings.TrimSpace(req.Query)
	if query == "" {
		return out, nil
	}
	if s.searchArticles == nil || s.entitySource == nil || s.publications == nil {
		return nil, fmt.Errorf("公开搜索端口未装配")
	}
	limit := req.Limit
	if limit == 0 {
		limit = 8
	}
	articlePaths, err := s.publications.PublishedEntityIndex(ctx, req.ProjectID, req.SiteID, contentcontract.EntityTypeArticle, req.Lang)
	if err != nil {
		return nil, err
	}
	publishedArticleIDs := make([]string, 0, len(articlePaths))
	for id, path := range articlePaths {
		if strings.TrimSpace(id) != "" && strings.TrimSpace(path) != "" {
			publishedArticleIDs = append(publishedArticleIDs, id)
		}
	}
	if len(publishedArticleIDs) > 0 {
		sort.Strings(publishedArticleIDs)
		articles, err := s.searchArticles(ctx, req.ProjectID, query, publishedArticleIDs, limit)
		if err != nil {
			return nil, err
		}
		for _, hit := range articles {
			if hit == nil || strings.TrimSpace(articlePaths[hit.ID]) == "" {
				continue
			}
			out.Articles = append(out.Articles, contentcontract.PublicArticleHit{ID: hit.ID, Title: hit.Title, Excerpt: hit.Excerpt, URL: seo.AbsoluteSiteURL(articlePaths[hit.ID])})
			if len(out.Articles) >= limit {
				break
			}
		}
	}
	kind := strings.TrimSpace(s.entitySource.EntityKind())
	if kind != "" {
		entityPaths, err := s.publications.PublishedEntityIndex(ctx, req.ProjectID, req.SiteID, kind, req.Lang)
		if err != nil {
			return nil, err
		}
		publishedEntityIDs := make([]string, 0, len(entityPaths))
		for id, path := range entityPaths {
			if strings.TrimSpace(id) != "" && strings.TrimSpace(path) != "" {
				publishedEntityIDs = append(publishedEntityIDs, id)
			}
		}
		if len(publishedEntityIDs) == 0 {
			return out, nil
		}
		sort.Strings(publishedEntityIDs)
		entities, err := s.entitySource.SearchPublishedEntities(ctx, req.ProjectID, query, publishedEntityIDs, limit)
		if err != nil {
			return nil, err
		}
		for _, hit := range entities {
			if hit == nil || strings.TrimSpace(entityPaths[hit.ID]) == "" {
				continue
			}
			out.Products = append(out.Products, contentcontract.PublicProductHit{ID: hit.ID, Name: hit.Title, Subtitle: hit.Subtitle, URL: seo.AbsoluteSiteURL(entityPaths[hit.ID])})
			if len(out.Products) >= limit {
				break
			}
		}
	}
	return out, nil
}
