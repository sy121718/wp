package mailcontract

import (
	"context"
	"net/http"
	"time"

	maildto "go_wp/internal/module/mail/dto"
	"go_wp/pkg/pagination"
)

type MailService interface {
	// HasCipherSecret 报告 app.secret 是否已配置（决定账号密钥能否落库）。
	HasCipherSecret() bool
	CreateAccount(ctx context.Context, req *maildto.SaveAccountReq) (*maildto.AccountItem, error)
	UpdateAccount(ctx context.Context, req *maildto.SaveAccountReq) (*maildto.AccountItem, error)
	GetAccount(ctx context.Context, id uint64) (*maildto.AccountItem, error)
	ListAccounts(ctx context.Context, purpose string) ([]*maildto.AccountItem, error)
	ListAccountsPage(ctx context.Context, purpose string, page, limit int) ([]*maildto.AccountItem, pagination.Page, error)
	DeleteAccount(ctx context.Context, id uint64) error
	DeleteAccounts(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error)
	SetDefaultAccount(ctx context.Context, id uint64) error
	ResumeAccount(ctx context.Context, id uint64) error
	TestSend(ctx context.Context, req *maildto.TestSendReq) (*maildto.TestSendResp, error)

	UpsertTemplate(ctx context.Context, req *maildto.SaveTemplateReq) (*maildto.TemplateItem, error)
	ListTemplatePresets(ctx context.Context) ([]maildto.TemplatePresetItem, error)

	ListTemplateVersions(ctx context.Context, templateID uint64) ([]*maildto.TemplateVersionItem, error)
	VariableCatalog(ctx context.Context) (*maildto.TemplateVariableCatalog, error)
	RollbackTemplate(ctx context.Context, templateKey, locale string, version int64) error

	TemplateForEditor(ctx context.Context, key, locale string) (*maildto.TemplateItem, *maildto.TemplateEditorMeta, error)
	ListTemplates(ctx context.Context, key string) ([]*maildto.TemplateItem, error)
	ListTemplatesPage(ctx context.Context, filter maildto.TemplateFilter, page, limit int) ([]*maildto.TemplateItem, pagination.Page, error)
	TemplateLocales(ctx context.Context) ([]string, error)
	DeleteTemplate(ctx context.Context, key, locale string) error
	DeleteTemplates(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error)

	ImportContacts(ctx context.Context, req *maildto.ImportContactsReq) (*maildto.ImportContactsResp, error)
	ListContacts(ctx context.Context, req *maildto.ContactFilterReq) (*maildto.ContactListResp, error)
	UpdateContactStatus(ctx context.Context, req *maildto.UpdateContactStatusReq) error
	UpdateContactsStatus(ctx context.Context, req *maildto.UpdateContactsStatusReq) error

	CreateContact(ctx context.Context, req *maildto.SaveContactReq) (id uint64, err error)

	// GetContact 读取单条联系人事实，供后台编辑页回填。
	GetContact(ctx context.Context, id uint64) (*maildto.ContactItem, error)

	UpdateContact(ctx context.Context, req *maildto.SaveContactReq) (err error)

	DeleteContacts(ctx context.Context, req *maildto.DeleteContactsReq) (deleted int64, err error)

	TagContacts(ctx context.Context, req *maildto.TagContactsReq) (changed int, err error)

	ListContactTags(ctx context.Context) (tags []string, err error)

	SaveCampaign(ctx context.Context, req *maildto.SaveCampaignReq) (*maildto.CampaignItem, error)
	ListCampaigns(ctx context.Context, req *maildto.CampaignListReq) (*maildto.CampaignListResp, error)
	GetCampaign(ctx context.Context, id uint64) (*maildto.CampaignItem, error)
	DeleteCampaign(ctx context.Context, id uint64) error
	DeleteCampaigns(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error)
	StartCampaign(ctx context.Context, req *maildto.StartCampaignReq) (*maildto.StartCampaignResp, error)

	ScheduleCampaign(ctx context.Context, campaignID uint64, at time.Time) error
	CancelSchedule(ctx context.Context, campaignID uint64) error
	StartOrScheduleCampaign(ctx context.Context, campaignID uint64, scheduleAt string) error

	CampaignReport(ctx context.Context, campaignID uint64, page, pageSize int) (*maildto.CampaignReport, error)

	SaveSegment(ctx context.Context, req *maildto.SaveSegmentReq) (*maildto.SegmentItem, error)
	ListSegments(ctx context.Context, status string) ([]*maildto.SegmentItem, error)
	ListSegmentsPage(ctx context.Context, status string, page, size int) (*maildto.SegmentListResp, error)
	GetSegment(ctx context.Context, id uint64) (*maildto.SegmentItem, error)
	DeleteSegment(ctx context.Context, id uint64) error
	DeleteSegments(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error)
	PreviewSegment(ctx context.Context, req *maildto.SegmentPreviewReq) (*maildto.SegmentPreviewResp, error)

	SaveList(ctx context.Context, req *maildto.SaveListReq) (*maildto.ListItem, error)
	ListLists(ctx context.Context, publicOnly bool) ([]*maildto.ListItem, error)
	DeleteList(ctx context.Context, id uint64) error
	ContactListMemberships(ctx context.Context, contactID uint64) ([]maildto.ListMemberItem, error)
	Subscribe(ctx context.Context, req *maildto.SubscribeReq) (*maildto.SubscribeResp, error)
	ConfirmDoubleOptIn(ctx context.Context, token string) (string, error)
	PreferenceCenter(ctx context.Context, token string) (*maildto.PreferenceCenterView, error)
	UpdatePreferences(ctx context.Context, token string, listIDs []uint64, action string) error
	// ExportContactData / EraseContactData 的 operatorID/operatorName 记入 GDPR 审计。
	ExportContactData(ctx context.Context, contactID uint64, operatorID, operatorName string) ([]byte, error)
	EraseContactData(ctx context.Context, contactID uint64, operatorID, operatorName string) error

	Dashboard(ctx context.Context, days int, includeBot bool) (*maildto.DashboardResp, error)
	AccountHealth(ctx context.Context) ([]maildto.AccountHealthItem, error)
	CheckDomainAuth(ctx context.Context, domain, selector string) (*maildto.DomainAuthResult, error)

	SaveAutomation(ctx context.Context, req *maildto.SaveAutomationReq) (*maildto.AutomationItem, error)
	ListAutomations(ctx context.Context, req *maildto.AutomationListReq) (*maildto.AutomationListResp, error)
	GetAutomation(ctx context.Context, id uint64) (*maildto.AutomationItem, error)
	SetAutomationStatus(ctx context.Context, req *maildto.SetAutomationStatusReq) error

	SaveAutomationLayout(ctx context.Context, req *maildto.SaveAutomationLayoutReq) error
	DeleteAutomation(ctx context.Context, id uint64) error
	DeleteAutomations(ctx context.Context, req *maildto.DeleteIDsReq) (deleted int64, err error)

	StartRun(ctx context.Context, automationID, contactID uint64, triggerEvent string) (bool, error)

	RunAutomation(ctx context.Context, runID uint64) error

	ListAutomationRuns(ctx context.Context, req *maildto.AutomationRunListReq) (*maildto.AutomationRunListResp, error)
	AutomationRunDetail(ctx context.Context, runID uint64) (*maildto.AutomationRunDetailResp, error)

	EnqueueDueRuns(ctx context.Context, limit int) (int, error)

	SendTemplate(ctx context.Context, req *maildto.SendTemplateReq) (*maildto.SendResult, error)

	SignTrackToken(p maildto.TrackPayload) (string, error)
	ParseTrackToken(token string) (maildto.TrackPayload, error)
	InjectTracking(html string, p maildto.TrackPayload) (string, error)
	NewAutomationDraft() *maildto.AutomationItem
	AutomationFrequencyFacts(freq string) (everyTime, once bool)
	AutomationCanvasMeta(ctx context.Context, item *maildto.AutomationItem) (maildto.AutomationCanvasMeta, error)
	RecordOpenEvent(ctx context.Context, p maildto.TrackPayload, ip, ua string)
	RecordClickEvent(ctx context.Context, p maildto.TrackPayload, ip, ua string)
	RecordTrackEvent(ctx context.Context, p maildto.TrackPayload, eventType, ip, ua string)
	UnsubscribeByToken(ctx context.Context, token, ip, ua string) (string, error)
}

