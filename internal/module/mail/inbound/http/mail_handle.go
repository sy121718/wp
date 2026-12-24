package mailhttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/mailer"

	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

const (
	mailErrScene = "mail"

	mailListPageSize = 20
)

// Handle 是 mail 数据接口与页面写端点的控制器集合。
type Handle struct {
	svc mailcontract.MailService

	// assignments / assignables 只服务活动分配抽屉；未装配时抽屉按未接入处理。
	assignments *assignment.Store
	assignables assignment.Directory
}

// NewHandle 构造 mail 控制器。
func NewHandle(svc mailcontract.MailService, assignments *assignment.Store,
	assignables assignment.Directory) *Handle {
	return &Handle{svc: svc, assignments: assignments, assignables: assignables}
}

type mailMsg = facing.Msg

func mailLabelMsg(pair mailenums.LabelPair) mailMsg {
	return mailMsg{Key: pair.Key, Fallback: pair.Fallback}
}

// mailIDOfText 把表单里的数字串转成无符号整数；空串或非数字返回 0。
func mailIDOfText(text string) uint64 {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0
	}
	return value
}

func parseID(raw string) uint64 {
	v, _ := strconv.ParseUint(strings.TrimSpace(raw), 10, 64)
	return v
}

func parseInt(raw string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v <= 0 {
		return def
	}
	return v
}

