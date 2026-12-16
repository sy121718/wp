package pagehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	bulkids "go_wp/pkg/web/bulkids"
)

const (
	// PagesListPageTemplate 是页面管理列表整页模板。
	PagesListPageTemplate = "admin/page/pages"

	// PageNewPageTemplate 是新建页面整页模板。
	PageNewPageTemplate = "admin/page/page_new"

	// PageNewDrawerTemplate 是新建页面抽屉片段模板。
	PageNewDrawerTemplate = "admin/page/drawers/page_new.html"

	// PageDetailPageTemplate 是页面详情（只读）整页模板。
	PageDetailPageTemplate = "admin/page/page_detail"

	// ProjectsNewPageTemplate 是新建站点工程整页模板。
	ProjectsNewPageTemplate = "admin/page/project_new"

	// PagesStalePageTemplate 是全站待重建清单整页模板。
	PagesStalePageTemplate = "admin/page/pages_stale"

	// PageHistoryListTemplate 是工作台修订历史片段模板。
	PageHistoryListTemplate = "fragments/history_list"
)

// pageMsg 是页面侧的归口消息事实：key + 兜底文案，由模板或共享出口取词。
type pageMsg = facing.Msg

func pageMsgText(c *web.Ctx, m pageMsg) string {
	return response.MsgText(c, m)
}

// pageMsgErr 把消息事实转成错误事实，保留 key、兜底与位置参数。
func pageMsgErr(m pageMsg) error {
	key := strings.TrimSpace(m.Key)
	fallback := strings.TrimSpace(m.Fallback)
	if len(m.Args) > 0 {
		if key == "" {
			key = fallback
		}
		key += "|" + strings.Join(m.Args, "|")
	}
	if key == "" {
		key = fallback
	}
	if key == "" {
		return facing.New(response.InternalKey)
	}
	if fallback == "" {
		return facing.New(key)
	}
	return facing.NewMessage(key, fallback)
}

const pageErrScene = "page"

func pageErrMsg(c *web.Ctx, err error) pageMsg {
	return pageErrMsgOf(c, pageview.PageErrorFact(c, pageErrScene, err))
}

func pageErrMsgQuiet(c *web.Ctx, err error) pageMsg {
	return pageErrMsgOf(c, pageview.PageErrorFactQuiet(c, pageErrScene, err))
}

func pageErrMsgOf(c *web.Ctx, f pageview.ErrFact) pageMsg {
	if f.Key == "" {
		return pageMsg{}
	}
	if f.Tail != "" {
		if detail := pageDetailText(c, f.Tail); detail != "" {

			return pageMsg{Fallback: response.ArgsText(c, f.Key, f.Fallback, nil) + "：" + detail}
		}
	}
	return pageMsg{Key: f.Key, Fallback: f.Fallback}
}

func pageDetailText(c *web.Ctx, tail string) string {
	parts, ok := i18n.ParseErrorDetails(tail)
	if !ok {
		logger.Scene(pageErrScene).With("tail", i18n.DetailTailForLog(tail)).
			Warn("业务错误的补充说明不是登记的词条形态，已丢弃（不再原样透出）")
		return ""
	}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		fallback, registered := pageenums.ErrDetailFallbacks[p.Key]
		if !registered || fallback == "" {
			logger.Scene(pageErrScene).With("detail_key", p.Key).
				Warn("业务错误的补充说明词条未登记，已省略该段")
			continue
		}
		out = append(out, response.FillText(c, p.Key, fallback, p.Args))
	}
	return strings.Join(out, "；")
}

// pageJump 只交结果事实：成功走统一提示组件，失败走共享失败出口。
// 回跳由发起页面声明，本层不再构造整页跳转提示。
func pageJump(c *web.Ctx, ok bool, msg pageMsg) {
	if ok {
		pageview.SuccessWith(c, pageview.SuccessFact{Key: msg.Key, Fallback: msg.Fallback, Args: msg.Args})
		return
	}
	pageview.FailMessage(c, pageErrScene, msg.Key, msg.Fallback, msg.Args...)
}

func pageListJump(c *web.Ctx, ok bool, msg pageMsg) {
	pageJump(c, ok, msg)
}

func outcomeMsg(o pageenums.Outcome) pageMsg {
	return pageMsg{Key: o.Key, Fallback: o.Fallback, Args: o.Args}
}

func pageInternalMsg() pageMsg {
	f := pageview.InternalErrorFact()
	return pageMsg{Key: f.Key, Fallback: f.Fallback}
}

type pagesAdminHandle struct {
	pages          pagecontract.PageService
	projects       projectcontract.ProjectReader
	projectCreator projectcontract.ProjectCreator

	blocks blockcontract.BlockService

	blueprints blueprintcontract.BlueprintService
}

