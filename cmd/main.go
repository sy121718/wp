package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"go_wp/config"
	"go_wp/internal/middleware"
	"go_wp/internal/routers"
	"go_wp/pkg/database"
	pkgpartition "go_wp/pkg/database/partition"
	"go_wp/pkg/lifecycle"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/queue"
	"go_wp/pkg/schedule"
	"go_wp/pkg/utils"
	"go_wp/public/lang"
	"go_wp/public/schema"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"go_wp/pkg/web"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

var errServerShutdown = errors.New("服务正在优雅关闭")

func main() {
	configPath := flag.String("config", "config.yaml", "配置文件路径")
	migrateOnly := flag.Bool("migrate-only", false, "只执行数据库结构迁移与业务 seed，然后退出（不启动 HTTP 服务）")
	initAdmin := flag.Bool("init-admin", false, "幂等初始化超级管理员账号（不启动监听；重复执行不覆盖已有账号）")
	initAdminUsername := flag.String("init-admin-username", "", "初始化管理员用户名（留空读 GOWP_INIT_ADMIN_USERNAME）")
	initAdminName := flag.String("init-admin-name", "超级管理员", "初始化管理员显示名")
	initAdminPasswordEnv := flag.String("init-admin-password-env", "GOWP_INIT_ADMIN_PASSWORD", "存放初始化管理员密码的环境变量名（禁止在命令行传明文密码）")
	adminDomain := flag.String("admin-domain", "", "登记独立管理域名到 domain_claims 并输出 TXT 验证值（不启动监听）")
	adminDomainStatus := flag.Bool("admin-domain-status", false, "查询已登记管理域名的验证与证书状态（不启动监听）")
	schemaDigest := flag.Bool("schema-digest", false, "输出内嵌数据库结构摘要与版本（不连接数据库）")
	langDigest := flag.Bool("lang-digest", false, "输出内嵌系统词条摘要（不连接数据库）")
	flag.Parse()

	if *schemaDigest {
		fmt.Println(schema.Digest())
		fmt.Println(schema.Version())
		return
	}
	if *langDigest {
		fmt.Println(lang.Digest())
		return
	}

	if *migrateOnly || *initAdmin || *adminDomain != "" || *adminDomainStatus {
		config.SuppressWorkers()
	}
	if *migrateOnly {
		config.ForceMigrations()
	}

	if *initAdmin {
		username := strings.TrimSpace(*initAdminUsername)
		if username == "" {
			username = strings.TrimSpace(os.Getenv("GOWP_INIT_ADMIN_USERNAME"))
		}
		passwordEnv := strings.TrimSpace(*initAdminPasswordEnv)
		if passwordEnv == "" {
			passwordEnv = "GOWP_INIT_ADMIN_PASSWORD"
		}
		password := os.Getenv(passwordEnv)
		if err := validateInitAdminInput(username, password); err != nil {
			log.Fatalf("初始化管理员参数校验失败: %v", err)
		}
		if _, err := loadAndPrepareRuntime(*configPath); err != nil {
			log.Fatalf("初始化失败: %v", err)
		}
		cmdErr := runInitAdmin(username, strings.TrimSpace(*initAdminName), password)
		closeErr := config.CloseComponents()
		if err := errors.Join(cmdErr, closeErr); err != nil {
			log.Fatalf("初始化管理员失败: %v", err)
		}
		return
	}

	if *adminDomain != "" || *adminDomainStatus {
		if _, err := loadAndPrepareRuntime(*configPath); err != nil {
			log.Fatalf("初始化失败: %v", err)
		}
		var cmdErr error
		if *adminDomain != "" {
			cmdErr = registerAdminDomain(*adminDomain)
		} else {
			cmdErr = showAdminDomainStatus()
		}
		closeErr := config.CloseComponents()
		if err := errors.Join(cmdErr, closeErr); err != nil {
			log.Fatalf("管理域名命令失败: %v", err)
		}
		return
	}

	if err := run(*configPath, *migrateOnly); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}

