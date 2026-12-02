package mailservice

import (
	mailcontract "go_wp/internal/module/mail/contract"
	"net/http"

	"gorm.io/gorm"

	mailmodel "go_wp/internal/module/mail/model"
)

type Service struct {
	m *mailmodel.MailModel

	cipherSecret string

	webhookClient *http.Client
	resolver      DNSResolver

	// productCards 是商品卡片块的只读端口（组合根接线；未接线时该块渲染为空）。
	productCards mailcontract.ProductCardPort
}

func NewService(db *gorm.DB, cipherSecret string) *Service {
	return &Service{m: mailmodel.NewMailModel(db), cipherSecret: cipherSecret}
}

func (s *Service) SetWebhookClient(c *http.Client) { s.webhookClient = c }

// SetDNSResolver 注入 DNS 解析器（测试与运维用）。
func (s *Service) SetDNSResolver(r DNSResolver) { s.resolver = r }

// SetProductCardPort 注入商品卡片只读端口（组合根接线）。
func (s *Service) SetProductCardPort(p mailcontract.ProductCardPort) { s.productCards = p }
