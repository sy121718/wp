package pagehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	blockcontract "go_wp/internal/module/block/contract"
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	blueprintdto "go_wp/internal/module/blueprint/dto"
	pagecontract "go_wp/internal/module/page/contract"
	pagedto "go_wp/internal/module/page/dto"
	pageenums "go_wp/internal/module/page/enums"
	pageservice "go_wp/internal/module/page/service"
	projectcontract "go_wp/internal/module/project/contract"
	projectenums "go_wp/internal/module/project/enums"
	"go_wp/pkg/backpath"
	"go_wp/pkg/binding"
	bulkids "go_wp/pkg/bulkids"
	"go_wp/pkg/facing"
	"go_wp/pkg/i18n"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"
)

const (
	// PagesListPageTemplate 是页面管理列表整页模板。
	PagesListPageTemplate = "admin/page/pages"

	// PageHistoryListTemplate 是工作台修订历史片段模板。
	PageHistoryListTemplate = "fragments/history_list"
)

var pageListBackKeys = []string{"project"}

const pageListPath = "/admin/pages"

func pageListBack(c *gin.Context) string {
	return backpath.FromRequest(c.Request.URL.Query(), pageListPath, "/admin", "page", pageListBackKeys...)
}

var pageListBackMsg = pageMsg{Key: pageenums.MsgPagesTitle, Fallback: "页面管理"}

// pageMsg 是页面侧的归口消息事实：key + 兜底文案，由模板或共享出口取词。
type pageMsg = facing.Msg

func pageMsgText(c *gin.Context, m pageMsg) string {
	return response.MsgText(c, m)
}

const pageErrScene = "page"

func pageErrMsg(c *gin.Context, err error) pageMsg {
	return pageErrMsgOf(c, pageview.PageErrorFact(c, pageErrScene, err))
}

func pageErrMsgQuiet(c *gin.Context, err error) pageMsg {
	return pageErrMsgOf(c, pageview.PageErrorFactQuiet(c, pageErrScene, err))
}

