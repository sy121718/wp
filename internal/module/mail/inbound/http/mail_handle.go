package mailhttp

import (
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"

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

// ---------------------------------------------------------------- API 出口

// AutomationSave 保存自动化流程定义。
func (h *Handle) AutomationSave(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SaveAutomationReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	return h.svc.SaveAutomation(c.Context(), req)
}

// AutomationLayout 保存自动化画布节点位置。
func (h *Handle) AutomationLayout(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SaveAutomationLayoutReq](c)
	if err != nil {
		return nil, err
	}
	return nil, h.svc.SaveAutomationLayout(c.Context(), req)
}

// AutomationList 列出自动化流程。
func (h *Handle) AutomationList(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailAutomationListQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListAutomations(c.Context(), &maildto.AutomationListReq{
		Status:   query.Status,
		Page:     parseInt(query.Page, 1),
		PageSize: parseInt(query.PageSize, 20),
	})
}

// AutomationGet 取一条自动化流程。
func (h *Handle) AutomationGet(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetAutomation(c.Context(), parseID(query.ID))
}

// AutomationStatus 切换自动化流程状态。
func (h *Handle) AutomationStatus(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SetAutomationStatusReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	return nil, h.svc.SetAutomationStatus(c.Context(), req)
}

// AutomationDelete 删除一条自动化流程。
func (h *Handle) AutomationDelete(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	return nil, h.svc.DeleteAutomation(c.Context(), parseID(query.ID))
}

// AutomationStartRun 手动触发一次自动化运行。
func (h *Handle) AutomationStartRun(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.AutomationRunReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	started, err := h.svc.StartRun(c.Context(), req.AutomationID, req.ContactID, "manual")
	if err != nil {
		return nil, err
	}
	if !started {
		return nil, mailenums.Err(mailenums.ErrAutomationRunExists)
	}
	return nil, nil
}

// AutomationRunList 列出自动化运行记录。
func (h *Handle) AutomationRunList(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailAutomationRunListQuery](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.ListAutomationRuns(c.Context(), &maildto.AutomationRunListReq{
		AutomationID: parseID(query.AutomationID),
		Status:       query.Status,
		Page:         parseInt(query.Page, 1),
		PageSize:     parseInt(query.PageSize, 20),
	})
	if err != nil {
		return nil, err
	}
	jsonRunTexts(response.RequestText(c), res.Items)
	return res, nil
}

// AutomationRunDetail 取一条自动化运行详情。
func (h *Handle) AutomationRunDetail(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	res, err := h.svc.AutomationRunDetail(c.Context(), parseID(query.ID))
	if err != nil {
		return nil, err
	}
	jsonRunDetailTexts(response.RequestText(c), res)
	return res, nil
}

// AutomationTick 推进一次到期运行。
func (h *Handle) AutomationTick(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailTickQuery](c)
	if err != nil {
		return nil, err
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 200
	}
	n, err := h.svc.EnqueueDueRuns(c.Context(), limit)
	if err != nil {
		return nil, err
	}
	return map[string]any{"queued": n}, nil
}

// AccountList 列出邮件账户。
func (h *Handle) AccountList(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailAccountListQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListAccounts(c.Context(), query.Purpose)
}

// AccountSave 保存邮件账户。
func (h *Handle) AccountSave(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.SaveAccountReq](c)
	if err != nil {
		return nil, err
	}
	var item *maildto.AccountItem
	if req.ID > 0 {
		item, err = h.svc.UpdateAccount(c.Context(), req)
	} else {
		item, err = h.svc.CreateAccount(c.Context(), req)
	}
	if err != nil {
		return nil, err
	}
	return item, nil
}

// AccountDelete 删除邮件账户。
func (h *Handle) AccountDelete(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	id := parseID(query.ID)
	if id == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	return nil, h.svc.DeleteAccount(c.Context(), id)
}

// AccountSetDefault 设置默认邮件账户。
func (h *Handle) AccountSetDefault(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	id := parseID(query.ID)
	if id == 0 {
		return nil, mailenums.Err(mailenums.ErrInvalidParam)
	}
	return nil, h.svc.SetDefaultAccount(c.Context(), id)
}

// AccountTestSend 发送一封测试邮件。
func (h *Handle) AccountTestSend(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.TestSendReq](c)
	if err != nil {
		return nil, err
	}
	req.Lang = response.RequestLanguage(c)
	return h.svc.TestSend(c.Context(), req)
}

// TemplateList 列出邮件模板。
func (h *Handle) TemplateList(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailTemplateListQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListTemplates(c.Context(), query.TemplateKey)
}

// TemplateSave 保存邮件模板。
func (h *Handle) TemplateSave(c *web.Ctx) (any, error) {
	req, err := binding.JSON[maildto.SaveTemplateReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	// 乐观锁冲突必须原样返回 409：编辑器据此提示「已被他人修改，请刷新」，
	// 统一压成 400 会让前端无法区分冲突与参数错误。
	return h.svc.UpsertTemplate(c.Context(), req)
}

// TemplateDelete 删除邮件模板。
func (h *Handle) TemplateDelete(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailTemplateKeyQuery](c)
	if err != nil {
		return nil, err
	}
	return nil, h.svc.DeleteTemplate(c.Context(), query.TemplateKey, query.Locale)
}

// ContactList 列出联系人。
func (h *Handle) ContactList(c *web.Ctx) (any, error) {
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
	return h.svc.ListContacts(c.Context(), req)
}

// ContactImport 导入联系人。
func (h *Handle) ContactImport(c *web.Ctx) (any, error) {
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
	return h.svc.ImportContacts(c.Context(), req)
}

// ContactStatus 改单条联系人状态。
func (h *Handle) ContactStatus(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.UpdateContactStatusReq](c)
	if err != nil {
		return nil, err
	}
	return nil, h.svc.UpdateContactStatus(c.Context(), req)
}

// CampaignList 列出群发活动。
func (h *Handle) CampaignList(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailCampaignListQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.ListCampaigns(c.Context(), &maildto.CampaignListReq{
		Status:   query.Status,
		Page:     parseInt(query.Page, 1),
		PageSize: parseInt(query.PageSize, 20),
	})
}

// CampaignGet 取一条群发活动。
func (h *Handle) CampaignGet(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetCampaign(c.Context(), parseID(query.ID))
}

// CampaignSave 保存群发活动。
func (h *Handle) CampaignSave(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.SaveCampaignReq](c)
	if err != nil {
		return nil, err
	}
	req.OperatorID = builtin.CurrentUserID(c)
	return h.svc.SaveCampaign(c.Context(), req)
}

// CampaignDelete 删除群发活动。
func (h *Handle) CampaignDelete(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	return nil, h.svc.DeleteCampaign(c.Context(), parseID(query.ID))
}

// CampaignStart 启动群发活动。
func (h *Handle) CampaignStart(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.StartCampaignReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.StartCampaign(c.Context(), req)
}
