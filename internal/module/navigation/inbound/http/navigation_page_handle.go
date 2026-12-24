package navigationhttp

import (
	"context"
	"errors"
	l10ncontract "go_wp/internal/module/l10n/contract"
	"go_wp/pkg/l10n"
	"net/http"
	"net/url"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationenums "go_wp/internal/module/navigation/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/web/safepath"

	"go_wp/pkg/web"
)

const (
	NavigationPanelCreatedTemplate = "admin/navigation/components/panel_created"
	NavigationsPageTemplate        = "admin/navigation/navigations"
	NavigationsNewPageTemplate     = "admin/navigation/navigation_new"
	NavigationEditPageTemplate     = "admin/navigation/navigation_edit"
	NavigationTranslationsTemplate = "admin/navigation/navigation_translations.html"
)

func (h *Handle) navEditFailureErr(c *web.Ctx, err error) error {
	// 保留错误真实状态码（409 冲突 / 500 内部错误等），避免全部降级为 400。
	return facing.WithStatus(navigationFailure(c, err), navigationErrorStatus(err))
}

func (h *Handle) navEditOwnedRowErr(c *web.Ctx, echo navigationdto.NavigationEditEcho) error {
	if echo.ID == "" || echo.ProjectID == "" || echo.Kind != normalizeNavKind(echo.Kind) {
		return facing.WithStatus(facing.NewMessage(navInvalidParamMsg.Key, navInvalidParamMsg.Fallback), http.StatusBadRequest)
	}
	item, err := h.svc.Get(c.Request().Context(), &navigationdto.GetReq{ID: echo.ID})
	if err != nil && err.Error() != navigationenums.ErrNotFound {
		logger.Scene("page").With("id", echo.ID).Error(err, "核对导航编辑归属失败")
		return facing.WithStatus(facing.New(navigationInternalKey), http.StatusInternalServerError)
	}
	if item == nil || item.ProjectID != echo.ProjectID || item.Kind != echo.Kind {
		return facing.WithStatus(facing.NewMessage(navNoticeItemMissing.Key, navNoticeItemMissing.Fallback), http.StatusNotFound)
	}
	return nil
}

const (
	navKindHeader       = "header"
	navKindHeaderMobile = "header_mobile"
	navKindFooter       = "footer"
	navKindFooterMobile = "footer_mobile"
)

func (h *Handle) NavigationsPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[navigationdto.NavigationsPageQuery](c)
	if err != nil {
		return nil, err
	}
	data, err := h.buildNavigationsData(c, query)
	if err != nil {
		logger.Scene("page").With("path", c.Request().URL.Path).Error(err, "加载导航菜单页失败")
		return nil, err
	}
	return c.View(NavigationsPageTemplate, data), nil
}

// NavigationNewPage 渲染新建菜单项整页：单一表单，失败留在本页错误区。
func (h *Handle) NavigationNewPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[navigationdto.NavigationsPageQuery](c)
	if err != nil {
		return nil, err
	}
	data, berr := h.buildNavigationsData(c, query)
	if berr != nil {
		logger.Scene("page").With("path", c.Request().URL.Path).Error(berr, "加载新建菜单项页失败")
		return nil, berr
	}
	return c.View(NavigationsNewPageTemplate, &navigationdto.NavigationsNewPageResp{
		Projects: data.Projects, SelectedProject: data.SelectedProject,
		Sites: data.Sites, SelectedSiteID: data.SelectedSiteID,
		Kind:          data.Kind,
		ParentOptions: data.ParentOptions, SourceGroups: data.SourceGroups,
	}), nil
}

// NavigationEditPage 渲染编辑菜单项整页：主字段与悬浮面板同页，但仍是两个独立表单。
func (h *Handle) NavigationEditPage(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[navigationdto.NavigationEditQuery](c)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(query.ID)
	projectID := strings.TrimSpace(query.Project)
	kind := strings.TrimSpace(query.Kind)
	if id == "" || projectID == "" || kind != normalizeNavKind(kind) {
		return nil, facing.WithStatus(navigationenums.Err(navigationenums.ErrInvalidParam), http.StatusBadRequest)
	}
	item, gerr := h.svc.Get(c.Request().Context(), &navigationdto.GetReq{ID: id})
	if gerr != nil {
		if gerr.Error() == navigationenums.ErrNotFound {
			return nil, facing.WithStatus(navigationenums.Err(navigationenums.ErrNotFound), http.StatusNotFound)
		}
		logger.Scene("page").With("id", id).Error(gerr, "加载导航编辑页失败")
		return nil, gerr
	}
	if item == nil || item.ProjectID != projectID || item.Kind != kind {
		return nil, facing.WithStatus(navigationenums.Err(navigationenums.ErrNotFound), http.StatusNotFound)
	}
	panelID := ""
	if item.PanelBlockID != nil {
		panelID = *item.PanelBlockID
	}
	blocks, panelAvail := h.loadPanelBlockOptions(c.Request().Context(), projectID)
	projects, sites, siteID := h.loadProjectSitesAndSelection(c.Request().Context(), projectID, item.SiteID, query.SiteID)
	return c.View(NavigationEditPageTemplate, &navigationdto.NavigationEditPageResp{
		Projects:       projects,
		Sites:          sites,
		SelectedSiteID: siteID,
		Echo: navigationdto.NavigationEditEcho{
			ID: item.ID, ProjectID: projectID, SiteID: siteID, Kind: kind, Title: item.Title,
			Path: item.Path, Target: item.Target, UpdatedAt: item.UpdatedAt,
			PanelBlockID: panelID, PanelWidth: item.PanelWidth,
		},
		PanelAvail: panelAvail, PanelBlocks: blocks,

		L10n: h.editFactsOf(c.Request().Context(), projectID, id, query.Lang),
	}), nil
}

