package blockhttp

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	blockcontract "go_wp/internal/module/block/contract"
	blockdto "go_wp/internal/module/block/dto"
	blockenums "go_wp/internal/module/block/enums"
	pagecontract "go_wp/internal/module/page/contract"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/utils"
	pageview "go_wp/pkg/view"

	"go_wp/pkg/web"
)

const (
	// BlocksPageTemplate 是区块管理整页模板。
	BlocksPageTemplate = "admin/block/blocks"

	// BlocksNewPageTemplate 是新建块整页模板。
	BlocksNewPageTemplate = "admin/block/block_new"

	// BlocksEditPageTemplate 是编辑块整页模板。
	BlocksEditPageTemplate = "admin/block/block_edit"

	// StalePagesDrawerTemplate 是待重建页面抽屉片段模板。
	StalePagesDrawerTemplate = "admin/partials/stale_pages_drawer.html"

	// BlockContentSavedTemplate 是工作台保存块内容后的结论片段模板。
	BlockContentSavedTemplate = "admin/block/components/block_content_saved.html"

	blockRefTextMaxBytes = 512
)

// truncateRunes 把引用文本按字节上限截断，且不切断多字节字符。
func truncateRunes(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// BlockPagePort 是块后台页面所需的最小页面端口（受影响列表与引用计数）。
type BlockPagePort interface {
	CountBlockReference(ctx context.Context, blockID string) (int64, error)
	ListBlockSourceRefs(ctx context.Context, blockID string) ([]blockcontract.BlockUsage, error)
	ListStalePages(ctx context.Context, req *pagecontract.StalePageListReq) (res *pagecontract.StalePageListResp, err error)
}

func toBlockRows(blocks []blockcontract.BlockResp, kind string) []blockdto.BlockRow {
	rows := make([]blockdto.BlockRow, 0, len(blocks))
	for _, b := range blocks {
		if b.Kind != kind {
			continue
		}
		rows = append(rows, toBlockRow(b))
	}
	return rows
}

func toOtherBlockRows(blocks []blockcontract.BlockResp) []blockdto.BlockRow {
	rows := make([]blockdto.BlockRow, 0, len(blocks))
	for _, b := range blocks {
		if b.Kind == "header" || b.Kind == "footer" {
			continue
		}
		rows = append(rows, toBlockRow(b))
	}
	return rows
}

func toBlockRow(b blockcontract.BlockResp) blockdto.BlockRow {
	return blockdto.BlockRow{
		ID: b.ID, ProjectID: b.ProjectID, Name: b.Name, Kind: b.Kind,
		ReuseMode: b.ReuseMode, UpdatedAt: b.UpdatedAt,
	}
}

// BlocksNewPage 渲染新建块整页：单一表单，不放列表。
func (h *Handle) BlocksNewPage(c *web.Ctx) {
	req, err := binding.ParseQuery[blockdto.BlocksPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, blockErrScene)
		return
	}
	projects, perr := h.projects.List(c.Request().Context())
	if perr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, blockErrScene, facing.New(response.InternalKey))
		return
	}
	selected := projectcontract.PickSelected(req.ProjectID, projects)
	pageview.RenderPage(c, BlocksNewPageTemplate, &blockdto.BlockNewPageData{
		Projects: projects, SelectedProject: selected,
	})
}

// BlocksEditPage 渲染编辑块整页：主表单只改名字 / 类型 / 复用方式，正文仍归工作台。
func (h *Handle) BlocksEditPage(c *web.Ctx) {
	req, err := binding.ParseQuery[blockdto.BlockEditPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, blockErrScene)
		return
	}
	projectID := strings.TrimSpace(req.ProjectID)
	blockID := strings.TrimSpace(req.ID)
	if projectID == "" || blockID == "" {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	block, derr := h.svc.Detail(c.Request().Context(), &blockcontract.DetailReq{ProjectID: projectID, ID: blockID})
	if derr != nil {
		pageview.FailScene(c, blockErrScene, derr)
		return
	}
	pageview.RenderPage(c, BlocksEditPageTemplate, &blockdto.BlockEditPageData{
		ID: block.ID, ProjectID: block.ProjectID, Name: block.Name,
		Kind: block.Kind, Category: block.Category, ReuseMode: block.ReuseMode,
		Version: block.Version,
	})
}