func splitTagInput(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ';' || r == '|' || r == ',' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func splitCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func jsonRunTexts(tr func(string, string) string, items []maildto.AutomationRunItem) {
	for i := range items {
		items[i].ErrorMessage = mailenums.FormatRunText(tr, items[i].ErrorMessage)
	}
}

func jsonRunDetailTexts(tr func(string, string) string, d *maildto.AutomationRunDetailResp) {
	if d == nil {
		return
	}
	d.Explain = mailenums.FormatRunText(tr, d.Explain)
	d.Run.ErrorMessage = mailenums.FormatRunText(tr, d.Run.ErrorMessage)
	for i := range d.Timeline {
		d.Timeline[i].Detail = mailenums.FormatRunText(tr, d.Timeline[i].Detail)
	}
}

func mailVisitorLog(c *web.Ctx, err error, msg string) {
	if err == nil {
		return
	}
	logger.Scene(mailErrScene).
		With("path", c.Request().URL.Path).
		With("detail", err.Error()).
		Warn(msg)
}

func mailVisitorLogError(c *web.Ctx, err error, msg string) {
	if err == nil {
		return
	}
	logger.Scene(mailErrScene).
		With("path", c.Request().URL.Path).
		Error(err, msg)
}

func mailTestSendFailedLabel(kind string) mailenums.LabelPair {
	switch strings.TrimSpace(kind) {
	case string(mailer.KindTemporary):
		return mailenums.TestSendFailedTemporary
	case string(mailer.KindPermanent):
		return mailenums.TestSendFailedPermanent
	case string(mailer.KindConfiguration):
		return mailenums.TestSendFailedConfiguration
	default:
		return mailenums.TestSendFailedUnknown
	}
}

func mailTestSendFailedMsg(c *web.Ctx, kind, detail string) mailMsg {
	if strings.TrimSpace(detail) != "" {
		logger.Scene(mailErrScene).
			With("user_id", builtin.CurrentUserID(c)).
			With("path", c.Request().URL.Path).
			With("kind", kind).
			Error(errors.New(detail), "测试邮件发送失败")
	}
	return mailLabelMsg(mailTestSendFailedLabel(kind))
}

// mailBatchIDs 把归一交给 service（去重、上限与解析都是业务规则），失败按 400 返回。
func mailBatchIDs(raw []string) ([]uint64, error) {
	ids, err := mailservice.NormalizeBatchIDs(raw)
	if err != nil {
		return nil, facing.WithStatus(err, http.StatusBadRequest)
	}
	return ids, nil
}

func mailBadReq(err error) error {
	return facing.WithStatus(err, http.StatusBadRequest)
}

func mailInvalidParamErr() error {
	return facing.WithStatus(mailenums.Err(mailenums.ErrInvalidParam), http.StatusBadRequest)
}

// ---------------------------------------------------------------- API 出口

// AutomationSave 保存自动化流程定义。
func (h *Handle) AutomationSave(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[maildto.SaveAutomationReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	item, err := h.svc.SaveAutomation(c.Request().Context(), req)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(item), nil
}

// AutomationLayout 保存自动化画布节点位置。
func (h *Handle) AutomationLayout(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[maildto.SaveAutomationLayoutReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.SaveAutomationLayout(c.Request().Context(), req); err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgSaveSuccess, nil), nil
}

// AutomationList 列出自动化流程。
func (h *Handle) AutomationList(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailAutomationListQuery](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListAutomations(c.Request().Context(), &maildto.AutomationListReq{
		Status:   query.Status,
		Page:     parseInt(query.Page, 1),
		PageSize: parseInt(query.PageSize, 20),
	})
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(res), nil
}

// AutomationGet 取一条自动化流程。
func (h *Handle) AutomationGet(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	item, err := h.svc.GetAutomation(c.Request().Context(), parseID(query.ID))
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(item), nil
}

// AutomationStatus 切换自动化流程状态。
func (h *Handle) AutomationStatus(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[maildto.SetAutomationStatusReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if err := h.svc.SetAutomationStatus(c.Request().Context(), req); err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgSaveSuccess, nil), nil
}

// AutomationDelete 删除一条自动化流程。
func (h *Handle) AutomationDelete(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteAutomation(c.Request().Context(), parseID(query.ID)); err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgDeleteSuccess, nil), nil
}

// AutomationStartRun 手动触发一次自动化运行。
func (h *Handle) AutomationStartRun(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[maildto.AutomationRunReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	started, err := h.svc.StartRun(c.Request().Context(), req.AutomationID, req.ContactID, "manual")
	if err != nil {
		return nil, mailBadReq(err)
	}
	if !started {
		return nil, mailBadReq(facing.New(mailenums.ErrAutomationRunExists))
	}
	return web.OKMsg(mailenums.MsgAutomationStarted, nil), nil
}

// jsonOutletTr 是 JSON 出口的取词口：投递/运行记录里的错误说明是数据接口字段，
// 取词走 pkg/response，不在 handler 里自建 i18n 闭包。
func jsonOutletTr(c *web.Ctx) func(string, string) string {
	return func(key, fallback string) string {
		return response.MsgText(c, facing.Msg{Key: key, Fallback: fallback})
	}
}

// AutomationRunList 列出自动化运行记录。
func (h *Handle) AutomationRunList(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailAutomationRunListQuery](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListAutomationRuns(c.Request().Context(), &maildto.AutomationRunListReq{
		AutomationID: parseID(query.AutomationID),
		Status:       query.Status,
		Page:         parseInt(query.Page, 1),
		PageSize:     parseInt(query.PageSize, 20),
	})
	if err != nil {
		return nil, mailBadReq(err)
	}
	jsonRunTexts(jsonOutletTr(c), res.Items)
	return web.OK(res), nil
}

// AutomationRunDetail 取一条自动化运行详情。
func (h *Handle) AutomationRunDetail(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.AutomationRunDetail(c.Request().Context(), parseID(query.ID))
	if err != nil {
		return nil, mailBadReq(err)
	}
	jsonRunDetailTexts(jsonOutletTr(c), res)
	return web.OK(res), nil
}

// AutomationTick 推进一次到期运行。
func (h *Handle) AutomationTick(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailTickQuery](c)
	if err != nil {
		return nil, err
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 200
	}
	n, err := h.svc.EnqueueDueRuns(c.Request().Context(), limit)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(map[string]any{"queued": n}), nil
}

// AccountList 列出邮件账户。
func (h *Handle) AccountList(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailAccountListQuery](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListAccounts(c.Request().Context(), query.Purpose)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(list), nil
}

// AccountSave 保存邮件账户。
func (h *Handle) AccountSave(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.SaveAccountReq](c)
	if err != nil {
		return nil, err
	}
	var item *maildto.AccountItem
	if req.ID > 0 {
		item, err = h.svc.UpdateAccount(c.Request().Context(), req)
	} else {
		item, err = h.svc.CreateAccount(c.Request().Context(), req)
	}
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgSaveSuccess, item), nil
}

// AccountDelete 删除邮件账户。
func (h *Handle) AccountDelete(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	id := parseID(query.ID)
	if id == 0 {
		return nil, mailBadReq(facing.New(mailenums.ErrInvalidParam))
	}
	if err := h.svc.DeleteAccount(c.Request().Context(), id); err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgDeleteSuccess, nil), nil
}

// AccountSetDefault 设置默认邮件账户。
func (h *Handle) AccountSetDefault(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	id := parseID(query.ID)
	if id == 0 {
		return nil, mailBadReq(facing.New(mailenums.ErrInvalidParam))
	}
	if err := h.svc.SetDefaultAccount(c.Request().Context(), id); err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgSaveSuccess, nil), nil
}

