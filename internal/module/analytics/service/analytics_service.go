package analyticsservice

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"gorm.io/gorm"

	analyticscontract "go_wp/internal/module/analytics/contract"
	analyticsenums "go_wp/internal/module/analytics/enums"
	analyticsmodel "go_wp/internal/module/analytics/model"
	projectcontract "go_wp/internal/module/project/contract"
)

var _ analyticscontract.AnalyticsService = (*Service)(nil)

var (
	ErrInvalidParam = analyticsenums.Err(analyticsenums.ErrInvalidParam)
	ErrInvalidRange = analyticsenums.Err(analyticsenums.ErrInvalidRange)
)

type Service struct {
	m *analyticsmodel.Model

	pepper string

	now func() time.Time

	projects projectcontract.ProjectService

	retention projectcontract.RetentionPolicyReader
}

func (s *Service) setProjects(projects projectcontract.ProjectService) {
	if s == nil || projects == nil {
		return
	}
	s.projects = projects
	s.retention, _ = projects.(projectcontract.RetentionPolicyReader)
}

func (s *Service) projectIDs(ctx context.Context) ([]string, error) {
	if s == nil || s.projects == nil {
		return nil, analyticsenums.Err(analyticsenums.ErrInvalidParam)
	}
	list, err := s.projects.List(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list))
	for i := range list {
		if id := strings.TrimSpace(list[i].ID); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, analyticsenums.Err(analyticsenums.ErrInvalidParam)
	}
	return ids, nil
}

func NewService(db *gorm.DB, projects projectcontract.ProjectService, pepper string) *Service {
	s := &Service{m: analyticsmodel.NewModel(db), pepper: pepper, now: func() time.Time { return time.Now().UTC() }}
	s.setProjects(projects)
	return s
}

func ResolveAnonSalt(independent, sessionSecret string) (salt string, independentSalt bool) {
	if v := strings.TrimSpace(independent); v != "" {
		return v, true
	}
	return deriveAnonSalt(sessionSecret), false
}

const anonSaltInfo = "go_wp/analytics/anon-hash/v1"

const anonSaltLen = 32

const anonSaltMinLen = 32

func WeakAnonSalt(salt string) bool {
	return len(strings.TrimSpace(salt)) < anonSaltMinLen
}

// SaltWarnings 给出打点盐配置的告警文案（不含日志调用本身）。
//
// 盐的来路在启动层决定（配置项 analytics.pepper 与会话密钥各是什么），
// 但「什么情况下要说哪句话」是打点口径的一部分，留在服务包里，启动层只负责打印。
func SaltWarnings(configured, salt string, independent bool) []string {
	if independent {
		if WeakAnonSalt(salt) {
			return []string{"analytics.pepper 过短（建议用 openssl rand -hex 32 生成 64 位十六进制）：短盐可被枚举反查，带盐哈希会退化成裸哈希"}
		}
		return nil
	}
	if strings.TrimSpace(salt) == "" {
		return []string{"打点匿名哈希的盐为空（未配置 analytics.pepper 且会话密钥为空）：裸哈希可被枚举反查，请配置独立盐（openssl rand -hex 32）"}
	}
	return []string{"未配置 analytics.pepper：打点盐由会话密钥经 HKDF 派生，不泄露会话密钥，但轮换会话密钥会使历史 IP 哈希断档；建议配置独立盐（openssl rand -hex 32）"}
}

func deriveAnonSalt(sessionSecret string) string {
	if sessionSecret == "" {
		return ""
	}
	key, err := hkdf.Key(sha256.New, []byte(sessionSecret), nil, anonSaltInfo, anonSaltLen)
	if err != nil {

		return ""
	}
	return hex.EncodeToString(key)
}

func (s *Service) hashAnon(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s.pepper + "\x00" + raw))
	return hex.EncodeToString(sum[:16])
}
