package userservice

import (
	"gorm.io/gorm"

	usercontract "go_wp/internal/module/user/contract"
	usermodel "go_wp/internal/module/user/model"
)

type Service struct {
	m *usermodel.UserModel

	pm    *usermodel.UserProfileModel
	prefm *usermodel.UserPreferenceModel
	mail  usercontract.MailSender

	siteName string
}

// NewService 构造用户服务：三个本模块 model 由 db 就地组合，邮件事务发送是跨模块契约。
func NewService(
	db *gorm.DB,
	mail usercontract.MailSender,
	siteName string,
) *Service {
	if siteName == "" {
		siteName = "本站"
	}
	return &Service{
		m:        usermodel.NewUserModel(db),
		pm:       usermodel.NewUserProfileModel(db),
		prefm:    usermodel.NewUserPreferenceModel(db),
		mail:     mail,
		siteName: siteName,
	}
}

var _ usercontract.UserService = (*Service)(nil)

var _ usercontract.CustomerAdminPort = (*Service)(nil)
