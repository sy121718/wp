package purchasehttp

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"

	"net/http"

	projectcontract "go_wp/internal/module/project/contract"
	purchasedto "go_wp/internal/module/purchase/dto"
	purchaseenums "go_wp/internal/module/purchase/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/enums"
	"go_wp/pkg/facing"
	json "go_wp/pkg/jsonx"
	"go_wp/pkg/web"
	bulkids "go_wp/pkg/web/bulkids"
)

const (
	sourceStatusFilterAll = "all"

	// SourcesPageTemplate 是采购来源列表整页模板。
	SourcesPageTemplate = "admin/purchase/sources.html"
	// SourceNewPageTemplate 是货源新建抽屉模板。
	SourceNewPageTemplate = "admin/purchase/drawers/source_new.html"
	// SourceEditPageTemplate 是货源编辑抽屉模板。
	SourceEditPageTemplate = "admin/purchase/drawers/source_edit.html"
)

func fillSourceOptions(d *purchasedto.SourcesPageResp, c *web.Ctx) *purchasedto.SourcesPageResp {
	d.Title = purchaseenums.MsgInventorySourcesTitle
	d.TypeOptions, d.StatusOptions = sourceTypeOptions(), sourceStatusOptions()
	d.RelatedOptions, d.FilterStatusAll = sourceRelatedOptions(), sourceStatusFilterAll
	d.ListQuery = binding.ListQuery(c, purchaseSourceBackKeys...)
	return d
}

func (h *Handle) SourcesPage(c *web.Ctx) (web.Result, error) {
	q, err := binding.Query[purchasedto.SourceListQueryReq](c)
	if err != nil {
		return nil, err
	}
	d := h.sourcesPageFacts(c, q)
	fillSourceOptions(d, c)
	return c.View(SourcesPageTemplate, d), nil
}

// sourceFormPage 取工程上下文与选项事实，供新建 / 编辑页共用。
func (h *Handle) sourceFormPage(c *web.Ctx, edit bool) (*purchasedto.SourceFormPageResp, error) {
	q, err := binding.Query[purchasedto.SourceListQueryReq](c)
	if err != nil {
		return nil, err
	}
	projects, loadErr := h.projects.List(c.Request().Context())
	if loadErr != nil {
		return nil, facing.WithStatus(loadErr, http.StatusInternalServerError)
	}
	selected := projectcontract.PickSelected(q.ProjectID, projects)
	d := &purchasedto.SourceFormPageResp{
		Projects:        projects,
		SelectedProject: selected,
		IsEdit:          edit,
		ID:              strings.TrimSpace(q.ID),
		TypeOptions:     sourceTypeOptions(),
		RelatedOptions:  sourceRelatedOptions(),
		StatusOptions:   sourceStatusOptions(),
		ListQuery:       binding.ListQuery(c, purchaseSourceBackKeys...),
	}
	return d, nil
}

// SourceNewPage 渲染货源新建页。
func (h *Handle) SourceNewPage(c *web.Ctx) (web.Result, error) {
	d, err := h.sourceFormPage(c, false)
	if err != nil {
		return nil, err
	}
	return c.Fragment(SourceNewPageTemplate, d), nil
}

// SourceEditPage 渲染货源编辑页：货源事实由 service 读取，只交业务字段。
func (h *Handle) SourceEditPage(c *web.Ctx) (web.Result, error) {
	d, err := h.sourceFormPage(c, true)
	if err != nil {
		return nil, err
	}
	id := d.ID
	if id == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}
	src, err := h.svc.GetSource(c.Request().Context(), &purchasedto.GetSourceReq{
		ID: id, ProjectID: d.SelectedProject,
	})
	if err != nil {
		return nil, purchaseErr(c, err)
	}
	d.Row = sourceRow(src)
	d.HasRow = true
	d.SelectedProject = src.ProjectID
	return c.Fragment(SourceEditPageTemplate, d), nil
}

func (h *Handle) sourcesPageFacts(c *web.Ctx, q *purchasedto.SourceListQueryReq) *purchasedto.SourcesPageResp {
	d, selected, ok := h.sourcePageBasics(c, q)
	if !ok {
		return d
	}
	filter := sourcePageFilter{d: d, projectID: selected, page: q.Page, limit: q.Limit}
	filter.type_, filter.status = strings.TrimSpace(q.Type), strings.TrimSpace(q.Status)
	filter.relatedParty, filter.keyword = strings.TrimSpace(q.RelatedParty), strings.TrimSpace(q.Keyword)

	filter.includeDisabled = filter.status == sourceStatusFilterAll
	if filter.includeDisabled {
		filter.status = ""
	}
	h.fillSourceRows(c, &filter)
	return d
}