// BlockEditSave 是编辑块整页的标准表单写：只改主字段，正文仍由工作台保存。
func (h *Handle) BlockEditSave(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.ParseForm[blockdto.BlockEditForm](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	version, perr := strconv.ParseUint(strings.TrimSpace(form.ExpectedVersion), 10, 64)
	if perr != nil || version == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}
	if _, uerr := h.svc.Update(c.Request().Context(), &blockcontract.UpdateReq{
		ID: form.ID, Name: form.Name, Kind: form.Kind, Category: form.Category,
		ReuseMode: form.ReuseMode, ExpectedVersion: version,
	}); uerr != nil {
		pageview.FailScene(c, blockErrScene, uerr)
		return
	}
	pageview.Success(c)
}

func (h *Handle) BlocksList(c *web.Ctx) {
	req, err := binding.ParseQuery[blockdto.BlocksPageQueryReq](c)
	if err != nil {
		pageview.FailParam(c, blockErrScene)
		return
	}
	projects, err := h.projects.List(c.Request().Context())
	if err != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, blockErrScene, facing.New(response.InternalKey))
		return
	}
	data := &blockdto.BlocksPageData{
		Projects: projects,
	}
	data.SelectedProject = projectcontract.PickSelected(req.ProjectID, projects)
	if data.SelectedProject != "" {
		blocks, err := h.svc.List(c.Request().Context(), &blockcontract.ListReq{ProjectID: data.SelectedProject})
		if err != nil {
			pageview.FailStatus(c, http.StatusInternalServerError, blockErrScene, facing.New(response.InternalKey))
			return
		}
		data.Headers = toBlockRows(blocks, "header")
		data.Footers = toBlockRows(blocks, "footer")
		data.Blocks = toOtherBlockRows(blocks)

		h.fillRefCounts(c.Request().Context(), data.SelectedProject, data.Headers, data.Footers, data.Blocks)
	}

	data.StaleImpact = h.blockStaleImpact(c, c.Request().Context())

	pageview.RenderPage(c, BlocksPageTemplate, data)
}

func (h *Handle) SaveBlockContent(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	req, err := binding.ParseJSON[blockdto.SaveContentReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, blockErrScene, blockenums.Err(blockenums.ErrBlockParamRequired))
		return
	}

	current, err := h.svc.Detail(c.Request().Context(), &blockcontract.DetailReq{ID: req.ID})
	if err != nil {
		pageview.FailScene(c, blockErrScene, err)
		return
	}
	if current == nil {
		pageview.FailStatus(c, http.StatusNotFound, blockErrScene, blockenums.Err(blockenums.ErrBlockNotFound))
		return
	}
	name := current.Name
	if strings.TrimSpace(req.Name) != "" {
		name = strings.TrimSpace(req.Name)
	}
	if _, uerr := h.svc.Update(c.Request().Context(), &blockcontract.UpdateReq{
		ID: req.ID, Name: name, Document: req.Document, ExpectedVersion: req.ExpectedVersion,
	}); uerr != nil {
		pageview.FailScene(c, blockErrScene, uerr)
		return
	}

	pageview.RenderFragment(c, BlockContentSavedTemplate, web.Data{
		"Name": name,
	})
}

const blockErrScene = "block"

const blockStalePageLimit = 8

var (
	blockImpactNoPageCapabilityMsg = facing.Msg{
		Key:      blockenums.ImpactUnavailableNoPageCapability,
		Fallback: "页面能力未装配（装配层未把 page 契约传给块管理页），本次无法统计待重建影响面。",
	}
	blockImpactProjectReadFailedMsg = facing.Msg{
		Key:      blockenums.ImpactUnavailableProjectReadFailed,
		Fallback: "读取站点工程失败，本次无法统计待重建影响面。",
	}
)

func (h *Handle) blockStaleImpact(c *web.Ctx, ctx context.Context) blockdto.StaleImpactView {

	unavailable := func(msg facing.Msg) blockdto.StaleImpactView {
		return blockdto.StaleImpactView{
			Available: false, Pages: []blockdto.StalePageRow{}, Total: 0, Truncated: false,
			Limit: blockStalePageLimit, Hint: response.MsgText(c, msg),
		}
	}
	if h == nil || h.pages == nil {
		return unavailable(blockImpactNoPageCapabilityMsg)
	}
	res, err := h.pages.ListStalePages(ctx, &pagecontract.StalePageListReq{
		Limit:      blockStalePageLimit,
		Descending: true,
	})
	if err != nil {

		logger.Scene("block").Error(err, "读取全站待重建清单失败，待重建影响面本次不可用")
		return unavailable(blockImpactProjectReadFailedMsg)
	}
	if res == nil {
		logger.Scene("block").Warn("全站待重建清单返回空结果（契约实现异常）")
		return unavailable(facing.Msg{})
	}
	pages := make([]blockdto.StalePageRow, 0, len(res.Pages))
	for i := range res.Pages {
		pages = append(pages, blockdto.StalePageRow{
			ID:          res.Pages[i].ID,
			Path:        res.Pages[i].Path,
			ProjectID:   res.Pages[i].ProjectID,
			ProjectName: res.Pages[i].ProjectName,
		})
	}
	return blockdto.StaleImpactView{
		Available: true, Pages: pages, Total: res.Total, Truncated: res.Truncated,
		Limit: blockStalePageLimit, Hint: "",
	}
}