// AccountTestSend 发送一封测试邮件。
func (h *Handle) AccountTestSend(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.TestSendReq](c)
	if err != nil {
		return nil, err
	}
	req.Lang = response.RequestLanguage(c)
	res, err := h.svc.TestSend(c.Request().Context(), req)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgTestSent, res), nil
}

// TemplateList 列出邮件模板。
func (h *Handle) TemplateList(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailTemplateListQuery](c)
	if err != nil {
		return nil, err
	}
	list, err := h.svc.ListTemplates(c.Request().Context(), query.TemplateKey)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(list), nil
}

// TemplateSave 保存邮件模板。
func (h *Handle) TemplateSave(c *web.Ctx) (web.Result, error) {
	req, err := binding.JSON[maildto.SaveTemplateReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	item, err := h.svc.UpsertTemplate(c.Request().Context(), req)
	if err != nil {
		// 乐观锁冲突必须原样返回 409：编辑器据此提示「已被他人修改，请刷新」，
		// 统一压成 400 会让前端无法区分冲突与参数错误。
		return nil, err
	}
	return web.OKMsg(mailenums.MsgSaveSuccess, item), nil
}

// TemplateDelete 删除邮件模板。
func (h *Handle) TemplateDelete(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailTemplateKeyQuery](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteTemplate(c.Request().Context(), query.TemplateKey, query.Locale); err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgDeleteSuccess, nil), nil
}

// ContactList 列出联系人。
func (h *Handle) ContactList(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailContactListQuery](c)
	if err != nil {
		return nil, err
	}
	req := &maildto.ContactFilterReq{
		Keyword:  query.Keyword,
		Status:   query.Status,
		Page:     parseInt(query.Page, 1),
		PageSize: parseInt(query.PageSize, 20),
	}
	if tags := strings.TrimSpace(query.Tags); tags != "" {
		req.Tags = splitCSV(tags)
	}
	res, err := h.svc.ListContacts(c.Request().Context(), req)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(res), nil
}

// ContactImport 导入联系人。
func (h *Handle) ContactImport(c *web.Ctx) (web.Result, error) {
	form, err := binding.Form[maildto.ContactImportFormReq](c)
	if err != nil {
		return nil, err
	}
	content := form.Content
	if content == "" {
		if raw, err := c.GetRawData(); err == nil {
			content = string(raw)
		}
	}
	req := &maildto.ImportContactsReq{
		Content:         []byte(content),
		ConsentDeclared: form.ConsentDeclared == "true",
		ConsentSource:   form.ConsentSource,
		UpdateExisting:  form.UpdateExisting == "true",
	}
	if tags := strings.TrimSpace(form.Tags); tags != "" {
		req.DefaultTags = splitCSV(tags)
	}
	res, err := h.svc.ImportContacts(c.Request().Context(), req)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgImportSuccess, res), nil
}

// ContactStatus 改单条联系人状态。
func (h *Handle) ContactStatus(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.UpdateContactStatusReq](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.UpdateContactStatus(c.Request().Context(), req); err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgSaveSuccess, nil), nil
}

// CampaignList 列出群发活动。
func (h *Handle) CampaignList(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailCampaignListQuery](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListCampaigns(c.Request().Context(), &maildto.CampaignListReq{
		Status:   query.Status,
		Page:     parseInt(query.Page, 1),
		PageSize: parseInt(query.PageSize, 20),
	})
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(res), nil
}

// CampaignGet 取一条群发活动。
func (h *Handle) CampaignGet(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.GetCampaign(c.Request().Context(), parseID(query.ID))
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OK(res), nil
}

// CampaignSave 保存群发活动。
func (h *Handle) CampaignSave(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.SaveCampaignReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	res, err := h.svc.SaveCampaign(c.Request().Context(), req)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgSaveSuccess, res), nil
}

// CampaignDelete 删除群发活动。
func (h *Handle) CampaignDelete(c *web.Ctx) (web.Result, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	if err := h.svc.DeleteCampaign(c.Request().Context(), parseID(query.ID)); err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgDeleteSuccess, nil), nil
}

// CampaignStart 启动群发活动。
func (h *Handle) CampaignStart(c *web.Ctx) (web.Result, error) {
	req, err := binding.Form[maildto.StartCampaignReq](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.StartCampaign(c.Request().Context(), req)
	if err != nil {
		return nil, mailBadReq(err)
	}
	return web.OKMsg(mailenums.MsgCampaignStarted, res), nil
}
