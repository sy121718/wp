package mailhttp

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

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
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
	text "go_wp/pkg/view/jet"
)

const (
	mailErrScene = "mail"

	mailInternalFallback = "操作失败，请稍后重试"

	mailListPageSize = 20
)

var (
	mailCampaignIDRequiredMsg = mailMsg{Key: mailenums.NoticeCampaignIDRequired, Fallback: "请先从活动列表选择一条活动，再查看它的报表。"}
	mailRunIDRequiredMsg      = mailMsg{Key: mailenums.NoticeRunIDRequired, Fallback: "请先从实例列表选择一条实例，再查看它的排障详情。"}
)

// Handle 是 mail 数据接口与页面写端点的控制器集合。
type Handle struct {
	svc mailcontract.MailService
}

// NewHandle 构造 mail 控制器。
func NewHandle(svc mailcontract.MailService) *Handle { return &Handle{svc: svc} }

// mailPageHandle 是 mail 后台页面控制器集合：页面与 HTML 写端点共用同一批服务契约。
type mailPageHandle struct {
	mail mailcontract.MailService

	assignments *assignment.Store
	assignables assignment.Directory
}

// NewMailPageHandle 构造 mail 后台页面控制器。
func NewMailPageHandle(mail mailcontract.MailService) *mailPageHandle {
	return &mailPageHandle{mail: mail}
}

type mailMsg = facing.Msg

type mailTr func(key, fallback string) string

// mailTranslate 取本请求的取词闭包，与模板里的 t/tf 同源。
func mailTranslate(c *gin.Context) mailTr { return pageview.ScopeTranslate(c) }

// mailLabel 按请求语言取一条标签词条。
func mailLabel(tr mailTr, pair mailenums.LabelPair) string {
	if strings.TrimSpace(pair.Key) == "" {
		return pair.Fallback
	}
	return tr(pair.Key, pair.Fallback)
}

func mailLabelMsg(pair mailenums.LabelPair) mailMsg {
	return mailMsg{Key: pair.Key, Fallback: pair.Fallback}
}

// mailErrMsg 把错误收成一条消息事实：业务错误保留 key，其余归口内部错误。
func mailErrMsg(c *gin.Context, err error) mailMsg {
	if err == nil {
		return mailMsg{}
	}
	fact := text.FactOf(c, mailErrScene, err)
	if !fact.Business {
		return mailInternalMsg()
	}
	return mailMsg{Key: fact.Key, Fallback: fact.Fallback}
}

func mailInternalMsg() mailMsg {
	return mailMsg{Key: mailenums.ErrInternal, Fallback: mailInternalFallback}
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

// mailQueryID 从查询串取标识：缺失与非法都按「没有」处理。
func mailQueryID(c *gin.Context) (uint64, bool) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil || strings.TrimSpace(query.ID) == "" {
		return 0, false
	}
	return mailIDOfText(query.ID), true
}

func mailPageNumber(raw string) int {
	return parseInt(raw, 1)
}

func mailListPaginationFacts(total int64, page int, param, base string) pagination.Page {
	pg := pagination.Page{Total: total, Page: page, Limit: mailListPageSize}
	pg.Base = base
	pg.PageParam = param
	pg.DropLimit = true
	return pg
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

func mailListQuery(params map[string]string) string {
	q := url.Values{}
	for k, v := range params {
		if strings.TrimSpace(v) != "" {
			q.Set(k, v)
		}
	}
	if len(q) == 0 {
		return ""
	}
	return "?" + q.Encode()
}

func mailPageQuery(page int) string {
	if page <= 1 {
		return ""
	}
	return mailListQuery(map[string]string{"page": strconv.Itoa(page)})
}

func toAnySlice[T any](in []T) []any {
	out := make([]any, 0, len(in))
	for i := range in {
		out = append(out, in[i])
	}
	return out
}

func toAnyRows[T any](in []T) []any {
	return toAnySlice(in)
}

func mailRunTexts(tr mailTr, items []maildto.AutomationRunItem) {
	for i := range items {
		items[i].ErrorMessage = mailenums.FormatRunText(tr, items[i].ErrorMessage)
	}
}

func mailRunDetailTexts(tr mailTr, d *maildto.AutomationRunDetailResp) {
	if d == nil {
		return
	}
	d.Explain = mailenums.FormatRunText(tr, d.Explain)
	d.Run.ErrorMessage = mailenums.FormatRunText(tr, d.Run.ErrorMessage)
	for i := range d.Timeline {
		d.Timeline[i].Detail = mailenums.FormatRunText(tr, d.Timeline[i].Detail)
	}
}

// mailJump 是页面读失败的统一出口：成功给消息事实，失败交共享失败出口。
func mailJump(c *gin.Context, ok bool, msg mailMsg) {
	if ok {
		pageview.SuccessWith(c, pageview.SuccessFact{Key: msg.Key, Fallback: msg.Fallback, Args: msg.Args})
		return
	}
	pageview.FailMessage(c, mailErrScene, msg.Key, msg.Fallback, msg.Args...)
}

// mailVisitorText 按请求语言取一条访客面文案。
func mailVisitorText(c *gin.Context, key, fallback string) string {
	return mailTranslate(c)(key, fallback)
}

func mailVisitorLog(c *gin.Context, err error, msg string) {
	if err == nil {
		return
	}
	logger.Scene(mailErrScene).
		With("path", c.Request.URL.Path).
		With("detail", err.Error()).
		Warn(msg)
}

func mailVisitorLogError(c *gin.Context, err error, msg string) {
	if err == nil {
		return
	}
	logger.Scene(mailErrScene).
		With("path", c.Request.URL.Path).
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

func mailTestSendFailedMsg(c *gin.Context, kind, detail string) mailMsg {
	if strings.TrimSpace(detail) != "" {
		logger.Scene(mailErrScene).
			With("user_id", builtin.CurrentUserID(c)).
			With("path", c.Request.URL.Path).
			With("kind", kind).
			Error(errors.New(detail), "测试邮件发送失败")
	}
	return mailLabelMsg(mailTestSendFailedLabel(kind))
}

// mailBatchIDsOrFail 把归一交给 service（去重、上限与解析都是业务规则），
// 这里只负责把失败事实交给共享出口。
func mailBatchIDsOrFail(c *gin.Context, raw []string) ([]uint64, bool) {
	ids, err := mailservice.NormalizeBatchIDs(raw)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, mailErrScene, err)
		return nil, false
	}
	return ids, true
}