func (h *Handle) loadPanelBlockOptions(ctx context.Context, projectID string) ([]navigationdto.NavigationPanelBlockOption, bool) {
	blocks := make([]navigationdto.NavigationPanelBlockOption, 0)
	if h.blocks == nil {
		return blocks, false
	}
	list, err := h.blocks.List(ctx, &blockcontract.ListReq{ProjectID: projectID})
	if err != nil {
		logger.Scene("page").With("project", projectID).Error(err, "加载导航面板块候选失败")
		return blocks, false
	}
	for _, b := range list {
		blocks = append(blocks, navigationdto.NavigationPanelBlockOption{ID: b.ID, Name: b.Name})
	}
	return blocks, true
}

func (h *Handle) loadProjectSitesAndSelection(ctx context.Context, projectID, preferredSiteID, fallbackSiteID string) ([]projectcontract.ProjectResp, []projectcontract.SiteResp, string) {
	projects, _ := h.projects.List(ctx)
	sites := h.listProjectSites(ctx, projectID)
	siteID := strings.TrimSpace(preferredSiteID)
	if siteID == "" {
		siteID = strings.TrimSpace(fallbackSiteID)
	}
	return projects, sites, siteID
}

func (h *Handle) loadNavigationTree(ctx context.Context, projectID, siteID, kind string) ([]*navigationdto.NavigationNode, error) {
	if siteID != "" {
		if bySite, ok := h.svc.(interface {
			TreeBySite(context.Context, string, string, string) ([]*navigationdto.NavigationNode, error)
		}); ok {
			return bySite.TreeBySite(ctx, projectID, siteID, kind)
		}
	}
	return h.svc.Tree(ctx, projectID, kind)
}

func (h *Handle) buildNavigationsData(c *web.Ctx, query *navigationdto.NavigationsPageQuery) (*navigationdto.NavigationsPageResp, error) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	sites, selectedSiteID := h.resolveSelectedSite(ctx, selected, query.SiteID)
	kind := normalizeNavKind(query.Kind)
	rows := make([]navigationdto.NavigationMenuRow, 0, 8)
	var groups []navigationcontract.SourceGroup
	if selected != "" {
		nodes, terr := h.loadNavigationTree(ctx, selected, selectedSiteID, kind)
		if terr != nil {
			return nil, terr
		}
		flattenNavRows(nodes, 0, &rows)

		if groups, terr = h.svc.SourceGroups(ctx, selected); terr != nil {
			logger.Scene("page").With("project", selected).Warn("导航来源候选加载失败，管理页仅显示自定义链接")
		}
	}

	sourceGroups := make([]navigationdto.NavigationSourceGroup, 0, len(groups))
	for _, g := range groups {
		usable := false
		for _, it := range g.Items {
			if strings.TrimSpace(it.URL) != "" {
				usable = true
				break
			}
		}
		sourceGroups = append(sourceGroups, navigationdto.NavigationSourceGroup{Type: g.Type, Title: g.Title, Items: g.Items, Usable: usable})
	}

	parents := make([]navigationdto.NavigationMenuRow, 0, len(rows))
	for _, r := range rows {
		if r.Depth == 0 {
			parents = append(parents, r)
		}
	}
	return &navigationdto.NavigationsPageResp{
		Projects: projects, SelectedProject: selected,
		Sites: sites, SelectedSiteID: selectedSiteID,
		Kind: kind,
		Rows: rows, ParentOptions: parents, SourceGroups: sourceGroups,

		MenuID: normalizeMenuFocus(query.Menu),
	}, nil
}

func (h *Handle) listProjectSites(ctx context.Context, projectID string) []projectcontract.SiteResp {
	if h.sites == nil || strings.TrimSpace(projectID) == "" {
		return nil
	}
	sites, err := h.sites.ListSites(ctx, projectID)
	if err != nil {
		logger.Scene("page").With("projectId", projectID).With("err", err).Warn("站点列表读取失败，导航页不显示站点筛选")
		return nil
	}
	return sites
}

