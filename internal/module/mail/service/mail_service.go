package mailservice

import (
	"net/http"

	"gorm.io/gorm"

	mailmodel "go_wp/internal/module/mail/model"
)

type Service struct {
	m *mailmodel.MailModel

	cipherSecret string

	webhookClient *http.Client
	resolver      DNSResolver
}

func NewService(db *gorm.DB, cipherSecret string) *Service {
	return &Service{m: mailmodel.NewMailModel(db), cipherSecret: cipherSecret}
}

func (s *Service) SetWebhookClient(c *http.Client) { s.webhookClient = c }

// SetDNSResolver 注入 DNS 解析器（测试与运维用）。
func (s *Service) SetDNSResolver(r DNSResolver) { s.resolver = r }
