package purchasehttp

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"

	"net/http"

	"github.com/gin-gonic/gin"

	projectcontract "go_wp/internal/module/project/contract"
	purchasecontract "go_wp/internal/module/purchase/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/binding"
	bulkids "go_wp/pkg/bulkids"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	pageview "go_wp/pkg/view"
)

const (
	sourceStatusFilterAll = "all"

	sourcePageSize = 200

	sourceMaxPageSize = 200

	sourcesPath = "/admin/inventory/sources"

	// SourcesPageTemplate 是采购来源列表整页模板。
	SourcesPageTemplate = "admin/purchase/sources.html"
	// SourceNewPageTemplate 是货源新建整页模板。
	SourceNewPageTemplate = "admin/purchase/source_new.html"
	// SourceEditPageTemplate 是货源编辑整页模板。
	SourceEditPageTemplate = "admin/purchase/source_edit.html"
)

type sourcePageHandle struct {
	purchase purchasecontract.PurchaseService
	projects projectcontract.ProjectService
}

func NewSourcePageHandle(purchase purchasecontract.PurchaseService,
	projects projectcontract.ProjectService) *sourcePageHandle {
	return &sourcePageHandle{purchase: purchase, projects: projects}
}

func fillSourceOptions(d *purchasedto.SourcesPageResp, c *gin.Context) *purchasedto.SourcesPageResp {
	d.Title = purchaseenums.MsgInventorySourcesTitle
	d.TypeOptions, d.StatusOptions = sourceTypeOptions(), sourceStatusOptions()
	d.RelatedOptions, d.FilterStatusAll = sourceRelatedOptions(), sourceStatusFilterAll
	d.ListQuery = binding.ListQuery(c, purchaseSourceBackKeys...)
	return d
}

func (h *sourcePageHandle) SourcesPage(c *gin.Context) {
	q, err := binding.ParseQuery[purchasedto.SourceListQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return
	}
	d := h.sourcesPageFacts(c, q)
	fillSourceOptions(d, c)
	pageview.RenderPage(c, SourcesPageTemplate, d)
}

