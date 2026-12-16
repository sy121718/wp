package masterdatahttp

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"go_wp/internal/middleware/builtin"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdatadto "go_wp/internal/module/masterdata/dto"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
)

const (
	// MasterDataChangesTemplate 是主数据变更记录页的模板。
	MasterDataChangesTemplate = "admin/masterdata/masterdata_changes.html"

	masterDataEntityPageSize = 50

	masterDataErrScene = "masterdata"
)

const (
	masterDataViewRecords  = "records"
	masterDataViewEntities = "entities"
)

// Handle 是主数据数据接口的控制器集合。
type Handle struct {
	svc masterdatacontract.MasterDataService

	// projects 只服务变更记录页的工程筛选。
	projects projectcontract.ProjectLister
}

// NewHandle 构造主数据数据接口控制器。
func NewHandle(svc masterdatacontract.MasterDataService, projects projectcontract.ProjectLister) *Handle {
	return &Handle{svc: svc, projects: projects}
}

func (h *Handle) ListChanges(c *web.Ctx) {
	req, err := binding.ParseQuery[masterdatadto.ListChangeReq](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}
	list, err := h.svc.ListChanges(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "masterdata", err)
		return
	}
	response.SuccessWithMessage(c, masterdataenums.MsgListSuccess, list)
}

func (h *Handle) CountChanges(c *web.Ctx) {
	req, err := binding.ParseQuery[masterdatadto.ListChangeReq](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}
	total, err := h.svc.CountChanges(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "masterdata", err)
		return
	}
	response.SuccessWithMessage(c, masterdataenums.MsgListSuccess, map[string]any{"total": total})
}

func (h *Handle) ListEntities(c *web.Ctx) {
	req, err := binding.ParseQuery[masterdatadto.ListEntityReq](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}
	list, err := h.svc.ListEntities(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "masterdata", err)
		return
	}
	response.SuccessWithMessage(c, masterdataenums.MsgListSuccess, list)
}

func (h *Handle) EntityTimeline(c *web.Ctx) {
	req, err := binding.ParseQuery[masterdatadto.EntityTimelineReq](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}
	res, err := h.svc.EntityTimeline(c.Request().Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "masterdata", err)
		return
	}
	response.SuccessWithMessage(c, masterdataenums.MsgListSuccess, res)
}