func NewPagesAdminHandle(pages pagecontract.PageService, projects projectcontract.ProjectReader,
	blocks blockcontract.BlockService, blueprints blueprintcontract.BlueprintService) *pagesAdminHandle {
	h := &pagesAdminHandle{pages: pages, projects: projects, blocks: blocks, blueprints: blueprints}
	if c, ok := projects.(projectcontract.ProjectCreator); ok {
		h.projectCreator = c
	}
	return h
}

func (h *pagesAdminHandle) projectCreatePort() projectcontract.ProjectCreator {
	if h.projectCreator != nil {
		return h.projectCreator
	}
	c, _ := h.projects.(projectcontract.ProjectCreator)
	return c
}

type PagesAdminHandle = pagesAdminHandle

func (h *pagesAdminHandle) blueprintOptions(ctx context.Context) []pagedto.BlueprintOption {
	if h.blueprints == nil {
		return nil
	}
	list, err := h.blueprints.List(ctx, &blueprintdto.ListReq{})
	if err != nil {
		logger.Scene("page").With("err", err).Warn("蓝图列表读取失败，新建页面表单不显示蓝图选项")
		return nil
	}
	out := make([]pagedto.BlueprintOption, 0, len(list))
	for _, b := range list {
		out = append(out, pagedto.BlueprintOption{ID: b.ID, Name: b.Name})
	}
	return out
}

func (h *pagesAdminHandle) PagesList(c *web.Ctx) {
	data, err := h.buildPagesData(c)
	if err != nil {
		data = &pagedto.PagesPageResp{
			Title: pageenums.MsgPagesTitle, Err: pageErrMsg(c, err),
		}
	}
	pageview.RenderPage(c, PagesListPageTemplate, data)
}

// PageNewPage 渲染新建页面整页：一个表单，不放列表与说明长文。
func (h *pagesAdminHandle) PageNewPage(c *web.Ctx) {
	data, ok := h.buildPageNewData(c)
	if !ok {
		return
	}
	pageview.RenderPage(c, PageNewPageTemplate, data)
}

// PageNewDrawer 渲染新建页面右侧抽屉片段。
func (h *pagesAdminHandle) PageNewDrawer(c *web.Ctx) {
	data, ok := h.buildPageNewData(c)
	if !ok {
		return
	}
	pageview.RenderFragment(c, PageNewDrawerTemplate, data)
}

func (h *pagesAdminHandle) buildPageNewData(c *web.Ctx) (*pagedto.PageNewPageResp, bool) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		pageview.FailScene(c, "project", err)
		return nil, false
	}
	query, qerr := binding.ParseQuery[pagedto.PageListQueryReq](c)
	if qerr != nil {
		pageview.FailParam(c, "page")
		return nil, false
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	return &pagedto.PageNewPageResp{
		Title: pageenums.MsgPagesTitle, Projects: projects, SelectedProject: selected,
		Blueprints: h.blueprintOptions(ctx),
	}, true
}

// ProjectNewPage 渲染新建站点工程整页。
func (h *pagesAdminHandle) ProjectNewPage(c *web.Ctx) {
	pageview.RenderPage(c, ProjectsNewPageTemplate, &pagedto.ProjectNewPageResp{
		Title: pageenums.MsgPagesTitle})
}

// PageDetailPage 渲染页面只读详情：事实与关联只读列表，编辑走独立入口。
func (h *pagesAdminHandle) PageDetailPage(c *web.Ctx) {
	req, err := binding.ParseQuery[pagedto.PageDetailPageQueryReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	ctx := c.Request().Context()
	projectID, err := h.resolvePageDetailProjectID(ctx, req)
	if err != nil {
		pageview.FailScene(c, "project", err)
		return
	}
	page, err := h.pages.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: req.ID})
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	view := &pagedto.PageDetailPageResp{
		Title: pageenums.MsgPagesTitle, ID: page.ID, ProjectID: page.ProjectID, Kind: page.Kind,
		DraftPath: page.DraftPath, Active: page.ActiveArtifactID != nil, Staged: page.StagedArtifactID != nil,
		Stale: page.Stale, Version: page.DraftVersion, UpdatedAt: page.UpdatedAt, Publications: page.Publications,
	}
	h.fillPageDetailMeta(ctx, page, view)
	pageview.RenderPage(c, PageDetailPageTemplate, view)
}

func (h *pagesAdminHandle) resolvePageDetailProjectID(ctx context.Context, req *pagedto.PageDetailPageQueryReq) (string, error) {
	if id := strings.TrimSpace(req.Project); id != "" {
		return id, nil
	}
	if id := strings.TrimSpace(req.ProjectID); id != "" {
		return id, nil
	}
	if h.projects == nil {
		return "", nil
	}
	projects, err := h.projects.List(ctx)
	if err != nil {
		return "", err
	}
	return projectcontract.PickSelected("", projects), nil
}

