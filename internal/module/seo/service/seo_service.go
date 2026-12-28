package seoservice

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	analyticscontract "go_wp/internal/module/analytics/contract"
	projectcontract "go_wp/internal/module/project/contract"
	seodto "go_wp/internal/module/seo/dto"
	seoenums "go_wp/internal/module/seo/enums"
	seomodel "go_wp/internal/module/seo/model"
	skillcontract "go_wp/internal/module/skill/contract"
	"go_wp/pkg/crypto"
	"go_wp/pkg/httpclient"
	"go_wp/pkg/httpclient/ssrf"
	json "go_wp/pkg/jsonx"
)

// Service 是 SEO/流量外部连接的设置服务。
type Service struct {
	db           *gorm.DB
	m            *seomodel.Model
	cipherSecret string

	sites     projectcontract.SiteReader
	projects  projectcontract.ProjectLister
	analytics analyticscontract.TrafficReader

	httpClient   *http.Client
	authURL      string
	tokenURL     string
	gscSitesURL  string
	gscSearchURL string
	ga4AdminURL  string
	ga4ReportURL string
	now          func() time.Time

	targetGuard    func(context.Context, string) error
	crawlUserAgent string
	crawlDelay     time.Duration
	crawlMu        sync.Mutex
	crawlCancels   map[int64]context.CancelFunc

	reportMu      sync.Mutex
	reportCancels map[int64]context.CancelFunc
	reportPending int

	dataForSEOBaseURL string

	skills   skillcontract.RunService
	jobMu    sync.Mutex
	jobRuns  map[string]*jobRun
	runnerID string

	bgMu       sync.Mutex
	bgCtx      context.Context
	bgCancel   context.CancelFunc
	bgStopping bool
	bgWg       sync.WaitGroup
}

// NewService 构造服务；cipherSecret 为空时拒绝保存密钥。
func NewService(db *gorm.DB, cipherSecret string, projects projectcontract.ProjectLister) *Service {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	return &Service{
		db:           db,
		m:            seomodel.New(db),
		projects:     projects,
		cipherSecret: cipherSecret,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: httpclient.NewSafeTransport(false, 10*time.Second),
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		authURL:      "https://accounts.google.com/o/oauth2/v2/auth",
		tokenURL:     "https://oauth2.googleapis.com/token",
		gscSitesURL:  "https://www.googleapis.com/webmasters/v3/sites",
		gscSearchURL: "https://www.googleapis.com/webmasters/v3/sites",
		ga4AdminURL:  "https://analyticsadmin.googleapis.com/v1beta/accountSummaries?pageSize=200",
		ga4ReportURL: "https://analyticsdata.googleapis.com/v1beta/properties",
		now:          time.Now,

		targetGuard: func(ctx context.Context, target string) error {
			return ssrf.Check(ctx, target)
		},
		crawlUserAgent: "GoWP-Crawl/0.1",
		crawlDelay:     300 * time.Millisecond,
		crawlCancels:   make(map[int64]context.CancelFunc),
		reportCancels:  make(map[int64]context.CancelFunc),

		dataForSEOBaseURL: "https://api.dataforseo.com/",
		jobRuns:           make(map[string]*jobRun),
		runnerID:          jobRunnerName + ":" + uuid.NewString()[:8],
		bgCtx:             bgCtx,
		bgCancel:          bgCancel,
	}
}

// BindLifecycle 将异步任务（job/crawl/report）接入进程级生命周期管理；
// 返回的 stop 函数会拒绝新任务、取消在途任务并等待其完成数据库收尾后再返回。
func (s *Service) BindLifecycle(parent context.Context) func() {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	s.bgMu.Lock()
	s.bgCtx = ctx
	s.bgCancel = cancel
	s.bgStopping = false
	s.bgMu.Unlock()
	return func() {
		s.bgMu.Lock()
		s.bgStopping = true
		c := s.bgCancel
		s.bgMu.Unlock()
		if c != nil {
			c()
		}
		s.bgWg.Wait()
	}
}

