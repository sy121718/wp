package adminhttp

import (
	"errors"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	admindto "go_wp/internal/module/admin/dto"
	adminenums "go_wp/internal/module/admin/enums"
	adminmodel "go_wp/internal/module/admin/model"
	adminservice "go_wp/internal/module/admin/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/datarule"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/view"
)

const (
	DatarulesPageTemplate    = "admin/system/datarules"
	DataruleFormPageTemplate = "admin/system/datarule_form.html"
)

func (h *Handle) RuleList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RuleListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.rule.RuleList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RuleDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RuleDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.rule.RuleDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RuleCreate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RuleCreateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.rule.RuleCreate(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RuleUpdate(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RuleUpdateReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.rule.RuleUpdate(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RuleDelete(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RuleDeleteReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.rule.RuleDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) RuleSchemaList(c *gin.Context) {
	res, err := h.rule.RuleSchemaList(c.Request.Context())
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RuleSchemaDetail(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RuleSchemaDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.rule.RuleSchemaDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	if res == nil {
		view.FailStatus(c, 400, "admin", facing.New(adminenums.ErrInvalidDomain))
		return
	}
	response.Success(c, res)
}

func (h *Handle) RuleAssignmentList(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RuleAssignmentListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.rule.RuleAssignmentList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c, res)
}

func (h *Handle) RuleAssignmentSave(c *gin.Context) {
	req, err := binding.ParseJSON[admindto.RuleAssignmentSaveReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	if err := h.rule.RuleAssignmentSave(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.SuccessWithMessage(c, adminenums.MsgSuccess, nil)
}

func (h *Handle) DatarulesPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RuleListReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	res, err := h.rule.RuleList(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	domains, err := h.rule.RuleSchemaList(c.Request.Context())
	if err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	if domains == nil {
		domains = []admindto.RuleDomainItem{}
	}
	page, limit := req.GetPage(), req.GetLimit()
	domain := strings.TrimSpace(req.Domain)
	data := &admindto.RuleListPageResp{
		Rows:         res.List,
		Total:        res.Total,
		Domains:      domains,
		FilterDomain: domain,
	}
	if !view.AttachPaginationView(data, "/admin/datarules",
		map[string]string{"domain": domain},
		pagination.Page{Total: res.Total, Page: page, Limit: limit}) {
		logger.Scene("admin").Error(errors.New("数据规则视图缺少 Pagination 字段"), "分页事实挂载失败")
	}
	view.RenderPage(c, DatarulesPageTemplate, data)
}

// DatarulesNewPage 渲染数据规则新建页：只交基础字段与数据域候选。
func (h *Handle) DatarulesNewPage(c *gin.Context) {
	domains, err := h.rule.RuleSchemaList(c.Request.Context())
	if err != nil {
		view.FailScene(c, "admin.datarule", err)
		return
	}
	detail := &admindto.RuleDetailResp{Status: 1}
	if len(domains) > 0 {
		detail.Domain = domains[0].Domain
	}
	view.RenderPage(c, DataruleFormPageTemplate, &admindto.DataruleEditPageResp{
		Detail:  detail,
		Domains: domains,
	})
}

func (h *Handle) DatarulesCreate(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RuleFormReq](c)
	if !ok {
		return
	}
	// 新建表单不带数据域配置：配置从空结构开始，由编辑页补齐。
	if err := h.rule.RuleCreate(c.Request.Context(), &admindto.RuleCreateReq{
		RuleName: req.RuleName, Domain: req.Domain, Config: admindto.RuleConfigDTO{},
		Status: req.Status, Remark: req.Remark,
	}); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	view.RenderFragment(c, systemFormWriteResultTemplate, &view.FormWriteResultView{Next: "datarules"})
}

func (h *Handle) DatarulesEditPage(c *gin.Context) {
	req, err := binding.ParseQuery[admindto.RuleDetailReq](c)
	if err != nil {
		view.FailParam(c, "admin")
		return
	}
	// err 与「查无此行」是两件事：err 非 nil 可能是数据库/连接故障，
	// 把它统一压成 ErrRuleNotFound 会让用户以为规则被删了，真正的原因却没有出口。
	detail, err := h.rule.RuleDetail(c.Request.Context(), req)
	if err != nil {
		view.FailScene(c, "admin.datarule", err)
		return
	}
	if detail == nil {
		view.FailScene(c, "admin.datarule", adminenums.Err(adminenums.ErrRuleNotFound))
		return
	}

	// 域选项读失败同样不能假成功：页面会渲染成「没有可选数据域」的空下拉，
	// 用户改了提交上去才发现域不存在。失败就按原 err 走统一出口。
	domains, err := h.rule.RuleSchemaList(c.Request.Context())
	if err != nil {
		view.FailScene(c, "admin.datarule", err)
		return
	}
	if domains == nil {
		domains = []admindto.RuleDomainItem{}
	}

	schema, err := h.rule.RuleSchemaDetail(c.Request.Context(), &admindto.RuleSchemaDetailReq{Domain: detail.Domain})
	if err != nil {
		view.FailScene(c, "admin.datarule", err)
		return
	}

	view.RenderPage(c, DataruleFormPageTemplate, &admindto.DataruleEditPageResp{
		Detail:  detail,
		Domains: domains,
		Editor:  schema,
	})
}

func (h *Handle) DatarulesUpdate(c *gin.Context) {
	form, ok := bindAdminForm[admindto.RuleFormReq](c)
	if !ok {
		return
	}
	if form.ID == 0 {
		view.FailScene(c, "admin.datarule", adminenums.BadRequest())
		return
	}
	req := &admindto.RuleUpdateReq{
		ID: form.ID, RuleName: form.RuleName, Domain: form.Domain,
		Status: form.Status, Remark: form.Remark,
		ConfigEditor: form.ConfigEditor, OmitFields: form.OmitFields,
		GroupLogic: form.GroupLogic, CondGroup: form.CondGroup,
		CondField: form.CondField, CondOp: form.CondOp, CondValue: form.CondValue,
	}
	config, cerr := h.dataruleConfigFor(c, req)
	if cerr != nil {
		view.FailScene(c, "admin.datarule", cerr)
		return
	}
	req.Config = config
	if err := h.rule.RuleUpdate(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.datarule", err)
		return
	}
	view.RenderFragment(c, systemFormWriteResultTemplate, &view.FormWriteResultView{Next: "datarules"})
}

// dataruleConfigFor 决定本次提交用哪份配置：
// 编辑器在场就解析整份表单提交，否则沿用库里已有配置（清空整个配置是另一件事）。
func (h *Handle) dataruleConfigFor(c *gin.Context, req *admindto.RuleUpdateReq) (admindto.RuleConfigDTO, error) {
	if strings.TrimSpace(req.ConfigEditor) != "" {
		cfg, err := dataruleConfigFromFields(req)
		if err != nil {
			return admindto.RuleConfigDTO{}, adminenums.BadRequest()
		}
		return dataruleDropEmptyGroups(cfg), nil
	}
	detail, err := h.rule.RuleDetail(c.Request.Context(), &admindto.RuleDetailReq{ID: req.ID})
	if err != nil {
		return admindto.RuleConfigDTO{}, err
	}
	if detail == nil {
		return admindto.RuleConfigDTO{}, adminenums.Err(adminenums.ErrRuleNotFound)
	}
	return detail.Config, nil
}

func (h *Handle) DatarulesDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RuleDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	if err := h.rule.RuleDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, "admin.write", err)
		return
	}
	response.Success(c)
}

func (h *Handle) DatarulesBulkDelete(c *gin.Context) {
	req, ok := bindAdminForm[admindto.RuleDeleteReq](c)
	if !ok {
		return
	}
	if rejectBulkDeleteOverLimit(c, req.IDList()) {
		return
	}
	if err := h.rule.RuleDelete(c.Request.Context(), req); err != nil {
		view.FailScene(c, adminErrScene, err)
		return
	}
	response.Success(c)
}

// dataruleConfigFromFields 把条件编辑器的**静态平行数组**还原成条件组。
//
// 线上键是 groupLogic（每组一个）与 condGroup / condField / condOp / condValue
// （每行各一个）：同名控件按 DOM 出现顺序保留多值，因此按顺序把状态、字段、
// 运算符与值配回同一行。配对失败一律返回错误，**不返回空配置** —— 空配置能通过
// service 的「空组」校验，会把畸形提交保存成「没有任何条件」，等于静默放宽数据权限。
//
// 组号只允许落在本次 groupLogic 声明的范围内：越界不按请求数字无限扩组。
func dataruleConfigFromFields(req *admindto.RuleUpdateReq) (admindto.RuleConfigDTO, error) {
	cfg := admindto.RuleConfigDTO{OmitFields: req.OmitFields}
	if cfg.OmitFields == nil {
		cfg.OmitFields = []string{}
	}

	logics := req.GroupLogic
	groupIdx := req.CondGroup
	fields := req.CondField
	ops := req.CondOp
	values := req.CondValue

	// 行数组必须等长：缺一个控件会让后面的值串到前一条件上，整份配置直接拒绝。
	if len(groupIdx) != len(fields) || len(groupIdx) != len(ops) || len(groupIdx) != len(values) {
		return admindto.RuleConfigDTO{}, errDataruleConditionMismatch
	}
	// 没有条件行时允许没有组状态（清空配置的合法路径）；有条件行则每组必须有状态。
	if len(groupIdx) > 0 && len(logics) == 0 {
		return admindto.RuleConfigDTO{}, errDataruleConditionMismatch
	}

	groups := make([]admindto.RuleConditionGroupDTO, 0, len(logics))
	for _, logic := range logics {
		groups = append(groups, admindto.RuleConditionGroupDTO{Logic: strings.TrimSpace(logic)})
	}
	for i, rawGroup := range groupIdx {
		g, err := strconv.Atoi(strings.TrimSpace(rawGroup))
		if err != nil || g < 0 || g >= len(groups) {
			return admindto.RuleConfigDTO{}, errDataruleConditionMismatch
		}
		groups[g].Conditions = append(groups[g].Conditions, admindto.RuleConditionDTO{
			Field: strings.TrimSpace(fields[i]),
			Op:    strings.TrimSpace(ops[i]),
			Value: strings.TrimSpace(values[i]),
		})
	}
	cfg.ConditionGroups = groups
	return cfg, nil
}

// errDataruleConditionMismatch 是条件行配对的受控错误：控制器据此拒绝保存。
var errDataruleConditionMismatch = errors.New("datarule condition rows are not pairable")

func dataruleUsableConditions(rows []admindto.RuleConditionDTO) []admindto.RuleConditionDTO {
	kept := make([]admindto.RuleConditionDTO, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.Field) == "" || strings.TrimSpace(row.Value) == "" {
			continue
		}
		kept = append(kept, row)
	}
	return kept
}

func dataruleDropEmptyGroups(cfg admindto.RuleConfigDTO) admindto.RuleConfigDTO {
	groups := make([]admindto.RuleConditionGroupDTO, 0, len(cfg.ConditionGroups))
	for _, group := range cfg.ConditionGroups {
		if conditions := dataruleUsableConditions(group.Conditions); len(conditions) > 0 {
			group.Conditions = conditions
			groups = append(groups, group)
		}
	}
	cfg.ConditionGroups = groups
	return cfg
}

func bootstrapDataRule(svc *adminservice.Service, db *gorm.DB) {
	domain, err := adminmodel.AdminDataRuleDomain()
	if err != nil {
		panic("admin 数据域声明不合法: " + err.Error())
	}
	if err := datarule.RegisterDomain(domain); err != nil {
		panic("admin 数据域注册失败: " + err.Error())
	}

	datarule.SetProvider(svc)
	if err := datarule.RegisterPluginWithDB(db); err != nil {
		logger.Scene("init").Error(err, "注册 datarule GORM 插件失败")
	}
}
