package navigationhttp

import (
	"context"
	"errors"
	l10ncontract "go_wp/internal/module/l10n/contract"
	"go_wp/pkg/l10n"
	"go_wp/pkg/response"
	"net/http"
	"net/url"
	"strings"

	blockcontract "go_wp/internal/module/block/contract"
	navigationcontract "go_wp/internal/module/navigation/contract"
	navigationdto "go_wp/internal/module/navigation/dto"
	navigationenums "go_wp/internal/module/navigation/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	pageview "go_wp/pkg/view"

	"github.com/gin-gonic/gin"
)

const (
	NavigationPanelCreatedTemplate = "admin/navigation/components/panel_created"
	NavigationsPageTemplate        = "admin/navigation/navigations"
	NavigationsNewPageTemplate     = "admin/navigation/navigation_new"
	NavigationEditPageTemplate     = "admin/navigation/navigation_edit"
	NavigationTranslationsTemplate = "admin/navigation/navigation_translations.html"
)

func (h *navigationPageHandle) navEditFailure(c *gin.Context, err error, echo navigationdto.NavigationEditEcho) {
	// 失败只交结果事实：页面不再静默跳转，也不携带后端导航头。
	navNotify(c, false, navigationErrMsg(c, err))
}

func (h *navigationPageHandle) navEditOwnedRow(c *gin.Context, echo navigationdto.NavigationEditEcho) bool {
	if echo.ID == "" || echo.ProjectID == "" || echo.Kind != normalizeNavKind(echo.Kind) {
		c.String(http.StatusBadRequest, "%s", response.MsgText(c, navInvalidParamMsg))
		return false
	}
	item, err := h.navigations.Get(c.Request.Context(), &navigationdto.GetReq{ID: echo.ID})
	if err != nil && err.Error() != navigationenums.ErrNotFound {
		logger.Scene("page").With("id", echo.ID).Error(err, "核对导航编辑归属失败")
		c.String(http.StatusInternalServerError, "%s", response.InternalText(c))
		return false
	}
	if item == nil || item.ProjectID != echo.ProjectID || item.Kind != echo.Kind {
		c.String(http.StatusNotFound, "%s", response.MsgText(c, navNoticeItemMissing))
		return false
	}
	return true
}

const (
	navigationsPageTitle = "MsgNavTitle"
)

const (
	navKindHeader       = "header"
	navKindHeaderMobile = "header_mobile"
	navKindFooter       = "footer"
	navKindFooterMobile = "footer_mobile"
)

type navigationPageHandle struct {
	navigations navigationcontract.NavigationService
	projects    projectcontract.ProjectLister

	blocks BlockPanelPort

	// l10n 是编辑页的语种与槽位读口（组合根注入）。
	l10n l10ncontract.EditReader
}

func NewNavigationPageHandle(navigations navigationcontract.NavigationService,
	projects projectcontract.ProjectLister, blocks BlockPanelPort) *navigationPageHandle {
	return &navigationPageHandle{navigations: navigations, projects: projects, blocks: blocks}
}

func (h *navigationPageHandle) NavigationsPage(c *gin.Context) {
	query, err := binding.ParseQuery[navigationdto.NavigationsPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "navigation")
		return
	}
	data, err := h.buildNavigationsData(c, query)
	if err != nil {

		logger.Scene("page").With("path", c.Request.URL.Path).Error(err, "加载导航菜单页失败")

		pageview.Fail(c, err)
		return
	}
	pageview.RenderPage(c, NavigationsPageTemplate, data)
}

// NavigationNewPage 渲染新建菜单项整页：单一表单，失败留在本页错误区。
func (h *navigationPageHandle) NavigationNewPage(c *gin.Context) {
	query, err := binding.ParseQuery[navigationdto.NavigationsPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "navigation")
		return
	}
	data, berr := h.buildNavigationsData(c, query)
	if berr != nil {
		logger.Scene("page").With("path", c.Request.URL.Path).Error(berr, "加载新建菜单项页失败")
		pageview.Fail(c, berr)
		return
	}
	pageview.RenderPage(c, NavigationsNewPageTemplate, &navigationdto.NavigationsNewPageResp{
		Title: navigationsPageTitle, Projects: data.Projects, SelectedProject: data.SelectedProject, Kind: data.Kind,
		ParentOptions: data.ParentOptions, SourceGroups: data.SourceGroups,
	})
}