// beginBackgroundTask 在 bgMu 保护下登记一个受停机管理的异步任务；
// 停机中返回 ok=false，调用方不得再派生 goroutine。
func (s *Service) beginBackgroundTask() (context.Context, bool) {
	s.bgMu.Lock()
	defer s.bgMu.Unlock()
	if s.bgStopping {
		return nil, false
	}
	if s.bgCtx == nil {
		s.bgCtx, s.bgCancel = context.WithCancel(context.Background())
	}
	s.bgWg.Add(1)
	return s.bgCtx, true
}

func isValidUUID(raw string) bool {
	_, err := uuid.Parse(strings.TrimSpace(raw))
	return err == nil
}

func validateOptionalProject(raw string) error {
	if id := strings.TrimSpace(raw); id != "" && !isValidUUID(id) {
		return seoenums.Err(seoenums.ErrProjectBad)
	}
	return nil
}

// SeoLinkDeps 是 seo 的晚接依赖。
type SeoLinkDeps struct {
	Sites projectcontract.SiteReader
	// Analytics 是本站访问汇总只读端口（流量总览双源对比与维度明细）。
	Analytics analyticscontract.TrafficReader
	// SkillRunner 是只读技能执行端口；缺失时任务 worker 节点显式失败。
	SkillRunner skillcontract.RunService
}

// Link 接齐 seo 的晚接端口。
func (s *Service) Link(d SeoLinkDeps) {
	if s == nil {
		return
	}
	if d.Sites != nil {
		s.sites = d.Sites
	}
	if d.Analytics != nil {
		s.analytics = d.Analytics
	}
	if d.SkillRunner != nil {
		s.skills = d.SkillRunner
	}
}

// ServiceOptions 覆盖提供方端点与 HTTP 客户端，供测试或自建代理使用。
type ServiceOptions struct {
	HTTPClient   *http.Client
	AuthURL      string
	TokenURL     string
	GSCSitesURL  string
	GSCSearchURL string
	GA4AdminURL  string
	GA4ReportURL string
	Now          func() time.Time

	// TargetGuard 覆盖抓取目标的 SSRF 校验；测试可放行本地 httptest。
	TargetGuard    func(context.Context, string) error
	CrawlUserAgent string
	CrawlDelay     time.Duration

	// DataForSEOBaseURL 覆盖研究接口根地址，测试可指向本地替身。
	DataForSEOBaseURL string
}

// NewServiceWithOptions 在默认构造上覆盖端点/客户端/时钟。
func NewServiceWithOptions(db *gorm.DB, cipherSecret string, projects projectcontract.ProjectLister, opts ServiceOptions) *Service {
	s := NewService(db, cipherSecret, projects)
	if opts.HTTPClient != nil {
		s.httpClient = opts.HTTPClient
	}
	if opts.AuthURL != "" {
		s.authURL = opts.AuthURL
	}
	if opts.TokenURL != "" {
		s.tokenURL = opts.TokenURL
	}
	if opts.GSCSitesURL != "" {
		s.gscSitesURL = opts.GSCSitesURL
	}
	if opts.GSCSearchURL != "" {
		s.gscSearchURL = opts.GSCSearchURL
	}
	if opts.GA4AdminURL != "" {
		s.ga4AdminURL = opts.GA4AdminURL
	}
	if opts.GA4ReportURL != "" {
		s.ga4ReportURL = opts.GA4ReportURL
	}
	if opts.Now != nil {
		s.now = opts.Now
	}
	if opts.TargetGuard != nil {
		s.targetGuard = opts.TargetGuard
	}
	if opts.CrawlUserAgent != "" {
		s.crawlUserAgent = opts.CrawlUserAgent
	}
	if opts.CrawlDelay >= 0 {
		s.crawlDelay = opts.CrawlDelay
	}
	if strings.TrimSpace(opts.DataForSEOBaseURL) != "" {
		s.dataForSEOBaseURL = opts.DataForSEOBaseURL
	}
	return s
}