func (h *pagesAdminHandle) fillPageDetailMeta(ctx context.Context, page *pagedto.PageResp, view *pagedto.PageDetailPageResp) {
	if page.ActivePath != nil {
		view.ActivePath = *page.ActivePath
	}
	if projects, err := h.projects.List(ctx); err == nil {
		for _, p := range projects {
			if p.ID == page.ProjectID {
				view.ProjectName = p.Name
				break
			}
		}
	}
	states, err := h.pages.PageLangStates(ctx, page.ID)
	if err != nil {
		logger.Scene("page").With("pageId", page.ID).Error(err, "读取页面语言产出状态失败")
		return
	}
	for _, st := range states {
		view.LangStates = append(view.LangStates, pageDetailLangRow(st))
	}
}

func pageDetailLangRow(st pagedto.PageLangStateResp) pagedto.PageLangResp {
	row := pagedto.PageLangResp{
		Lang: st.Lang, IsDefault: st.IsDefault, Excluded: st.Excluded, Published: st.Published,
	}
	row.StatusKey, row.StatusFallback = pageenums.LangStatusLabel(pageenums.LangStatusOf(st.Excluded, st.Published))
	if st.IsDefault {
		row.NoteKey, row.NoteFallback = pageenums.LangNoteDefault, "站点默认语言，始终产出"
	}
	return row
}

const staleFullListLimit = 500

// PagesStalePage 渲染全站待重建清单整页：支持按工程与路径关键字筛选、勾选或一键重建。
func (h *pagesAdminHandle) PagesStalePage(c *web.Ctx) {
	query, err := binding.ParseQuery[pagedto.PagesStaleQueryReq](c)
	if err != nil {
		query = &pagedto.PagesStaleQueryReq{}
	}
	view := h.buildPagesStaleData(c.Request().Context(), query)
	pageview.RenderPage(c, PagesStalePageTemplate, view)
}

func (h *pagesAdminHandle) buildPagesStaleData(ctx context.Context, query *pagedto.PagesStaleQueryReq) *pagedto.PagesStalePageResp {
	projects, _ := h.projects.List(ctx)
	projectID := strings.TrimSpace(query.Project)
	keyword := strings.TrimSpace(query.Keyword)
	pg, limit := pagination.ParsePageParams(query.Page, query.Limit)
	overview := h.staleScopeOverview(ctx, projectID, keyword, pg, limit)
	return &pagedto.PagesStalePageResp{
		Title:           pageenums.MsgPagesTitle,
		Available:       overview.Available,
		Projects:        projects,
		SelectedProject: projectID,
		FilterKeyword:   keyword,
		Rows:            overview.Rows,
		Total:           overview.Total,
		Limit:           overview.Limit,
		Truncated:       overview.Truncated,
		Pagination:      overview.Pagination,
	}
}