type MailQueryReader interface {
	ListContacts(ctx context.Context, req *maildto.ContactFilterReq) (res *maildto.ContactListResp, err error)

	ListCampaigns(ctx context.Context, req *maildto.CampaignListReq) (res *maildto.CampaignListResp, err error)

	CampaignReport(ctx context.Context, campaignID uint64, page, pageSize int) (res *maildto.CampaignReport, err error)

	ListTemplates(ctx context.Context, key string) (res []*maildto.TemplateItem, err error)

	ListAccounts(ctx context.Context, purpose string) (res []*maildto.AccountItem, err error)
}

type CampaignWriter interface {
	SaveCampaign(ctx context.Context, req *maildto.SaveCampaignReq) (res *maildto.CampaignItem, err error)

	StartCampaign(ctx context.Context, req *maildto.StartCampaignReq) (res *maildto.StartCampaignResp, err error)

	DeleteCampaign(ctx context.Context, id uint64) (err error)
}

type ContactWriter interface {
	CreateContact(ctx context.Context, req *maildto.SaveContactReq) (id uint64, err error)

	UpdateContact(ctx context.Context, req *maildto.SaveContactReq) (err error)

	UpdateContactStatus(ctx context.Context, req *maildto.UpdateContactStatusReq) (err error)

	DeleteContacts(ctx context.Context, req *maildto.DeleteContactsReq) (deleted int64, err error)

	TagContacts(ctx context.Context, req *maildto.TagContactsReq) (changed int, err error)
}

