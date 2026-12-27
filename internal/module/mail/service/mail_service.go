package mailservice

import (
	"context"
	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	"net"
	"net/http"
	"os"
	"time"

	"gorm.io/gorm"

	mailmodel "go_wp/internal/module/mail/model"
	"go_wp/pkg/cache"
	mailprovider "go_wp/pkg/mailer/provider"
)

const defaultMailAccountCacheTTL = 15 * time.Second

// MailRenderer 是邮件片段与正文渲染端口；实现由展示层提供，组合根注入。
type MailRenderer interface {
	TrackingPixel(url string) (string, error)
	BodyEndIndex(html string) int
	Unsubscribe(lang string, view maildto.TemplateUnsubscribeView) (string, error)
	ProductCard(view maildto.TemplateProductCardView) (string, error)
	TemplateDocument(view maildto.TemplateDocumentView) (string, error)
	TemplateBlock(view maildto.TemplateBlockView) (string, error)
	TemplateNodeInner(view maildto.TemplateNodeInnerView) (string, error)
	TestMessage(lang, part string) (string, error)
	FormNotice(lang string, view maildto.FormNoticeView) (string, error)
}

type Service struct {
	m *mailmodel.MailModel

	cipherSecret string

	webhookClient *http.Client
	resolver      DNSResolver

	// smtpAllowedHosts 为管理员批准的 SMTP 中继允许清单（域名 / IP / CIDR）；
	// 默认读 GOWP_MAIL_SMTP_ALLOWED_HOSTS，为空时仅允许公网全局单播地址。
	smtpAllowedHosts []string
	smtpLookupIP     func(ctx context.Context, host string) ([]net.IPAddr, error)

	// productCards 是商品卡片块的只读端口（组合根接线；未接线时该块渲染为空）。
	productCards mailcontract.ProductCardPort

	renderer MailRenderer

	defaultAccCache *cache.LocalCache[SendPurpose, *mailmodel.MailAccountEntity]
	accountCache    *cache.LocalCache[uint64, *mailmodel.MailAccountEntity]
	templateCache   *cache.LocalCache[string, *mailmodel.MailTemplateEntity]
}

func NewService(db *gorm.DB, cipherSecret string, renderer MailRenderer) *Service {
	return &Service{
		m:                mailmodel.NewMailModel(db),
		cipherSecret:     cipherSecret,
		renderer:         renderer,
		smtpAllowedHosts: mailprovider.ParseSMTPAllowedHosts(os.Getenv("GOWP_MAIL_SMTP_ALLOWED_HOSTS")),
		defaultAccCache: cache.NewLocalCache[SendPurpose, *mailmodel.MailAccountEntity](cache.LocalOptions[SendPurpose, *mailmodel.MailAccountEntity]{
			Capacity:        16,
			TTL:             defaultMailAccountCacheTTL,
			MissingCapacity: 16,
			MissingTTL:      defaultMailAccountCacheTTL,
		}),
		accountCache: cache.NewLocalCache[uint64, *mailmodel.MailAccountEntity](cache.LocalOptions[uint64, *mailmodel.MailAccountEntity]{
			Capacity:        128,
			TTL:             defaultMailAccountCacheTTL,
			MissingCapacity: 64,
			MissingTTL:      defaultMailAccountCacheTTL,
		}),
		templateCache: cache.NewLocalCache[string, *mailmodel.MailTemplateEntity](cache.LocalOptions[string, *mailmodel.MailTemplateEntity]{
			Capacity:        256,
			TTL:             defaultMailAccountCacheTTL,
			MissingCapacity: 128,
			MissingTTL:      defaultMailAccountCacheTTL,
		}),
	}
}

// MailLinkDeps 是邮件域的晚接依赖。
type MailLinkDeps struct {
	// WebhookClient 是投递回执回调用的 HTTP 客户端。
	WebhookClient *http.Client
	// DNSResolver 是域名校验用的解析器。
	DNSResolver DNSResolver
	// ProductCard 是商品卡片只读端口（组合根接线）。
	ProductCard mailcontract.ProductCardPort
	// SMTPAllowedHosts 覆盖管理员批准的 SMTP 中继清单（保存、测试、worker 发信共用）。
	SMTPAllowedHosts []string
	// SMTPLookupIP 仅用于隔离测试注入替身 DNS 解析器。
	SMTPLookupIP func(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Link 接齐邮件域的晚接端口。
func (s *Service) Link(d MailLinkDeps) {
	if s == nil {
		return
	}
	if d.WebhookClient != nil {
		s.webhookClient = d.WebhookClient
	}
	if d.DNSResolver != nil {
		s.resolver = d.DNSResolver
	}
	if d.ProductCard != nil {
		s.productCards = d.ProductCard
	}
	if d.SMTPAllowedHosts != nil {
		s.smtpAllowedHosts = append([]string(nil), d.SMTPAllowedHosts...)
	}
	if d.SMTPLookupIP != nil {
		s.smtpLookupIP = d.SMTPLookupIP
	}
}