// PagesStaleRebuild 触发待重建清单页面的重新构建与发布。
func (h *pagesAdminHandle) PagesStaleRebuild(c *web.Ctx) {
	form, err := binding.ParseForm[pagedto.PagesStaleRebuildFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	msg, rerr := h.rebuildStaleForm(c.Request().Context(), form)
	if rerr != nil {
		pageview.FailScene(c, pageErrScene, rerr)
		return
	}
	pageListJump(c, true, msg)
}

type stalePageIDsLister interface {
	ListStalePageIDs(ctx context.Context, projectID string) ([]string, error)
}

func (h *pagesAdminHandle) rebuildStaleForm(ctx context.Context, form *pagedto.PagesStaleRebuildFormReq) (pageMsg, error) {
	ids := cleanPageIDs(form.IDs)
	if strings.TrimSpace(form.All) == "1" || strings.EqualFold(strings.TrimSpace(form.All), "true") {
		projectID := strings.TrimSpace(form.ProjectID)
		if lister, ok := h.pages.(stalePageIDsLister); ok {
			list, err := lister.ListStalePageIDs(ctx, projectID)
			if err != nil {
				return pageMsg{}, err
			}
			ids = cleanPageIDs(list)
		} else {
			res, err := h.pages.ListStalePages(ctx, &pagecontract.StalePageListReq{ProjectID: projectID, Limit: staleFullListLimit})
			if err != nil {
				return pageMsg{}, err
			}
			if res != nil {
				raw := make([]string, 0, len(res.Pages))
				for i := range res.Pages {
					raw = append(raw, res.Pages[i].ID)
				}
				ids = cleanPageIDs(raw)
			}
		}
	}
	if len(ids) == 0 {
		return pageMsg{}, facing.New(pagesStaleNoneKey)
	}
	if err := h.pages.RebuildStale(ctx, ids); err != nil {
		return pageMsg{}, err
	}
	return pageMsg{Key: pagesStaleRebuiltKey, Fallback: "已重建 {0} 个页面", Args: []string{strconv.Itoa(len(ids))}}, nil
}

type pageListPager interface {
	ListPaged(ctx context.Context, req *pagecontract.ListReq) (*pagination.Result[pagedto.PageResp], error)
}

func (h *pagesAdminHandle) listPagesPaged(ctx context.Context, req *pagecontract.ListReq) ([]pagedto.PageResp, pagination.Page, error) {
	if pager, ok := h.pages.(pageListPager); ok {
		res, err := pager.ListPaged(ctx, req)
		if err != nil {
			return nil, pagination.Page{}, err
		}
		if res == nil {
			return nil, pagination.Page{}, nil
		}
		return res.Items, res.Paging(), nil
	}
	pages, err := h.pages.List(ctx, req)
	if err != nil {
		return nil, pagination.Page{}, err
	}
	return pages, pagination.Page{Total: int64(len(pages)), Page: 1, Limit: max(req.Limit, 20)}, nil
}

func (h *pagesAdminHandle) buildPagesData(c *web.Ctx) (*pagedto.PagesPageResp, error) {
	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}

	// 还没有工程是正常的首次进入，不用空工程 ID 查询页面或发布状态。
	// 全站待重建仍给出确定的空态：模板用 isset 判断该键，缺键会让区块整块消失而不是显示「没有待重建」。
	if len(projects) == 0 {
		return emptyPagesData(projects), nil
	}

	filter, projectID, filteredProject, themeID := h.pageListScope(c, projects)
	pg, limit := pagination.ParsePageParams(filter.Page, filter.Limit)

	statuses := mergePageQueryStrings(filter.Status, filter.Statuses)
	statusSingle := singlePageQueryString(statuses)
	pages, paging, err := h.listPagesPaged(ctx, &pagecontract.ListReq{
		ProjectID: projectID, ThemeID: themeID,
		Lang: filter.Lang, LangState: filter.State,
		Keyword: filter.Keyword, Status: statusSingle, Statuses: statuses,
		Page: pg, Limit: limit,
	})
	if err != nil {
		return nil, err
	}
	langOptions, langStates, selectedLang := pageListLangFilter(h.enabledLangsOf(ctx, projectID), filter.Lang, filter.State)
	receiptPending, receiptOldest, receiptLast := h.receiptBacklog(ctx)
	resp := &pagedto.PagesPageResp{
		Title: pageenums.MsgPagesTitle, Projects: projects, Pages: h.pageRowsOf(pages),
		SelectedProject: projectID, FilteredProject: filteredProject,
		LangOptions: langOptions, LangStateOptions: langStates, SelectedLang: selectedLang, FilteredLang: selectedLang != "",
		FilterKeyword: strings.TrimSpace(filter.Keyword), FilterStatus: statusSingle, FilterStatuses: statuses,
		Pagination: paging, Blueprints: h.blueprintOptions(ctx),
		ReceiptPending: receiptPending, ReceiptOldest: receiptOldest, ReceiptLastConverge: receiptLast,
		ReceiptAlert: receiptPending > 0, ReceiptKnown: true, StaleOverview: h.staleOverview(ctx),
	}
	resp.HasFilter = resp.ComputeHasFilter()
	return resp, nil
}

func singlePageQueryString(vals []string) string {
	if len(vals) == 1 {
		return vals[0]
	}
	return ""
}