func run(configPath string, migrateOnly bool) error {
	serverCfg, err := loadAndPrepareRuntime(configPath)
	if err != nil {
		return err
	}
	logRuntimeHealthSummary()

	if migrateOnly {
		// migrate-only 也要走统一收尾：失败不能绕过显式关闭。
		seedErr := error(nil)
		if config.RunMigrationsEnabled() {
			seedErr = runPartitionMaintenance()
		}
		closeErr := config.CloseComponents()
		if seedErr != nil {
			return errors.Join(seedErr, closeErr)
		}
		if closeErr != nil {
			logger.Scene("init").Error(closeErr, "组件关闭失败")
		}
		logger.Scene("init").Info("数据库迁移与 seed 完成（-migrate-only），未启动 HTTP 服务")
		return nil
	}

	// 后台循环挂在 bgCtx 上：进程收尾时先 cancel 再 Shutdown，
	// 循环不会在库已关闭之后还去领任务。
	bgCtx, stopBackground := context.WithCancel(context.Background())
	reqCtx, cancelRequests := context.WithCancelCause(context.Background())
	defer cancelRequests(nil)

	inflight := newInflightTracker()

	fr := prepareFlightRecorder()
	sched := buildInfraSchedulerFromRuntime()

	var router *web.Router
	var assembly *routers.Assembly
	withAssemblyGC(func() {
		router, assembly, err = buildHTTPRouterWithOptions(bgCtx, inflight, config.ValidateReady, fr, sched)
	})
	if err != nil {
		stopBackground()
		closeErr := config.CloseComponents()
		return errors.Join(err, closeErr)
	}

	shutdown := &shutdownChain{
		stopBackground: stopBackground,
		waitTasks: func() {
			assembly.StopBackground()
			stopInfraScheduler(sched)
		},
		waitAfterHTTP:  assembly.WaitAfterHTTP,
		cancelRequests: func() { cancelRequests(errServerShutdown) },
		inflight:       inflight.Count,
		waitInflight:   inflight.Wait,
	}
	defer shutdown.run()

	// 首次加载不可变 HostRegistry 快照（逐工程进入 RLS 作用域）；失败不开放访客入口。
	siteHTTPS := serverCfg.SiteHTTPS != nil && *serverCfg.SiteHTTPS
	if serverCfg.SiteHTTPS == nil && strings.EqualFold(serverCfg.Mode, "release") {
		siteHTTPS = true
	}
	managedDomains, err := assembly.ReloadHosts(bgCtx, siteHTTPS)
	if err != nil {
		shutdown.run()
		return fmt.Errorf("首次加载站点域名快照失败: %w", err)
	}
	isReleaseCaddy := serverCfg.Caddy.Enabled && strings.EqualFold(strings.TrimSpace(serverCfg.Mode), "release")
	syncCerts := func(ctx context.Context) error {
		certs, serr := scanCaddyCerts(serverCfg.Caddy.DataDir)
		if serr != nil {
			logger.Scene("init").With("err", serr).Warn("扫描 Caddy 证书目录失败")
			return serr
		}
		updated, uerr := assembly.SyncDomainCertStatuses(ctx, certs, isReleaseCaddy, time.Now())
		if uerr != nil {
			logger.Scene("init").With("err", uerr).Warn("回写域名证书状态失败")
			return uerr
		}
		if updated > 0 {
			logger.Scene("init").With("updated", updated).Info("已同步域名证书状态")
		}
		return nil
	}
	assembly.SetHostReloadHook(func(ctx context.Context) error {
		domains, rerr := assembly.ReloadHosts(ctx, siteHTTPS)
		if rerr != nil {
			return rerr
		}
		if serverCfg.Caddy.Enabled {
			if err := reloadCaddyDomains(serverCfg, domains); err != nil {
				return err
			}
			_ = syncCerts(ctx)
		}
		return nil
	})

	// 先准备并真正监听端口，拿稳端口后再启动后台任务，避免端口冲突时后台空跑一轮。
	// 内嵌 Caddy 生产模式不占用 server.port，因此跳过对它的检查/释放。
	if !isReleaseCaddy {
		if err := utils.EnsurePortReadyWithStrategy(serverCfg.PortStrategy, serverCfg.Mode, serverCfg.Port); err != nil {
			shutdown.run()
			return err
		}
	}

	// 先完成规则和模板编译，再记录诊断窗口，避免保留装配期间的大量临时调用栈。
	// 在开始监听前启用，覆盖首个请求和后台任务的首轮执行。
	if fr != nil {
		if err := fr.Start(); err != nil {
			logger.Scene("init").With("err", err).Warn("FlightRecorder 启动失败，黑匣子追踪未开启")
		} else {
			shutdown.stopFlightRecorder = fr.Stop
			logger.Scene("init").With("dir", fr.Status().Dir).Info("FlightRecorder 黑匣子已开启")
		}
	}

	entry, err := startWebEntry(serverCfg, router, reqCtx, managedDomains)
	if err != nil {
		shutdown.run()
		return err
	}
	shutdown.shutdownHTTP = entry.shutdown
	if isReleaseCaddy {
		_ = syncCerts(bgCtx)
		stopCertSync := startCaddyCertSyncLoop(bgCtx, syncCerts)
		prevWait := shutdown.waitTasks
		shutdown.waitTasks = func() {
			stopCertSync()
			if prevWait != nil {
				prevWait()
			}
		}
	}

	assembly.StartBackground()
	if err := queue.StartConfiguredWorker(); err != nil {
		shutdown.run()
		return fmt.Errorf("启动队列工作器失败: %w", err)
	}
	startInfraScheduler(bgCtx, sched)
	// 模板与规则校验、启动任务的组件版本比对均已完成。只在此处归还一次
	// 临时内存，避免空闲时长期保留启动峰值，不改变请求期间的回收策略。
	debug.FreeOSMemory()
	inflight.enableIdleHeapRelease(bgCtx)
	releasePages := func() {
		if err := releaseStartupPages(); err != nil {
			logger.Scene("init").With("err", err).Warn("启动映射页回收未完成，继续由系统管理")
		}
	}
	var releaseAfterTrace <-chan time.Time
	if startupPageDelay > 0 && shutdown.stopFlightRecorder != nil {
		timer := time.NewTimer(startupPageDelay)
		defer timer.Stop()
		releaseAfterTrace = timer.C
	} else {
		releasePages()
	}
	logger.Scene("init").With("entry", entry.name).With("addr", entry.addr).Info("服务启动")

	serverErrCh := entry.errCh

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	for {
		select {
		case <-releaseAfterTrace:
			releaseAfterTrace = nil
			releasePages()
		case err := <-serverErrCh:
			shutdown.run()
			if err != nil {
				return fmt.Errorf("HTTP 服务启动失败: %w", err)
			}
			return nil
		case <-quit:
			logger.Scene("init").Info("收到退出信号，开始关闭...")
			shutdown.run()
			logger.Scene("init").Info("服务已退出")
			return nil
		}
	}
}

