package projectservice

import (
	"context"
	"strings"

	projectcontract "go_wp/internal/module/project/contract"
	projectdto "go_wp/internal/module/project/dto"
	projectenums "go_wp/internal/module/project/enums"
	json "go_wp/pkg/jsonx"
)

// ThemeCatalog 提供主题管理及站点外观选择所需的工程和主题列表。
type ThemeCatalog interface {
	List(context.Context) ([]projectdto.ProjectResp, error)
	ListThemes(context.Context, string) ([]projectdto.ThemeResp, error)
}

// 只在未指定工程时使用默认值。显式选择失效时，不能把操作带到另一工程。
func siteProject(ctx context.Context, projects ThemeCatalog, requested string) (*projectdto.SiteManagePageResp, error) {
	list, err := projects.List(ctx)
	if err != nil {
		return nil, err
	}
	id := projectcontract.PickSelected(requested, list)
	result := &projectdto.SiteManagePageResp{Projects: list, SelectedProjectID: id, NoProjectEmpty: len(list) == 0}
	if id == "" {
		return result, nil
	}
	for _, p := range list {
		if p.ID == id {
			return result, nil
		}
	}
	return nil, projectenums.Err(projectenums.ErrInvalidParam)
}

func SiteCreation(ctx context.Context, projects ThemeCatalog, requested string) (*projectdto.SiteManagePageResp, error) {
	data, err := siteProject(ctx, projects, requested)
	if err != nil {
		return nil, err
	}
	if data.SelectedProjectID == "" {
		return nil, projectenums.Err(projectenums.ErrProjectRequired)
	}
	data.Themes, err = projects.ListThemes(ctx, data.SelectedProjectID)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func (s *SiteService) SiteManagement(ctx context.Context, projects ThemeCatalog, requested string) (*projectdto.SiteManagePageResp, error) {
	data, err := siteProject(ctx, projects, requested)
	if err != nil || data.NoProjectEmpty {
		return data, err
	}
	data.Sites, err = s.ListSites(ctx, data.SelectedProjectID)
	if err != nil {
		return nil, err
	}
	for _, site := range data.Sites {
		if site.ProjectID != data.SelectedProjectID {
			return nil, projectenums.Err(projectenums.ErrInvalidParam)
		}
		data.CanActivate = data.CanActivate || site.CanActivate
		data.CanDisable = data.CanDisable || site.CanDisable
		data.CanSetDefault = data.CanSetDefault || site.CanSetDefault
		data.CanDeleteDraft = data.CanDeleteDraft || site.CanDeleteDraft
	}
	return data, nil
}

func (s *SiteService) UpdateSiteForm(ctx context.Context, form *projectdto.SiteUpdateForm) error {
	rawSettings, merr := json.Marshal(map[string]any{
		"siteDesc": strings.TrimSpace(form.SiteDesc),
	})
	if merr != nil {
		return projectenums.Err(projectenums.ErrInvalidParam)
	}

	_, uerr := s.UpdateSite(ctx, &projectdto.SiteUpdateReq{
		ID:              strings.TrimSpace(form.SiteID),
		ProjectID:       strings.TrimSpace(form.ProjectID),
		Name:            strings.TrimSpace(form.Name),
		DefaultLang:     strings.TrimSpace(form.DefaultLang),
		EnabledLangs:    splitLangsCSV(form.EnabledLangs),
		Settings:        rawSettings,
		ExpectedVersion: form.ExpectedVersion,
	})
	return uerr
}

func splitLangsCSV(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (s *SiteService) CreateSiteForm(ctx context.Context, form *projectdto.SiteCreateForm) error {
	_, cerr := s.CreateSite(ctx, &projectdto.SiteCreateReq{
		ProjectID: strings.TrimSpace(form.ProjectID), Code: strings.TrimSpace(form.Code),
		Name: strings.TrimSpace(form.Name), PrimaryDomain: strings.TrimSpace(form.PrimaryDomain),
		ThemeID: strings.TrimSpace(form.ThemeID), DefaultLang: strings.TrimSpace(form.DefaultLang),
		EnabledLangs: splitLangsCSV(form.EnabledLangs),
	})
	return cerr
}

// SiteThemeOptions 只为已核验的目标站点加载同工程的主题。
func (s *SiteService) SiteThemeOptions(ctx context.Context, projects ThemeCatalog, q *projectdto.SiteQuery) (*projectdto.SiteThemeView, error) {
	pid, id := strings.TrimSpace(q.ProjectID), strings.TrimSpace(q.SiteID)
	if pid == "" || id == "" {
		return nil, projectenums.Err(projectenums.ErrInvalidParam)
	}
	site, err := s.GetSite(ctx, pid, id)
	if err != nil {
		return nil, err
	}
	if site == nil || site.ProjectID != pid || site.ID != id {
		return nil, projectenums.Err(projectenums.ErrInvalidParam)
	}
	themes, err := projects.ListThemes(ctx, pid)
	if err != nil {
		return nil, err
	}
	return &projectdto.SiteThemeView{Site: site, Themes: themes}, nil
}
