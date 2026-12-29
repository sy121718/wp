package pagehttp

import (
	"context"
	"errors"
	"strings"

	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	projectdto "go_wp/internal/module/project/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/i18n"
	"go_wp/pkg/web"
)

// errPagesServiceMissing 表示页面服务未装配（装配缺陷，不是用户输入问题）。
var errPagesServiceMissing = errors.New("pages service 未装配")

// pageOf 读页面明细（含所属工程）。
func (h *pagesAdminHandle) pageOf(c *web.Ctx, pageID string) (*pagecontract.PageResp, error) {
	if h.pages == nil {
		return nil, errPagesServiceMissing
	}
	ctx := c.Context()
	projectID, err := h.service.ProjectOfPage(ctx, pageID)
	if err != nil {
		return nil, err
	}
	return h.service.Detail(ctx, &pagecontract.DetailReq{ProjectID: projectID, ID: pageID})
}

// enabledLangsOf 给出工程启用的语言；取不到时退回默认语言。
func (h *pagesAdminHandle) enabledLangsOf(ctx context.Context, projectID string) []string {
	if h.projects != nil && strings.TrimSpace(projectID) != "" {
		if langs, err := h.projects.EnabledLangs(ctx, projectID); err == nil && len(langs) > 0 {
			return langs
		}
	}
	return []string{i18n.GetDefaultLang()}
}

func (h *pagesAdminHandle) TranslationMissesPage(c *web.Ctx) (any, error) {
	filter, err := binding.Query[pagedto.TranslationMissQueryReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()
	projectID := strings.TrimSpace(filter.Project)
	var projects []projectdto.ProjectResp
	if h.projects != nil {
		projects, err = h.projects.List(ctx)
		if err != nil {
			return nil, err
		}
		if projectID == "" && len(projects) == 1 {
			projectID = projects[0].ID
		}
	}
	view := &pagedto.TranslationMissPageResp{Projects: projects, SelectedProject: projectID, Rows: []pagedto.TranslationMissResp{}}
	if projectID == "" {
		return view, nil
	}
	if h.pages == nil {
		return nil, errPagesServiceMissing
	}
	view.Rows, err = h.pages.UntranslatedPageLangs(ctx, projectID)
	if err != nil {
		return nil, err
	}
	return view, nil
}

func (h *pagesAdminHandle) TranslationMissCancel(c *web.Ctx) error {
	req, err := binding.Form[pagedto.PageLangFormReq](c)
	if err != nil {
		return err
	}
	pageID := strings.TrimSpace(req.PageID)
	lang := strings.TrimSpace(req.Lang)
	_, err = h.service.ExcludePageLang(c.Context(), pageID, lang)
	return err
}
