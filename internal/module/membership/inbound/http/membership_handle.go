package membershiphttp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	"go_wp/pkg/web"
	"go_wp/pkg/web/reqparams"
)

func (h *Handle) listProjects(ctx context.Context) ([]projectcontract.ProjectResp, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects.List(ctx)
}

// pickProject 在未指定工程时回落到第一个工程。
func (h *Handle) pickProject(raw string, projects []projectcontract.ProjectResp) string {
	return projectcontract.PickSelected(raw, projects)
}

func (h *Handle) recalcAvailable() bool {
	if h.svc == nil {
		return false
	}

	if probe, ok := h.svc.(recalcProbe); ok {
		return probe.RecalcReady()
	}
	return false
}

type recalcProbe interface {
	RecalcReady() bool
}

// formInt / formInt64 解析查询串里的整数字串；缺失或非法值回落到给定默认。
func formInt(raw string, fallback int) int {
	value := strings.TrimSpace(raw)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func formInt64(raw string, fallback int64) int64 {
	value := strings.TrimSpace(raw)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return fallback
	}
	return parsed
}

func trimSpace(raw string) string { return strings.TrimSpace(raw) }

// membershipListQuery 按筛选参数重建页面链接的查询串，空值不落进链接。
func membershipListQuery(params map[string]string) string {
	q := url.Values{}
	for k, v := range params {
		if strings.TrimSpace(v) != "" {
			q.Set(k, v)
		}
	}
	return q.Encode()
}

const (
	// MembershipTiersPageTemplate 是会员等级与权益页的模板。
	MembershipTiersPageTemplate = "admin/membership/membership.html"
	// MembershipAssignmentsPageTemplate 是会员归属页的模板。
	MembershipAssignmentsPageTemplate = "admin/membership/membership_assignments.html"
	// MembershipRecalcResultTemplate 是等级重算结果片段。
	MembershipRecalcResultTemplate = "admin/membership/components/membership_recalc_result.html"

	membershipTiersPath       = "/admin/membership"
	membershipAssignmentsPath = "/admin/membership/assignments"

	assignmentsPageSize    = 20
	assignmentsMaxPageSize = 200
)

// MembershipPage 渲染会员等级与权益页。
func (h *Handle) MembershipPage(c *web.Ctx) {
	query, err := binding.ParseQuery[membershipdto.TiersPageQuery](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}

	ctx := c.Request().Context()

	loadErrText := ""

	projects, loadErr := h.listProjects(ctx)
	loadFailed := loadErr != nil
	if loadFailed {
		projects = nil
		loadErrText = membershipText(c, loadErr)
	}

	selected := ""
	if !loadFailed {
		selected = h.pickProject(query.Project, projects)
	}

	rows := []membershipdto.MembershipTierRow{}
	if !loadFailed && selected != "" {
		list, lerr := h.svc.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: selected})
		if lerr != nil {
			if loadErrText == "" {
				loadErrText = membershipText(c, lerr)
			}
		} else {
			for _, tier := range list {
				rows = append(rows, membershipTierRowOf(tier))
			}
		}
	}

	pageview.RenderPage(c, MembershipTiersPageTemplate, &membershipdto.MembershipTiersPageResp{
		Title:                 membershipenums.PageTiersTitle,
		Projects:              projects,
		SelectedProject:       selected,
		Tiers:                 rows,
		HasTiers:              len(rows) > 0,
		KindFreeShippingValue: membershipenums.KindFreeShipping,
		KindDiscountValue:     membershipenums.KindDiscount,
		ListQuery:             membershipListQuery(map[string]string{"project": selected}),
		LoadErr:               loadErrText,
		LoadFailed:            loadFailed,
	})
}

// MembershipTierFormDrawerTemplate 是会员等级新建/编辑右抽屉模板（无整页壳）。
const MembershipTierFormDrawerTemplate = "admin/membership/drawers/membership_tier_form.html"

// MembershipTierNewDrawer 渲染新建等级抽屉。
func (h *Handle) MembershipTierNewDrawer(c *web.Ctx) {
	h.renderTierDrawer(c, 0)
}