// 仅在组装 HTTP 服务期间提前回收模板与规则编译的临时对象。
// 尊重环境变量和进程已有的 GC 设置，监听前恢复默认回收节奏。
func withAssemblyGC(build func()) {
	if _, explicit := os.LookupEnv("GOGC"); !explicit {
		samples := []metrics.Sample{{Name: "/gc/gogc:percent"}}
		metrics.Read(samples)
		if samples[0].Value.Uint64() == 100 {
			previous := debug.SetGCPercent(45)
			defer debug.SetGCPercent(previous)
		}
	}
	build()
}

// shutdownChain 是一次进程启动拥有的收尾顺序，只执行一次。
type shutdownChain struct {
	stopBackground func()
	waitTasks      func()
	shutdownHTTP   func(context.Context) error
	// cancelRequests 在 Shutdown 超时仍存在在途请求时取消 http.Server.BaseContext，
	// 通知长耗时处理器（慢查询 / 流式响应）提前退出，减少强制断库风险。
	cancelRequests func()

	inflight     func() int
	waitInflight func(context.Context)

	// waitAfterHTTP 排空在途 HTTP 请求刚投递的收尾轻异步任务（task.Runner.Wait）。
	// 必须排在 HTTP 排空之后、closeComponents 之前：这些任务会碰数据库/缓存，
	// 库先关掉就会在半空中拿到「连接已关闭」。零值（nil）时跳过，保持既有停机链不变。
	waitAfterHTTP func(context.Context) error

	stopFlightRecorder func()
	closeComponents    func()

	httpTimeout  time.Duration
	drainTimeout time.Duration

	once sync.Once
}

