package contentservice

import (
	"context"
	"net/http"
	"strings"

	contentenums "go_wp/internal/module/content/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/facing"
)

// ArticleSiteID 只在未指定站点时读取工程默认站点。
func ArticleSiteID(ctx context.Context, sites projectcontract.SiteReader, projectID, siteID string) (string, error) {
	siteID = strings.TrimSpace(siteID)
	if sites == nil || projectID == "" {
		if siteID == "" {
			return "", nil
		}
		return "", facing.WithStatus(contentenums.Err(contentenums.ErrInvalidParam), http.StatusBadRequest)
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
		return "", facing.WithStatus(contentenums.Err(contentenums.ErrNotFound), http.StatusNotFound)
	}
	return site.ID, nil
}