// NavigationEditPage 渲染编辑菜单项整页：主字段与悬浮面板同页，但仍是两个独立表单。
func (h *navigationPageHandle) NavigationEditPage(c *gin.Context) {
	query, err := binding.ParseQuery[navigationdto.NavigationEditQuery](c)
	if err != nil {
		pageview.FailParam(c, "navigation")
		return
	}
	id := strings.TrimSpace(query.ID)
	projectID := strings.TrimSpace(query.Project)
	kind := strings.TrimSpace(query.Kind)
	if id == "" || projectID == "" || kind != normalizeNavKind(kind) {
		pageview.FailStatus(c, http.StatusBadRequest, navigationErrScene, navigationenums.Err(navigationenums.ErrInvalidParam))
		return
	}
	item, gerr := h.navigations.Get(c.Request.Context(), &navigationdto.GetReq{ID: id})
	if gerr != nil {
		if gerr.Error() == navigationenums.ErrNotFound {
			pageview.FailStatus(c, http.StatusNotFound, navigationErrScene, navigationenums.Err(navigationenums.ErrNotFound))
			return
		}
		logger.Scene("page").With("id", id).Error(gerr, "加载导航编辑页失败")
		pageview.FailScene(c, navigationErrScene, gerr)
		return
	}
	if item == nil || item.ProjectID != projectID || item.Kind != kind {
		pageview.FailStatus(c, http.StatusNotFound, navigationErrScene, navigationenums.Err(navigationenums.ErrNotFound))
		return
	}
	panelID := ""
	if item.PanelBlockID != nil {
		panelID = *item.PanelBlockID
	}
	blocks := make([]navigationdto.NavigationPanelBlockOption, 0)
	panelAvail := h.blocks != nil
	if panelAvail {
		list, lerr := h.blocks.List(c.Request.Context(), &blockcontract.ListReq{ProjectID: projectID})
		if lerr != nil {
			logger.Scene("page").With("project", projectID).Error(lerr, "加载导航面板块候选失败")
			panelAvail = false
		} else {
			for _, b := range list {
				blocks = append(blocks, navigationdto.NavigationPanelBlockOption{ID: b.ID, Name: b.Name})
			}
		}
	}
	projects, _ := h.projects.List(c.Request.Context())
	pageview.RenderPage(c, NavigationEditPageTemplate, &navigationdto.NavigationEditPageResp{
		Title: navigationsPageTitle, Projects: projects,
		Echo: navigationdto.NavigationEditEcho{
			ID: item.ID, ProjectID: projectID, Kind: kind, Title: item.Title,
			Path: item.Path, Target: item.Target, UpdatedAt: item.UpdatedAt,
			PanelBlockID: panelID, PanelWidth: item.PanelWidth,
		},
		PanelAvail: panelAvail, PanelBlocks: blocks,

		L10n: h.editFactsOf(c.Request.Context(), projectID, id, query.Lang),
	})
}

func (h *navigationPageHandle) buildNavigationsData(c *gin.Context, query *navigationdto.NavigationsPageQuery) (*navigationdto.NavigationsPageResp, error) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	kind := normalizeNavKind(query.Kind)
	rows := make([]navigationdto.NavigationMenuRow, 0, 8)
	var groups []navigationcontract.SourceGroup
	if selected != "" {
		nodes, terr := h.navigations.Tree(ctx, selected, kind)
		if terr != nil {
			return nil, terr
		}
		flattenNavRows(nodes, 0, &rows)

		if groups, terr = h.navigations.SourceGroups(ctx, selected); terr != nil {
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
		Title: navigationsPageTitle, Projects: projects, SelectedProject: selected, Kind: kind,
		Rows: rows, ParentOptions: parents, SourceGroups: sourceGroups,

		MenuID: normalizeMenuFocus(query.Menu),
	}, nil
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
		ID: strings.TrimSpace(form.ID), ProjectID: strings.TrimSpace(form.ProjectID), Kind: strings.TrimSpace(form.Kind),
		Title: form.Title, Path: form.Path, Target: form.Target, UpdatedAt: form.ExpectedUpdatedAt,
		PanelBlockID: form.PanelBlockID, PanelWidth: form.PanelWidth,
	}
}

// bindNavEditForm 绑定导航编辑抽屉的表单；失败已按本域出口写出响应。
//
// 绑定走 binding.ParseForm（只读 body），不是同义绑定包装；
// 「缺少 id / 版本戳」的既有回显与提示仍由调用方决定。
func (h *navigationPageHandle) bindNavEditForm(c *gin.Context) (*navigationdto.PanelForm, bool) {
	form, err := binding.ParseForm[navigationdto.PanelForm](c)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", response.MsgText(c, navInvalidParamMsg))
		return nil, false
	}
	return form, true
}

// navEditMissingID 处理「表单没有 id」：动作页统一给失败结论。
func (h *navigationPageHandle) navEditMissingID(c *gin.Context, _ navigationdto.NavigationEditEcho) {
	navNotify(c, false, navInvalidParamMsg)
}

// navEditStaleVersion 处理「表单没带版本戳」：按既有出口写 400。
func navEditStaleVersion(c *gin.Context) {
	c.String(http.StatusBadRequest, "%s", response.MsgText(c, navInvalidParamMsg))
}