type dataForSEOSecret struct {
	Password string `json:"api_password"`
}

// GoogleSettings 返回 Google OAuth 客户端配置、连接状态及本站 GSC/GA4 属性绑定。
// GoogleSettings 返回 Google 授权配置页的展示数据。
// canEdit 与异步 TrafficBindings 入口共用同一写权限判断：只读时不拉取候选资源；
// 绑定读取失败直接上抛，不得伪装成一份可保存的空绑定。
func (s *Service) GoogleSettings(ctx context.Context, projectID string, canEdit bool) (*seodto.GoogleSettingsPageResp, error) {
	if err := validateOptionalProject(projectID); err != nil {
		return nil, err
	}
	projects, err := s.ProjectOptions(ctx)
	if err != nil {
		return nil, err
	}
	selected := pickProjectOption(projectID, projects)
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return nil, err
	}
	resp := &seodto.GoogleSettingsPageResp{Projects: projects, Selected: selected}
	if conn != nil {
		creds, cerr := s.loadGoogleCredentials(conn)
		if cerr != nil {
			return nil, cerr
		}
		resp.ClientID, _ = conn.PublicConfig["client_id"].(string)
		resp.HasSecret = creds.ClientSecret != ""
		resp.Status = conn.Status
		resp.Connected = creds.RefreshToken != ""
		resp.Configured = resp.ClientID != "" && creds.ClientSecret != ""
	}
	if selected != "" {
		bindings, berr := s.TrafficBindings(ctx, selected, canEdit)
		if berr != nil {
			return nil, berr
		}
		if bindings != nil {
			resp.Bindings = *bindings
		}
	}
	return resp, nil
}

// SaveGoogleClient 保存客户端 ID/密钥；密钥留空表示不改已保存值。
func (s *Service) SaveGoogleClient(ctx context.Context, req *seodto.GoogleClientReq) error {
	if req == nil {
		return seoenums.Err(seoenums.ErrProviderInvalid)
	}
	existing, err := s.m.GetConnection(ctx, seoenums.ProviderGoogle)
	if err != nil {
		return err
	}
	creds := googleCredentials{}
	if existing != nil {
		creds, err = s.loadGoogleCredentials(existing)
		if err != nil {
			return err
		}
	}
	if plain := strings.TrimSpace(req.ClientSecret); plain != "" {
		creds.ClientSecret = plain
	}
	clientID := strings.TrimSpace(req.ClientID)
	status := seoenums.StatusDisconnected
	if clientID != "" && creds.ClientSecret != "" {
		status = seoenums.StatusConfigured
	}
	if clientID != "" && creds.ClientSecret != "" && creds.RefreshToken != "" {
		status = seoenums.StatusConnected
	}
	cipherText, err := s.encryptGoogleCredentials(creds)
	if err != nil {
		return err
	}
	var expectedVersion int64
	if existing != nil {
		expectedVersion = existing.Version
	}
	if err := s.m.UpsertConnection(ctx, &seomodel.Connection{
		Provider:             seoenums.ProviderGoogle,
		PublicConfig:         seomodel.JSONMap{"client_id": clientID},
		CredentialCiphertext: cipherText,
		Status:               status,
		TokenExpiresAt:       creds.expiryTime(),
		Version:              expectedVersion,
	}); err != nil {
		if err == seomodel.ErrConnectionConflict {
			return seoenums.Err(seoenums.ErrConnectionBad)
		}
		return err
	}
	return nil
}