// sourceFormPage 取工程上下文与选项事实，供新建 / 编辑页共用。
func (h *sourcePageHandle) sourceFormPage(c *gin.Context, edit bool) *purchasedto.SourceFormPageResp {
	q, err := binding.ParseQuery[purchasedto.SourceListQueryReq](c)
	if err != nil {
		pageview.FailParam(c, "purchase")
		return nil
	}
	projects, loadErr := h.projects.List(c.Request.Context())
	if loadErr != nil {
		pageview.FailStatus(c, http.StatusInternalServerError, purchaseErrScene, loadErr)
		return nil
	}
	selected := strings.TrimSpace(q.ProjectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	d := &purchasedto.SourceFormPageResp{
		Projects:        projects,
		SelectedProject: selected,
		IsEdit:          edit,
		ID:              strings.TrimSpace(q.ID),
		TypeOptions:     sourceTypeOptions(),
		RelatedOptions:  sourceRelatedOptions(),
		StatusOptions:   sourceStatusOptions(),
		ListQuery:       binding.ListQuery(c, purchaseSourceBackKeys...),
		CancelHref:      sourcesPath + "?project=" + selected,
	}
	return d
}

// SourceNewPage 渲染货源新建页。
func (h *sourcePageHandle) SourceNewPage(c *gin.Context) {
	d := h.sourceFormPage(c, false)
	if d == nil {
		return
	}
	pageview.RenderPage(c, SourceNewPageTemplate, d)
}

// SourceEditPage 渲染货源编辑页：货源事实由 service 读取，只交业务字段。
func (h *sourcePageHandle) SourceEditPage(c *gin.Context) {
	d := h.sourceFormPage(c, true)
	if d == nil {
		return
	}
	id := d.ID
	if id == "" {
		pageview.FailParam(c, "purchase")
		return
	}
	src, err := h.purchase.GetSource(c.Request.Context(), &purchasedto.GetSourceReq{
		ID: id, ProjectID: d.SelectedProject,
	})
	if err != nil {
		purchaseFail(c, err)
		return
	}
	d.Row = sourceRow(src)
	d.HasRow = true
	d.SelectedProject = src.ProjectID
	d.CancelHref = sourcesPath + "?project=" + d.SelectedProject
	pageview.RenderPage(c, SourceEditPageTemplate, d)
}

func (h *sourcePageHandle) sourcesPageFacts(c *gin.Context, q *purchasedto.SourceListQueryReq) *purchasedto.SourcesPageResp {
	d, selected, ok := h.sourcePageBasics(c, q)
	if !ok {
		return d
	}
	page, limit := pagination.NormalizePageParams(q.Page, q.Limit, sourcePageSize, sourceMaxPageSize)
	filter := sourcePageFilter{d: d, projectID: selected, page: page, limit: limit}
	filter.type_, filter.status = strings.TrimSpace(q.Type), strings.TrimSpace(q.Status)
	filter.relatedParty, filter.keyword = strings.TrimSpace(q.RelatedParty), strings.TrimSpace(q.Keyword)

	filter.includeDisabled = filter.status == sourceStatusFilterAll
	if filter.includeDisabled {
		filter.status = ""
	}
	h.fillSourceRows(c, &filter)
	return d
}

func (h *sourcePageHandle) sourcePageBasics(c *gin.Context, q *purchasedto.SourceListQueryReq) (
	d *purchasedto.SourcesPageResp, selected string, ok bool) {
	projects, loadErr := h.projects.List(c.Request.Context())
	d = &purchasedto.SourcesPageResp{
		Projects:        projects,
		Sources:         []purchasedto.SourceRowResp{},
		FilterType:      strings.TrimSpace(q.Type),
		FilterRelated:   strings.TrimSpace(q.RelatedParty),
		FilterStatus:    strings.TrimSpace(q.Status),
		FilterKeyword:   strings.TrimSpace(q.Keyword),
		FilterStatusAll: sourceStatusFilterAll,

		Summary: purchasedto.SourceSummaryView{Groups: []purchasedto.SourceSummaryGroupView{}},
	}
	if loadErr != nil {

		d.Projects, d.LoadFailed = nil, true
		d.Err = purchaseErrText(c, loadErr)
		return d, "", false
	}
	selected = strings.TrimSpace(q.ProjectID)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	d.SelectedProject = selected
	return d, selected, true
}

type sourcePageFilter struct {
	d               *purchasedto.SourcesPageResp
	projectID       string
	type_           string
	relatedParty    string
	status          string
	keyword         string
	includeDisabled bool
	page            int
	limit           int
}

func (h *sourcePageHandle) fillSourceRows(c *gin.Context, f *sourcePageFilter) {
	ctx := c.Request.Context()

	filterReq := &purchasedto.ListSourceReq{
		ProjectID: f.projectID, Type: f.type_, RelatedParty: f.relatedParty,
		Status: f.status, Keyword: f.keyword, IncludeDisabled: f.includeDisabled,
	}

	var total int64
	if n, cerr := h.purchase.CountSources(ctx, filterReq); cerr != nil {

		if f.d.Err == "" {
			f.d.Err = purchaseErrText(c, cerr)
		}
	} else {
		total = n
		f.page = clampPurchasePage(f.page, f.limit, total)
		listReq := *filterReq
		listReq.Page, listReq.Size = f.page, f.limit
		list, lerr := h.purchase.ListSources(ctx, &listReq)
		if lerr != nil {
			if f.d.Err == "" {
				f.d.Err = purchaseErrText(c, lerr)
			}
		} else {
			for _, item := range list {
				f.d.Sources = append(f.d.Sources, sourceRow(item))
			}
		}
	}
	f.d.Summary, f.d.HasSummary = h.sourceSummary(c, ctx, f.projectID, &f.d.Err)

	statusForLink := f.status
	if f.includeDisabled {
		statusForLink = sourceStatusFilterAll
	}
	f.d.Pagination = pagination.Page{Total: total, Page: f.page, Limit: f.limit}
	f.d.Pagination.Base = reqparams.FilterBaseURL(sourcesPath, map[string]string{
		"project":      f.projectID,
		"type":         f.type_,
		"relatedParty": f.relatedParty,
		"status":       statusForLink,
		"keyword":      f.keyword,
	})
}

func (h *sourcePageHandle) SourceCreate(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.SourceFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	req, ferr := form.CreateReq()
	if ferr != nil {
		purchaseFail(c, ferr)
		return
	}
	if _, err := h.purchase.CreateSource(c.Request.Context(), req); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *sourcePageHandle) SourceUpdate(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.SourceFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}

	req, ferr := form.UpdateReq()
	if ferr != nil {
		purchaseFail(c, ferr)
		return
	}
	if _, err := h.purchase.UpdateSource(c.Request.Context(), req); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *sourcePageHandle) SourceDelete(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.SourceDeleteFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}
	if err := h.purchase.DeleteSource(c.Request.Context(), &purchasedto.DeleteSourceReq{
		ID: form.ID, ProjectID: form.ProjectID,
	}); err != nil {
		purchaseFail(c, err)
		return
	}
	pageview.Success(c)
}