// 关闭两段超时：先让 http.Server 停止接收并排空，再给仍在执行的处理器一段兜底等待。
const (
	shutdownHTTPTimeout  = 5 * time.Second
	shutdownDrainTimeout = 10 * time.Second
)

// run 是幂等的统一收尾：cancel → 等任务 → 关 HTTP（超期取消请求根 ctx 并排空）→ 关组件。
func (s *shutdownChain) run() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		if s.stopBackground != nil {
			s.stopBackground()
		}
		if s.waitTasks != nil {
			// 等待在途一轮结束，之后才允许关闭数据库。
			s.waitTasks()
		}
		if s.shutdownHTTP != nil {
			timeout := s.httpTimeout
			if timeout <= 0 {
				timeout = shutdownHTTPTimeout
			}
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()
			if err := s.shutdownHTTP(ctx); err != nil {
				logger.Scene("init").Error(err, "HTTP Server 关闭失败")
			}
			if s.inflight != nil && s.inflight() > 0 {
				if s.cancelRequests != nil {
					s.cancelRequests()
				}
				drain := s.drainTimeout
				if drain <= 0 {
					drain = shutdownDrainTimeout
				}
				waitCtx, waitCancel := context.WithTimeout(context.Background(), drain)
				if s.waitInflight != nil {
					s.waitInflight(waitCtx)
				}
				waitCancel()
				if left := s.inflight(); left > 0 {
					logger.Scene("init").
						With("inflight", left).
						Error(nil, "HTTP 关闭后仍有在途请求未退出，超时放弃等待并关闭组件（这些请求会拿到连接已关闭的错误）")
				}
			}
		}
		// 在途请求收尾时投递的轻异步任务（通知、审计、触发重建）必须在关组件之前排空，
		// 否则它们会在数据库/缓存已关闭之后执行。排空超时只记日志，不阻断关组件。
		if s.waitAfterHTTP != nil {
			drain := s.drainTimeout
			if drain <= 0 {
				drain = shutdownDrainTimeout
			}
			afterCtx, afterCancel := context.WithTimeout(context.Background(), drain)
			if err := s.waitAfterHTTP(afterCtx); err != nil {
				logger.Scene("task").Error(err, "后台轻异步任务未在超时内排空，放弃等待并继续关闭组件")
			}
			afterCancel()
		}
		if s.stopFlightRecorder != nil {
			s.stopFlightRecorder()
		}
		closeComponents := s.closeComponents
		if closeComponents == nil {
			closeComponents = func() {
				if err := config.CloseComponents(); err != nil {
					logger.Scene("init").Error(err, "组件关闭失败")
				}
			}
		}
		closeComponents()
	})
}

func runPartitionMaintenance() error {
	db, err := database.GetDB()
	if err != nil {
		return fmt.Errorf("分区维护前置检查失败: %w", err)
	}
	created, err := pkgpartition.EnsureAhead(context.Background(), db, schema.PartitionOptions(), pkgpartition.AheadMonths)
	if err != nil {
		return fmt.Errorf("分区维护失败: %w", err)
	}
	if len(created) > 0 {
		logger.Scene("init").With("count", len(created)).Info("已补齐未来分区（-migrate-only）")
	}
	return nil
}