// PreferenceService 是访客偏好中心与订阅确认所需的最小契约（由 service.Service 实现）。
type PreferenceService interface {
	PreferenceCenter(ctx context.Context, token string) (*maildto.PreferenceCenterView, error)
	UpdatePreferences(ctx context.Context, token string, listIDs []uint64, action string) error
	ConfirmDoubleOptIn(ctx context.Context, token string) (string, error)
	Subscribe(ctx context.Context, req *maildto.SubscribeReq) (*maildto.SubscribeResp, error)
}

// ProviderEventService 是投递商入站回调所需的最小契约（由 service.Service 实现）。
type ProviderEventService interface {
	AccountByWebhookToken(ctx context.Context, token string) (*maildto.MailAccountWebhook, error)
	IngestProviderEvent(ctx context.Context, account *maildto.MailAccountWebhook, r *http.Request, body []byte) error
}

type TransactionalSender interface {
	SendTransactional(ctx context.Context, in *SendInput) (*SendOutcome, error)
}

type SendInput struct {
	TemplateKey string

	Locale string

	To string

	Vars map[string]any
}

type SendOutcome struct {
	Queued bool

	Suppressed bool
}

type TrackingService interface {
	ParseTrackToken(token string) (maildto.TrackPayload, error)
	InjectTracking(html string, p maildto.TrackPayload) (string, error)
	NewAutomationDraft() *maildto.AutomationItem
	AutomationFrequencyFacts(freq string) (everyTime, once bool)
	AutomationStructureEditable(status string) bool
	RecordOpenEvent(ctx context.Context, p maildto.TrackPayload, ip, ua string)
	RecordClickEvent(ctx context.Context, p maildto.TrackPayload, ip, ua string)
	RecordTrackEvent(ctx context.Context, p maildto.TrackPayload, eventType, ip, ua string)
	UnsubscribeByToken(ctx context.Context, token, ip, ua string) (string, error)
}

// SendTemplateReq 是单封模板邮件发送的请求（透传 maildto）。
type SendTemplateReq = maildto.SendTemplateReq