func (h *Handle) sourcePageBasics(c *web.Ctx, q *purchasedto.SourceListQueryReq) (
	d *purchasedto.SourcesPageResp, selected string, ok bool) {
	projects, loadErr := h.projects.List(c.Request().Context())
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
	selected = projectcontract.PickSelected(q.ProjectID, projects)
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

func (h *Handle) fillSourceRows(c *web.Ctx, f *sourcePageFilter) {
	ctx := c.Request().Context()

	res, err := h.svc.ListSourcesPage(ctx, &purchasedto.ListSourceReq{
		ProjectID: f.projectID, Type: f.type_, RelatedParty: f.relatedParty,
		Status: f.status, Keyword: f.keyword, IncludeDisabled: f.includeDisabled,
		Page: f.page, Size: f.limit,
	})

	if err != nil {
		if f.d.Err == "" {
			f.d.Err = purchaseErrText(c, err)
		}
	} else {
		f.d.Pagination = res.Pagination
		for _, item := range res.List {
			f.d.Sources = append(f.d.Sources, sourceRow(item))
		}
	}
	f.d.Summary, f.d.HasSummary = h.sourceSummary(c, ctx, f.projectID, &f.d.Err)

}

func (h *Handle) SourceCreate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[purchasedto.SourceFormReq](c)
	if err != nil {
		return nil, facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}
	req, err := form.CreateReq()
	if err != nil {
		return nil, purchaseErr(c, err)
	}
	req.OperatorID = operatorFromContext(c)
	if _, err := h.svc.CreateSource(c.Request().Context(), req); err != nil {
		return nil, purchaseErr(c, err)
	}
	return web.Success(), nil
}

func (h *Handle) SourceUpdate(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[purchasedto.SourceFormReq](c)
	if err != nil {
		return nil, facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	req, err := form.UpdateReq()
	if err != nil {
		return nil, purchaseErr(c, err)
	}
	req.OperatorID = operatorFromContext(c)
	if _, err := h.svc.UpdateSource(c.Request().Context(), req); err != nil {
		return nil, purchaseErr(c, err)
	}
	return web.Success(), nil
}

func (h *Handle) SourceDelete(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[purchasedto.SourceDeleteFormReq](c)
	if err != nil {
		return nil, facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.svc.DeleteSource(c.Request().Context(), &purchasedto.DeleteSourceReq{
		ID: form.ID, ProjectID: form.ProjectID, OperatorID: operatorFromContext(c),
	}); err != nil {
		return nil, purchaseErr(c, err)
	}
	return web.Success(), nil
}

func (h *Handle) SourcesBulkDelete(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[purchasedto.SourceBulkFormReq](c)
	if err != nil {
		return nil, facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	if tooMany := purchaseBulkIDsTooMany(form.IDs); tooMany != nil {
		return nil, purchaseMsgErr(purchaseBulkIDsMsg(c, tooMany))
	}
	if err := h.svc.BulkDeleteSources(c.Request().Context(), &purchasedto.BulkDeleteSourceReq{
		IDs: form.IDs, ProjectID: form.ProjectID, OperatorID: operatorFromContext(c),
	}); err != nil {
		var tooMany *bulkids.IDsError
		if errors.As(err, &tooMany) {
			return nil, purchaseMsgErr(purchaseBulkIDsMsg(c, err))
		}
		return nil, err
	}
	return web.Success(), nil
}

func (h *Handle) sourceSummary(c *web.Ctx, ctx context.Context, projectID string, pageErr *string) (out purchasedto.SourceSummaryView, ok bool) {
	out = purchasedto.SourceSummaryView{Groups: []purchasedto.SourceSummaryGroupView{}}
	if projectID == "" {
		return out, false
	}
	res, err := h.svc.SourceSummary(ctx, &purchasedto.SourceSummaryReq{ProjectID: projectID})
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
		PaymentTermDays: s.PaymentTermDays, DefaultCurrency: s.DefaultCurrency,
		ContactName: s.ContactName, ContactPhone: s.ContactPhone,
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