func (h *navigationPageHandle) NavigationUpdate(c *gin.Context) {
	form, ok := h.bindNavEditForm(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(form.ID)
	echo := navEditEchoOf(form)
	if id == "" {
		h.navEditMissingID(c, echo)
		return
	}
	if strings.TrimSpace(echo.UpdatedAt) == "" {
		navEditStaleVersion(c)
		return
	}
	if !h.navEditOwnedRow(c, echo) {
		return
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
	if _, err := h.navigations.Update(c.Request.Context(), req); err != nil {

		logger.Scene("page").With("id", id).Error(err, "更新导航项失败")
		h.navEditFailure(c, err, echo)
		return
	}
	navNotify(c, true, navDoneNotice)
}

var errPanelUnavailable = errors.New("面板块能力未装配")

type BlockPanelPort interface {
	List(ctx context.Context, req *blockcontract.ListReq) ([]blockcontract.BlockResp, error)
	Create(ctx context.Context, req *blockcontract.CreateReq) (*blockcontract.BlockResp, error)
}

func (h *navigationPageHandle) PanelSet(c *gin.Context) {
	form, ok := h.bindNavEditForm(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(form.ID)
	echo := navEditEchoOf(form)
	if id == "" {
		h.navEditMissingID(c, echo)
		return
	}
	if strings.TrimSpace(echo.UpdatedAt) == "" {
		navEditStaleVersion(c)
		return
	}
	if !h.navEditOwnedRow(c, echo) {
		return
	}

	blockID := strings.TrimSpace(form.PanelBlockID)
	req := &navigationdto.UpdateReq{ID: id, PanelBlockID: &blockID}
	if w := strings.TrimSpace(form.PanelWidth); w != "" {
		req.PanelWidth = &w
	}
	if v := strings.TrimSpace(form.ExpectedUpdatedAt); v != "" {
		req.ExpectedUpdatedAt = &v
	}
	if _, err := h.navigations.Update(c.Request.Context(), req); err != nil {
		logger.Scene("page").With("id", id).Error(err, "设置菜单悬浮面板失败")
		h.navEditFailure(c, err, echo)
		return
	}
	navNotify(c, true, navDoneNotice)
}

func (h *navigationPageHandle) PanelCreate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[navigationdto.PanelForm](c)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", response.MsgText(c, navInvalidParamMsg))
		return
	}
	projectID := strings.TrimSpace(form.ProjectID)
	kind := normalizeNavKind(form.Kind)
	title := strings.TrimSpace(form.Title)

	menuID := strings.TrimSpace(form.ID)
	if !h.navEditOwnedRow(c, navigationdto.NavigationEditEcho{ID: menuID, ProjectID: projectID, Kind: strings.TrimSpace(form.Kind)}) {
		return
	}
	if h.blocks == nil {
		logger.Scene("page").With("project", projectID).Error(errPanelUnavailable, "新建面板块失败：块能力未装配")
		navNotify(c, false, pageview.InternalMsg())
		return
	}
	name := panelBlockName(navTr(c), kind, title)
	created, err := h.blocks.Create(c.Request.Context(), &blockcontract.CreateReq{
		ProjectID: projectID, Name: name, Kind: "block",
	})
	if err != nil {
		logger.Scene("page").With("project_id", projectID).Error(err, "新建面板块失败")
		navNotify(c, false, navigationErrMsg(c, err))
		return
	}

	target := "/workbench?block=" + url.QueryEscape(created.ID)
	if back := navListBackMenu(c); back != "" {
		target += "&returnUrl=" + url.QueryEscape(back)
	}

	// 新建面板块是真实业务视图：提示由共享组件出，下一步链接由模板声明，
	// 不降成不含目标链接的纯提示，也不在 Go 里拼跳转页。
	pageview.RenderFragment(c, NavigationPanelCreatedTemplate, pageview.Objects(
		pageview.Object("Target", target),
	))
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
func (h *navigationPageHandle) editFactsOf(ctx context.Context, projectID, id, lang string) l10ncontract.EditFacts {
	if h.l10n == nil {
		return l10ncontract.EditFacts{}
	}
	facts, err := h.l10n.EditFacts(ctx, projectID, l10n.EntityNavigation, id, lang)
	if err != nil {
		return l10ncontract.EditFacts{}
	}
	return facts
}

func navListBack(c *gin.Context) string {
	return backpath.FromRequest(c.Request.URL.Query(), navigationListPath, "/admin", "navigation", "project", "kind")
}

func navListBackMenu(c *gin.Context) string {
	return backpath.FromRequest(c.Request.URL.Query(), navigationListPath, "/admin", "navigation", "project", "kind", "menu")
}

var navDoneNotice = navText{Key: navigationenums.ActionDone, Fallback: "操作已完成"}

// navNotify 只交成功/失败事实：成功走共享提示，失败走共享失败出口。
// 页面跳转由发起模板声明，后端不再携带回跳地址或标题。
func navNotify(c *gin.Context, ok bool, msg navText) {
	if ok {
		pageview.SuccessWith(c, pageview.SuccessFact{Key: msg.Key, Fallback: msg.Fallback, Args: msg.Args})
		return
	}
	pageview.FailMessage(c, navigationErrScene, msg.Key, msg.Fallback, msg.Args...)
}
