package membershiphttp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	membershipcontract "go_wp/internal/module/membership/contract"
	membershipdto "go_wp/internal/module/membership/dto"
	membershipenums "go_wp/internal/module/membership/enums"
	membershipmodel "go_wp/internal/module/membership/model"
	projectcontract "go_wp/internal/module/project/contract"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/pagination"
	"go_wp/pkg/reqparams"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// membershipPageHandle 是会员后台页面控制器：等级页与归属页共享服务、工程契约与查询解析。
type membershipPageHandle struct {
	svc      membershipcontract.MembershipService
	projects projectcontract.ProjectService
}

// NewMembershipPageHandle 构造会员后台页面控制器。
func NewMembershipPageHandle(svc membershipcontract.MembershipService,
	projects projectcontract.ProjectService) *membershipPageHandle {
	return &membershipPageHandle{svc: svc, projects: projects}
}

func (h *membershipPageHandle) listProjects(ctx context.Context) ([]projectcontract.ProjectResp, error) {
	if h.projects == nil {
		return nil, nil
	}
	return h.projects.List(ctx)
}

// pickProject 在未指定工程时回落到第一个工程。
func (h *membershipPageHandle) pickProject(raw string, projects []projectcontract.ProjectResp) string {
	if v := trimSpace(raw); v != "" {
		return v
	}
	if len(projects) > 0 {
		return projects[0].ID
	}
	return ""
}

func (h *membershipPageHandle) recalcAvailable() bool {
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
	MembershipRecalcResultTemplate = "admin/membership/membership_recalc_result.html"

	membershipTiersPath       = "/admin/membership"
	membershipAssignmentsPath = "/admin/membership/assignments"

	assignmentsPageSize    = 20
	assignmentsMaxPageSize = 200
)

// MembershipPage 渲染会员等级与权益页。
func (h *membershipPageHandle) MembershipPage(c *gin.Context) {
	query, err := binding.ParseQuery[membershipdto.TiersPageQuery](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}

	ctx := c.Request.Context()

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

// MembershipTierEditPageTemplate 是会员等级编辑独立页模板。
const MembershipTierEditPageTemplate = "admin/membership/membership_tier_edit.html"

// MembershipTierFormPageTemplate 是会员等级新建页模板。
const MembershipTierFormPageTemplate = "admin/membership/membership_tier_form.html"

const membershipFormWriteResultTemplate = "admin/partials/form_write_result.html"

// MembershipTierNewPage 渲染会员等级新建页：工程上下文来自列表筛选。
func (h *membershipPageHandle) MembershipTierNewPage(c *gin.Context) {
	query, err := binding.ParseQuery[membershipdto.TiersPageQuery](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	projects, err := h.listProjects(c.Request.Context())
	if err != nil {
		pageview.FailScene(c, membershipErrScene, err)
		return
	}
	selected := h.pickProject(query.Project, projects)
	if selected == "" {
		c.Redirect(http.StatusFound, "/admin/membership")
		return
	}
	pageview.RenderPage(c, MembershipTierFormPageTemplate, &membershipdto.MembershipTierFormPageResp{
		Title:                 membershipenums.PageTiersTitle,
		SelectedProject:       selected,
		KindFreeShippingValue: membershipenums.KindFreeShipping,
		KindDiscountValue:     membershipenums.KindDiscount,
		CancelHref:            "/admin/membership?project=" + selected,
	})
}

// MembershipTierCreatePage 是会员等级新建页的写入口。
func (h *membershipPageHandle) MembershipTierCreatePage(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form, err := binding.ParseForm[membershipdto.TierFormReq](c)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, membershipErrScene, membershipenums.Err(membershipenums.ErrInvalidParam))
		return
	}
	req, err := form.CreateReq()
	if err != nil {
		membershipFail(c, err)
		return
	}
	if _, err := h.svc.CreateTier(c.Request.Context(), req); err != nil {
		membershipFail(c, err)
		return
	}
	pageview.RenderFragment(c, membershipFormWriteResultTemplate, &pageview.FormWriteResultView{
		Next: "membership", Project: req.ProjectID,
	})
}

