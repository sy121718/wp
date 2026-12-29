package pagehttp

import (
	"context"
	"errors"
	"fmt"
	pagination "go_wp/pkg/pagination"
	"strconv"
	"strings"
	"time"

	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"

	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	bulkids "go_wp/pkg/web/bulkids"
)

// pageMsg 是页面侧的归口消息事实：key + 兜底文案，由模板或共享出口取词。
type pageMsg = facing.Msg

const pageErrScene = "page"

func pageMsgErr(msg pageMsg) error {
	return facing.WithFallback(pageenums.Err(msg.Key), msg.Fallback)
}

func outcomeMsg(o pageenums.Outcome) pageMsg {
	return pageMsg{Key: o.Key, Fallback: o.Fallback, Args: o.Args}
}

func pageInternalMsg() pageMsg {
	f := pageview.InternalErrorFact()
	return pageMsg{Key: f.Key, Fallback: f.Fallback}
}

type pageReports interface {
	ListPaged(ctx context.Context, req *pagedto.ListReq) (*pagination.Result[pagedto.PageResp], error)
	ListStalePages(ctx context.Context, req *pagedto.StalePageListReq) (res *pagedto.StalePageListResp, err error)
	ListRevisions(ctx context.Context, req *pagedto.RevisionReq) (res []pagedto.RevisionResp, err error)
	UntranslatedPageLangs(ctx context.Context, projectID string) (rows []pagedto.TranslationMissResp, err error)
}

type pagesAdminHandle struct {
	pages          pageReports
	service        *pageservice.Service
	projects       projectcontract.ProjectReader
	projectCreator projectcontract.ProjectCreator
	sites          projectcontract.SiteReader

	blocks blockcontract.BlockService

	blueprints blueprintcontract.BlueprintService
}

