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
}

func NewService(db *gorm.DB, cipherSecret string) *Service {
	return &Service{m: mailmodel.NewMailModel(db), cipherSecret: cipherSecret}
}

func (s *Service) SetWebhookClient(c *http.Client) { s.webhookClient = c }
