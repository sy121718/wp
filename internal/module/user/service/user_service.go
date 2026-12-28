package userservice

import (
	"context"
	projectcontract "go_wp/internal/module/project/contract"
	"gorm.io/gorm"

	usercontract "go_wp/internal/module/user/contract"
	usermodel "go_wp/internal/module/user/model"
)

type Service struct {
	features projectcontract.FeatureReader
	m        *usermodel.UserModel

	pm    *usermodel.UserProfileModel
	prefm *usermodel.UserPreferenceModel
	mail  usercontract.MailSender

	siteName string
}

// NewService 构造用户服务：三个本模块 model 由 db 就地组合，邮件事务发送是跨模块契约。
func NewService(
	db *gorm.DB,
	mail usercontract.MailSender,
	siteName string, features projectcontract.FeatureReader,
) *Service {
	if siteName == "" {
		siteName = "本站"
	}
	return &Service{
		m:        usermodel.NewUserModel(db),
		pm:       usermodel.NewUserProfileModel(db),
		prefm:    usermodel.NewUserPreferenceModel(db),
		mail:     mail,
		siteName: siteName, features: features,
	}
}

var _ usercontract.UserService = (*Service)(nil)

var _ usercontract.CustomerAdminPort = (*Service)(nil)

// UserRoles 批量读用户角色标签（供折扣规则 user_roles 条件使用）。
func (s *Service) UserRoles(ctx context.Context, userIDs []uint64) (map[uint64][]string, error) {
	if s == nil || s.m == nil {
		return map[uint64][]string{}, nil
	}
	return s.m.ListRolesByIDs(ctx, userIDs)
}
