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
	"go_wp/pkg/logger"
	"go_wp/pkg/web"
	bulkids "go_wp/pkg/web/bulkids"
)

const (
	sourceStatusFilterAll = "all"
)

func fillSourceOptions(d *purchasedto.SourcesPageResp, c *web.Ctx) *purchasedto.SourcesPageResp {
	d.Title = purchaseenums.MsgInventorySourcesTitle
	d.TypeOptions, d.StatusOptions = sourceTypeOptions(), sourceStatusOptions()
	d.RelatedOptions, d.FilterStatusAll = sourceRelatedOptions(), sourceStatusFilterAll
	d.ListQuery = binding.ListQuery(c, purchaseSourceBackKeys...)
	return d
}

func (h *Handle) SourcesPage(c *web.Ctx) (any, error) {
	q, err := binding.Query[purchasedto.SourceListQueryReq](c)
	if err != nil {
		return nil, err
	}

	d, err := h.sourcesPageFacts(c, q)
	if err != nil {
		return nil, err
	}
	fillSourceOptions(d, c)

	return d, nil
}

// sourceFormPage 取工程上下文与选项事实，供新建 / 编辑页共用。
func (h *Handle) sourceFormPage(c *web.Ctx, edit bool) (*purchasedto.SourceFormPageResp, error) {
	q, err := binding.Query[purchasedto.SourceListQueryReq](c)
	if err != nil {
		return nil, err
	}
	projects, loadErr := h.projects.List(c.Request().Context())
	if loadErr != nil {
		return nil, loadErr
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
func (h *Handle) SourceNewPage(c *web.Ctx) (any, error) {
	d, err := h.sourceFormPage(c, false)
	if err != nil {
		return nil, err
	}

	return d, nil
}

// SourceEditPage 渲染货源编辑页：货源事实由 service 读取，只交业务字段。
func (h *Handle) SourceEditPage(c *web.Ctx) (any, error) {
	d, err := h.sourceFormPage(c, true)
	if err != nil {
		return nil, err
	}

	id := d.ID
	if id == "" {
		return nil, facing.WithStatus(facing.New(enums.ErrInvalidParams), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	src, err := h.svc.GetSource(ctx, &purchasedto.GetSourceReq{
		ID: id, ProjectID: d.SelectedProject,
	})
	if err != nil {
		return nil, err
	}

	d.Row = sourceRow(src)
	d.HasRow = true
	d.SelectedProject = src.ProjectID

	return d, nil
}

func (h *Handle) sourcesPageFacts(c *web.Ctx, q *purchasedto.SourceListQueryReq) (*purchasedto.SourcesPageResp, error) {
	ctx := c.Request().Context()
	projects, selected, err := h.selectProject(c, q.ProjectID)
	if err != nil {
		return nil, err
	}
	d := &purchasedto.SourcesPageResp{
		Projects:        projects,
		Sources:         []purchasedto.SourceRowResp{},
		FilterType:      strings.TrimSpace(q.Type),
		FilterRelated:   strings.TrimSpace(q.RelatedParty),
		FilterStatus:    strings.TrimSpace(q.Status),
		FilterKeyword:   strings.TrimSpace(q.Keyword),
		FilterStatusAll: sourceStatusFilterAll,

		Summary: purchasedto.SourceSummaryView{Groups: []purchasedto.SourceSummaryGroupView{}},
	}

	d.SelectedProject = selected
	if selected == "" {
		return d, nil
	}
	status := d.FilterStatus
	includeDisabled := status == sourceStatusFilterAll
	if includeDisabled {
		status = ""
	}
	res, err := h.svc.ListSourcesPage(ctx, &purchasedto.ListSourceReq{
		ProjectID: selected, Type: d.FilterType, RelatedParty: d.FilterRelated, Status: status, Keyword: d.FilterKeyword, IncludeDisabled: includeDisabled,
		Page: q.Page, Size: q.Limit,
	})
	if err != nil {
		return nil, err
	}
	d.Pagination = res.Pagination
	for _, item := range res.List {
		d.Sources = append(d.Sources, sourceRow(item))
	}
	// 关联方报表是独立抽屉，暂不可用时列表仍能操作。
	d.Summary, d.HasSummary = h.sourceSummary(ctx, selected)
	return d, nil
}

func (h *Handle) SourceCreate(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.SourceFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	req, err := form.CreateReq()
	if err != nil {
		return err
	}

	req.OperatorID = operatorFromContext(c)
	ctx := c.Request().Context()

	_, err = h.svc.CreateSource(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) SourceUpdate(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.SourceFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	req, err := form.UpdateReq()
	if err != nil {
		return err
	}

	req.OperatorID = operatorFromContext(c)
	ctx := c.Request().Context()

	_, err = h.svc.UpdateSource(ctx, req)
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) SourceDelete(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.SourceDeleteFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	ctx := c.Request().Context()

	err = h.svc.DeleteSource(ctx, &purchasedto.DeleteSourceReq{
		ID: form.ID, ProjectID: form.ProjectID, OperatorID: operatorFromContext(c),
	})
	if err != nil {
		return err
	}

	return nil
}

func (h *Handle) SourcesBulkDelete(c *web.Ctx) error {
	form, err := binding.Form[purchasedto.SourceBulkFormReq](c)
	if err != nil {
		return facing.WithStatus(purchaseenums.Err(purchaseenums.ErrInvalidParam), http.StatusBadRequest)
	}

	if tooMany := purchaseBulkIDsTooMany(form.IDs); tooMany != nil {
		return purchaseMsgErr(purchaseBulkIDsMsg(c, tooMany))
	}

	ctx := c.Request().Context()

	err = h.svc.BulkDeleteSources(ctx, &purchasedto.BulkDeleteSourceReq{
		IDs: form.IDs, ProjectID: form.ProjectID, OperatorID: operatorFromContext(c),
	})
	if err != nil {
		var tooMany *bulkids.IDsError
		if errors.As(err, &tooMany) {
			return purchaseMsgErr(purchaseBulkIDsMsg(c, err))
		}
		return err
	}

	return nil
}

func (h *Handle) sourceSummary(ctx context.Context, projectID string) (out purchasedto.SourceSummaryView, ok bool) {
	out = purchasedto.SourceSummaryView{Groups: []purchasedto.SourceSummaryGroupView{}}
	if projectID == "" {
		return out, false
	}
	res, err := h.svc.SourceSummary(ctx, &purchasedto.SourceSummaryReq{ProjectID: projectID})
	if err != nil {
		logger.Scene(purchaseErrScene).Error(err, "货源关联方报表读取失败")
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