func mergeMasterDataQueryStrings(single string, list []string) []string {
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

func masterDataFilterOf(query *masterdatadto.ChangesPageQuery) masterdatadto.ChangesFilter {
	types := mergeMasterDataQueryStrings(query.EntityType, query.EntityTypes)
	actions := mergeMasterDataQueryStrings(query.Action, query.Actions)
	var singleType, singleAction string
	if len(types) == 1 {
		singleType = types[0]
	}
	if len(actions) == 1 {
		singleAction = actions[0]
	}
	return masterdatadto.ChangesFilter{
		EntityType:  singleType,
		EntityTypes: types,
		EntityID:    strings.TrimSpace(query.EntityID),
		Field:       strings.TrimSpace(query.Field),
		Action:      singleAction,
		Actions:     actions,
		Keyword:     strings.TrimSpace(query.Keyword),
		OperatorID:  strings.TrimSpace(query.OperatorID),
		Since:       strings.TrimSpace(query.Since),
		Until:       strings.TrimSpace(query.Until),
	}
}

// masterDataFilterSpecific 判断筛选是否已锁定到单个实体。
func masterDataFilterSpecific(f masterdatadto.ChangesFilter) bool {
	return len(f.EntityTypes) == 1 && f.EntityID != ""
}

func masterDataHasFilter(f masterdatadto.ChangesFilter) bool {
	return f.Since != "" || f.Until != "" || len(f.EntityTypes) > 0 || f.EntityType != "" ||
		f.EntityID != "" || f.Field != "" || len(f.Actions) > 0 || f.Action != "" ||
		f.Keyword != "" || f.OperatorID != ""
}

// masterDataFilterValues 把筛选摊成页面链接的查询参数。
func masterDataFilterValues(f masterdatadto.ChangesFilter, projectID string) url.Values {
	q := url.Values{}
	if strings.TrimSpace(projectID) != "" {
		q.Set("project", strings.TrimSpace(projectID))
	}
	for _, et := range f.EntityTypes {
		q.Add("entityType", et)
	}
	if f.EntityID != "" {
		q.Set("entityId", f.EntityID)
	}
	if f.Field != "" {
		q.Set("field", f.Field)
	}
	for _, a := range f.Actions {
		q.Add("action", a)
	}
	if f.Keyword != "" {
		q.Set("keyword", f.Keyword)
	}
	if f.OperatorID != "" {
		q.Set("operatorId", f.OperatorID)
	}
	if f.Since != "" {
		q.Set("since", f.Since)
	}
	if f.Until != "" {
		q.Set("until", f.Until)
	}
	return q
}

// masterDataEntityValues 在整体筛选上覆盖实体维度。
func masterDataEntityValues(f masterdatadto.ChangesFilter, projectID, entityType, entityID string) url.Values {
	vals := masterDataFilterValues(f, projectID)
	vals.Set("entityType", entityType)
	vals.Set("entityId", entityID)
	return vals
}

// MasterDataChangesPage 渲染变更记录页。
func (h *Handle) MasterDataChangesPage(c *web.Ctx) {
	query, err := binding.ParseQuery[masterdatadto.ChangesPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}

	ctx := c.Request().Context()
	projects, err := h.projects.List(ctx)

	loadFailed := err != nil
	pageErr := ""
	if loadFailed {
		pageErr = masterDataErrText(c, err)
	}
	selected := projectcontract.PickSelected(query.Project, projects)
	filter := masterDataFilterOf(query)
	page, limit := pagination.ParsePageParams(query.Page, query.Limit)

	rows := []masterdatadto.ChangeRowResp{}
	var total int64
	var current *masterdatadto.EntityTimelineHeadResp
	entityRows := []masterdatadto.EntityRowResp{}
	var entityTotal int64

	if !loadFailed {
		listReq := &masterdatadto.ListChangeReq{
			ProjectID: selected, EntityType: filter.EntityType, EntityTypes: filter.EntityTypes, EntityID: filter.EntityID,
			Field: filter.Field, Action: filter.Action, Actions: filter.Actions, Keyword: filter.Keyword,
			OperatorID: filter.OperatorID, Since: filter.Since, Until: filter.Until,
			Page: page, Size: limit,
		}
		if masterDataFilterSpecific(filter) {

			timeline, terr := h.svc.EntityTimeline(ctx, &masterdatadto.EntityTimelineReq{
				ProjectID: selected, EntityType: filter.EntityType, EntityID: filter.EntityID,
				Page: page, Size: limit,
			})
			if terr != nil {
				pageErr = firstNonEmpty(pageErr, masterDataErrText(c, terr))
			} else {
				total = timeline.Total
				if timeline.Limit > 0 {
					page, limit = timeline.Page, timeline.Limit
				}
				timelinePair := masterdataenums.EntityTypeLabel(timeline.EntityType)
				current = &masterdatadto.EntityTimelineHeadResp{
					EntityType:         timeline.EntityType,
					EntityTypeKey:      timelinePair.Key,
					EntityTypeFallback: timelinePair.Fallback,
					EntityID:           timeline.EntityID,
					EntityLabel:        timeline.EntityLabel,
					Total:              timeline.Total,
				}
				for _, row := range timeline.Changes {
					rows = append(rows, changeRow(row))
				}
			}
		} else {
			res, lerr := h.svc.ListChangesPage(ctx, listReq)
			if lerr != nil {
				pageErr = firstNonEmpty(pageErr, masterDataErrText(c, lerr))
			} else {
				total, page, limit = res.Total, res.Page, res.Limit
				for _, row := range res.List {
					rows = append(rows, changeRow(row))
				}
			}
		}

		entityReq := &masterdatadto.ListEntityReq{
			ProjectID: selected, EntityType: filter.EntityType, EntityTypes: filter.EntityTypes, EntityID: filter.EntityID,
			Field: filter.Field, Action: filter.Action, Actions: filter.Actions, Keyword: filter.Keyword,
			OperatorID: filter.OperatorID, Since: filter.Since, Until: filter.Until,
			Page: 1, Size: masterDataEntityPageSize,
		}
		entRes, eerr := h.svc.ListEntitiesPage(ctx, entityReq)
		if eerr != nil {
			pageErr = firstNonEmpty(pageErr, masterDataErrText(c, eerr))
		} else {
			entityTotal = entRes.Total
			for _, item := range entRes.List {
				entityRows = append(entityRows, entityRow(item, filter, selected))
			}
		}
	}

	viewMode := strings.TrimSpace(query.View)
	if viewMode != masterDataViewEntities || masterDataFilterSpecific(filter) {
		viewMode = masterDataViewRecords
	}

	base := reqparams.FilterBaseURLValues("/admin/masterdata/changes", masterDataFilterValues(filter, selected))

	// 页面标题与筛选选项由模板取词，后端不再预取。
	view := &masterdatadto.MasterDataChangesPageResp{
		Projects:        projects,
		SelectedProject: selected,
		EntityTypes:     masterDataEntityTypeOptions(),
		Actions:         masterDataActionOptions(),

		FilterEntityType:  filter.EntityType,
		FilterEntityTypes: filter.EntityTypes,
		FilterEntityID:    filter.EntityID,
		FilterField:       filter.Field,
		FilterAction:      filter.Action,
		FilterActions:     filter.Actions,
		FilterKeyword:     filter.Keyword,
		FilterOperatorID:  filter.OperatorID,
		FilterSince:       filter.Since,
		FilterUntil:       filter.Until,
		FilterSpecific:    masterDataFilterSpecific(filter),
		HasFilter:         masterDataHasFilter(filter),
		ViewMode:          viewMode,
		RecordsViewURL:    base,
		EntitiesViewURL:   pagination.QueryURL(base, "view", masterDataViewEntities),
		Current:          current,
		Rows:             rows,
		Total:            total,
		Entities:         entityRows,
		EntityTotal:      entityTotal,
		EntityShown:      len(entityRows),
		EntityPageSize:   masterDataEntityPageSize,

		EntityTruncated: entityTotal > int64(len(entityRows)),
		Err:             pageErr,

		LoadFailed: loadFailed,
	}

	view.Pagination = pagination.Page{Total: total, Page: page, Limit: limit, Base: base}

	pageview.RenderPage(c, MasterDataChangesTemplate, view)
}

var masterDataFacingTexts = map[string]string{
	masterdataenums.ErrInvalidParam:      "参数不合法，请检查筛选条件。",
	masterdataenums.ErrEntityTypeInvalid: "实体类型不在变更记录的白名单内。",
	masterdataenums.ErrActionInvalid:     "变更动作不合法。",
	masterdataenums.ErrEntityIDRequired:  "实体 id 必填。",
	masterdataenums.ErrProjectRequired:   "未指定工程，也无法从数据里解析出唯一工程。",
	masterdataenums.ErrTimeRangeInvalid:  "时间范围不合法：起始时间不能晚于结束时间。",
}

func masterDataErrText(c *web.Ctx, err error) string {
	if err == nil {
		return ""
	}
	// 业务错误按错误事实取词：key 由声明给出，兜底只在缺词时使用。
	if fact, ok := facing.FactOf(err); ok && fact.Business {
		return response.ArgsText(c, fact.Key, firstNonEmpty(fact.Fallback, masterDataFacingTexts[fact.Key]), nil)
	}
	logger.Scene(masterDataErrScene).
		With("user_id", builtin.CurrentUserID(c)).
		Error(err, "主数据变更记录页取数失败（非业务错误，只对外给归口文案）")
	return response.InternalText(c)
}

func changeRow(row *masterdatadto.ChangeResp) masterdatadto.ChangeRowResp {
	if row == nil {
		return masterdatadto.ChangeRowResp{}
	}
	entityPair := masterdataenums.EntityTypeLabel(row.EntityType)
	actionPair := masterdataenums.ActionLabel(row.Action)
	fieldPair := masterdataenums.FieldLabel(row.EntityType, row.Field)
	return masterdatadto.ChangeRowResp{
		Time:               masterDataTimeLabel(row.CreatedAt),
		EntityType:         row.EntityType,
		EntityTypeKey:      entityPair.Key,
		EntityTypeFallback: entityPair.Fallback,
		EntityID:           row.EntityID,
		EntityLabel:        row.EntityLabel,
		Action:             row.Action,
		ActionKey:          actionPair.Key,
		ActionFallback:     actionPair.Fallback,
		Field:              row.Field,
		FieldKey:           fieldPair.Key,
		FieldFallback:      fieldPair.Fallback,
		OldValue:           masterDataValueLabel(row.OldValue),
		NewValue:           masterDataValueLabel(row.NewValue),
		Origin:             row.Origin,
		OperatorID:         masterDataValueLabel(row.OperatorID),
	}
}

func entityRow(item *masterdatadto.EntityHistoryResp, filter masterdatadto.ChangesFilter, projectID string) masterdatadto.EntityRowResp {
	if item == nil {
		return masterdatadto.EntityRowResp{}
	}
	entityPair := masterdataenums.EntityTypeLabel(item.EntityType)
	actionPair := masterdataenums.ActionLabel(item.LastAction)
	fieldPair := masterdataenums.FieldLabel(item.EntityType, item.LastField)
	return masterdatadto.EntityRowResp{
		EntityType:         item.EntityType,
		EntityTypeKey:      entityPair.Key,
		EntityTypeFallback: entityPair.Fallback,
		EntityID:           item.EntityID,
		EntityLabel:        masterDataValueLabel(item.EntityLabel),
		ChangeCount:        item.ChangeCount,
		LastAction:         item.LastAction,
		LastActionKey:      actionPair.Key,
		LastActionFallback: actionPair.Fallback,
		LastField:          item.LastField,
		LastFieldKey:       fieldPair.Key,
		LastFieldFallback:  fieldPair.Fallback,
		LastOperatorID:     masterDataValueLabel(item.LastOperatorID),
		LastAt:             masterDataTimeLabel(item.LastAt),
		URL: reqparams.FilterBaseURLValues("/admin/masterdata/changes",
			masterDataEntityValues(filter, projectID, item.EntityType, item.EntityID)),
	}
}

func masterDataValueLabel(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return value
}

func masterDataTimeLabel(at string) string {
	if strings.TrimSpace(at) == "" {
		return "—"
	}
	if t, err := time.Parse(time.RFC3339, at); err == nil {
		return t.Local().Format("2006-01-02 15:04")
	}
	return at
}

func masterDataEntityTypeOptions() []masterdatadto.LabelOptionResp {
	options := make([]masterdatadto.LabelOptionResp, 0, len(masterdataenums.EntityTypes()))
	for _, entityType := range masterdataenums.EntityTypes() {
		pair := masterdataenums.EntityTypeLabel(entityType)
		options = append(options, masterdatadto.LabelOptionResp{
			Value: entityType, LabelKey: pair.Key, LabelFallb: pair.Fallback,
		})
	}
	return options
}

func masterDataActionOptions() []masterdatadto.LabelOptionResp {
	options := make([]masterdatadto.LabelOptionResp, 0, len(masterdataenums.Actions()))
	for _, action := range masterdataenums.Actions() {
		pair := masterdataenums.ActionLabel(action)
		options = append(options, masterdatadto.LabelOptionResp{
			Value: action, LabelKey: pair.Key, LabelFallb: pair.Fallback,
		})
	}
	return options
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