func logRuntimeHealthSummary() {
	gomaxprocs := runtime.GOMAXPROCS(0)
	gogc := strings.TrimSpace(os.Getenv("GOGC"))
	if gogc == "" {
		gogc = "100(default)"
	}
	const unlimited = int64(^uint64(0) >> 1)
	curLimit := debug.SetMemoryLimit(-1)
	memLimitEnv := strings.TrimSpace(os.Getenv("GOMEMLIMIT"))
	memLimit := memLimitEnv
	if memLimit == "" {
		if curLimit > 0 && curLimit < unlimited {
			memLimit = fmt.Sprintf("%dB", curLimit)
		} else {
			memLimit = "unset"
		}
	}

	maxOpen, maxIdle := 100, 10
	life, idle := "1h(default)", "10m(default)"
	lifeExplicit, idleExplicit := "", ""
	if db, err := database.GetDB(); err == nil && db != nil {
		if sqlDB, serr := db.DB(); serr == nil {
			maxOpen = sqlDB.Stats().MaxOpenConnections
		}
	}
	if snap, serr := config.Current(); serr == nil && snap != nil {
		if n := snap.Database.MaxIdleConns; n > 0 {
			maxIdle = n
		}
		if s := strings.TrimSpace(snap.Database.ConnMaxLifetime); s != "" {
			life = s
			lifeExplicit = s
		}
		if s := strings.TrimSpace(snap.Database.ConnMaxIdleTime); s != "" {
			idle = s
			idleExplicit = s
		}
	}

	logger.Scene("init").
		With("gomaxprocs", gomaxprocs).
		With("gogc", gogc).
		With("gomemlimit", memLimit).
		With("pg_max_open", maxOpen).
		With("pg_max_idle", maxIdle).
		With("pg_conn_max_lifetime", life).
		With("pg_conn_max_idle_time", idle).
		Info("运行时与连接池基线摘要")

	if memLimit == "unset" {
		logger.Scene("init").Warn("未配置 GOMEMLIMIT：容器生产环境建议显式配置（如 512MiB）以防峰值 OOM")
	}
	if isPoolLifetimeZeroOrUnset(lifeExplicit) || isPoolLifetimeZeroOrUnset(idleExplicit) {
		logger.Scene("init").Warn("database.conn_max_lifetime / conn_max_idle_time 未显式配置或为 0（当前沿用底座默认/不回收），生产建议按需显式配置非 0 时长")
	}
}

func isPoolLifetimeZeroOrUnset(raw string) bool {
	if raw == "" {
		return true
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return raw == "0"
	}
	return d <= 0
}

// validateReleaseSecrets 在生产模式启动前校验关键密钥：
// 弱/空 app.secret 会让支付通道密钥加密与站点哈希 pepper 失去保护，必须 fail-fast。
// repeatedSecretPattern 识别「短片段循环重复」拼出的伪随机密钥（如 0123456789abcdef 重复两遍）。
func repeatedSecretPattern(secret string) bool {
	n := len(secret)
	for period := 1; period <= n/2; period++ {
		if n%period == 0 && strings.Repeat(secret[:period], n/period) == secret {
			return true
		}
	}
	return false
}

func validateReleaseSecrets(snap *config.Config) error {
	if snap == nil || !strings.EqualFold(strings.TrimSpace(snap.Server.Mode), "release") {
		return nil
	}
	secret := strings.TrimSpace(snap.App.Secret)
	lower := strings.ToLower(secret)
	weak := map[string]bool{
		"": true, "change-me": true, "changeme": true, "secret": true, "app-secret": true,
		"gowp-mock-local": true, "your-secret-key": true, "your-secret-key-change-this": true,
		"gosky-dev-session-secret-change-me-in-production": true,
	}
	if len(secret) < 32 || weak[lower] || strings.Contains(lower, "change-me") || strings.Contains(lower, "example") || repeatedSecretPattern(secret) {
		return fmt.Errorf("生产环境（server.mode=release）app.secret 未配置、过短（<32 字符）或使用了弱默认值，拒绝启动：请配置高强度随机密钥")
	}
	return nil
}

func loadAndPrepareRuntime(configPath string) (config.ServerConfig, error) {
	if err := config.Init(configPath); err != nil {
		return config.ServerConfig{}, fmt.Errorf("配置加载失败: %w", err)
	}

	snap, err := config.Current()
	if err != nil {
		return config.ServerConfig{}, err
	}
	if err := validateReleaseSecrets(snap); err != nil {
		return config.ServerConfig{}, err
	}

	if err := config.InitComponents(); err != nil {
		return config.ServerConfig{}, fmt.Errorf("组件初始化失败: %w", err)
	}

	return snap.Server, nil
}