func pageErrMsgOf(c *gin.Context, f pageview.ErrFact) pageMsg {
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

func pageDetailText(c *gin.Context, tail string) string {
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
func pageJump(c *gin.Context, ok bool, msg pageMsg, _ string, _ pageMsg) {
	if ok {
		pageview.SuccessWith(c, pageview.SuccessFact{Key: msg.Key, Fallback: msg.Fallback, Args: msg.Args})
		return
	}
	pageview.FailMessage(c, pageErrScene, msg.Key, msg.Fallback, msg.Args...)
}

func pageListJump(c *gin.Context, ok bool, msg pageMsg) {
	pageJump(c, ok, msg, pageListBack(c), pageListBackMsg)
}

func outcomeMsg(o pageenums.Outcome) pageMsg {
	return pageMsg{Key: o.Key, Fallback: o.Fallback, Args: o.Args}
}

func pageInternalMsg() pageMsg {
	f := pageview.InternalErrorFact()
	return pageMsg{Key: f.Key, Fallback: f.Fallback}
}

type pagesAdminHandle struct {
	pages    pagecontract.PageService
	projects projectcontract.ProjectService

	blocks blockcontract.BlockService

	blueprints blueprintcontract.BlueprintService

	siteIndex siteContentIndexCache

	contentStore contentTranslationPort
}

func NewPagesAdminHandle(pages pagecontract.PageService, projects projectcontract.ProjectService,
	blocks blockcontract.BlockService, blueprints blueprintcontract.BlueprintService) *pagesAdminHandle {
	return &pagesAdminHandle{pages: pages, projects: projects, blocks: blocks, blueprints: blueprints}
}

type PagesAdminHandle = pagesAdminHandle

func (h *pagesAdminHandle) SetBlueprints(b blueprintcontract.BlueprintService) { h.blueprints = b }

func (h *pagesAdminHandle) blueprintOptions(ctx context.Context) []blueprintOption {
	if h.blueprints == nil {
		return nil
	}
	list, err := h.blueprints.List(ctx, &blueprintdto.ListReq{})
	if err != nil {
		logger.Scene("page").With("err", err).Warn("蓝图列表读取失败，新建页面表单不显示蓝图选项")
		return nil
	}
	out := make([]blueprintOption, 0, len(list))
	for _, b := range list {
		out = append(out, blueprintOption{ID: b.ID, Name: b.Name})
	}
	return out
}

type pagesPageData struct {
	Title    string `view:"title"`
	Menu     string `view:"menu"`
	Projects []projectcontract.ProjectResp
	Pages    []PageRowResp

	Blueprints []blueprintOption

	Err pageMsg

	ReceiptPending int64
	ReceiptOldest  string

	ReceiptLastConverge *utils.JSONTime
	ReceiptAlert        bool

	ReceiptKnown bool

	SelectedProject string

	FilteredProject bool

	LangOptions []PageListLangOptionResp

	LangStateOptions []PageListStateOptionResp

	SelectedLang string

	FilteredLang bool

	StaleOverview *StaleOverviewResp
}

type blueprintOption struct {
	ID   string
	Name string
}

func (h *pagesAdminHandle) PagesList(c *gin.Context) {
	data, err := h.buildPagesData(c)
	if err != nil {
		data = &pagesPageData{
			Title: pageenums.MsgPagesTitle, Menu: "pages",

			Err: pageErrMsg(c, err),
		}
	}
	pageview.RenderPage(c, PagesListPageTemplate, data)
}

func (h *pagesAdminHandle) buildPagesData(c *gin.Context) (*pagesPageData, error) {
	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)
	if err != nil {
		return nil, err
	}

	filter, ferr := binding.ParseQuery[pagedto.PageListQueryReq](c)
	if ferr != nil {
		logger.Scene("page").With("err", ferr).Warn("页面列表筛选参数解析失败，按无筛选渲染")
		filter = &pagedto.PageListQueryReq{}
	}

	projectID, filteredProject := focusProjectID(projects, filter.Project)

	themeID := ""
	if projectID != "" {
		if theme, err := h.projects.GetActiveTheme(ctx, projectID); err == nil && theme != nil {
			themeID = theme.ID
		}
	}

	pages, err := h.pages.List(ctx, &pagecontract.ListReq{
		ProjectID: projectID, ThemeID: themeID,
		Lang: filter.Lang, LangState: filter.State,
	})
	if err != nil {
		return nil, err
	}
	rows := h.pageRowsOf(pages)

	langOptions, langStates, selectedLang := pageListLangFilter(h.enabledLangsOf(ctx, projectID), filter.Lang, filter.State)

	receiptPending, receiptOldest, receiptLast := h.receiptBacklog(ctx)

	stale := h.staleOverview(ctx)
	return &pagesPageData{
		Title: pageenums.MsgPagesTitle, Menu: "pages",
		Projects: projects, Pages: rows,

		SelectedProject: projectID,
		FilteredProject: filteredProject,

		LangOptions:      langOptions,
		LangStateOptions: langStates,
		SelectedLang:     selectedLang,
		FilteredLang:     selectedLang != "",

		Blueprints: h.blueprintOptions(ctx),

		ReceiptPending:      receiptPending,
		ReceiptOldest:       receiptOldest,
		ReceiptLastConverge: receiptLast,
		ReceiptAlert:        receiptPending > 0,

		ReceiptKnown: true,

		StaleOverview: stale,
	}, nil
}

func (h *pagesAdminHandle) pageRowsOf(pages []pagedto.PageResp) []PageRowResp {
	rows := make([]PageRowResp, 0, len(pages))
	for _, p := range pages {
		row := PageRowResp{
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

func pageListLangFilter(langs []string, wantLang, wantState string) (options []PageListLangOptionResp, states []PageListStateOptionResp, selected string) {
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
	options = make([]PageListLangOptionResp, 0, len(langs))
	for i := range langs {
		options = append(options, PageListLangOptionResp{
			Value: langs[i], Label: langs[i],
			Default: langs[i] == defaultLang, Active: langs[i] == selected,
		})
	}
	states = pageListStateOptions(wantState)
	return options, states, selected
}

func pageListStateOptions(want string) []PageListStateOptionResp {
	active := pageenums.LangStatusParse(want, pageenums.LangStatusPublished)
	order := []string{pageenums.LangStatusPublished, pageenums.LangStatusDraft, pageenums.LangStatusExcluded}
	out := make([]PageListStateOptionResp, 0, len(order))
	for _, status := range order {
		key, fallback := pageenums.LangStatusLabel(status)
		out = append(out, PageListStateOptionResp{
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

func (h *pagesAdminHandle) CreateProject(c *gin.Context) {
	req, err := binding.ParseForm[pagedto.ProjectCreateFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		pageListJump(c, false, pagesLocalNoticeProjectNameRequired)
		return
	}
	if _, err := h.projects.Create(c.Request.Context(), &projectcontract.CreateReq{
		Name: name, Settings: json.RawMessage("{}"),
	}); err != nil {
		logger.Scene("page").With("name", name).Error(err, "创建站点工程失败")

		pageListJump(c, false, pageErrMsgQuiet(c, err))
		return
	}
	pageListJump(c, true, pageProjectCreatedMsg())
}

func (h *pagesAdminHandle) CreatePage(c *gin.Context) {
	req, err := binding.ParseForm[pagedto.PageCreateFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	projectID := strings.TrimSpace(req.ProjectID)
	path := strings.TrimSpace(req.DraftPath)

	if projectID == "" {
		pageListJump(c, false, pageMsg{Key: pageenums.ErrProjectRequired, Fallback: pageenums.ErrProjectRequired})
		return
	}
	if path == "" {
		pageListJump(c, false, pagesLocalNoticePathRequired)
		return
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	if _, err := h.pages.Create(c.Request.Context(), &pagecontract.CreateReq{
		ProjectID:         projectID,
		Kind:              "home",
		ContentTargetType: "none",
		DraftPath:         path,
		DraftDocument:     json.RawMessage(`{"settings":{"layout":{"mode":"full"}},"root":[]}`),
		BlueprintID:       strings.TrimSpace(req.BlueprintID),
	}); err != nil {
		logger.Scene("page").With("projectId", projectID).With("path", path).Error(err, "创建页面失败")
		pageListJump(c, false, pageErrMsgQuiet(c, err))
		return
	}
	pageListJump(c, true, pageCreatedMsg())
}

func (h *pagesAdminHandle) DeletePage(c *gin.Context) {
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
	if err := h.pages.Delete(c.Request.Context(), &pagecontract.DeleteReq{ID: id}); err != nil {
		logger.Scene("page").With("pageId", id).Error(err, "删除页面失败")

		pageListJump(c, false, pageErrMsgQuiet(c, err))
		return
	}
	pageListJump(c, true, pageDeletedMsg())
}

// PagesBulkDelete 是勾选多页的批量删除：一次 Service 调用、同一事务整批删除。
// 原始 ids 原样交给 service（去重、上限、形状与引用复核都归 service），
// 控制器不预过滤也不统计跳过数 —— 要么全成，要么整批拒绝。
func (h *pagesAdminHandle) PagesBulkDelete(c *gin.Context) {
	form, err := binding.ParseForm[pagedto.PageBulkDeleteFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, pageenums.Err(pageenums.ErrInvalidParam))
		return
	}
	if err := h.pages.BulkDelete(c.Request.Context(), &pagedto.BulkDeleteReq{IDs: form.IDs}); err != nil {
		// 交原始错误事实：拒绝状态码（404 / 409）与逐条明细都在它上面，
		// 先转成消息再走出口会把状态码压成 400。
		pageview.FailScene(c, pageErrScene, err)
		return
	}
	pageListJump(c, true, pageDeletedMsg())
}

func pageProjectCreatedMsg() pageMsg {
	return pageMsg{Key: projectenums.MsgProjectCreated, Fallback: "站点工程创建成功"}
}

func pageCreatedMsg() pageMsg {
	return pageMsg{Key: pageenums.MsgPageCreated, Fallback: "页面创建成功"}
}

func pageDeletedMsg() pageMsg {
	return outcomeMsg(pageenums.PagesBulkDeleteOutcome(1, 0))
}

var (
	pagesLocalNoticeMissingID = pageMsg{Key: pageenums.BulkPageMissingID, Fallback: "缺少页面 id，未执行删除。"}

	pagesLocalNoticeProjectNameRequired = pageMsg{Key: pageenums.PageFormProjectNameRequired, Fallback: "站点工程名称不能为空，未创建。"}

	pagesLocalNoticePathRequired = pageMsg{Key: pageenums.PageFormPathRequired, Fallback: "页面路径不能为空，未创建。"}
)

func pageBulkIDsMsg(c *gin.Context, err error) pageMsg {
	var tooMany *bulkids.IDsError
	if !errors.As(err, &tooMany) {

		logger.Scene(pageErrScene).With("path", c.Request.URL.Path).
			Error(err, "批量 id 读取失败：未命中受控错误，只对外给归口文案")
		return pageInternalMsg()
	}
	logger.Scene(pageErrScene).With("path", c.Request.URL.Path).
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

func (h *Handle) Create(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.CreateReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgPageCreated, res)
}

func (h *Handle) Detail(c *gin.Context) {
	req, err := binding.ParseQuery[pagedto.DetailReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.Detail(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgPageDetail, res)
}

func (h *Handle) List(c *gin.Context) {
	req, err := binding.ParseQuery[pagedto.ListReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.List(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) SaveDraft(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.SaveDraftReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.SaveDraft(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgDraftSaved, res)
}

func (h *Handle) Build(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.BuildReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.Build(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgBuildReady, res)
}

func (h *Handle) Publish(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.PublishReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if req.AllLangs {

		res, err := h.svc.PublishAllLanguages(c.Request.Context(), req)
		if err != nil {
			response.ErrorStatusAuto(c, pageErrScene, err)
			return
		}
		response.SuccessWithMessage(c, pageenums.MsgPublished, res)
		return
	}
	res, err := h.svc.Publish(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgPublished, res)
}

func (h *Handle) RebuildArtifact(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.RebuildArtifactReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.RebuildArtifact(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) GarbageCollectArtifacts(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.GCArtifactsReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.GarbageCollectArtifacts(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) SEOPatrol(c *gin.Context) {
	req, err := binding.ParseQuery[pagedto.SEOPatrolReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.SEOPatrol(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) AuditPublication(c *gin.Context) {
	res, err := h.svc.AuditPublication(c.Request.Context())
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) Rollback(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.RollbackReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.Rollback(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgRollbackDone, res)
}

func (h *Handle) UpdateURL(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.UpdateURLReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.UpdateURL(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgURLUpdated, res)
}

func (h *Handle) Delete(c *gin.Context) {
	req, err := binding.ParseJSON[pagedto.DeleteReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	if err := h.svc.Delete(c.Request.Context(), req); err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgPageDeleted, nil)
}

func (h *Handle) ListRevisions(c *gin.Context) {
	req, err := binding.ParseQuery[pagedto.RevisionReq](c)
	if err != nil {
		response.ParamError(c)
		return
	}
	res, err := h.svc.ListRevisions(c.Request.Context(), req)
	if err != nil {
		response.ErrorStatusAuto(c, pageErrScene, err)
		return
	}
	response.SuccessWithMessage(c, pageenums.MsgRevisionsListed, res)
}

func (h *pagesAdminHandle) HistoryPanel(c *gin.Context) {
	// 工作台面板发的是 urlencoded 表单（app-panels/history.js），只读 body、不合并 query。
	req, err := binding.ParseForm[pagedto.PageHistoryRestoreFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, err)
		return
	}
	pageID := strings.TrimSpace(req.PageID)

	view := &PageHistoryListResp{Revisions: []HistoryRowResp{}, Error: pageMsg{}}
	if pageID != "" && h.pages != nil {
		revs, err := h.pages.ListRevisions(c.Request.Context(), &pagecontract.RevisionReq{PageID: pageID})
		if err != nil {
			view.Error = pageMsg{Key: pageenums.HistoryLoadFailed, Fallback: "加载失败"}
		} else {
			views := make([]HistoryRowResp, 0, len(revs))
			for _, r := range revs {
				views = append(views, HistoryRowResp{
					Version: r.Version, Path: r.DraftPath,
					CreatedAt: r.CreatedAt,
				})
			}
			view.Revisions = views
		}
	}
	pageview.RenderBare(c, PageHistoryListTemplate, view)
}

func (h *pagesAdminHandle) HistoryRestore(c *gin.Context) {
	ctx := c.Request.Context()
	req, err := binding.ParseForm[pagedto.PageHistoryRestoreFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, pageErrScene, err)
		return
	}
	pageID := strings.TrimSpace(req.PageID)
	version, err := strconv.ParseInt(strings.TrimSpace(req.Version), 10, 64)
	if pageID == "" || err != nil || h.pages == nil {

		response.ErrorWithMessage(c, http.StatusBadRequest, pageenums.ErrInvalidParam)
		return
	}
	revs, err := h.pages.ListRevisions(ctx, &pagecontract.RevisionReq{PageID: pageID})
	if err != nil {
		logger.Scene("page").With("page_id", pageID).Error(err, "读取页面修订失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, response.InternalKey)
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
		response.ErrorWithMessage(c, http.StatusNotFound, pageenums.ErrRevisionNotFound)
		return
	}
	page, err := h.pageOf(c, pageID)
	if err != nil {
		response.ErrorWithMessage(c, http.StatusNotFound, pageenums.ErrPageNotFound)
		return
	}
	res, err := h.pages.SaveDraft(ctx, &pagecontract.SaveDraftReq{
		ID: pageID, ExpectedVersion: page.DraftVersion,
		DraftPath: target.DraftPath, DraftDocument: target.DraftDocument,
	})
	if err != nil {

		logger.Scene("page").With("page_id", pageID).Error(err, "恢复页面修订失败")
		response.ErrorWithMessage(c, http.StatusConflict, pageenums.ErrDraftVersionConflict)
		return
	}
	response.Success(c, gin.H{"draftVersion": res.DraftVersion})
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

func (h *pagesAdminHandle) staleOverview(ctx context.Context) *StaleOverviewResp {
	empty := &StaleOverviewResp{
		Available: true, Total: 0, Pages: []StaleItemResp{},

		Limit: staleOverviewLimit, Truncated: false,
	}
	unavailable := &StaleOverviewResp{
		Available: false, Total: 0, Pages: []StaleItemResp{},
		Limit: 0, Truncated: false,
	}
	if h == nil || h.pages == nil {

		return unavailable
	}
	res, err := h.pages.ListStalePages(ctx, &pagecontract.StalePageListReq{

		Limit:      staleOverviewLimit,
		Descending: true,
	})
	if err != nil {
		if errors.Is(err, pageservice.ErrProjectRequired) {
			return empty
		}
		logger.Scene("page").With("err", err).Warn("读取全站待重建清单失败（页面列表页的该区块显示为不可用）")
		return unavailable
	}
	if res == nil {

		logger.Scene("page").Warn("全站待重建清单返回空结果（契约实现异常）")
		return unavailable
	}
	items := make([]StaleItemResp, 0, len(res.Pages))
	for i := range res.Pages {
		stage, at := rebuildFailureFact(res.Pages[i].RebuildFailedStage, res.Pages[i].RebuildFailedAt)
		items = append(items, StaleItemResp{
			ID:                  res.Pages[i].ID,
			Path:                strings.TrimSpace(res.Pages[i].Path),
			ProjectName:         strings.TrimSpace(res.Pages[i].ProjectName),
			Published:           res.Pages[i].Published,
			FailedStageKey:      stage.Key,
			FailedStageFallback: stage.Fallback,
			FailedAt:            at,
		})
	}
	return &StaleOverviewResp{
		Available: true,
		Total:     res.Total,
		Pages:     items,
		Limit:     res.Limit,
		Truncated: res.Truncated,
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

// StaleItemResp 是全站待重建清单的一行事实；文案由模板取词。
type StaleItemResp struct {
	ID          string
	Path        string
	ProjectName string

	Published bool

	FailedStageKey      string
	FailedStageFallback string

	FailedAt *utils.JSONTime
}

// StaleOverviewResp 是全站待重建区块的渲染事实。
type StaleOverviewResp struct {
	Available bool
	Total     int
	Pages     []StaleItemResp
	Limit     int
	Truncated bool
}

// PageRowResp 是页面列表的一行事实；文案由模板取词。
type PageRowResp struct {
	ID           string
	ProjectID    string
	Kind         string
	DraftPath    string
	ActivePath   string
	Publications []pagedto.PagePublicationResp
	Active       bool
	Staged       bool
	Stale        bool
	Version      int64
	UpdatedAt    utils.JSONTime

	LangScope     string
	LangStatusKey string
	LangStatusFb  string
}

// PageListLangOptionResp 是页面列表的语言筛选项。
type PageListLangOptionResp struct {
	Value   string
	Label   string
	Default bool
	Active  bool
}

// PageListStateOptionResp 是页面列表的语言状态筛选项。
type PageListStateOptionResp struct {
	Value    string
	Key      string
	Fallback string
	Active   bool
}

// PageHistoryListResp 是工作台修订历史片段的数据。
type PageHistoryListResp struct {
	Revisions []HistoryRowResp

	Error any
}

// HistoryRowResp 是修订历史的一行事实。
type HistoryRowResp struct {
	Version   int64
	Path      string
	CreatedAt utils.JSONTime
}
