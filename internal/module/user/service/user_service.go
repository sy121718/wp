package userservice

import (
	"context"

	"gorm.io/gorm"

	projectcontract "go_wp/internal/module/project/contract"
	usercontract "go_wp/internal/module/user/contract"
	userenums "go_wp/internal/module/user/enums"
	usermodel "go_wp/internal/module/user/model"
	"go_wp/pkg/captcha"
	"go_wp/pkg/risk"
)

type Service struct {
	challenge *captcha.VisitorChallenge
	features  projectcontract.FeatureReader
	m         *usermodel.UserModel

	pm    *usermodel.UserProfileModel
	prefm *usermodel.UserPreferenceModel
	mail  usercontract.MailSender

	siteName string
}

type Option func(*Service)

func WithVisitorChallenge(challenge *captcha.VisitorChallenge) Option {
	return func(s *Service) { s.challenge = challenge }
}

// 只采用站点快照中的域名。风险处置在账号查询和写入前执行，已提交的回执始终重新核验。
func (s *Service) checkVisitorAuth(ctx context.Context, action risk.Action, subject risk.Subject, host, ip, token string) error {
	subject.VisitorChallenge = s.challenge.Enabled(host, string(action))
	if err := risk.Check(ctx, action, subject); err != nil {
		return err
	}
	if token != "" {
		return s.challenge.Verify(ctx, host, string(action), token, ip)
	}
	if subject.VisitorChallenge && risk.ChallengeRequiredFor(ctx, action) {
		return userenums.Err(userenums.ErrStepUp)
	}
	return nil
}

func (s *Service) ChallengeSiteKey() string {
	return s.challenge.SiteKey()
}

// NewService 构造用户服务：三个本模块 model 由 db 就地组合，邮件事务发送是跨模块契约。
func NewService(
	db *gorm.DB,
	mail usercontract.MailSender,
	siteName string,
	features projectcontract.FeatureReader,
	options ...Option,
) *Service {
	if siteName == "" {
		siteName = "本站"
	}
	svc := &Service{
		m:        usermodel.NewUserModel(db),
		pm:       usermodel.NewUserProfileModel(db),
		prefm:    usermodel.NewUserPreferenceModel(db),
		mail:     mail,
		siteName: siteName,
		features: features,
	}
	for _, option := range options {
		option(svc)
	}
	return svc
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