// ---------------------------------------------------------------- API 出口

// AutomationSave 保存自动化流程定义。
func (h *Handle) AutomationSave(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.SaveAutomationReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	item, err := h.svc.SaveAutomation(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, item)
}

// AutomationLayout 保存自动化画布节点位置。
func (h *Handle) AutomationLayout(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.SaveAutomationLayoutReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	if err := h.svc.SaveAutomationLayout(c.Request.Context(), req); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgSaveSuccess, nil)
}

// AutomationList 列出自动化流程。
func (h *Handle) AutomationList(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailAutomationListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, err := h.svc.ListAutomations(c.Request.Context(), &maildto.AutomationListReq{
		Status:   query.Status,
		Page:     parseInt(query.Page, 1),
		PageSize: parseInt(query.PageSize, 20),
	})
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, res)
}

// AutomationGet 取一条自动化流程。
func (h *Handle) AutomationGet(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	item, err := h.svc.GetAutomation(c.Request.Context(), parseID(query.ID))
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, item)
}

// AutomationStatus 切换自动化流程状态。
func (h *Handle) AutomationStatus(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.SetAutomationStatusReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	if err := h.svc.SetAutomationStatus(c.Request.Context(), req); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgSaveSuccess, nil)
}

// AutomationDelete 删除一条自动化流程。
func (h *Handle) AutomationDelete(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	if err := h.svc.DeleteAutomation(c.Request.Context(), parseID(query.ID)); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgDeleteSuccess, nil)
}

// AutomationStartRun 手动触发一次自动化运行。
func (h *Handle) AutomationStartRun(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.AutomationRunReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	req.OperatorID = builtin.CurrentUserID(c)
	started, err := h.svc.StartRun(c.Request.Context(), req.AutomationID, req.ContactID, "manual")
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	if !started {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", facing.New(mailenums.ErrAutomationRunExists))
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgAutomationStarted, nil)
}

// jsonOutletTr 是 JSON 出口的取词口：投递/运行记录里的错误说明是数据接口字段，
// 取词走 pkg/response，不在 handler 里自建 i18n 闭包。
func jsonOutletTr(c *gin.Context) mailTr {
	return func(key, fallback string) string {
		return response.MsgText(c, facing.Msg{Key: key, Fallback: fallback})
	}
}

// AutomationRunList 列出自动化运行记录。
func (h *Handle) AutomationRunList(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailAutomationRunListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, err := h.svc.ListAutomationRuns(c.Request.Context(), &maildto.AutomationRunListReq{
		AutomationID: parseID(query.AutomationID),
		Status:       query.Status,
		Page:         parseInt(query.Page, 1),
		PageSize:     parseInt(query.PageSize, 20),
	})
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}

	mailRunTexts(jsonOutletTr(c), res.Items)
	response.Success(c, res)
}

// AutomationRunDetail 取一条自动化运行详情。
func (h *Handle) AutomationRunDetail(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, err := h.svc.AutomationRunDetail(c.Request.Context(), parseID(query.ID))
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	mailRunDetailTexts(jsonOutletTr(c), res)
	response.Success(c, res)
}

// AutomationTick 推进一次到期运行。
func (h *Handle) AutomationTick(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailTickQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 200
	}
	n, err := h.svc.EnqueueDueRuns(c.Request.Context(), limit)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, gin.H{"queued": n})
}

