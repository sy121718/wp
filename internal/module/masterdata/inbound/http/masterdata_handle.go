package masterdatahttp

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go_wp/internal/middleware/builtin"
	masterdatacontract "go_wp/internal/module/masterdata/contract"
	masterdatadto "go_wp/internal/module/masterdata/dto"
	masterdataenums "go_wp/internal/module/masterdata/enums"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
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
}

// NewHandle 构造主数据数据接口控制器。
func NewHandle(svc masterdatacontract.MasterDataService) *Handle { return &Handle{svc: svc} }

func (h *Handle) ListChanges(c *gin.Context) {
	req, err := binding.ParseQuery[masterdatadto.ListChangeReq](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}
	list, err := h.svc.ListChanges(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "masterdata", err)
		return
	}
	response.SuccessWithMessage(c, masterdataenums.MsgListSuccess, list)
}

func (h *Handle) CountChanges(c *gin.Context) {
	req, err := binding.ParseQuery[masterdatadto.ListChangeReq](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}
	total, err := h.svc.CountChanges(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "masterdata", err)
		return
	}
	response.SuccessWithMessage(c, masterdataenums.MsgListSuccess, gin.H{"total": total})
}

func (h *Handle) ListEntities(c *gin.Context) {
	req, err := binding.ParseQuery[masterdatadto.ListEntityReq](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}
	list, err := h.svc.ListEntities(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "masterdata", err)
		return
	}
	response.SuccessWithMessage(c, masterdataenums.MsgListSuccess, list)
}

func (h *Handle) EntityTimeline(c *gin.Context) {
	req, err := binding.ParseQuery[masterdatadto.EntityTimelineReq](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}
	res, err := h.svc.EntityTimeline(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "masterdata", err)
		return
	}
	response.SuccessWithMessage(c, masterdataenums.MsgListSuccess, res)
}

type masterDataChangePageHandle struct {
	changes  masterdatacontract.MasterDataService
	projects projectcontract.ProjectService
}

// NewMasterDataChangePageHandle 构造变更记录页控制器。
func NewMasterDataChangePageHandle(changes masterdatacontract.MasterDataService,
	projects projectcontract.ProjectService) *masterDataChangePageHandle {
	return &masterDataChangePageHandle{changes: changes, projects: projects}
}

func masterDataFilterOf(query *masterdatadto.ChangesPageQuery) masterdatadto.ChangesFilter {
	return masterdatadto.ChangesFilter{
		EntityType: strings.TrimSpace(query.EntityType),
		EntityID:   strings.TrimSpace(query.EntityID),
		Field:      strings.TrimSpace(query.Field),
		Action:     strings.TrimSpace(query.Action),
		Keyword:    strings.TrimSpace(query.Keyword),
		OperatorID: strings.TrimSpace(query.OperatorID),
		Since:      strings.TrimSpace(query.Since),
		Until:      strings.TrimSpace(query.Until),
	}
}

// masterDataFilterSpecific 判断筛选是否已锁定到单个实体。
func masterDataFilterSpecific(f masterdatadto.ChangesFilter) bool {
	return f.EntityType != "" && f.EntityID != ""
}

// masterDataFilterValues 把筛选摊成页面链接的查询参数。
func masterDataFilterValues(f masterdatadto.ChangesFilter, projectID string) map[string]string {
	return map[string]string{
		"project": projectID, "entityType": f.EntityType, "entityId": f.EntityID,
		"field": f.Field, "action": f.Action, "keyword": f.Keyword,
		"operatorId": f.OperatorID, "since": f.Since, "until": f.Until,
	}
}

// masterDataEntityValues 在整体筛选上覆盖实体维度。
func masterDataEntityValues(f masterdatadto.ChangesFilter, projectID, entityType, entityID string) map[string]string {
	vals := masterDataFilterValues(f, projectID)
	vals["entityType"] = entityType
	vals["entityId"] = entityID
	return vals
}