// MembershipTierEditPage 渲染单个等级的编辑页。
func (h *membershipPageHandle) MembershipTierEditPage(c *gin.Context) {
	query, err := binding.ParseQuery[membershipdto.TiersPageQuery](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	ctx := c.Request.Context()
	projects, loadErr := h.listProjects(ctx)
	if loadErr != nil {
		pageview.FailScene(c, membershipErrScene, loadErr)
		return
	}
	selected := h.pickProject(query.Project, projects)
	tierID := formInt64(query.Edit, 0)
	if selected == "" || tierID <= 0 {
		pageview.FailParam(c, membershipErrScene)
		return
	}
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
	pageview.RenderPage(c, MembershipTierEditPageTemplate, &membershipdto.MembershipTierEditPageResp{
		Title:                 membershipenums.PageTiersTitle,
		SelectedProject:       selected,
		Tier:                  tier,
		KindFreeShippingValue: membershipenums.KindFreeShipping,
		KindDiscountValue:     membershipenums.KindDiscount,
		ListHref:              "/admin/membership?" + membershipListQuery(map[string]string{"project": selected}),
	})
}

// MembershipAssignmentsPage 渲染会员归属页。
func (h *membershipPageHandle) MembershipAssignmentsPage(c *gin.Context) {
	query, err := binding.ParseQuery[membershipdto.AssignmentsPageQuery](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}

	ctx := c.Request.Context()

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

		n, cerr := h.svc.CountAssignments(ctx, &membershipdto.CountAssignmentsReq{
			ProjectID: selected, TierID: filterTier, Source: filterSource, UserID: filterUser,
		})
		if cerr != nil {
			if loadErrText == "" {
				loadErrText = membershipText(c, cerr)
			}
		} else {
			total = n
			page = clampPage(page, limit, total)
			list, lerr := h.svc.ListAssignments(ctx, &membershipdto.ListAssignmentsReq{
				ProjectID: selected, TierID: filterTier, Source: filterSource, UserID: filterUser,
				Page: page, Size: limit,
			})
			if lerr != nil {
				if loadErrText == "" {
					loadErrText = membershipText(c, lerr)
				}
			} else {
				for _, item := range list {
					rows = append(rows, membershipAssignRowOf(item))
				}
			}
			p := pagination.Page{Total: total, Page: page, Limit: limit}
			p.Base = reqparams.FilterBaseURL(membershipAssignmentsPath, map[string]string{
				"project": selected,
				"tierId":  itoa64(filterTier),
				"source":  filterSource,
				"userId":  itoaU64(filterUser),
			})
			pg = p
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
	values := []string{"", membershipmodel.SourceAuto, membershipmodel.SourceManual}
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

func clampPage(page, limit int, total int64) int {
	if limit <= 0 {
		return 1
	}
	maxPage := int((total + int64(limit) - 1) / int64(limit))
	if maxPage < 1 {
		return 1
	}
	if page > maxPage {
		return maxPage
	}
	return page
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

// membershipFormFail 是表单绑定与字段解析失败的统一出口：只给受控文案，不上屏内部原文。
func membershipFormFail(c *gin.Context, err error) {
	pageview.FailStatus(c, http.StatusBadRequest, membershipErrScene, err)
}

// runMembershipWrite 是会员写端点的统一骨架：绑定 → 投影 → 调用服务 → 成功出口。
//
// 三个回调各自只做一件事；任一环节失败都已写出响应，控制器不再重复判断。
func runMembershipWrite[F any, R any](c *gin.Context,
	build func(*F) (R, error),
	call func(context.Context, R) (any, error),
	success func(*gin.Context)) {
	form := bindMembershipForm[F](c)
	if form == nil {
		return
	}
	req, err := build(form)
	if err != nil {
		membershipFormFail(c, err)
		return
	}
	if _, err := call(c.Request.Context(), req); err != nil {
		membershipFail(c, err)
		return
	}
	success(c)
}

// bindMembershipForm 绑定会员写表单；失败已由这里写出 400。
func bindMembershipForm[T any](c *gin.Context) *T {
	form, err := binding.ParseForm[T](c)
	if err != nil {
		membershipFormFail(c, membershipenums.Err(membershipenums.ErrInvalidParam))
		return nil
	}
	return form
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

// membershipMessageFallback 只在缺词时兜底，绝不让裸 key 上屏。
var membershipMessageFallback = map[string]string{
	membershipenums.MsgTierCreated:      "等级已创建",
	membershipenums.MsgTierUpdated:      "等级已更新",
	membershipenums.MsgTierDeleted:      "等级已删除",
	membershipenums.MsgEntitlementSaved: "权益已保存",
	membershipenums.MsgAssignSet:        "已指定会员等级（该账号不再参与自动升级）",
	membershipenums.MsgAssignUnlocked:   "已解除手工锁定的会员归属",
}

// membershipWriteOK 是写操作的统一成功提示：走共享提示组件，按词条取词。
func membershipWriteOK(c *gin.Context, key string) {
	pageview.SuccessMessage(c, key, membershipMessageFallback[key])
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

func membershipFail(c *gin.Context, err error) {
	fact, business := facing.FactOf(err)
	if !business {
		pageview.FailStatus(c, http.StatusInternalServerError, membershipErrScene, err)
		return
	}
	pageview.FailStatus(c, membershipErrStatus(fact), membershipErrScene, err)
}

func membershipText(c *gin.Context, err error) string {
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
	svc membershipcontract.MembershipService
}

func NewHandle(svc membershipcontract.MembershipService) *Handle {
	return &Handle{svc: svc}
}

func (h *Handle) ListTiers(c *gin.Context) {
	req, err := binding.ParseQuery[membershipdto.ListTiersReq](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	list, err := h.svc.ListTiers(c.Request.Context(), req)
	if err != nil {
		membershipFail(c, err)
		return
	}
	response.Success(c, list)
}

func (h *Handle) GetTier(c *gin.Context) {
	req, err := binding.ParseQuery[membershipdto.GetTierReq](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	res, err := h.svc.GetTier(c.Request.Context(), req)
	if err != nil {
		membershipFail(c, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) CreateTier(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	runMembershipWrite(c, (*membershipdto.TierFormReq).CreateReq,
		func(ctx context.Context, req *membershipdto.CreateTierReq) (any, error) {
			return h.svc.CreateTier(ctx, req)
		},
		func(c *gin.Context) { membershipWriteOK(c, membershipenums.MsgTierCreated) })
}

func (h *Handle) UpdateTier(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	runMembershipWrite(c, (*membershipdto.TierFormReq).UpdateReq,
		func(ctx context.Context, req *membershipdto.UpdateTierReq) (any, error) {
			return h.svc.UpdateTier(ctx, req)
		},
		func(c *gin.Context) { membershipWriteOK(c, membershipenums.MsgTierUpdated) })
}

func (h *Handle) DeleteTier(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	runMembershipWrite(c, (*membershipdto.DeleteTierFormReq).DeleteReq,
		func(ctx context.Context, req *membershipdto.DeleteTierReq) (any, error) {
			return nil, h.svc.DeleteTier(ctx, req)
		},
		func(c *gin.Context) { membershipWriteOK(c, membershipenums.MsgTierDeleted) })
}

func (h *Handle) SaveEntitlements(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	runMembershipWrite(c, (*membershipdto.EntitlementFormReq).SaveReq,
		func(ctx context.Context, req *membershipdto.SaveEntitlementsReq) (any, error) {
			return h.svc.SaveEntitlements(ctx, req)
		},
		func(c *gin.Context) { membershipWriteOK(c, membershipenums.MsgEntitlementSaved) })
}

func (h *Handle) ListAssignments(c *gin.Context) {
	req, err := binding.ParseQuery[membershipdto.ListAssignmentsReq](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	list, err := h.svc.ListAssignments(c.Request.Context(), req)
	if err != nil {
		membershipFail(c, err)
		return
	}
	total, cerr := h.svc.CountAssignments(c.Request.Context(), &membershipdto.CountAssignmentsReq{
		ProjectID: req.ProjectID, TierID: req.TierID, Source: req.Source, UserID: req.UserID,
	})
	if cerr != nil {
		membershipFail(c, cerr)
		return
	}
	response.Success(c, gin.H{"list": list, "total": total})
}

func (h *Handle) AssignSet(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	runMembershipWrite(c, (*membershipdto.AssignFormReq).AssignReq,
		func(ctx context.Context, req *membershipdto.AssignManualReq) (any, error) {
			return h.svc.AssignManual(ctx, req)
		},
		func(c *gin.Context) { membershipWriteOK(c, membershipenums.MsgAssignSet) })
}

func (h *Handle) AssignUnlock(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	runMembershipWrite(c, (*membershipdto.UnlockFormReq).UnlockReq,
		func(ctx context.Context, req *membershipdto.UnlockManualReq) (any, error) {
			return nil, h.svc.UnlockManual(ctx, req)
		},
		func(c *gin.Context) { membershipWriteOK(c, membershipenums.MsgAssignUnlocked) })
}

func (h *Handle) Resolve(c *gin.Context) {
	req, err := binding.ParseQuery[membershipdto.ResolveReq](c)
	if err != nil {
		pageview.FailParam(c, membershipErrScene)
		return
	}
	res, err := h.svc.Resolve(c.Request.Context(), req.ProjectID, req.UserID)
	if err != nil {
		membershipFail(c, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) Recalc(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	form := bindMembershipForm[membershipdto.RecalcProjectReq](c)
	if form == nil {
		return
	}
	res, err := h.svc.RecalcProject(c.Request.Context(), form)
	if err != nil {
		membershipFail(c, err)
		return
	}
	pageview.RenderFragment(c, MembershipRecalcResultTemplate, pageview.Objects(
		pageview.Object("Scanned", res.Scanned),
		pageview.Object("Changed", res.Changed),
		pageview.Object("Skipped", res.Skipped),
	))
}