// DataForSEOSettings 返回 DataForSEO 凭据状态。
func (s *Service) DataForSEOSettings(ctx context.Context) (*seodto.DataForSEOSettingsPageResp, error) {
	conn, err := s.m.GetConnection(ctx, seoenums.ProviderDataForSEO)
	if err != nil {
		return nil, err
	}
	resp := &seodto.DataForSEOSettingsPageResp{}
	if conn == nil {
		return resp, nil
	}
	resp.Login, _ = conn.PublicConfig["login"].(string)
	resp.HasSecret = conn.CredentialCiphertext != ""
	resp.Status = conn.Status
	resp.Configured = resp.Login != "" && resp.HasSecret
	return resp, nil
}

// SaveDataForSEO 保存 DataForSEO 凭据；密码留空表示不改已保存值。
func (s *Service) SaveDataForSEO(ctx context.Context, req *seodto.DataForSEOReq) error {
	if req == nil {
		return seoenums.Err(seoenums.ErrProviderInvalid)
	}
	existing, err := s.m.GetConnection(ctx, seoenums.ProviderDataForSEO)
	if err != nil {
		return err
	}
	credential := ""
	if existing != nil {
		credential = existing.CredentialCiphertext
	}
	if plain := strings.TrimSpace(req.Password); plain != "" {
		credential, err = s.encrypt(dataForSEOSecret{Password: plain})
		if err != nil {
			return err
		}
	}
	status := seoenums.StatusDisconnected
	if strings.TrimSpace(req.Login) != "" && credential != "" {
		status = seoenums.StatusConfigured
	}
	var expectedVersion int64
	if existing != nil {
		expectedVersion = existing.Version
	}
	if err := s.m.UpsertConnection(ctx, &seomodel.Connection{
		Provider:             seoenums.ProviderDataForSEO,
		PublicConfig:         seomodel.JSONMap{"login": strings.TrimSpace(req.Login)},
		CredentialCiphertext: credential,
		Status:               status,
		Version:              expectedVersion,
	}); err != nil {
		if err == seomodel.ErrConnectionConflict {
			return seoenums.Err(seoenums.ErrConnectionBad)
		}
		return err
	}
	return nil
}

// Extensions 返回 pg_trgm/vector/zhparser/pg_jieba 的安装与可用状态。
func (s *Service) Extensions(ctx context.Context) (*seodto.ExtensionsPageResp, error) {
	names := []string{"pg_trgm", "vector", "zhparser", "pg_jieba"}
	installed, err := s.m.ListInstalledExtensions(ctx, names)
	if err != nil {
		return nil, err
	}
	available, err := s.m.ListAvailableExtensions(ctx, names)
	if err != nil {
		return nil, err
	}
	installedBy := make(map[string]string, len(installed))
	for _, row := range installed {
		installedBy[row.Extname] = row.Extversion
	}
	availableBy := make(map[string]string, len(available))
	for _, row := range available {
		availableBy[row.Extname] = row.DefaultVersion
	}
	resp := &seodto.ExtensionsPageResp{
		Rows:         make([]seodto.ExtensionRow, 0, len(names)),
		InstallCmd:   "scripts/init-db-extensions.sh --apply --with-pgvector --with-zhparser --with-pg-jieba",
		CheckCommand: "scripts/init-db-extensions.sh --check",
	}
	for _, name := range names {
		installedVersion := installedBy[name]
		resp.Rows = append(resp.Rows, seodto.ExtensionRow{
			Name:      name,
			Installed: installedVersion,
			Available: availableBy[name],
			Enabled:   installedVersion != "",
		})
	}
	resp.Enhanced = installedBy["vector"] != ""
	return resp, nil
}

func (s *Service) encrypt(value any) (string, error) {
	if strings.TrimSpace(s.cipherSecret) == "" {
		return "", seoenums.Err(seoenums.ErrNoCipher)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return crypto.Encrypt(string(raw), s.cipherSecret)
}

func pickProjectOption(raw string, projects []seodto.ProjectOption) string {
	if id := strings.TrimSpace(raw); id != "" {
		return id
	}
	if len(projects) > 0 {
		return projects[0].ID
	}
	return ""
}