func buildHTTPRouterWithOptions(
	bgCtx context.Context,
	inflight *inflightTracker,
	ready func() error,
	fr *lifecycle.FlightRecorder,
	sched *schedule.Scheduler,
) (*web.Router, *routers.Assembly, error) {
	router := web.New(nil)
	// 在途追踪必须是**最外层**中间件，且要在任何路由注册之前挂：
	// 路由注册时固定处理器链，注册后再 Use 不会进入已有链路。
	if inflight != nil {
		router.Use(inflight.Middleware())
	}
	var opts routers.RuntimeOptions
	if fr != nil {
		threshold := 2 * time.Second
		if snap, serr := config.Current(); serr == nil && snap != nil && snap.Diagnostics.SlowRequestThreshold > 0 {
			threshold = snap.Diagnostics.SlowRequestThreshold
		}
		router.Use(slowRequestFlightRecorderMiddleware(fr, threshold))
		opts.FlightRecorder = func() (lifecycle.FlightRecorderStatus, bool) {
			return fr.Status(), true
		}
		opts.CaptureTrace = fr.Capture
	}
	if sched != nil {
		opts.ScheduleStatus = sched.Status
	}
	// 代理信任是显式配置：只有 server.trusted_proxies 里的 CIDR 才采信 X-Forwarded-For，
	// 未配置时一律用直连 RemoteAddr（该头可被客户端伪造，不能按 debug/release 一刀切）。
	trustedProxies := []string(nil)
	if snap, serr := config.Current(); serr == nil && snap != nil {
		trustedProxies = snap.Server.TrustedProxies
	}
	if err := router.SetTrustedProxies(trustedProxies); err != nil {
		return nil, nil, fmt.Errorf("解析 server.trusted_proxies 失败: %w", err)
	}

	middleware.Setup(router)

	assembly, err := routers.BuildAssemblyWithOptions(bgCtx, router, ready, opts)
	if err != nil {
		return nil, nil, err
	}
	return router, assembly, nil
}

func prepareFlightRecorder() *lifecycle.FlightRecorder {
	snap, err := config.Current()
	if err != nil || snap == nil || !snap.Diagnostics.FlightRecorderEnabled {
		return nil
	}
	fr, err := lifecycle.NewFlightRecorder(lifecycle.FlightRecorderOptions{
		Dir:      snap.Diagnostics.FlightRecorderDir,
		Cooldown: snap.Diagnostics.FlightRecorderCooldown,
		MaxFiles: snap.Diagnostics.FlightRecorderMaxFiles,
	})
	if err != nil {
		logger.Scene("init").With("err", err).Warn("FlightRecorder 构造失败，黑匣子追踪未开启")
		return nil
	}
	return fr
}

func slowRequestFlightRecorderMiddleware(fr *lifecycle.FlightRecorder, threshold time.Duration) web.Middleware {
	if fr == nil || threshold <= 0 {
		return func(c *web.Ctx) { c.Next() }
	}
	var capturing atomic.Bool
	return func(c *web.Ctx) {
		start := time.Now()
		c.Next()
		if time.Since(start) >= threshold && capturing.CompareAndSwap(false, true) {
			go func() {
				defer capturing.Store(false)
				defer func() {
					if r := recover(); r != nil {
						logger.Scene("diagnostics").With("panic", r).Error(nil, "慢请求黑匣子抓拍发生 panic")
					}
				}()
				if path, err := fr.Capture("slow-http"); err != nil && !errors.Is(err, lifecycle.ErrFlightRecorderCooldown) && !errors.Is(err, lifecycle.ErrFlightRecorderDisabled) {
					logger.Scene("diagnostics").With("err", err).Warn("慢请求黑匣子抓拍失败")
				} else if path != "" {
					logger.Scene("diagnostics").With("trace", path).Warn("慢请求触发 FlightRecorder 黑匣子抓拍")
				}
			}()
		}
	}
}

func buildInfraSchedulerFromRuntime() *schedule.Scheduler {
	db, err := database.GetDB()
	if err != nil || db == nil {
		return nil
	}
	sched, serr := buildInfraScheduler(db)
	if serr != nil {
		logger.Scene("schedule").With("err", serr).Warn("基础设施定时调度器构造失败，已跳过托管任务")
		return nil
	}
	return sched
}

