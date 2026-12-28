package contentservice

import (
	"context"
	"strings"

	contentenums "go_wp/internal/module/content/enums"
	projectcontract "go_wp/internal/module/project/contract"
)

// ArticleSiteID 只在未指定站点时读取工程默认站点。
func ArticleSiteID(ctx context.Context, sites projectcontract.SiteReader, projectID, siteID string) (string, error) {
	siteID = strings.TrimSpace(siteID)
	if sites == nil || projectID == "" {
		if siteID == "" {
			return "", nil
		}
		return "", contentenums.Err(contentenums.ErrInvalidParam)
	}
	var site *projectcontract.SiteResp
	var err error
	if siteID == "" {
		site, err = sites.GetDefaultSite(ctx, projectID)
	} else {
		site, err = sites.GetSite(ctx, projectID, siteID)
	}
	if err != nil {
		return "", err
	}
	if site == nil || site.ID == "" || site.ProjectID != projectID || (siteID != "" && site.ID != siteID) {
		return "", contentenums.Err(contentenums.ErrNotFound)
	}
	return site.ID, nil
}

// ArticleWriteSiteID 单站工程允许省略站点，多站工程的单项发布必须指明目标，避免误写默认站点。
func ArticleWriteSiteID(ctx context.Context, sites projectcontract.SiteReader, projectID, siteID string) (string, error) {
	if projectID == "" {
		return "", contentenums.Err(contentenums.PublishErrNoProject)
	}
	if sites == nil {
		return "", contentenums.Err(contentenums.PublishErrUnavailable)
	}
	if strings.TrimSpace(siteID) != "" {
		return ArticleSiteID(ctx, sites, projectID, siteID)
	}
	list, err := sites.ListSites(ctx, projectID)
	if err != nil {
		return "", err
	}
	if len(list) != 1 || list[0].ID == "" || list[0].ProjectID != projectID {
		return "", contentenums.Err(contentenums.ErrInvalidParam)
	}
	return list[0].ID, nil
}