func NewPagesAdminHandle(pages *pageservice.Service, projects projectcontract.ProjectReader,
	blocks blockcontract.BlockService, blueprints blueprintcontract.BlueprintService) *pagesAdminHandle {
	h := &pagesAdminHandle{pages: pages, service: pages, projects: projects, blocks: blocks, blueprints: blueprints}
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

func (h *pagesAdminHandle) PagesList(c *web.Ctx) (any, error) {
	return h.buildPagesData(c)
}

// PageNew 为整页和抽屉提供同一份新建表单数据。
func (h *pagesAdminHandle) PageNew(c *web.Ctx) (any, error) {
	query, err := binding.Query[pagedto.PageListQueryReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()

	projects, err := h.projects.List(ctx)
	if err != nil {
		c.SetScene("project")
		return nil, err
	}

	scope, err := pageservice.ResolvePageScope(ctx, projects, h.sites, query, true)
	if err != nil {
		return nil, err
	}

	options, err := pageservice.NewPageBlueprints(ctx, h.blueprints, scope)
	if err != nil {
		return nil, err
	}
	return &pagedto.PageNewPageResp{
		Title: pageenums.MsgPagesTitle, Projects: projects, SelectedProject: scope.ProjectID,
		Sites: scope.Sites, SelectedSiteID: scope.SiteID,
		Blueprints: options,
	}, nil
}

// ProjectNewPage 渲染新建站点工程整页。
func (h *pagesAdminHandle) ProjectNewPage(c *web.Ctx) (any, error) {
	return &pagedto.ProjectNewPageResp{
		Title: pageenums.MsgPagesTitle,
	}, nil
}

// PageDetailPage 渲染页面只读详情：事实与关联只读列表，编辑走独立入口。
func (h *pagesAdminHandle) PageDetailPage(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.PageDetailPageQueryReq](c)
	if err != nil {
		return nil, err
	}

	ctx := c.Context()

	projectID, err := h.resolvePageDetailProjectID(ctx, req)
	if err != nil {
		c.SetScene("project")
		return nil, err
	}

	page, err := h.service.Detail(ctx, &pagedto.DetailReq{ProjectID: projectID, ID: req.ID})
	if err != nil {
		return nil, err
	}

	view := &pagedto.PageDetailPageResp{
		Title: pageenums.MsgPagesTitle, ID: page.ID, ProjectID: page.ProjectID, Kind: page.Kind,
		DraftPath: page.DraftPath, Active: page.ActiveArtifactID != nil, Staged: page.StagedArtifactID != nil,
		Stale: page.Stale, Version: page.DraftVersion, UpdatedAt: page.UpdatedAt, Publications: page.Publications,
	}
	h.fillPageDetailMeta(ctx, page, view)

	return view, nil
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
	states, err := h.service.PageLangStates(ctx, page.ID)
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

// PagesStalePage 渲染全站待重建清单整页：支持按工程与路径关键字筛选、勾选或一键重建。
func (h *pagesAdminHandle) PagesStalePage(c *web.Ctx) (any, error) {
	query, err := binding.Query[pagedto.PagesStaleQueryReq](c)
	if err != nil {
		return nil, err
	}
	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(query.Project)
	if projectID == "" && len(projects) == 1 {
		projectID = strings.TrimSpace(projects[0].ID)
	}
	keyword := strings.TrimSpace(query.Keyword)

	overview, err := h.staleScopeOverview(ctx, &pagecontract.StalePageListReq{ProjectID: projectID, Keyword: keyword, Page: query.Page, Limit: query.Limit, Paged: true, Descending: true})
	if err != nil {
		return nil, err
	}
	overview.Title, overview.Projects = pageenums.MsgPagesTitle, projects
	overview.SelectedProject, overview.FilterKeyword = projectID, keyword
	return overview, nil
}

// PagesStaleRebuild 触发待重建清单页面的重新构建与发布。
func (h *pagesAdminHandle) PagesStaleRebuild(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[pagedto.PagesStaleRebuildFormReq](c)
	if err != nil {
		return nil, err
	}
	count, err := h.service.RebuildStaleSelection(c.Context(), form)
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, facing.New(pagesStaleNoneKey)
	}
	return web.SuccessMessage(pagesStaleRebuiltKey, "已提交 {0} 个页面的重建任务", strconv.Itoa(count)), nil
}

func (h *pagesAdminHandle) buildPagesData(c *web.Ctx) (*pagedto.PagesPageResp, error) {
	ctx := c.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}

	// 还没有工程是正常的首次进入，不用空工程 ID 查询页面或发布状态。
	// 全站待重建仍给出确定的空态：模板用 isset 判断该键，缺键会让区块整块消失而不是显示「没有待重建」。
	if len(projects) == 0 {
		return emptyPagesData(projects), nil
	}

	filter, err := binding.Query[pagedto.PageListQueryReq](c)
	if err != nil {
		return nil, err
	}
	scope, err := pageservice.ResolvePageScope(ctx, projects, h.sites, filter, false)
	if err != nil {
		return nil, err
	}
	projectID := scope.ProjectID

	langOptions, selectedLang := pageservice.PageListLanguages(h.enabledLangsOf(ctx, projectID), filter.Lang)
	req, hasFilter := pageservice.PageListFilter(filter, projectID, scope.SiteID, "", selectedLang)
	result, err := h.pages.ListPaged(ctx, req)
	if err != nil {
		return nil, err
	}

	receiptPending, receiptOldest, receiptLast := h.receiptBacklog(ctx)
	resp := &pagedto.PagesPageResp{
		Title: pageenums.MsgPagesTitle, Projects: projects, Sites: scope.Sites, Pages: pageservice.PageListRows(result.Items, req.Lang),
		SelectedProject: projectID, SelectedSiteID: scope.SiteID, FilteredProject: scope.Filtered,
		LangOptions: langOptions, SelectedState: req.LangState, SelectedLang: selectedLang, FilteredLang: selectedLang != "",
		FilterKeyword: req.Keyword, FilterStatus: req.Status, FilterStatuses: req.Statuses, HasFilter: hasFilter,
		Pagination:     result.Paging(),
		ReceiptPending: receiptPending, ReceiptOldest: receiptOldest, ReceiptLastConverge: receiptLast,
		ReceiptAlert: receiptPending > 0, ReceiptKnown: true, StaleOverview: h.staleOverview(ctx),
	}

	return resp, nil
}

// emptyPagesData 是首次进入、尚无工程时的确定空态（含全站待重建空态）。
func emptyPagesData(projects []projectcontract.ProjectResp) *pagedto.PagesPageResp {
	return &pagedto.PagesPageResp{
		Title: pageenums.MsgPagesTitle, Projects: projects, Pages: []pagedto.PageRowResp{},
		StaleOverview: emptyStaleOverview(),
	}
}

