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
	"go_wp/pkg/schedule"
	"go_wp/pkg/task"
	"go_wp/pkg/utils"
	"go_wp/public/schema"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"go_wp/pkg/web"
	"golang.org/x/net/netutil"
	"gorm.io/gorm"
)

var errServerShutdown = errors.New("服务正在优雅关闭")

func main() {
	configPath := flag.String("config", "config.yaml", "配置文件路径")
	migrateOnly := flag.Bool("migrate-only", false, "只执行数据库结构迁移与业务 seed，然后退出（不启动 HTTP 服务）")
	flag.Parse()

	if *migrateOnly {
		config.ForceMigrations()
		config.SuppressWorkers()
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

	// 轻异步排空器：请求收尾的非关键异步工作（通知、审计、触发重建）在事务提交后
	// 才启动，并在停机时于关组件之前排空。不设包级全局实例，只在本进程构造一次。
	bgRunner := task.NewRunner(task.RunnerOptions{
		DefaultTimeout: 30 * time.Second,
		OnError: func(err error) {
			logger.Scene("task").With("err", err.Error()).Error(nil, "后台轻异步任务失败")
		},
	})

	fr, stopFR := startFlightRecorder()
	sched := buildInfraSchedulerFromRuntime()

	router, assembly, err := buildHTTPRouterWithOptions(bgCtx, inflight, config.ValidateReady, fr, sched)
	if err != nil {
		stopFR()
		stopBackground()
		closeErr := config.CloseComponents()
		return errors.Join(err, closeErr)
	}

	shutdown := &shutdownChain{
		stopBackground: stopBackground,
		waitTasks: func() {
			assembly.Stop()
			stopInfraScheduler(sched)
		},
		cancelRequests:     func() { cancelRequests(errServerShutdown) },
		inflight:           inflight.Count,
		waitInflight:       inflight.Wait,
		waitAfterHTTP:      bgRunner.Wait,
		stopFlightRecorder: stopFR,
	}
	defer shutdown.run()

	// 先准备并真正监听端口，拿稳端口后再启动后台任务，避免端口冲突时后台空跑一轮。
	if err := utils.EnsurePortReadyWithStrategy(serverCfg.PortStrategy, serverCfg.Mode, serverCfg.Port); err != nil {
		shutdown.run()
		return err
	}

	addr := listenAddr(serverCfg)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		shutdown.run()
		return fmt.Errorf("监听端口 %s 失败: %w", addr, err)
	}
	if serverCfg.MaxConnections > 0 {
		ln = netutil.LimitListener(ln, serverCfg.MaxConnections)
	}

	assembly.StartBackground()
	startInfraScheduler(bgCtx, sched)
	logger.Scene("init").With("addr", ln.Addr().String()).Info("服务启动")

	srv := buildHTTPServer(serverCfg, router, reqCtx)
	shutdown.shutdownHTTP = func(ctx context.Context) error { return srv.Shutdown(ctx) }

	serverErrCh := serveHTTPServer(srv, ln)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(quit)

	select {
	case err := <-serverErrCh:
		shutdown.run()
		if err != nil {
			return fmt.Errorf("HTTP 服务启动失败: %w", err)
		}
		return nil
	case <-quit:
		logger.Scene("init").Info("收到退出信号，开始关闭...")
	}

	shutdown.run()
	logger.Scene("init").Info("服务已退出")
	return nil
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
	if v, verr := config.GetViper(); verr == nil && v != nil {
		if n := v.GetInt("database.max_idle_conns"); n > 0 {
			maxIdle = n
		}
		if s := strings.TrimSpace(v.GetString("database.conn_max_lifetime")); s != "" {
			life = s
			lifeExplicit = s
		}
		if s := strings.TrimSpace(v.GetString("database.conn_max_idle_time")); s != "" {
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

func loadAndPrepareRuntime(configPath string) (config.ServerConfig, error) {
	if err := config.Init(configPath); err != nil {
		return config.ServerConfig{}, fmt.Errorf("配置加载失败: %w", err)
	}

	snap, err := config.Current()
	if err != nil {
		return config.ServerConfig{}, err
	}

	if err := config.InitComponents(); err != nil {
		return config.ServerConfig{}, fmt.Errorf("组件初始化失败: %w", err)
	}

	return snap.Server, nil
}

// buildHTTPRouter 装配路由但不启动后台循环；监听端口就绪后再 StartBackground()。
func buildHTTPRouter(
	bgCtx context.Context,
	inflight *inflightTracker,
	ready func() error,
) (*web.Router, *routers.Assembly, error) {
	return buildHTTPRouterWithOptions(bgCtx, inflight, ready, nil, nil)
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
	// 代理信任是显式配置：非开发模式只取直连 RemoteAddr，
	// 开发模式才允许用 X-Forwarded-For（该头可伪造，仅本地调试）。
	router.SetTrustedProxies(!mw.DevMode())

	middleware.Setup(router)

	assembly, err := routers.BuildAssemblyWithOptions(bgCtx, router, ready, opts)
	if err != nil {
		return nil, nil, err
	}
	return router, assembly, nil
}

func startFlightRecorder() (*lifecycle.FlightRecorder, func()) {
	snap, err := config.Current()
	if err != nil || snap == nil || !snap.Diagnostics.FlightRecorderEnabled {
		return nil, func() {}
	}
	fr, err := lifecycle.NewFlightRecorder(lifecycle.FlightRecorderOptions{
		Dir:      snap.Diagnostics.FlightRecorderDir,
		Cooldown: snap.Diagnostics.FlightRecorderCooldown,
		MaxFiles: snap.Diagnostics.FlightRecorderMaxFiles,
	})
	if err != nil {
		logger.Scene("init").With("err", err).Warn("FlightRecorder 构造失败，黑匣子追踪未开启")
		return nil, func() {}
	}
	if err := fr.Start(); err != nil {
		logger.Scene("init").With("err", err).Warn("FlightRecorder 启动失败，黑匣子追踪未开启")
		return nil, func() {}
	}
	logger.Scene("init").With("dir", snap.Diagnostics.FlightRecorderDir).Info("FlightRecorder 黑匣子已开启")
	return fr, fr.Stop
}

func slowRequestFlightRecorderMiddleware(fr *lifecycle.FlightRecorder, threshold time.Duration) web.Middleware {
	if fr == nil || threshold <= 0 {
		return func(c *web.Ctx) { c.Next() }
	}
	return func(c *web.Ctx) {
		start := time.Now()
		c.Next()
		if time.Since(start) >= threshold {
			go func() {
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
	if !mw.DevMode() {
		return fmt.Sprintf(":%d", cfg.Port)
	}
	if cfg.DebugAllowPublic {
		logger.Scene("init").With("port", cfg.Port).Warn(
			"debug/test 模式且 server.debug_allow_public=true：绑定全部网络接口。" +
				"该模式下存在一键登录、CORS 反射任意 Origin、信任所有代理三处放宽，" +
				"仅限隔离的开发网络使用；生产环境必须 server.mode=release")
		return fmt.Sprintf(":%d", cfg.Port)
	}
	local := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	logger.Scene("init").With("addr", local).Info(
		"debug/test 模式：仅监听 127.0.0.1（需局域网 / 手机访问时设置 server.debug_allow_public: true）")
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
