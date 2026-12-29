package mailhttp

import (
	"context"
	"strconv"
	"strings"

	"go_wp/internal/middleware/builtin"
	maildto "go_wp/internal/module/mail/dto"
	mailenums "go_wp/internal/module/mail/enums"
	mailservice "go_wp/internal/module/mail/service"
	"go_wp/pkg/assignment"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/pagination"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

const (
	mailErrScene = "mail"

	mailListPageSize = 20
)

// Handle 是 mail 数据接口与页面写端点的控制器集合。
type Handle struct {
	svc                 *mailservice.Service
	listContacts        func(ctx context.Context, req *maildto.ContactFilterReq) (res *maildto.ContactListResp, err error)
	getContact          func(ctx context.Context, id uint64) (*maildto.ContactItem, error)
	listContactTags     func(ctx context.Context) (tags []string, err error)
	listSegmentsPage    func(ctx context.Context, status string, page, size int) (*maildto.SegmentListResp, error)
	previewSegment      func(ctx context.Context, req *maildto.SegmentPreviewReq) (*maildto.SegmentPreviewResp, error)
	createContact       func(ctx context.Context, req *maildto.SaveContactReq) (id uint64, err error)
	updateContact       func(ctx context.Context, req *maildto.SaveContactReq) (err error)
	deleteContacts      func(ctx context.Context, req *maildto.DeleteContactsReq) (deleted int64, err error)
	tagContacts         func(ctx context.Context, req *maildto.TagContactsReq) (changed int, err error)
	deleteSegments      func(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error)
	automationRunDetail func(ctx context.Context, runID uint64) (res *maildto.AutomationRunDetailResp, err error)
	testSend            func(ctx context.Context, req *maildto.TestSendReq) (res *maildto.TestSendResp, err error)
	ListTemplatesPage   func(ctx context.Context, filter maildto.TemplateFilter, page, limit int) (res []*maildto.TemplateItem, pg pagination.Page, err error)
	TemplateLocales     func(ctx context.Context) ([]string, error)
	ListAutomations     func(ctx context.Context, req *maildto.AutomationListReq) (res *maildto.AutomationListResp, err error)

	// assignments / assignables 只服务活动分配抽屉；未装配时抽屉按未接入处理。
	assignments *assignment.Store
	assignables assignment.Directory
}

// NewHandle 构造 mail 控制器。
func NewHandle(svc *mailservice.Service, assignments *assignment.Store,
	assignables assignment.Directory) *Handle {
	return &Handle{
		svc:                 svc,
		listContacts:        svc.ListContacts,
		getContact:          svc.GetContact,
		listContactTags:     svc.ListContactTags,
		listSegmentsPage:    svc.ListSegmentsPage,
		previewSegment:      svc.PreviewSegment,
		createContact:       svc.CreateContact,
		updateContact:       svc.UpdateContact,
		deleteContacts:      svc.DeleteContacts,
		tagContacts:         svc.TagContacts,
		deleteSegments:      svc.DeleteSegments,
		automationRunDetail: svc.AutomationRunDetail,
		testSend:            svc.TestSend,
		ListTemplatesPage:   svc.ListTemplatesPage,
		TemplateLocales:     svc.TemplateLocales,
		ListAutomations:     svc.ListAutomations,
		assignments:         assignments,
		assignables:         assignables,
	}
}

// mailIDOfText 把表单里的数字串转成无符号整数；空串或非数字返回 0。
func mailIDOfText(text string) uint64 {
	value, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
	if err != nil {
		return 0
	}
	return value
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
	return h.ListAutomations(c.Context(), &maildto.AutomationListReq{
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
	return h.svc.GetAutomation(c.Context(), mailIDOfText(query.ID))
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
		AutomationID: mailIDOfText(query.AutomationID),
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
	res, err := h.automationRunDetail(c.Context(), mailIDOfText(query.ID))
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

// AccountTestSend 发送一封测试邮件。
func (h *Handle) AccountTestSend(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.TestSendReq](c)
	if err != nil {
		return nil, err
	}
	req.Lang = response.RequestLanguage(c)
	return h.testSend(c.Context(), req)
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

// CampaignGet 取一条群发活动。
func (h *Handle) CampaignGet(c *web.Ctx) (any, error) {
	query, err := binding.Query[maildto.MailIDQuery](c)
	if err != nil {
		return nil, err
	}
	return h.svc.GetCampaign(c.Context(), mailIDOfText(query.ID))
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

// CampaignStart 启动群发活动。
func (h *Handle) CampaignStart(c *web.Ctx) (any, error) {
	req, err := binding.Form[maildto.StartCampaignReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.StartCampaign(c.Context(), req)
}