func mergePageQueryStrings(single string, list []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(list)+1)
	if v := strings.TrimSpace(single); v != "" {
		seen[v] = struct{}{}
		out = append(out, v)
	}
	for _, raw := range list {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// emptyPagesData 是首次进入、尚无工程时的确定空态（含全站待重建空态）。
func emptyPagesData(projects []projectcontract.ProjectResp) *pagedto.PagesPageResp {
	return &pagedto.PagesPageResp{
		Title: pageenums.MsgPagesTitle, Projects: projects, Pages: []pagedto.PageRowResp{},
		StaleOverview: emptyStaleOverview(),
	}
}

// pageListScope 解析筛选、选定工程并取该工程当前主题；筛选参数非法时按无筛选渲染。
func (h *pagesAdminHandle) pageListScope(c *web.Ctx, projects []projectcontract.ProjectResp) (*pagedto.PageListQueryReq, string, bool, string) {
	filter, err := binding.ParseQuery[pagedto.PageListQueryReq](c)
	if err != nil {
		logger.Scene("page").With("err", err).Warn("页面列表筛选参数解析失败，按无筛选渲染")
		filter = &pagedto.PageListQueryReq{}
	}
	wantProject := strings.TrimSpace(filter.Project)
	if wantProject == "" {
		wantProject = strings.TrimSpace(filter.ProjectID)
	}
	projectID, filteredProject := focusProjectID(projects, wantProject)
	themeID := ""
	if projectID != "" {
		if theme, err := h.projects.GetActiveTheme(c.Request().Context(), projectID); err == nil && theme != nil {
			themeID = theme.ID
		}
	}
	return filter, projectID, filteredProject, themeID
}

func (h *pagesAdminHandle) pageRowsOf(pages []pagedto.PageResp) []pagedto.PageRowResp {
	rows := make([]pagedto.PageRowResp, 0, len(pages))
	for _, p := range pages {
		row := pagedto.PageRowResp{
			ID: p.ID, ProjectID: p.ProjectID, Kind: p.Kind,
			DraftPath: p.DraftPath, Publications: p.Publications, Active: p.ActiveArtifactID != nil,
			Staged: p.StagedArtifactID != nil, Stale: p.Stale,
			Version: p.DraftVersion, UpdatedAt: p.UpdatedAt,
		}
		if p.ActivePath != nil {
			row.ActivePath = *p.ActivePath
		}

		if p.LangStatus != "" {
			row.LangScope = p.LangStatus
			row.LangStatusKey, row.LangStatusFb = pageenums.LangStatusLabel(p.LangStatus)
		}
		rows = append(rows, row)
	}
	return rows
}

func pageListLangFilter(langs []string, wantLang, wantState string) (options []pagedto.PageListLangOptionResp, states []pagedto.PageListStateOptionResp, selected string) {
	langs = dedupeLangs(langs)
	if len(langs) <= 1 {
		return nil, nil, ""
	}
	defaultLang := i18n.GetDefaultLang()

	wantLang = strings.TrimSpace(wantLang)
	for i := range langs {
		if strings.EqualFold(langs[i], wantLang) {
			selected = langs[i]
			break
		}
	}
	options = make([]pagedto.PageListLangOptionResp, 0, len(langs))
	for i := range langs {
		options = append(options, pagedto.PageListLangOptionResp{
			Value: langs[i], Label: langs[i],
			Default: langs[i] == defaultLang, Active: langs[i] == selected,
		})
	}
	states = pageListStateOptions(wantState)
	return options, states, selected
}

func pageListStateOptions(want string) []pagedto.PageListStateOptionResp {
	active := pageenums.LangStatusParse(want, pageenums.LangStatusPublished)
	order := []string{pageenums.LangStatusPublished, pageenums.LangStatusDraft, pageenums.LangStatusExcluded}
	out := make([]pagedto.PageListStateOptionResp, 0, len(order))
	for _, status := range order {
		key, fallback := pageenums.LangStatusLabel(status)
		out = append(out, pagedto.PageListStateOptionResp{
			Value: status, Key: key, Fallback: fallback, Active: status == active,
		})
	}
	return out
}

func dedupeLangs(langs []string) []string {
	seen := make(map[string]bool, len(langs))
	out := make([]string, 0, len(langs))
	for _, lang := range langs {
		lang = strings.TrimSpace(lang)
		if lang == "" || seen[lang] {
			continue
		}
		seen[lang] = true
		out = append(out, lang)
	}
	return out
}

func focusProjectID(projects []projectcontract.ProjectResp, want string) (id string, filtered bool) {
	want = strings.TrimSpace(want)
	if want != "" {
		for i := range projects {
			if projects[i].ID == want {
				return projects[i].ID, true
			}
		}
	}
	if len(projects) == 0 {
		return "", false
	}
	return projects[0].ID, false
}

func (h *pagesAdminHandle) CreateProject(c *web.Ctx) {
	req, err := binding.ParseForm[pagedto.ProjectCreateFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		pageview.FailMessage(c, pageErrScene, pagesLocalNoticeProjectNameRequired.Key, pagesLocalNoticeProjectNameRequired.Fallback)
		return
	}
	settings := json.RawMessage("{}")
	if dom := strings.TrimSpace(req.Domain); dom != "" {
		if raw, merr := json.Marshal(projectcontract.SiteSettings{Domain: dom}); merr == nil {
			settings = raw
		}
	}
	project, err := h.projectCreatePort().Create(c.Request().Context(), &projectcontract.CreateReq{
		Name:        name,
		Settings:    settings,
		DefaultLang: strings.TrimSpace(req.DefaultLang),
		ThemeName:   strings.TrimSpace(req.ThemeName),
	})
	if err != nil {
		pageview.FailScene(c, "project", err)
		return
	}
	pageview.RenderFragment(c, "admin/page/components/project_created.html", &pagedto.ProjectCreatedResp{Project: *project})
}

func (h *pagesAdminHandle) CreatePage(c *web.Ctx) {
	req, err := binding.ParseForm[pagedto.PageCreateFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(req.ProjectID)
	path := strings.TrimSpace(req.DraftPath)

	if projectID == "" {
		pageview.FailScene(c, pageErrScene, pageenums.Err(pageenums.ErrProjectRequired))
		return
	}
	if path == "" {
		pageview.FailMessage(c, pageErrScene, pagesLocalNoticePathRequired.Key, pagesLocalNoticePathRequired.Fallback)
		return
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	page, err := h.pages.Create(c.Request().Context(), &pagecontract.CreateReq{
		ProjectID:         projectID,
		Kind:              "home",
		ContentTargetType: "none",
		DraftPath:         path,
		DraftDocument:     json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[]}`),
		BlueprintID:       strings.TrimSpace(req.BlueprintID),
	})
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	pageview.RenderFragment(c, "admin/page/components/page_created.html", &pagedto.PageCreatedResp{Page: page})
}

func (h *pagesAdminHandle) DeletePage(c *web.Ctx) {
	req, err := binding.ParseForm[pagedto.PageDeleteFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		pageListJump(c, false, pagesLocalNoticeMissingID)
		return
	}
	if err := h.pages.Delete(c.Request().Context(), &pagecontract.DeleteReq{ID: id}); err != nil {
		logger.Scene("page").With("pageId", id).Error(err, "删除页面失败")

		pageListJump(c, false, pageErrMsgQuiet(c, err))
		return
	}
	pageListJump(c, true, pageDeletedMsg())
}

// PagesBulkDelete 是勾选多页的批量删除：一次 Service 调用、同一事务整批删除。
// 原始 ids 原样交给 service（去重、上限、形状与引用复核都归 service），
// 控制器不预过滤也不统计跳过数 —— 要么全成，要么整批拒绝。
func (h *pagesAdminHandle) PagesBulkDelete(c *web.Ctx) {
	form, err := binding.ParseForm[pagedto.PageBulkDeleteFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	if err := h.pages.BulkDelete(c.Request().Context(), &pagedto.BulkDeleteReq{IDs: form.IDs}); err != nil {
		// 交原始错误事实：拒绝状态码（404 / 409）与逐条明细都在它上面，
		// 先转成消息再走出口会把状态码压成 400。
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	pageListJump(c, true, pageDeletedMsg())
}

// PagesBulkPublish 是勾选多页的批量发布：逐页发布全部启用语言。
func (h *pagesAdminHandle) PagesBulkPublish(c *web.Ctx) {
	form, err := binding.ParseForm[pagedto.PageBulkPublishFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	msg, perr := h.bulkPublishPages(c.Request().Context(), form.IDs)
	if perr != nil {
		pageview.FailScene(c, pageErrScene, perr)
		return
	}
	pageListJump(c, true, msg)
}

func (h *pagesAdminHandle) bulkPublishPages(ctx context.Context, rawIDs []string) (pageMsg, error) {
	ids := cleanPageIDs(rawIDs)
	if len(ids) == 0 {
		return pageMsg{}, facing.New(pagesBulkPubNoneKey)
	}
	published := 0
	for _, id := range ids {
		res, err := h.pages.PublishAllLanguages(ctx, &pagecontract.PublishReq{ID: id})
		if err != nil {
			return pageMsg{}, err
		}
		if res == nil || hasPublishLangFailure(res.Results) {
			return pageMsg{}, facing.New(pagesBulkPubFailKey)
		}
		published++
	}
	return pageMsg{Key: pagesBulkPubDoneKey, Fallback: "已发布 {0} 个页面", Args: []string{strconv.Itoa(published)}}, nil
}

func hasPublishLangFailure(results []pagedto.LangPublishResp) bool {
	for i := range results {
		if results[i].Status == "failed" {
			return true
		}
	}
	return false
}

func cleanPageIDs(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		id := strings.TrimSpace(item)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

const (
	pagesStaleNoneKey    = "pgStaleNoneSel"
	pagesStaleRebuiltKey = "pgStaleRebuilt"
	pagesBulkPubDoneKey  = "pgBulkPubDone"
	pagesBulkPubNoneKey  = "pgBulkPubNone"
	pagesBulkPubFailKey  = "pgBulkPubFail"
)

func pageDeletedMsg() pageMsg {
	return outcomeMsg(pageenums.PagesBulkDeleteOutcome(1, 0))
}

var (
	pagesLocalNoticeMissingID = pageMsg{Key: pageenums.BulkPageMissingID, Fallback: "缺少页面 id，未执行删除。"}

	pagesLocalNoticeProjectNameRequired = pageMsg{Key: pageenums.PageFormProjectNameRequired, Fallback: "站点工程名称不能为空，未创建。"}

	pagesLocalNoticePathRequired = pageMsg{Key: pageenums.PageFormPathRequired, Fallback: "页面路径不能为空，未创建。"}
)

func pageBulkIDsMsg(c *web.Ctx, err error) pageMsg {
	var tooMany *bulkids.IDsError
	if !errors.As(err, &tooMany) {

		logger.Scene(pageErrScene).With("path", c.Request().URL.Path).
			Error(err, "批量 id 读取失败：未命中受控错误，只对外给归口文案")
		return pageInternalMsg()
	}
	logger.Scene(pageErrScene).With("path", c.Request().URL.Path).
		With("count", tooMany.Count).With("max", tooMany.Max).
		Warn("批量操作被拒：提交的 id 数量超过上限")
	return pageMsg{Key: bulkids.MsgTooMany, Fallback: bulkids.TooManyTemplate}.
		WithArgs(strconv.Itoa(tooMany.Max), strconv.Itoa(tooMany.Count))
}

type Handle struct {
	svc pagecontract.PageService
}

func NewHandle(svc pagecontract.PageService) *Handle {
	return &Handle{svc: svc}
}

func (h *Handle) Create(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.CreateReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.Create(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgPageCreated, res)
}

func (h *Handle) Detail(c *web.Ctx) {
	req, err := binding.ParseQuery[pagedto.DetailReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.Detail(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgPageDetail, res)
}

func (h *Handle) List(c *web.Ctx) {
	req, err := binding.ParseQuery[pagedto.ListReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) SaveDraft(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.SaveDraftReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.SaveDraft(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgDraftSaved, res)
}

func (h *Handle) Build(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.BuildReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.Build(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgBuildReady, res)
}

func (h *Handle) Publish(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.PublishReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	if req.AllLangs {

		res, err := h.svc.PublishAllLanguages(c.Request().Context(), req)
		if err != nil {
			pageview.FailScene(c, pageErrScene, err)
			return
		}
		response.SuccessWithMessage(c, pageenums.MsgPublished, res)
		return
	}
	res, err := h.svc.Publish(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgPublished, res)
}

func (h *Handle) RebuildArtifact(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.RebuildArtifactReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.RebuildArtifact(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) GarbageCollectArtifacts(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.GCArtifactsReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.GarbageCollectArtifacts(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) SEOPatrol(c *web.Ctx) {
	req, err := binding.ParseQuery[pagedto.SEOPatrolReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.SEOPatrol(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) AuditPublication(c *web.Ctx) {
	res, err := h.svc.AuditPublication(c.Request().Context())
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) Rollback(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.RollbackReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.Rollback(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgRollbackDone, res)
}

func (h *Handle) UpdateURL(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.UpdateURLReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.UpdateURL(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgURLUpdated, res)
}

func (h *Handle) Delete(c *web.Ctx) {
	req, err := binding.ParseJSON[pagedto.DeleteReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	if err := h.svc.Delete(c.Request().Context(), req); err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgPageDeleted, nil)
}

func (h *Handle) ListRevisions(c *web.Ctx) {
	req, err := binding.ParseQuery[pagedto.RevisionReq](c)
	if err != nil {
		pageview.FailParam(c, pageErrScene)
		return
	}
	res, err := h.svc.ListRevisions(c.Request().Context(), req)
	if err != nil {
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgRevisionsListed, res)
}

func (h *pagesAdminHandle) HistoryPanel(c *web.Ctx) {
	// 工作台面板发的是 urlencoded 表单（app-panels/history.js），只读 body、不合并 query。
	req, err := binding.ParseForm[pagedto.PageHistoryRestoreFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, err)
		return
	}
	pageID := strings.TrimSpace(req.PageID)

	view := &pagedto.PageHistoryListResp{Revisions: []pagedto.HistoryRowResp{}, Error: pageMsg{}}
	if pageID != "" && h.pages != nil {
		revs, err := h.pages.ListRevisions(c.Request().Context(), &pagecontract.RevisionReq{PageID: pageID})
		if err != nil {
			view.Error = pageMsg{Key: pageenums.HistoryLoadFailed, Fallback: "加载失败"}
		} else {
			views := make([]pagedto.HistoryRowResp, 0, len(revs))
			for _, r := range revs {
				views = append(views, pagedto.HistoryRowResp{
					Version: r.Version, Path: r.DraftPath,
					CreatedAt: r.CreatedAt,
				})
			}
			view.Revisions = views
		}
	}
	pageview.RenderBare(c, PageHistoryListTemplate, view)
}

func (h *pagesAdminHandle) HistoryRestore(c *web.Ctx) {
	ctx := c.Request().Context()
	req, err := binding.ParseForm[pagedto.PageHistoryRestoreFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, err)
		return
	}
	pageID := strings.TrimSpace(req.PageID)
	version, err := strconv.ParseInt(strings.TrimSpace(req.Version), 10, 64)
	if pageID == "" || err != nil || h.pages == nil {

		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, facing.New(pageenums.ErrInvalidParam))
		return
	}
	revs, err := h.pages.ListRevisions(ctx, &pagecontract.RevisionReq{PageID: pageID})
	if err != nil {
		logger.Scene("page").With("page_id", pageID).Error(err, "读取页面修订失败")
		pageview.FailStatus(c, http.StatusInternalServerError, pageErrScene, facing.New(response.InternalKey))
		return
	}
	var target *pagecontract.RevisionResp
	for i := range revs {
		if revs[i].Version == version {
			target = &revs[i]
			break
		}
	}
	if target == nil {
		pageview.FailStatus(c, http.StatusNotFound, pageErrScene, facing.New(pageenums.ErrRevisionNotFound))
		return
	}
	page, err := h.pageOf(c, pageID)
	if err != nil {
		pageview.FailStatus(c, http.StatusNotFound, pageErrScene, facing.New(pageenums.ErrPageNotFound))
		return
	}
	res, err := h.pages.SaveDraft(ctx, &pagecontract.SaveDraftReq{
		ID: pageID, ExpectedVersion: page.DraftVersion,
		DraftPath: target.DraftPath, DraftDocument: target.DraftDocument,
	})
	if err != nil {

		logger.Scene("page").With("page_id", pageID).Error(err, "恢复页面修订失败")
		pageview.FailStatus(c, http.StatusConflict, pageErrScene, facing.New(pageenums.ErrDraftVersionConflict))
		return
	}
	response.Success(c, map[string]any{"draftVersion": res.DraftVersion})
}

type receiptBacklogObserver interface {
	PendingReceiptBacklog(ctx context.Context) (pending int64, oldestAge time.Duration, lastConvergeAt time.Time, err error)
}

func (h *pagesAdminHandle) receiptBacklog(ctx context.Context) (pending int64, oldest string, last *utils.JSONTime) {
	observer, ok := h.pages.(receiptBacklogObserver)
	if !ok {
		return 0, "", nil
	}
	count, oldestAge, lastConvergeAt, err := observer.PendingReceiptBacklog(ctx)
	if err != nil {
		logger.Scene("page").With("err", err).Warn("读取待收敛发布回执失败（列表页不显示回执状态）")
		return 0, "", nil
	}
	if count > 0 && oldestAge > 0 {
		oldest = formatReceiptAge(oldestAge)
	}

	if !lastConvergeAt.IsZero() {
		last = utils.NewJSONTimePtr(&lastConvergeAt)
	}
	return count, oldest, last
}

func formatReceiptAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
	}
}

const staleOverviewLimit = 8

// emptyStaleOverview 是「确认没有待重建页面」的空态事实，不是读取失败。
func emptyStaleOverview() *pagedto.StaleOverviewResp {
	return &pagedto.StaleOverviewResp{
		Available: true, Total: 0, Pages: []pagedto.StaleItemResp{},

		Limit: staleOverviewLimit, Truncated: false,
	}
}

func (h *pagesAdminHandle) staleOverview(ctx context.Context) *pagedto.StaleOverviewResp {
	o := h.staleScopeOverview(ctx, "", "", 0, staleOverviewLimit)
	return &pagedto.StaleOverviewResp{
		Available: o.Available, Total: o.Total, Pages: o.Rows,
		Limit: o.Limit, Truncated: o.Truncated,
	}
}

func (h *pagesAdminHandle) staleScopeOverview(ctx context.Context, projectID, keyword string, page, limit int) *pagedto.PagesStalePageResp {
	unavailable := &pagedto.PagesStalePageResp{
		Available: false, Total: 0, Rows: []pagedto.StaleItemResp{},
		Limit: 0, Truncated: false,
	}
	if h == nil || h.pages == nil {

		return unavailable
	}
	res, err := h.pages.ListStalePages(ctx, &pagecontract.StalePageListReq{
		ProjectID:  projectID,
		Keyword:    keyword,
		Page:       page,
		Limit:      limit,
		Descending: true,
	})
	if err != nil {
		if errors.Is(err, pageservice.ErrProjectRequired) {
			e := emptyStaleOverview()
			return &pagedto.PagesStalePageResp{Available: true, Rows: []pagedto.StaleItemResp{}, Limit: e.Limit}
		}
		logger.Scene("page").With("err", err).Warn("读取全站待重建清单失败（页面列表页的该区块显示为不可用）")
		return unavailable
	}
	if res == nil {

		logger.Scene("page").Warn("全站待重建清单返回空结果（契约实现异常）")
		return unavailable
	}
	items := make([]pagedto.StaleItemResp, 0, len(res.Pages))
	for i := range res.Pages {
		stage, at := rebuildFailureFact(res.Pages[i].RebuildFailedStage, res.Pages[i].RebuildFailedAt)
		items = append(items, pagedto.StaleItemResp{
			ID:                  res.Pages[i].ID,
			ProjectID:           res.Pages[i].ProjectID,
			Path:                strings.TrimSpace(res.Pages[i].Path),
			ProjectName:         strings.TrimSpace(res.Pages[i].ProjectName),
			Published:           res.Pages[i].Published,
			FailedStageKey:      stage.Key,
			FailedStageFallback: stage.Fallback,
			FailedAt:            at,
		})
	}
	return &pagedto.PagesStalePageResp{
		Available:  true,
		Total:      res.Total,
		Rows:       items,
		Limit:      res.Limit,
		Truncated:  res.Truncated,
		Pagination: res.Pagination,
	}
}

func rebuildFailureFact(stage string, at *utils.JSONTime) (pageMsg, *utils.JSONTime) {
	stage = strings.TrimSpace(stage)
	if stage == "" && at == nil {
		return pageMsg{}, nil
	}

	key, fallback := pageenums.RebuildStageLabel(stage)
	return pageMsg{Key: key, Fallback: fallback}, at
}
