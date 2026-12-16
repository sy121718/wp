package mailservice

import (
	mailcontract "go_wp/internal/module/mail/contract"
	maildto "go_wp/internal/module/mail/dto"
	"net/http"

	"gorm.io/gorm"

	mailmodel "go_wp/internal/module/mail/model"
)

// MailRenderer 是邮件片段与正文渲染端口；实现由展示层提供，组合根注入。
type MailRenderer interface {
	TrackingPixel(url string) (string, error)
	BodyEndIndex(html string) int
	Unsubscribe(lang string, view maildto.TemplateUnsubscribeView) (string, error)
	ProductCard(view maildto.TemplateProductCardView) (string, error)
	TemplateDocument(view maildto.TemplateDocumentView) (string, error)
	TemplateBlock(view maildto.TemplateBlockView) (string, error)
	TemplateNodeInner(view maildto.TemplateNodeInnerView) (string, error)
	TestMessage(lang, part, key string) (string, error)
}

type Service struct {
	m *mailmodel.MailModel

	cipherSecret string

	webhookClient *http.Client
	resolver      DNSResolver

	// productCards 是商品卡片块的只读端口（组合根接线；未接线时该块渲染为空）。
	productCards mailcontract.ProductCardPort

	renderer MailRenderer
}

func NewService(db *gorm.DB, cipherSecret string, renderer MailRenderer) *Service {
	return &Service{m: mailmodel.NewMailModel(db), cipherSecret: cipherSecret, renderer: renderer}
}

// MailLinkDeps 是邮件域的晚接依赖。
type MailLinkDeps struct {
	// WebhookClient 是投递回执回调用的 HTTP 客户端。
	WebhookClient *http.Client
	// DNSResolver 是域名校验用的解析器。
	DNSResolver DNSResolver
	// ProductCard 是商品卡片只读端口（组合根接线）。
	ProductCard mailcontract.ProductCardPort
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
}