// MembershipTierEditDrawer 渲染编辑等级抽屉；tierId 来自列表行的编辑按钮。
func (h *Handle) MembershipTierEditDrawer(c *web.Ctx) {
	query, err := binding.ParseQuery[membershipdto.TiersPageQuery](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	h.renderTierDrawer(c, formInt64(query.Edit, 0))
}

// renderTierDrawer 是新建与编辑抽屉的共同渲染：tierID 为 0 时是新建。
func (h *Handle) renderTierDrawer(c *web.Ctx, tierID int64) {
	query, err := binding.ParseQuery[membershipdto.TiersPageQuery](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	ctx := c.Request().Context()
	projects, err := h.listProjects(ctx)
	if err != nil {
		pageview.FailScene(c, membershipErrScene, err)
		return
	}
	selected := h.pickProject(query.Project, projects)
	if selected == "" {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	data := &membershipdto.MembershipTierFormDrawerResp{SelectedProject: selected}
	if tierID > 0 {
		list, lerr := h.svc.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: selected})
		if lerr != nil {
			pageview.FailScene(c, membershipErrScene, lerr)
			return
		}
		tier := membershipTierEditOf(list, tierID)
		if tier == nil {
			pageview.FailStatus(c, http.StatusNotFound, membershipErrScene,
				membershipenums.Err(membershipenums.ErrNotFound))
			return
		}
		data.Tier, data.IsEdit = tier, true
	}
	pageview.RenderFragment(c, MembershipTierFormDrawerTemplate, data)
}

// MembershipAssignmentsPage 渲染会员归属页。
func (h *Handle) MembershipAssignmentsPage(c *web.Ctx) {
	query, err := binding.ParseQuery[membershipdto.AssignmentsPageQuery](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}

	ctx := c.Request().Context()

	loadErrText := ""

	projects, loadErr := h.listProjects(ctx)
	loadFailed := loadErr != nil
	if loadFailed {
		projects = nil
		loadErrText = membershipText(c, loadErr)
	}

	selected := ""
	if !loadFailed {
		selected = h.pickProject(query.Project, projects)
	}

	filterTier := formInt64(query.TierID, 0)
	filterSource := strings.TrimSpace(query.Source)
	filterUser := uint64(formInt64(query.UserID, 0))
	page, limit := pagination.ParsePageParamsWith(query.Page, query.Limit, assignmentsPageSize, assignmentsMaxPageSize)

	rows := []membershipdto.MembershipAssignRow{}
	tierOptions := []membershipdto.TierOption{}
	var total int64
	var pg pagination.Page

	if !loadFailed && selected != "" {

		tiers, terr := h.svc.ListTiers(ctx, &membershipdto.ListTiersReq{ProjectID: selected})
		if terr != nil {
			if loadErrText == "" {
				loadErrText = membershipText(c, terr)
			}
		} else {
			tierOptions = membershipTierOptions(tiers, filterTier)
		}

		res, lerr := h.svc.ListAssignmentsPage(ctx, &membershipdto.ListAssignmentsReq{
			ProjectID: selected, TierID: filterTier, Source: filterSource, UserID: filterUser,
			Page: page, Size: limit,
		})
		if lerr != nil {
			if loadErrText == "" {
				loadErrText = membershipText(c, lerr)
			}
		} else {
			total, page, limit = res.Total, res.Page, res.Size
			rows = h.assignRows(ctx, res.Items)
			pg = membershipAssignPagination(total, page, limit, selected, filterTier, filterSource, filterUser)
		}
	}

	pageview.RenderPage(c, MembershipAssignmentsPageTemplate, &membershipdto.MembershipAssignmentsPageResp{
		Title:           membershipenums.PageAssignmentsTitle,
		Projects:        projects,
		SelectedProject: selected,
		TierOptions:     tierOptions,
		SourceOptions:   membershipSourceOptions(filterSource),
		FilterTier:      filterTier,
		FilterSource:    filterSource,
		SourceManual:    membershipenums.SourceManual,
		FilterUser:      filterUser,
		Rows:            rows,
		Total:           total,
		ListQuery: membershipListQuery(map[string]string{
			"project": selected,
			"tierId":  itoa64(filterTier),
			"source":  filterSource,
			"userId":  itoaU64(filterUser),
			"page":    strconv.Itoa(page),
		}),
		LoadErr:         loadErrText,
		LoadFailed:      loadFailed,
		RecalcAvailable: h.recalcAvailable(),
		Pagination:      pg,
	})
}

func membershipTierRowOf(tier *membershipdto.TierResp) membershipdto.MembershipTierRow {
	row := membershipdto.MembershipTierRow{
		ID:              tier.ID,
		Name:            tier.Name,
		SortOrder:       tier.SortOrder,
		ThresholdAmount: tier.ThresholdAmount,
		IsDefault:       tier.IsDefault,
		Remark:          tier.Remark,
	}
	for _, ent := range tier.Entitlements {
		switch ent.Kind {
		case membershipenums.KindFreeShipping:
			row.FreeShipping = ent.ValueInt == 1
			row.HasEntitlement = true
		case membershipenums.KindDiscount:
			row.HasDiscount = true
			row.DiscountPercent = ent.ValueInt
			row.HasEntitlement = true
		}
	}
	return row
}

// assignRows 把 service 的归属行投影成页面行，并把 userId 批量换成可读客户名。
func (h *Handle) assignRows(ctx context.Context, items []*membershipdto.AssignmentResp) []membershipdto.MembershipAssignRow {
	rows := make([]membershipdto.MembershipAssignRow, 0, len(items))
	for _, item := range items {
		rows = append(rows, membershipAssignRowOf(item))
	}
	names := h.customerNames(ctx, rows)
	for i := range rows {
		basic, ok := names[rows[i].UserID]
		if !ok || basic == nil {
			continue
		}
		rows[i].CustomerName = membershipCustomerLabel(basic)
		rows[i].CustomerEmail = basic.Email
	}
	return rows
}

// membershipAssignPagination 装配分页条：Base 里带上当前筛选，翻页不丢条件。
func membershipAssignPagination(total int64, page, limit int, projectID string, tierID int64,
	source string, userID uint64) pagination.Page {
	p := pagination.Page{Total: total, Page: page, Limit: limit}
	p.Base = reqparams.FilterBaseURL(membershipAssignmentsPath, map[string]string{
		"project": projectID,
		"tierId":  itoa64(tierID),
		"source":  source,
		"userId":  itoaU64(userID),
	})
	return p
}

// membershipCustomerLabel 取一个可读的客户名：姓名 → 昵称 → 用户名依次回落。
func membershipCustomerLabel(basic *usercontract.CustomerBasic) string {
	for _, v := range []string{basic.DisplayName, basic.Nickname, basic.Username} {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func membershipAssignRowOf(item *membershipdto.AssignmentResp) membershipdto.MembershipAssignRow {
	return membershipdto.MembershipAssignRow{
		ID:         item.ID,
		UserID:     item.UserID,
		TierID:     item.TierID,
		TierName:   item.TierName,
		Source:     item.Source,
		AssignedAt: item.AssignedAt,
	}
}

func membershipSourceOptions(selected string) []membershipdto.ValueOption {
	values := []string{"", membershipenums.SourceAuto, membershipenums.SourceManual}
	out := make([]membershipdto.ValueOption, 0, len(values))
	for _, v := range values {
		out = append(out, membershipdto.ValueOption{Value: v, Selected: v == selected})
	}
	return out
}

func membershipTierOptions(tiers []*membershipdto.TierResp, selected int64) []membershipdto.TierOption {
	out := make([]membershipdto.TierOption, 0, len(tiers))
	for _, tier := range tiers {
		out = append(out, membershipdto.TierOption{Value: tier.ID, Label: tier.Name, Selected: tier.ID == selected})
	}
	return out
}

func itoa64(v int64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatInt(v, 10)
}

func itoaU64(v uint64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatUint(v, 10)
}

func membershipTierEditOf(list []*membershipdto.TierResp, tierID int64) *membershipdto.MembershipTierEdit {
	if tierID <= 0 {
		return nil
	}
	for _, tier := range list {
		if tier.ID != tierID {
			continue
		}
		edit := &membershipdto.MembershipTierEdit{
			ID:              tier.ID,
			Name:            tier.Name,
			SortOrder:       tier.SortOrder,
			ThresholdAmount: tier.ThresholdAmount,
			Remark:          tier.Remark,
			IsDefault:       tier.IsDefault,
		}
		for _, ent := range tier.Entitlements {
			switch ent.Kind {
			case membershipenums.KindFreeShipping:
				edit.FreeShipping = ent.ValueInt == 1
			case membershipenums.KindDiscount:
				edit.HasDiscount = true
				edit.DiscountPercent = ent.ValueInt
			}
		}
		return edit
	}
	return nil
}

// membershipStatusErr 给业务错误补上真实状态码（404/409/503），
// 让统一失败出口按声明语义而不是一律 400 渲染。
func membershipStatusErr(err error) error {
	if err == nil {
		return nil
	}
	fact, business := facing.FactOf(err)
	if !business {
		return err
	}
	return facing.WithStatus(err, membershipErrStatus(fact))
}

// membershipUint 把表单里的无符号整数字串转成数值；空串或非法值返回错误。
func membershipUint(text, field string) (uint64, error) {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0, membershipenums.Err(membershipenums.ErrInvalidParam)
	}
	return value, nil
}

// membershipInt 是 DTO 解析的本地别名（控制器只做绑定，解析归 DTO）。
func membershipInt(text string) (int64, error) { return membershipdto.ParseIntField(text) }

// membershipYuan 是 DTO 金额解析的本地别名。
func membershipYuan(text string) (int64, error) { return membershipdto.ParseYuan(text) }

// membershipEntitlements 把「免运费勾选 + 折扣数字」映射成权益清单。
// 空折扣表示该等级没有折扣权益；0 与非法值交给 service 的统一校验。
func membershipEntitlements(freeShipping, discount string) []membershipdto.EntitlementReq {
	items := make([]membershipdto.EntitlementReq, 0, 2)
	if strings.TrimSpace(freeShipping) != "" {
		items = append(items, membershipdto.EntitlementReq{
			Kind: membershipenums.KindFreeShipping, ValueInt: 1,
		})
	}
	if strings.TrimSpace(discount) != "" {
		value, err := strconv.ParseInt(strings.TrimSpace(discount), 10, 64)
		if err != nil {
			value = -1
		}
		items = append(items, membershipdto.EntitlementReq{
			Kind: membershipenums.KindDiscount, ValueInt: value,
		})
	}
	return items
}

const membershipErrScene = "membership"

var membershipConflictKeys = map[string]struct{}{
	membershipenums.ErrTierNameTaken:       {},
	membershipenums.ErrThresholdTaken:      {},
	membershipenums.ErrDefaultTierExists:   {},
	membershipenums.ErrDefaultTierRequired: {},
	membershipenums.ErrTierInUse:           {},
	membershipenums.ErrManualNotLocked:     {},
}

func membershipErrStatus(fact facing.Fact) int {
	switch fact.Key {
	case membershipenums.ErrNotFound:
		return http.StatusNotFound
	case membershipenums.ErrRecalcUnavailable:
		return http.StatusServiceUnavailable
	}
	if _, ok := membershipConflictKeys[fact.Key]; ok {
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

func membershipFail(c *web.Ctx, err error) {
	fact, business := facing.FactOf(err)
	if !business {
		pageview.FailStatus(c, http.StatusInternalServerError, membershipErrScene, err)
		return
	}
	pageview.FailStatus(c, membershipErrStatus(fact), membershipErrScene, err)
}

func membershipText(c *web.Ctx, err error) string {
	fact, business := facing.FactOf(err)
	if !business {
		return response.MessageOf(c, membershipErrScene, err)
	}

	text := response.MessageOf(c, membershipErrScene, facing.New(fact.Key))
	if fact.Tail != "" {
		text += membershipDetailSep(response.RequestLanguage(c)) + fact.Tail
	}
	return text
}

func membershipDetailSep(lang string) string {
	if strings.HasPrefix(strings.ToLower(lang), "zh") {
		return "："
	}
	return ": "
}

type Handle struct {
	svc      membershipcontract.MembershipService
	projects projectcontract.ProjectLister

	// customers 只读客户账号的轻量投影，用来把归属行上的 userId 显示成可读的客户；
	// 会员模块不 import user 的 service/model，读写都走对方的 contract 端口。
	customers usercontract.BasicCustomerReader
}

// NewHandle 构造会员控制器：projects 只服务后台页面的工程筛选。
func NewHandle(svc membershipcontract.MembershipService, projects projectcontract.ProjectLister) *Handle {
	return &Handle{svc: svc, projects: projects}
}

// WithCustomers 回接客户读口（可选）：没接时归属行只显示 userId。
func (h *Handle) WithCustomers(customers usercontract.BasicCustomerReader) *Handle {
	h.customers = customers
	return h
}

// customerNames 一次性取回本页归属行涉及的客户名与邮箱；失败时返回空 map（页面照常渲染 userId）。
func (h *Handle) customerNames(ctx context.Context, rows []membershipdto.MembershipAssignRow) map[uint64]*usercontract.CustomerBasic {
	if h.customers == nil || len(rows) == 0 {
		return nil
	}
	ids := make([]uint64, 0, len(rows))
	seen := make(map[uint64]struct{}, len(rows))
	for _, row := range rows {
		if row.UserID == 0 {
			continue
		}
		if _, ok := seen[row.UserID]; ok {
			continue
		}
		seen[row.UserID] = struct{}{}
		ids = append(ids, row.UserID)
	}
	if len(ids) == 0 {
		return nil
	}
	got, err := h.customers.ByIDs(ctx, ids)
	if err != nil {
		return nil
	}
	return got
}

func (h *Handle) ListTiers(c *web.Ctx) {
	req, err := binding.ParseQuery[membershipdto.ListTiersReq](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	list, err := h.svc.ListTiers(c.Request().Context(), req)
	if err != nil {
		membershipFail(c, err)
		return
	}
	response.Success(c, list)
}

func (h *Handle) GetTier(c *web.Ctx) {
	req, err := binding.ParseQuery[membershipdto.GetTierReq](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	res, err := h.svc.GetTier(c.Request().Context(), req)
	if err != nil {
		membershipFail(c, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) CreateTier(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[membershipdto.TierFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := form.CreateReq()
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.CreateTier(c.Request().Context(), req); err != nil {
		return nil, membershipStatusErr(err)
	}
	return web.SuccessMessage(membershipenums.MsgTierCreated, "等级已创建"), nil
}

func (h *Handle) UpdateTier(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[membershipdto.TierFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := form.UpdateReq()
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.UpdateTier(c.Request().Context(), req); err != nil {
		return nil, membershipStatusErr(err)
	}
	return web.SuccessMessage(membershipenums.MsgTierUpdated, "等级已更新"), nil
}

func (h *Handle) DeleteTier(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[membershipdto.DeleteTierFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := form.DeleteReq()
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteTier(c.Request().Context(), req); err != nil {
		return nil, membershipStatusErr(err)
	}
	return web.SuccessMessage(membershipenums.MsgTierDeleted, "等级已删除"), nil
}

func (h *Handle) SaveEntitlements(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[membershipdto.EntitlementFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := form.SaveReq()
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.SaveEntitlements(c.Request().Context(), req); err != nil {
		return nil, membershipStatusErr(err)
	}
	return web.SuccessMessage(membershipenums.MsgEntitlementSaved, "权益已保存"), nil
}

func (h *Handle) ListAssignments(c *web.Ctx) {
	req, err := binding.ParseQuery[membershipdto.ListAssignmentsReq](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	list, err := h.svc.ListAssignments(c.Request().Context(), req)
	if err != nil {
		membershipFail(c, err)
		return
	}
	total, cerr := h.svc.CountAssignments(c.Request().Context(), &membershipdto.CountAssignmentsReq{
		ProjectID: req.ProjectID, TierID: req.TierID, Source: req.Source, UserID: req.UserID,
	})
	if cerr != nil {
		membershipFail(c, cerr)
		return
	}
	response.Success(c, map[string]any{"list": list, "total": total})
}

func (h *Handle) AssignSet(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[membershipdto.AssignFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := form.AssignReq()
	if err != nil {
		return nil, err
	}
	if _, err := h.svc.AssignManual(c.Request().Context(), req); err != nil {
		return nil, membershipStatusErr(err)
	}
	return web.SuccessMessage(membershipenums.MsgAssignSet, "已指定会员等级（该账号不再参与自动升级）"), nil
}

func (h *Handle) AssignUnlock(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[membershipdto.UnlockFormReq](c)
	if err != nil {
		return nil, err
	}
	req, err := form.UnlockReq()
	if err != nil {
		return nil, err
	}
	if err := h.svc.UnlockManual(c.Request().Context(), req); err != nil {
		return nil, membershipStatusErr(err)
	}
	return web.SuccessMessage(membershipenums.MsgAssignUnlocked, "已解除手工锁定的会员归属"), nil
}

func (h *Handle) Resolve(c *web.Ctx) {
	req, err := binding.ParseQuery[membershipdto.ResolveReq](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	res, err := h.svc.Resolve(c.Request().Context(), req.ProjectID, req.UserID)
	if err != nil {
		membershipFail(c, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) Recalc(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[membershipdto.RecalcProjectReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.RecalcProject(c.Request().Context(), req)
	if err != nil {
		return nil, membershipStatusErr(err)
	}
	return c.Fragment(MembershipRecalcResultTemplate, web.Data{
		"Scanned": res.Scanned,
		"Changed": res.Changed,
		"Skipped": res.Skipped,
	}), nil
}