func (h *pagesAdminHandle) CreateProject(c *web.Ctx) (any, error) {
	req, err := binding.Form[pagedto.ProjectCreateFormReq](c)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, pageMsgErr(pagesLocalNoticeProjectNameRequired)
	}
	settings := json.RawMessage("{}")
	if dom := strings.TrimSpace(req.Domain); dom != "" {
		if raw, merr := json.Marshal(projectcontract.SiteSettings{Domain: dom}); merr == nil {
			settings = raw
		}
	}
	project, err := h.projectCreatePort().Create(c.Context(), &projectcontract.CreateReq{
		Name:        name,
		Settings:    settings,
		DefaultLang: strings.TrimSpace(req.DefaultLang),
		ThemeName:   strings.TrimSpace(req.ThemeName),
	})
	if err != nil {
		c.SetScene("project")
		return nil, err
	}
	return &pagedto.ProjectCreatedResp{Project: *project}, nil
}

func (h *pagesAdminHandle) CreatePage(c *web.Ctx) (any, error) {
	req, err := binding.Form[pagedto.PageCreateFormReq](c)
	if err != nil {
		return nil, err
	}
	projectID := strings.TrimSpace(req.ProjectID)
	siteID := strings.TrimSpace(req.SiteID)
	path := strings.TrimSpace(req.DraftPath)

	if projectID == "" {
		return nil, pageenums.Err(pageenums.ErrProjectRequired)
	}
	ctx := c.Context()
	if path == "" {
		return nil, pageMsgErr(pagesLocalNoticePathRequired)
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	page, err := h.service.Create(ctx, &pagecontract.CreateReq{
		ProjectID:         projectID,
		SiteID:            siteID,
		Kind:              "home",
		ContentTargetType: "none",
		DraftPath:         path,
		BlueprintID:       strings.TrimSpace(req.BlueprintID),
	})
	if err != nil {
		return nil, err
	}
	return &pagedto.PageCreatedResp{Page: page}, nil
}

func (h *pagesAdminHandle) DeletePage(c *web.Ctx) error {
	req, err := binding.Form[pagedto.PageDeleteFormReq](c)
	if err != nil {
		return err
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return pageMsgErr(pagesLocalNoticeMissingID)
	}
	if err := h.service.Delete(c.Context(), &pagecontract.DeleteReq{ID: id}); err != nil {
		logger.Scene("page").With("pageId", id).Error(err, "删除页面失败")
		return err
	}

	return nil
}

// PagesBulkDelete 是勾选多页的批量删除：一次 Service 调用、同一事务整批删除。
// 原始 ids 原样交给 service（去重、上限、形状与引用复核都归 service），
// 控制器不预过滤也不统计跳过数 —— 要么全成，要么整批拒绝。
func (h *pagesAdminHandle) PagesBulkDelete(c *web.Ctx) error {
	form, err := binding.Form[pagedto.PageBulkDeleteFormReq](c)
	if err != nil {
		return err
	}
	// 交原始错误事实：拒绝状态码（404 / 409）与逐条明细都在它上面，
	// 先转成消息再走出口会把状态码压成 400。
	return h.service.BulkDelete(c.Context(), &pagedto.BulkDeleteReq{IDs: form.IDs})
}

// PagesBulkPublish 是勾选多页的批量发布：逐页发布全部启用语言。
func (h *pagesAdminHandle) PagesBulkPublish(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[pagedto.PageBulkPublishFormReq](c)
	if err != nil {
		return nil, err
	}
	msg, perr := h.bulkPublishPages(c.Context(), form.IDs)
	if perr != nil {
		return nil, perr
	}
	return web.SuccessMessage(msg.Key, msg.Fallback, msg.Args...), nil
}

func (h *pagesAdminHandle) bulkPublishPages(ctx context.Context, rawIDs []string) (pageMsg, error) {
	ids := cleanPageIDs(rawIDs)
	if len(ids) == 0 {
		return pageMsg{}, facing.New(pagesBulkPubNoneKey)
	}
	published := 0
	for _, id := range ids {
		res, err := h.service.PublishAllLanguages(ctx, &pagecontract.PublishReq{ID: id})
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
	return pageMsg{
		Key:      bulkids.MsgTooMany,
		Fallback: bulkids.TooManyTemplate,
		Args:     []string{strconv.Itoa(tooMany.Max), strconv.Itoa(tooMany.Count)},
	}
}

type Handle struct {
	build               func(ctx context.Context, req *pagedto.BuildReq) (res *pagedto.PublishResp, err error)
	publish             func(ctx context.Context, req *pagedto.PublishReq) (res *pagedto.PublishResp, err error)
	publishAllLanguages func(ctx context.Context, req *pagedto.PublishReq) (res *pagedto.PublishAllResp, err error)
	saveDraft           func(ctx context.Context, req *pagedto.SaveDraftReq) (res *pagedto.PageResp, err error)
	listRedirects       func(ctx context.Context, req *pagedto.RedirectListReq) (res *pagedto.RedirectListResp, err error)
	createRedirect      func(ctx context.Context, req *pagedto.RedirectCreateReq) (res *pagedto.RedirectItemResp, err error)
	service             *pageservice.Service
}

func NewHandle(svc *pageservice.Service) *Handle {
	return &Handle{
		service:             svc,
		build:               svc.Build,
		publish:             svc.Publish,
		publishAllLanguages: svc.PublishAllLanguages,
		saveDraft:           svc.SaveDraft,
		listRedirects:       svc.ListRedirects,
		createRedirect:      svc.CreateRedirect,
	}
}

func (h *Handle) Create(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.CreateReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.Create(c.Context(), req)
}

func (h *Handle) Detail(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.DetailReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.Detail(c.Context(), req)
}

func (h *Handle) List(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.ListReq](c)
	if err != nil {
		return nil, err
	}

	return h.service.List(c.Context(), req)
}

func (h *Handle) SaveDraft(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.SaveDraftReq](c)
	if err != nil {
		return nil, err
	}
	return h.saveDraft(c.Context(), req)
}