// blockBatchRefCounter 是按工程批量统计块引用数的可选端口：
// 当 page 模块尚未提供批量端口时，列表页不逐行调用全站扇出的 CountBlockReference，
// 避免产生 B×P 级事务与 JSONB 全表扫描风暴，统一显示为未知（-1）。
type blockBatchRefCounter interface {
	CountBlockReferences(ctx context.Context, projectID string, blockIDs []string) (map[string]int64, error)
}

func (h *Handle) fillRefCounts(ctx context.Context, projectID string, groups ...[]blockdto.BlockRow) {
	var ids []string
	for g := range groups {
		rows := groups[g]
		for i := range rows {
			rows[i].RefCount = -1
			if rows[i].ReuseMode == blockenums.ReuseGlobal {
				ids = append(ids, rows[i].ID)
			}
		}
	}
	if len(ids) == 0 || h == nil || h.pages == nil {
		return
	}
	batch, ok := h.pages.(blockBatchRefCounter)
	if !ok {
		return
	}
	counts, err := batch.CountBlockReferences(ctx, projectID, ids)
	if err != nil {
		logger.Scene("block").With("project_id", projectID).Error(err, "批量统计块引用页面数失败（影响面显示为未知）")
		return
	}
	for g := range groups {
		rows := groups[g]
		for i := range rows {
			if rows[i].ReuseMode != blockenums.ReuseGlobal {
				continue
			}
			if n, exists := counts[rows[i].ID]; exists {
				rows[i].RefCount = n
			} else {
				rows[i].RefCount = 0
			}
		}
	}
}

func (h *Handle) BlocksStaleDrawer(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	if h == nil || h.pages == nil {
		c.WriteHeader(http.StatusNotFound)
		return
	}
	res, err := h.pages.ListStalePages(c.Request().Context(), &pagecontract.StalePageListReq{
		Limit:      blockStalePageLimit,
		Descending: true,
	})
	if err != nil {
		logger.Scene("block").Error(err, "读取全站待重建清单失败（抽屉片段）")
		c.WriteHeader(http.StatusNotFound)
		return
	}
	if res == nil {
		logger.Scene("block").Warn("全站待重建清单返回空结果（契约实现异常，抽屉片段）")
		c.WriteHeader(http.StatusNotFound)
		return
	}
	rows := make([]blockdto.StaleDrawerRow, 0, len(res.Pages))
	projects := make(map[string]struct{}, 2)
	for i := range res.Pages {
		projects[res.Pages[i].ProjectID] = struct{}{}
		rows = append(rows, blockdto.StaleDrawerRow{
			ID:          res.Pages[i].ID,
			Path:        res.Pages[i].Path,
			ProjectName: res.Pages[i].ProjectName,
			Published:   res.Pages[i].Published,

			RebuildFailure: rebuildFailureViewOf(res.Pages[i].RebuildFailedStage, res.Pages[i].RebuildFailedAt),
		})
	}

	pageview.RenderBare(c, StalePagesDrawerTemplate, blockdto.StalePagesDrawerView{
		Rows: rows, Total: res.Total, Truncated: res.Truncated,
		Limit: blockStalePageLimit, MultiProject: len(projects) > 1,
	})
}

func rebuildFailureViewOf(stage string, at *utils.JSONTime) blockdto.RebuildFailureView {
	if strings.TrimSpace(stage) == "" && at == nil {
		return blockdto.RebuildFailureView{}
	}
	view := blockdto.RebuildFailureView{Has: true, StageFallback: stage}
	switch stage {
	case "plan":
		view.StageKey, view.StageFallback = blockenums.ImpactStagePlan, "计划阶段（站点语言清单或旧发布范围读不到）"
	case "build":
		view.StageKey, view.StageFallback = blockenums.ImpactStageBuild, "构建 / 发布阶段"
	}
	if at != nil {
		view.At = time.Time(*at).Local().Format("2006-01-02 15:04")
	}
	return view
}
