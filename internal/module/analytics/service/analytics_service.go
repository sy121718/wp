package analyticsservice

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"sync/atomic"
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
	db *gorm.DB
	m  *analyticsmodel.Model

	pepper string

	now func() time.Time

	projects projectcontract.ProjectLister
	sites    projectcontract.SiteReader

	collectMu         sync.Mutex
	collectBuf        []*analyticsmodel.PageViewEntity
	collectTimer      *time.Timer
	collectClosed     bool
	inFlightByProject map[string][]chan struct{}
	flushWg           sync.WaitGroup

	activeCache     atomic.Pointer[activeProjectsSnapshot]
	activeRefreshMu sync.Mutex
}

type activeProjectsSnapshot struct {
	ids     map[string]bool
	expires time.Time
}

func (s *Service) setProjects(projects projectcontract.ProjectLister) {
	if s == nil || projects == nil {
		return
	}
	s.projects = projects
}

// LinkSites 注入站点读口，供站点级日汇总获取活跃站点 ID 集合。
func (s *Service) LinkSites(sites projectcontract.SiteReader) {
	if s == nil || sites == nil {
		return
	}
	s.sites = sites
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

func NewService(db *gorm.DB, projects projectcontract.ProjectLister, pepper string) *Service {
	s := &Service{db: db, m: analyticsmodel.NewModel(db), pepper: pepper, now: func() time.Time { return time.Now().UTC() }}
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