// AccountList 列出邮件账户。
func (h *Handle) AccountList(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailAccountListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	list, err := h.svc.ListAccounts(c.Request.Context(), query.Purpose)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, list)
}

// AccountSave 保存邮件账户。
func (h *Handle) AccountSave(c *gin.Context) {
	req, err := binding.ParseForm[maildto.SaveAccountReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	var item *maildto.AccountItem
	if req.ID > 0 {
		item, err = h.svc.UpdateAccount(c.Request.Context(), req)
	} else {
		item, err = h.svc.CreateAccount(c.Request.Context(), req)
	}
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgSaveSuccess, item)
}

// AccountDelete 删除邮件账户。
func (h *Handle) AccountDelete(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	id := parseID(query.ID)
	if id == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", facing.New(mailenums.ErrInvalidParam))
		return
	}
	if err := h.svc.DeleteAccount(c.Request.Context(), id); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgDeleteSuccess, nil)
}

// AccountSetDefault 设置默认邮件账户。
func (h *Handle) AccountSetDefault(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	id := parseID(query.ID)
	if id == 0 {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", facing.New(mailenums.ErrInvalidParam))
		return
	}
	if err := h.svc.SetDefaultAccount(c.Request.Context(), id); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgSaveSuccess, nil)
}

// AccountTestSend 发送一封测试邮件。
func (h *Handle) AccountTestSend(c *gin.Context) {
	req, err := binding.ParseForm[maildto.TestSendReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	req.Lang = response.RequestLanguage(c)
	res, err := h.svc.TestSend(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgTestSent, res)
}

// TemplateList 列出邮件模板。
func (h *Handle) TemplateList(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailTemplateListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	list, err := h.svc.ListTemplates(c.Request.Context(), query.TemplateKey)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, list)
}

// TemplateSave 保存邮件模板。
func (h *Handle) TemplateSave(c *gin.Context) {
	req, err := binding.ParseJSON[maildto.SaveTemplateReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	item, err := h.svc.UpsertTemplate(c.Request.Context(), req)
	if err != nil {
		// 乐观锁冲突必须原样返回 409：编辑器据此提示「已被他人修改，请刷新」，
		// 统一压成 400 会让前端无法区分冲突与参数错误。
		pageview.FailScene(c, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgSaveSuccess, item)
}

// TemplateDelete 删除邮件模板。
func (h *Handle) TemplateDelete(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailTemplateKeyQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	if err := h.svc.DeleteTemplate(c.Request.Context(), query.TemplateKey, query.Locale); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgDeleteSuccess, nil)
}

// ContactList 列出联系人。
func (h *Handle) ContactList(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailContactListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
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
	res, err := h.svc.ListContacts(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, res)
}

// ContactImport 导入联系人。
func (h *Handle) ContactImport(c *gin.Context) {
	form, err := binding.ParseForm[maildto.ContactImportFormReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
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
	res, err := h.svc.ImportContacts(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgImportSuccess, res)
}

// ContactStatus 改单条联系人状态。
func (h *Handle) ContactStatus(c *gin.Context) {
	req, err := binding.ParseForm[maildto.UpdateContactStatusReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	if err := h.svc.UpdateContactStatus(c.Request.Context(), req); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgSaveSuccess, nil)
}

// CampaignList 列出群发活动。
func (h *Handle) CampaignList(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailCampaignListQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, err := h.svc.ListCampaigns(c.Request.Context(), &maildto.CampaignListReq{
		Status:   query.Status,
		Page:     parseInt(query.Page, 1),
		PageSize: parseInt(query.PageSize, 20),
	})
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, res)
}

// CampaignGet 取一条群发活动。
func (h *Handle) CampaignGet(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, err := h.svc.GetCampaign(c.Request.Context(), parseID(query.ID))
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.Success(c, res)
}

// CampaignSave 保存群发活动。
func (h *Handle) CampaignSave(c *gin.Context) {
	req, err := binding.ParseForm[maildto.SaveCampaignReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, err := h.svc.SaveCampaign(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgSaveSuccess, res)
}

// CampaignDelete 删除群发活动。
func (h *Handle) CampaignDelete(c *gin.Context) {
	query, err := binding.ParseQuery[maildto.MailIDQuery](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	if err := h.svc.DeleteCampaign(c.Request.Context(), parseID(query.ID)); err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgDeleteSuccess, nil)
}

// CampaignStart 启动群发活动。
func (h *Handle) CampaignStart(c *gin.Context) {
	req, err := binding.ParseForm[maildto.StartCampaignReq](c)
	if err != nil {
		pageview.FailParam(c, "mail")
		return
	}
	res, err := h.svc.StartCampaign(c.Request.Context(), req)
	if err != nil {
		pageview.FailStatus(c, http.StatusBadRequest, "mail", err)
		return
	}
	response.SuccessWithMessage(c, mailenums.MsgCampaignStarted, res)
}