func (h *Handle) Build(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.BuildReq](c)
	if err != nil {
		return nil, err
	}
	return h.build(c.Context(), req)
}

func (h *Handle) Publish(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.PublishReq](c)
	if err != nil {
		return nil, err
	}
	if req.AllLangs {
		res, err := h.publishAllLanguages(c.Context(), req)
		if err != nil {
			return nil, err
		}
		return res, nil
	}
	return h.publish(c.Context(), req)
}

func (h *Handle) RebuildArtifact(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.RebuildArtifactReq](c)
	if err != nil {
		return nil, err
	}

	return h.service.RebuildArtifact(c.Context(), req)
}

func (h *Handle) GarbageCollectArtifacts(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.GCArtifactsReq](c)
	if err != nil {
		return nil, err
	}

	return h.service.GarbageCollectArtifacts(c.Context(), req)
}

func (h *Handle) SEOPatrol(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.SEOPatrolReq](c)
	if err != nil {
		return nil, err
	}

	return h.service.SEOPatrol(c.Context(), req)
}

func (h *Handle) AuditPublication(c *web.Ctx) (any, error) {
	return h.service.AuditPublication(c.Context())
}

func (h *Handle) Rollback(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.RollbackReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.Rollback(c.Context(), req)
}

func (h *Handle) UpdateURL(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.UpdateURLReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.UpdateURL(c.Context(), req)
}

func (h *Handle) Delete(c *web.Ctx) (any, error) {
	req, err := binding.JSON[pagedto.DeleteReq](c)
	if err != nil {
		return nil, err
	}
	return nil, h.service.Delete(c.Context(), req)
}

func (h *Handle) ListRevisions(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.RevisionReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.ListRevisions(c.Context(), req)
}

func (h *pagesAdminHandle) HistoryPanel(c *web.Ctx) (any, error) {
	// 工作台面板发的是 urlencoded 表单（app-panels/history.js），只读 body、不合并 query。
	req, err := binding.Form[pagedto.PageHistoryRestoreFormReq](c)
	if err != nil {
		return nil, err
	}
	pageID := strings.TrimSpace(req.PageID)

	if pageID == "" {
		return nil, pageenums.Err(pageenums.ErrInvalidParam)
	}
	if h.pages == nil {
		return nil, errPagesServiceMissing
	}
	revs, err := h.pages.ListRevisions(c.Context(), &pagecontract.RevisionReq{PageID: pageID})
	if err != nil {
		return nil, err
	}
	view := &pagedto.PageHistoryListResp{Revisions: make([]pagedto.HistoryRowResp, 0, len(revs))}
	for _, r := range revs {
		view.Revisions = append(view.Revisions, pagedto.HistoryRowResp{Version: r.Version, Path: r.DraftPath, CreatedAt: r.CreatedAt})
	}
	return view, nil
}