func buildInfraScheduler(db *gorm.DB) (*schedule.Scheduler, error) {
	var sched *schedule.Scheduler
	tasks := []schedule.Task{
		{
			Name:               "schedule.prune_runs",
			Expr:               "0 3 * * *",
			WithoutOverlapping: true,
			Handler: func(ctx context.Context) error {
				if sched == nil {
					return nil
				}
				_, err := sched.PruneRuns(ctx, 0)
				return err
			},
		},
		{
			Name:               "database.partition_maintenance",
			Expr:               "15 3 * * *",
			WithoutOverlapping: true,
			Handler: func(ctx context.Context) error {
				if db == nil {
					return nil
				}
				_, err := pkgpartition.EnsureAhead(ctx, db, schema.PartitionOptions(), pkgpartition.AheadMonths)
				return err
			},
		},
	}
	var err error
	sched, err = schedule.New(schedule.Config{DB: db}, tasks...)
	if err != nil {
		return nil, err
	}
	return sched, nil
}

func startInfraScheduler(ctx context.Context, sched *schedule.Scheduler) {
	if sched == nil {
		return
	}
	if err := sched.Start(ctx); err != nil {
		logger.Scene("schedule").With("err", err).Warn("基础设施定时调度器启动失败")
		return
	}
	logger.Scene("schedule").With("tasks", len(sched.TaskNames())).Info("基础设施定时调度器已启动")
}

func stopInfraScheduler(sched *schedule.Scheduler) {
	if sched == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), shutdownDrainTimeout)
	defer cancel()
	if err := sched.Stop(ctx); err != nil {
		logger.Scene("schedule").With("err", err).Warn("基础设施定时调度器停止超时")
	}
}

func listenAddr(cfg config.ServerConfig) string {
	// 配置模式和开发环境独立收紧监听范围，不依赖调试功能是否开启。
	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode != "debug" && mode != "test" && !mw.DevMode() {
		return fmt.Sprintf(":%d", cfg.Port)
	}
	if cfg.DebugAllowPublic {
		logger.Scene("init").With("port", cfg.Port).Warn(
			"调试模式或开发环境且 server.debug_allow_public=true：绑定全部网络接口。" +
				"开发环境还可能开启一键登录（需 GOWP_ENABLE_DEV_LOGIN=1）或放宽 CORS，" +
				"仅限隔离的开发网络使用；生产环境必须 server.mode=release")
		return fmt.Sprintf(":%d", cfg.Port)
	}
	local := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	logger.Scene("init").With("addr", local).Info(
		"调试模式或开发环境：仅监听 127.0.0.1（需局域网 / 手机访问时设置 server.debug_allow_public: true）")
	return local
}

// buildHTTPServer 仅设置 ReadHeaderTimeout 与 IdleTimeout（对标 laravel/go serve.go）；
// 普通路由的写截止时间由 RouteWriteDeadlineMiddleware 按路由施加，避免误杀流式与大文件。
func buildHTTPServer(serverCfg config.ServerConfig, handler http.Handler, baseCtx context.Context) *http.Server {
	srv := &http.Server{
		Addr:              listenAddr(serverCfg),
		Handler:           handler,
		ReadHeaderTimeout: serverCfg.ReadHeaderTimeout,
		IdleTimeout:       serverCfg.IdleTimeout,
		// 显式收紧请求头上限（256KB），防止超大请求头耗尽连接内存。
		MaxHeaderBytes: 256 << 10,
	}
	if baseCtx != nil {
		srv.BaseContext = func(net.Listener) context.Context { return baseCtx }
	}
	return srv
}

func serveHTTPServer(srv *http.Server, ln net.Listener) chan error {
	serverErrCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrCh <- err
		}
		close(serverErrCh)
	}()
	return serverErrCh
}

var initAdminUsernameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{2,49}$`)

func validateInitAdminInput(username, password string) error {
	if !initAdminUsernameRe.MatchString(username) {
		return fmt.Errorf("用户名 %q 不合法（需 3~50 位，以字母/数字开头，仅含字母/数字/下划线/点/短横线）", username)
	}
	if len(password) < 12 {
		return errors.New("管理员密码长度不能少于 12 个字符")
	}
	lower := strings.ToLower(password)
	if strings.EqualFold(password, username) {
		return errors.New("管理员密码不能与用户名相同")
	}
	weak := map[string]bool{
		"password1234": true, "password123456": true, "123456789012": true,
		"admin1234567": true, "admin12345678": true, "changeme1234": true,
		"qwerty123456": true,
	}
	if weak[lower] || strings.Contains(lower, "change-me") || repeatedSecretPattern(password) {
		return errors.New("管理员密码过于简单或包含常见弱口令模式")
	}
	hasLetter, hasDigitOrSymbol := false, false
	for _, r := range password {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			hasLetter = true
		default:
			hasDigitOrSymbol = true
		}
	}
	if !hasLetter || !hasDigitOrSymbol {
		return errors.New("管理员密码必须同时包含字母以及数字或符号")
	}
	return nil
}

type initAdminResult struct {
	ID            int64
	Username      string
	Created       bool
	PoliciesAdded int64
}

func runInitAdmin(username, displayName, password string) error {
	db, err := database.GetDB()
	if err != nil {
		return fmt.Errorf("获取数据库连接失败: %w", err)
	}
	res, err := initAdminAccount(context.Background(), db, username, displayName, password)
	if err != nil {
		return err
	}
	if res.Created {
		logger.Scene("init").
			With("action", "init_admin").
			With("status", "created").
			With("username", res.Username).
			With("admin_id", res.ID).
			With("policies_copied", res.PoliciesAdded).
			Info("首管理员账号初始化完成")
		fmt.Printf("init_admin status=created id=%d username=%s policies_copied=%d\n", res.ID, res.Username, res.PoliciesAdded)
		return nil
	}
	logger.Scene("init").
		With("action", "init_admin").
		With("status", "already_exists").
		With("username", res.Username).
		Info("管理员账号已存在，按幂等策略跳过（未覆盖密码或角色）")
	fmt.Printf("init_admin status=already_exists username=%s\n", res.Username)
	return nil
}

func initAdminAccount(ctx context.Context, db *gorm.DB, username, displayName, password string) (initAdminResult, error) {
	if err := validateInitAdminInput(username, password); err != nil {
		return initAdminResult{}, err
	}
	if db == nil {
		return initAdminResult{}, errors.New("数据库句柄为空")
	}
	if displayName == "" {
		displayName = username
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return initAdminResult{}, fmt.Errorf("密码哈希失败: %w", err)
	}

	out := initAdminResult{Username: username}
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var inserted []struct{ ID int64 }
		if err := tx.Raw(`
			INSERT INTO public.sys_admin
				(username, password, name, status, is_admin, login_failure_count, create_by, create_time, update_by, update_time)
			VALUES (?, ?, ?, 1, 1, 0, 0, ?, 0, ?)
			ON CONFLICT (username) DO NOTHING
			RETURNING id
		`, username, string(hashed), displayName, now, now).Scan(&inserted).Error; err != nil {
			return fmt.Errorf("写入 sys_admin 失败: %w", err)
		}
		if len(inserted) == 0 {
			return nil
		}
		out.ID = inserted[0].ID
		out.Created = true
		sub := strconv.FormatInt(out.ID, 10)
		// 新建超级管理员若 id != 1，复用内置超管（v0='1'）的 p 策略，确保首次登录即可管理站点。
		if sub != "1" {
			res := tx.Exec(`
				INSERT INTO public.sys_casbin_rule (ptype, v0, v1, v2, v3, v4, v5)
				SELECT 'p', ?, v1, v2, v3, v4, v5
				FROM public.sys_casbin_rule
				WHERE ptype = 'p' AND v0 = '1'
				ON CONFLICT (ptype, v0, v1, v2, v3, v4, v5) DO NOTHING
			`, sub)
			if res.Error != nil {
				return fmt.Errorf("复制超级管理员 Casbin 策略失败: %w", res.Error)
			}
			out.PoliciesAdded = res.RowsAffected
		}
		return nil
	})
	if err != nil {
		return initAdminResult{}, err
	}
	return out, nil
}