func (h *Handle) resolveSelectedSite(ctx context.Context, projectID, rawSiteID string) ([]projectcontract.SiteResp, string) {
	sites := h.listProjectSites(ctx, projectID)
	want := strings.TrimSpace(rawSiteID)
	if want == "" {
		return sites, ""
	}
	if h.sites == nil {
		return sites, want
	}
	for i := range sites {
		if sites[i].ID == want {
			return sites, sites[i].ID
		}
	}
	return sites, ""
}

func normalizeMenuFocus(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > 64 {
		return ""
	}
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F', r == '-':
		default:
			return ""
		}
	}
	return v
}

func flattenNavRows(nodes []*navigationdto.NavigationNode, depth int, out *[]navigationdto.NavigationMenuRow) {
	for i, n := range nodes {
		*out = append(*out, navigationdto.NavigationMenuRow{
			ID: n.ID, Title: n.Title, Path: n.Path, Depth: depth,
			Target: n.Target, SourceType: n.SourceType,
			First: i == 0, Last: i == len(nodes)-1,
			PanelBlockID: panelBlockIDOf(n), PanelWidth: n.PanelWidth,
			UpdatedAt: n.UpdatedAt,
		})
		flattenNavRows(n.Children, depth+1, out)
	}
}

func panelBlockIDOf(n *navigationdto.NavigationNode) string {
	if n == nil || n.PanelBlockID == nil {
		return ""
	}
	return strings.TrimSpace(*n.PanelBlockID)
}

func normalizeNavKind(kind string) string {
	switch strings.TrimSpace(kind) {
	case navKindHeader, navKindHeaderMobile, navKindFooter, navKindFooterMobile:
		return strings.TrimSpace(kind)
	}
	return navKindHeader
}

// navEditEchoOf 把绑定结果投影成回显事实（重渲抽屉时原样带回用户输入）。
func navEditEchoOf(form *navigationdto.PanelForm) navigationdto.NavigationEditEcho {
	if form == nil {
		return navigationdto.NavigationEditEcho{}
	}
	return navigationdto.NavigationEditEcho{
		ID: strings.TrimSpace(form.ID), ProjectID: strings.TrimSpace(form.ProjectID), SiteID: strings.TrimSpace(form.SiteID),
		Kind:  strings.TrimSpace(form.Kind),
		Title: form.Title, Path: form.Path, Target: form.Target, UpdatedAt: form.ExpectedUpdatedAt,
		PanelBlockID: form.PanelBlockID, PanelWidth: form.PanelWidth,
	}
}

// bindNavEditForm 绑定导航编辑抽屉的表单；失败交统一错误出口。
func (h *Handle) bindNavEditForm(c *web.Ctx) (*navigationdto.PanelForm, error) {
	form, err := binding.Form[navigationdto.PanelForm](c)
	if err != nil {
		return nil, facing.WithStatus(facing.NewMessage(navInvalidParamMsg.Key, navInvalidParamMsg.Fallback), http.StatusBadRequest)
	}
	return form, nil
}

func navEditInvalidParamErr() error {
	return facing.WithStatus(facing.NewMessage(navInvalidParamMsg.Key, navInvalidParamMsg.Fallback), http.StatusBadRequest)
}

func (h *Handle) NavigationUpdate(c *web.Ctx) (web.Result, error) {
	form, err := h.bindNavEditForm(c)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(form.ID)
	echo := navEditEchoOf(form)
	if id == "" || strings.TrimSpace(echo.UpdatedAt) == "" {
		return nil, navEditInvalidParamErr()
	}
	if err := h.navEditOwnedRowErr(c, echo); err != nil {
		return nil, err
	}
	req := &navigationdto.UpdateReq{ID: id}
	if v := strings.TrimSpace(form.Title); v != "" {
		req.Title = &v
	}
	if v := strings.TrimSpace(form.Path); v != "" {
		req.Path = &v
	}
	if v := strings.TrimSpace(form.Target); v != "" {
		req.Target = &v
	}
	if v := strings.TrimSpace(form.ExpectedUpdatedAt); v != "" {
		req.ExpectedUpdatedAt = &v
	}
	if _, err := h.svc.Update(c.Request().Context(), req); err != nil {
		logger.Scene("page").With("id", id).Error(err, "更新导航项失败")
		return nil, h.navEditFailureErr(c, err)
	}
	return web.SuccessMessage(navDoneNotice.Key, navDoneNotice.Fallback, navDoneNotice.Args...), nil
}

var errPanelUnavailable = errors.New("面板块能力未装配")