func (h *sourcePageHandle) SourcesBulkDelete(c *gin.Context) {
	form, err := binding.ParseForm[purchasedto.SourceBulkFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, purchaseErrScene, purchaseenums.Err(purchaseenums.ErrInvalidParam))
		return
	}

	if tooMany := purchaseBulkIDsTooMany(form.IDs); tooMany != nil {
		purchaseFailMsg(c, purchaseBulkIDsMsg(c, tooMany))
		return
	}
	if err := h.purchase.BulkDeleteSources(c.Request.Context(), &purchasedto.BulkDeleteSourceReq{
		IDs: form.IDs, ProjectID: form.ProjectID,
	}); err != nil {
		var tooMany *bulkids.IDsError
		if errors.As(err, &tooMany) {
			purchaseFailMsg(c, purchaseBulkIDsMsg(c, err))
			return
		}
		pageview.FailScene(c, purchaseErrScene, err)
		return
	}
	pageview.Success(c)
}

func (h *sourcePageHandle) sourceSummary(c *gin.Context, ctx context.Context, projectID string, pageErr *string) (out purchasedto.SourceSummaryView, ok bool) {
	out = purchasedto.SourceSummaryView{Groups: []purchasedto.SourceSummaryGroupView{}}
	if projectID == "" {
		return out, false
	}
	res, err := h.purchase.SourceSummary(ctx, &purchasedto.SourceSummaryReq{ProjectID: projectID})
	if err != nil {

		if *pageErr == "" {
			*pageErr = purchaseErrText(c, err)
		}
		return out, false
	}
	groups := make([]purchasedto.SourceSummaryGroupView, 0, len(res.Groups))
	for _, g := range res.Groups {
		groups = append(groups, purchasedto.SourceSummaryGroupView{
			Type: g.Type, RelatedParty: g.RelatedParty, Count: g.Count,
		})
	}
	return purchasedto.SourceSummaryView{
		Total: res.Total, Internal: res.Internal, External: res.External,
		RelatedParty: res.RelatedParty, Unrelated: res.Unrelated,
		SettlePriced: res.SettlePriced, Groups: groups,
	}, true
}

func sourceRow(s *purchasedto.SourceResp) purchasedto.SourceRowResp {
	settlePrice := "—"
	if s.SettlePrice != nil {
		settlePrice = strconv.FormatFloat(*s.SettlePrice, 'f', 2, 64)
	}
	return purchasedto.SourceRowResp{
		ID: s.ID, Code: s.Code, Name: s.Name,
		Type: s.Type, RelatedParty: s.RelatedParty,
		Status:      s.Status,
		SettlePrice: settlePrice, HasSettlePrice: s.SettlePrice != nil,
		Config: prettyJSON(s.Config), Sort: s.Sort, UpdatedAt: s.UpdatedAt,
	}
}

// 选项只交「值 + 固定词条 key + 兜底」；取词归模板。

func sourceTypeOptions() []purchasedto.OptionResp {
	return []purchasedto.OptionResp{
		{Value: purchaseenums.SourceTypeExternal},
		{Value: purchaseenums.SourceTypeInternal},
	}
}

func sourceStatusOptions() []purchasedto.OptionResp {
	return []purchasedto.OptionResp{
		{Value: purchaseenums.SourceStatusActive},
		{Value: purchaseenums.SourceStatusDisabled},
	}
}

func sourceRelatedOptions() []purchasedto.OptionResp {
	return []purchasedto.OptionResp{
		{Value: ""},
		{Value: "true"},
		{Value: "false"},
	}
}

func prettyJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return string(raw)
	}
	return buf.String()
}