// MasterDataChangesPage 渲染变更记录页。
func (h *masterDataChangePageHandle) MasterDataChangesPage(c *gin.Context) {
	query, err := binding.ParseQuery[masterdatadto.ChangesPageQuery](c)
	if err != nil {
		pageview.FailParam(c, "masterdata")
		return
	}

	ctx := c.Request.Context()
	projects, err := h.projects.List(ctx)

	loadFailed := err != nil
	pageErr := ""
	if loadFailed {
		pageErr = masterDataErrText(c, err)
	}
	selected := strings.TrimSpace(query.Project)
	if selected == "" && len(projects) > 0 {
		selected = projects[0].ID
	}
	filter := masterDataFilterOf(query)
	page, limit := pagination.ParsePageParams(query.Page, query.Limit)

	rows := []masterdatadto.ChangeRowResp{}
	var total int64
	var current *masterdatadto.EntityTimelineHeadResp
	entityRows := []masterdatadto.EntityRowResp{}
	var entityTotal int64

	if !loadFailed {
		listReq := &masterdatadto.ListChangeReq{
			ProjectID: selected, EntityType: filter.EntityType, EntityID: filter.EntityID,
			Field: filter.Field, Action: filter.Action, Keyword: filter.Keyword,
			OperatorID: filter.OperatorID, Since: filter.Since, Until: filter.Until,
			Page: page, Size: limit,
		}
		if masterDataFilterSpecific(filter) {

			timeline, terr := h.changes.EntityTimeline(ctx, &masterdatadto.EntityTimelineReq{
				ProjectID: selected, EntityType: filter.EntityType, EntityID: filter.EntityID,
				Page: page, Size: limit,
			})
			if terr != nil {
				pageErr = firstNonEmpty(pageErr, masterDataErrText(c, terr))
			} else {
				total = timeline.Total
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
			list, lerr := h.changes.ListChanges(ctx, listReq)
			if lerr != nil {
				pageErr = firstNonEmpty(pageErr, masterDataErrText(c, lerr))
			} else {
				for _, row := range list {
					rows = append(rows, changeRow(row))
				}
			}
			if count, cerr := h.changes.CountChanges(ctx, listReq); cerr == nil {
				total = count
			} else {
				pageErr = firstNonEmpty(pageErr, masterDataErrText(c, cerr))
			}
		}

		entityReq := &masterdatadto.ListEntityReq{
			ProjectID: selected, EntityType: filter.EntityType, EntityID: filter.EntityID,
			Field: filter.Field, Action: filter.Action, Keyword: filter.Keyword,
			OperatorID: filter.OperatorID, Since: filter.Since, Until: filter.Until,
			Page: 1, Size: masterDataEntityPageSize,
		}
		entities, eerr := h.changes.ListEntities(ctx, entityReq)
		if eerr != nil {
			pageErr = firstNonEmpty(pageErr, masterDataErrText(c, eerr))
		} else {
			for _, item := range entities {
				entityRows = append(entityRows, entityRow(item, filter, selected))
			}
		}
		if count, cerr := h.changes.CountEntities(ctx, entityReq); cerr == nil {
			entityTotal = count
		}
	}

	viewMode := strings.TrimSpace(query.View)
	if viewMode != masterDataViewEntities || masterDataFilterSpecific(filter) {
		viewMode = masterDataViewRecords
	}

	base := reqparams.FilterBaseURL("/admin/masterdata/changes", masterDataFilterValues(filter, selected))

	// 页面标题与筛选选项由模板取词，后端不再预取。
	view := &masterdatadto.MasterDataChangesPageResp{
		Menu:            "masterdata-changes",
		Projects:        projects,
		SelectedProject: selected,
		EntityTypes:     masterDataEntityTypeOptions(),
		Actions:         masterDataActionOptions(),

		FilterEntityType: filter.EntityType,
		FilterEntityID:   filter.EntityID,
		FilterField:      filter.Field,
		FilterAction:     filter.Action,
		FilterKeyword:    filter.Keyword,
		FilterOperatorID: filter.OperatorID,
		FilterSince:      filter.Since,
		FilterUntil:      filter.Until,
		FilterSpecific:   masterDataFilterSpecific(filter),
		ViewMode:         viewMode,
		RecordsViewURL:   base,
		EntitiesViewURL:  base + "&view=" + masterDataViewEntities,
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

func masterDataErrText(c *gin.Context, err error) string {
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
		URL: reqparams.FilterBaseURL("/admin/masterdata/changes",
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