func (h *pagesAdminHandle) HistoryRestore(c *web.Ctx) (any, error) {
	ctx := c.Context()
	req, err := binding.Form[pagedto.PageHistoryRestoreFormReq](c)
	if err != nil {
		return nil, err
	}
	pageID := strings.TrimSpace(req.PageID)
	version, err := strconv.ParseInt(strings.TrimSpace(req.Version), 10, 64)
	if pageID == "" || err != nil || h.pages == nil {
		return nil, pageenums.Err(pageenums.ErrInvalidParam)
	}
	revs, err := h.pages.ListRevisions(ctx, &pagecontract.RevisionReq{PageID: pageID})
	if err != nil {
		logger.Scene("page").With("page_id", pageID).Error(err, "读取页面修订失败")
		return nil, response.ErrInternal
	}
	var target *pagecontract.RevisionResp
	for i := range revs {
		if revs[i].Version == version {
			target = &revs[i]
			break
		}
	}
	if target == nil {
		return nil, pageenums.Err(pageenums.ErrRevisionNotFound)
	}
	page, err := h.pageOf(c, pageID)
	if err != nil {
		return nil, pageenums.Err(pageenums.ErrPageNotFound)
	}
	res, err := h.service.SaveDraft(ctx, &pagecontract.SaveDraftReq{
		ID: pageID, ExpectedVersion: page.DraftVersion,
		DraftPath: target.DraftPath, DraftDocument: target.DraftDocument,
	})
	if err != nil {
		logger.Scene("page").With("page_id", pageID).Error(err, "恢复页面修订失败")
		return nil, pageenums.Err(pageenums.ErrDraftVersionConflict)
	}
	return map[string]any{"draftVersion": res.DraftVersion}, nil
}

func (h *pagesAdminHandle) receiptBacklog(ctx context.Context) (pending int64, oldest string, last *utils.JSONTime) {
	observer := h.service
	if observer == nil {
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
	o, err := h.staleScopeOverview(ctx, &pagecontract.StalePageListReq{Limit: staleOverviewLimit, Descending: true})
	if err != nil {
		logger.Scene("page").With("err", err).Warn("待重建概览暂不可用")
		return &pagedto.StaleOverviewResp{Available: false}
	}
	return &pagedto.StaleOverviewResp{
		Available: true, Total: o.Total, Pages: o.Rows,
		Limit: o.Limit, Truncated: o.Truncated,
	}
}

func (h *pagesAdminHandle) staleScopeOverview(ctx context.Context, req *pagecontract.StalePageListReq) (*pagedto.PagesStalePageResp, error) {
	if h == nil || h.pages == nil {
		return nil, errPagesServiceMissing
	}
	res, err := h.pages.ListStalePages(ctx, req)
	if errors.Is(err, pageservice.ErrProjectRequired) && req.ProjectID == "" {
		return &pagedto.PagesStalePageResp{Rows: []pagedto.StaleItemResp{}, Limit: req.Limit}, nil
	}
	if err != nil {
		return nil, err
	}
	if res == nil {
		return nil, errors.New("待重建清单返回空结果")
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
		Total:      res.Total,
		Rows:       items,
		Limit:      res.Limit,
		Truncated:  res.Truncated,
		Pagination: res.Pagination,
	}, nil
}

func rebuildFailureFact(stage string, at *utils.JSONTime) (pageMsg, *utils.JSONTime) {
	stage = strings.TrimSpace(stage)
	if stage == "" && at == nil {
		return pageMsg{}, nil
	}

	key, fallback := pageenums.RebuildStageLabel(stage)
	return pageMsg{Key: key, Fallback: fallback}, at
}

func (h *Handle) SiteDrafts(c *web.Ctx) (any, error) {
	req, err := binding.Query[pagedto.SiteDraftsReq](c)
	if err != nil {
		return nil, err
	}
	return h.service.SiteDrafts(c.Context(), req)
}