type BlockPanelPort interface {
	List(ctx context.Context, req *blockcontract.ListReq) ([]blockcontract.BlockResp, error)
	Create(ctx context.Context, req *blockcontract.CreateReq) (*blockcontract.BlockResp, error)
}

func (h *Handle) PanelSet(c *web.Ctx) (web.Result, error) {
	form, err := h.bindNavEditForm(c)
	if err != nil {
		return nil, err
	}
	id := strings.TrimSpace(form.ID)
	echo := navEditEchoOf(form)
	if id == "" || strings.TrimSpace(echo.UpdatedAt) == "" {
		return nil, navEditInvalidParamErr()
	}
	if err := h.navEditOwnedRowErr(c, echo); err != nil {
		return nil, err
	}

	blockID := strings.TrimSpace(form.PanelBlockID)
	req := &navigationdto.UpdateReq{ID: id, PanelBlockID: &blockID}
	if w := strings.TrimSpace(form.PanelWidth); w != "" {
		req.PanelWidth = &w
	}
	if v := strings.TrimSpace(form.ExpectedUpdatedAt); v != "" {
		req.ExpectedUpdatedAt = &v
	}
	if _, err := h.svc.Update(c.Request().Context(), req); err != nil {
		logger.Scene("page").With("id", id).Error(err, "设置菜单悬浮面板失败")
		return nil, h.navEditFailureErr(c, err)
	}
	return web.SuccessMessage(navDoneNotice.Key, navDoneNotice.Fallback, navDoneNotice.Args...), nil
}

func (h *Handle) PanelCreate(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[navigationdto.PanelForm](c)
	if err != nil {
		return nil, navEditInvalidParamErr()
	}
	projectID := strings.TrimSpace(form.ProjectID)
	kind := normalizeNavKind(form.Kind)
	title := strings.TrimSpace(form.Title)

	menuID := strings.TrimSpace(form.ID)
	if err := h.navEditOwnedRowErr(c, navigationdto.NavigationEditEcho{ID: menuID, ProjectID: projectID, Kind: strings.TrimSpace(form.Kind)}); err != nil {
		return nil, err
	}
	if h.blocks == nil {
		logger.Scene("page").With("project", projectID).Error(errPanelUnavailable, "新建面板块失败：块能力未装配")
		return nil, facing.WithStatus(facing.New(navigationInternalKey), http.StatusInternalServerError)
	}
	name := panelBlockName(navTr(c), kind, title)
	created, err := h.blocks.Create(c.Request().Context(), &blockcontract.CreateReq{
		ProjectID: projectID, Name: name, Kind: "block",
	})
	if err != nil {
		logger.Scene("page").With("project_id", projectID).Error(err, "新建面板块失败")
		return nil, h.navEditFailureErr(c, err)
	}

	target := "/workbench?block=" + url.QueryEscape(created.ID)
	if back := navListBackMenu(c); back != "" {
		target += "&returnUrl=" + url.QueryEscape(back)
	}

	// 新建面板块是真实业务视图：提示由共享组件出，下一步链接由模板声明，
	// 不降成不含目标链接的纯提示，也不在 Go 里拼跳转页。
	return c.Fragment(NavigationPanelCreatedTemplate, web.Data{
		"Target": target,
	}), nil
}

func panelBlockName(tr func(key, fallback string) string, kind, title string) string {
	pos := tr(navigationenums.PanelBlockNameMenu, "菜单")
	switch kind {
	case "header":
		pos = tr(navigationenums.PanelBlockNameHeader, "页眉菜单")
	case "header_mobile":
		pos = tr(navigationenums.PanelBlockNameHeaderMobile, "页眉移动菜单")
	case "footer":
		pos = tr(navigationenums.PanelBlockNameFooter, "页脚菜单")
	case "footer_mobile":
		pos = tr(navigationenums.PanelBlockNameFooterMobile, "页脚移动菜单")
	}
	t := strings.TrimSpace(title)
	if t == "" {
		t = tr(navigationenums.PanelBlockNamePanel, "面板")
	}
	return pos + "·" + t
}

const navigationListPath = "/admin/navigations"

// editFactsOf 取该导航在当前语种下的本地化槽位事实；未装配或读取失败时给空事实。
func (h *Handle) editFactsOf(ctx context.Context, projectID, id, lang string) l10ncontract.EditFacts {
	if h.l10n == nil {
		return l10ncontract.EditFacts{}
	}
	facts, err := h.l10n.EditFacts(ctx, projectID, l10n.EntityNavigation, id, lang)
	if err != nil {
		return l10ncontract.EditFacts{}
	}
	return facts
}

func navListBackMenu(c *web.Ctx) string {
	return safepath.FromRequest(c.Request().URL.Query(), navigationListPath, "/admin", "navigation", "project", "kind", "menu")
}

var navDoneNotice = facing.Msg{Key: navigationenums.ActionDone, Fallback: "操作已完成"}
