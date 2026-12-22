package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"go_wp/config"
	"go_wp/public/lang"
	"go_wp/public/schema"
)

type checkStatus string

const (
	statusOK   checkStatus = "ok"
	statusWarn checkStatus = "warn"
	statusFail checkStatus = "fail"
)

type checkResult struct {
	Name   string
	Status checkStatus
	Detail string
}

func (r checkResult) icon() string {
	switch r.Status {
	case statusOK:
		return "✅"
	case statusWarn:
		return "⚠️ "
	default:
		return "❌"
	}
}

type doctorReport struct {
	results []checkResult
}

func (r doctorReport) counts() (ok, warn, fail int) {
	for _, item := range r.results {
		switch item.Status {
		case statusOK:
			ok++
		case statusWarn:
			warn++
		default:
			fail++
		}
	}
	return ok, warn, fail
}

func (r doctorReport) exitCode() int {
	_, _, fail := r.counts()
	if fail > 0 {
		return 1
	}
	return 0
}

// doctorDeps 是体检依赖的外部事实来源，测试注入假实现。
type doctorDeps struct {
	dial       func(network, addr string, timeout time.Duration) (net.Conn, error)
	readFile   func(path string) ([]byte, error)
	writeProbe func(dir string) error
	glob       func(pattern string) ([]string, error)
	schemaHash func() string
	langHash   func() string
	goVersion  func() string
	getenv     func(key string) string
}

func defaultDoctorDeps() doctorDeps {
	return doctorDeps{
		dial:       net.DialTimeout,
		readFile:   os.ReadFile,
		writeProbe: writeProbeFile,
		glob:       filepath.Glob,
		schemaHash: schema.Digest,
		langHash:   lang.Digest,
		goVersion:  runtime.Version,
		getenv:     os.Getenv,
	}
}

// writeProbeFile 在目录里创建并删除一个临时文件，用于判定可写。
func writeProbeFile(dir string) error {
	file, err := os.CreateTemp(dir, ".wp-doctor-*")
	if err != nil {
		return err
	}
	name := file.Name()
	if _, err := file.WriteString("probe"); err != nil {
		file.Close()
		os.Remove(name)
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(name)
		return err
	}
	return os.Remove(name)
}

type doctorConfig struct {
	loaded            bool
	loadErr           error
	serverMode        string
	serverPort        int
	dbHost            string
	dbPort            int
	dbName            string
	dbUser            string
	dbMaxOpenConns    int
	dbMaxIdleConns    int
	dbConnMaxLifetime string
	dbConnMaxIdleTime string
	redisEnabled      bool
	redisAddr         string
	redisPassword     string
	redisDB           int
	queueEnabled      bool
	queueProvider     string
	queueRunWorker    bool
}

func loadDoctorConfig(root, path string) doctorConfig {
	cfg := doctorConfig{
		serverPort: 8080,
		dbHost:     "127.0.0.1",
		dbPort:     5432,
		dbName:     "wp",
		redisAddr:  "127.0.0.1:6379",
	}

	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		cfg.loadErr = err
		return cfg
	}
	parsed, err := config.LoadBytes(data)
	if err != nil {
		cfg.loadErr = err
		return cfg
	}

	cfg.loaded = true
	cfg.serverMode = strings.TrimSpace(parsed.Server.Mode)
	if parsed.Server.Port > 0 {
		cfg.serverPort = parsed.Server.Port
	}
	if parsed.Database.Host != "" {
		cfg.dbHost = parsed.Database.Host
	}
	if parsed.Database.Port > 0 {
		cfg.dbPort = parsed.Database.Port
	}
	if parsed.Database.DBName != "" {
		cfg.dbName = parsed.Database.DBName
	}
	cfg.dbUser = parsed.Database.User
	cfg.dbMaxOpenConns = parsed.Database.MaxOpenConns
	cfg.dbMaxIdleConns = parsed.Database.MaxIdleConns
	cfg.dbConnMaxLifetime = strings.TrimSpace(parsed.Database.ConnMaxLifetime)
	cfg.dbConnMaxIdleTime = strings.TrimSpace(parsed.Database.ConnMaxIdleTime)
	cfg.redisEnabled = parsed.Redis.Enabled
	cfg.redisPassword = parsed.Redis.Password
	cfg.redisDB = parsed.Redis.DB
	if parsed.Redis.Host != "" {
		port := parsed.Redis.Port
		if port <= 0 {
			port = 6379
		}
		cfg.redisAddr = net.JoinHostPort(parsed.Redis.Host, fmt.Sprintf("%d", port))
	}
	cfg.queueEnabled = parsed.Queue.Enabled
	cfg.queueProvider = strings.ToLower(strings.TrimSpace(parsed.Queue.Provider))
	cfg.queueRunWorker = parsed.Queue.RunWorker
	return cfg
}

func (deps doctorDeps) run(root, configPath string) doctorReport {
	cfg := loadDoctorConfig(root, configPath)
	report := doctorReport{}

	report.results = append(report.results, deps.checkRuntime(root))
	report.results = append(report.results, deps.checkMemoryLimits())
	report.results = append(report.results, checkConfig(cfg, configPath))
	report.results = append(report.results, checkDBPool(cfg))
	report.results = append(report.results, checkReachable(deps.dial, "postgres", net.JoinHostPort(cfg.dbHost, fmt.Sprintf("%d", cfg.dbPort)), true))
	report.results = append(report.results, deps.checkRedis(cfg))
	report.results = append(report.results, checkQueue(cfg))
	report.results = append(report.results, deps.checkSchema(root))
	report.results = append(report.results, deps.checkLang(root))
	report.results = append(report.results, deps.checkWritable(root))
	report.results = append(report.results, checkListenPort(deps.dial, net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", cfg.serverPort))))
	return report
}

func (deps doctorDeps) checkRuntime(root string) checkResult {
	version := deps.goVersion()
	detail := version
	if data, err := deps.readFile(filepath.Join(root, "go.mod")); err == nil {
		if declared := declaredGoVersion(string(data)); declared != "" {
			detail = fmt.Sprintf("%s（go.mod 声明 %s）", version, declared)
		}
	}
	return checkResult{Name: "runtime", Status: statusOK, Detail: detail}
}

func (deps doctorDeps) env(key string) string {
	if deps.getenv != nil {
		return strings.TrimSpace(deps.getenv(key))
	}
	return strings.TrimSpace(os.Getenv(key))
}

// checkMemoryLimits 检查 Go 运行时内存与调度参数（GOMEMLIMIT/GOMAXPROCS/GOGC）。
// 未设置 GOMEMLIMIT 时给出 warn（不阻断本地开发启动）。
func (deps doctorDeps) checkMemoryLimits() checkResult {
	gomaxprocs := runtime.GOMAXPROCS(0)
	gogc := deps.env("GOGC")
	if gogc == "" {
		gogc = "100(default)"
	}
	memLimitEnv := deps.env("GOMEMLIMIT")
	curLimit := debug.SetMemoryLimit(-1)
	const unlimited = int64(^uint64(0) >> 1)
	hasLimit := memLimitEnv != "" || (curLimit > 0 && curLimit < unlimited)
	memLimitText := memLimitEnv
	if memLimitText == "" {
		if hasLimit {
			memLimitText = fmt.Sprintf("%dB", curLimit)
		} else {
			memLimitText = "unset"
		}
	}
	detail := fmt.Sprintf("GOMAXPROCS=%d GOGC=%s GOMEMLIMIT=%s", gomaxprocs, gogc, memLimitText)
	if !hasLimit {
		return checkResult{
			Name:   "memory",
			Status: statusWarn,
			Detail: detail + "（建议容器生产环境配置 GOMEMLIMIT 如 512MiB 防 OOM）",
		}
	}
	return checkResult{Name: "memory", Status: statusOK, Detail: detail}
}

// checkDBPool 检查 PG 连接池容量与生命周期参数；缺配生命周期或为 0 时给 warn。
func checkDBPool(cfg doctorConfig) checkResult {
	maxOpen := cfg.dbMaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 100
	}
	maxIdle := cfg.dbMaxIdleConns
	if maxIdle <= 0 {
		maxIdle = 10
	}
	life := cfg.dbConnMaxLifetime
	idle := cfg.dbConnMaxIdleTime
	lifeDisplay := life
	if lifeDisplay == "" {
		lifeDisplay = "1h(default)"
	}
	idleDisplay := idle
	if idleDisplay == "" {
		idleDisplay = "10m(default)"
	}
	detail := fmt.Sprintf("MaxOpenConns=%d MaxIdleConns=%d ConnMaxLifetime=%s ConnMaxIdleTime=%s",
		maxOpen, maxIdle, lifeDisplay, idleDisplay)

	if life == "" || idle == "" || isZeroDurationText(life) || isZeroDurationText(idle) {
		return checkResult{
			Name:   "dbpool",
			Status: statusWarn,
			Detail: detail + "（建议在 database.* 中显式配置非 0 连接池生命周期参数）",
		}
	}
	return checkResult{Name: "dbpool", Status: statusOK, Detail: detail}
}

func isZeroDurationText(raw string) bool {
	if raw == "" {
		return true
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return raw == "0"
	}
	return d <= 0
}

func declaredGoVersion(gomod string) string {
	for _, line := range strings.Split(gomod, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(line, "go "); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

func checkConfig(cfg doctorConfig, path string) checkResult {
	if !cfg.loaded {
		return checkResult{Name: "config", Status: statusFail, Detail: fmt.Sprintf("配置加载/校验失败 %s（%v）", path, cfg.loadErr)}
	}
	return checkResult{
		Name:   "config",
		Status: statusOK,
		Detail: fmt.Sprintf("%s：database=%s@%s:%d/%s server.port=%d", path, cfg.dbUser, cfg.dbHost, cfg.dbPort, cfg.dbName, cfg.serverPort),
	}
}

// checkReachable 探测依赖是否可达：关键依赖不可达判失败，可选依赖降级为提示。
func checkReachable(dial func(network, addr string, timeout time.Duration) (net.Conn, error), name, addr string, required bool) checkResult {
	conn, err := dial("tcp", addr, 3*time.Second)
	if err != nil {
		status := statusWarn
		if required {
			status = statusFail
		}
		return checkResult{Name: name, Status: status, Detail: fmt.Sprintf("%s 不可达：%v", addr, err)}
	}
	_ = conn.Close()
	return checkResult{Name: name, Status: statusOK, Detail: fmt.Sprintf("%s 可达", addr)}
}

// checkListenPort 判定 HTTP 端口能否监听：占用只提示（服务可能已在运行）。
func checkListenPort(dial func(network, addr string, timeout time.Duration) (net.Conn, error), addr string) checkResult {
	conn, err := dial("tcp", addr, 3*time.Second)
	if err != nil {
		return checkResult{Name: "port", Status: statusOK, Detail: fmt.Sprintf("%s 空闲（可监听）", addr)}
	}
	_ = conn.Close()
	return checkResult{Name: "port", Status: statusWarn, Detail: fmt.Sprintf("%s 已被占用（服务可能正在运行）", addr)}
}

func (deps doctorDeps) checkRedis(cfg doctorConfig) checkResult {
	isRelease := strings.EqualFold(cfg.serverMode, "release")
	queueNeedsRedis := cfg.queueEnabled && (cfg.queueProvider == "asynq" || cfg.queueProvider == "redis")
	required := isRelease || queueNeedsRedis
	if !cfg.redisEnabled {
		if isRelease {
			return checkResult{Name: "redis", Status: statusFail, Detail: "release 模式要求 Redis 会话存储（pkg/auth.RequireSessionStorage），但 redis.enabled=false"}
		}
		if queueNeedsRedis {
			return checkResult{Name: "redis", Status: statusFail, Detail: fmt.Sprintf("queue.provider=%s 但 redis.enabled=false", cfg.queueProvider)}
		}
		return checkResult{Name: "redis", Status: statusWarn, Detail: "not_enabled（配置中 redis.enabled=false）"}
	}
	if err := pingRedisRESP(deps.dial, cfg.redisAddr, cfg.redisPassword, cfg.redisDB, 3*time.Second); err != nil {
		status := statusWarn
		if required {
			status = statusFail
		}
		return checkResult{Name: "redis", Status: status, Detail: fmt.Sprintf("%s Redis 会话存储不可用（PING 失败）：%v", cfg.redisAddr, err)}
	}
	return checkResult{Name: "redis", Status: statusOK, Detail: fmt.Sprintf("%s Redis RESP PING=PONG（db=%d）", cfg.redisAddr, cfg.redisDB)}
}

func checkQueue(cfg doctorConfig) checkResult {
	if !cfg.loaded {
		return checkResult{Name: "queue", Status: statusWarn, Detail: "配置未加载，跳过队列前置条件检查"}
	}
	if !cfg.queueEnabled {
		return checkResult{Name: "queue", Status: statusWarn, Detail: "未启用（queue.enabled=false）；知识库向量异步重建等持久事务任务不可用，需 queue.enabled=true、queue.provider=postgres 并在消费实例开启 run_worker=true"}
	}
	if cfg.queueProvider != "postgres" {
		return checkResult{Name: "queue", Status: statusWarn, Detail: fmt.Sprintf("provider=%s（非事务异步队列）；知识库向量异步重建等持久事务任务要求 queue.provider=postgres 并在消费实例开启 run_worker=true", cfg.queueProvider)}
	}
	if !cfg.queueRunWorker {
		return checkResult{Name: "queue", Status: statusWarn, Detail: "provider=postgres 但 run_worker=false（任务可入队但不会在本实例消费；单实例部署请设 run_worker=true）"}
	}
	return checkResult{Name: "queue", Status: statusOK, Detail: "provider=postgres，run_worker=true（支持事务入队与知识库异步重建；注：当前持久任务不支持任务级取消接口）"}
}

func writeRESPCommand(conn net.Conn, args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	_, err := conn.Write([]byte(b.String()))
	return err
}

func pingRedisRESP(dial func(network, addr string, timeout time.Duration) (net.Conn, error), addr, password string, db int, timeout time.Duration) error {
	conn, err := dial("tcp", addr, timeout)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	br := bufio.NewReader(conn)
	if password != "" {
		if err := writeRESPCommand(conn, "AUTH", password); err != nil {
			return err
		}
		line, err := br.ReadString('\n')
		if err != nil {
			return fmt.Errorf("AUTH 响应失败: %w", err)
		}
		if !strings.HasPrefix(line, "+") {
			return fmt.Errorf("AUTH 被拒绝: %s", strings.TrimSpace(line))
		}
	}
	if db > 0 {
		if err := writeRESPCommand(conn, "SELECT", fmt.Sprintf("%d", db)); err != nil {
			return err
		}
		line, err := br.ReadString('\n')
		if err != nil {
			return fmt.Errorf("SELECT 响应失败: %w", err)
		}
		if !strings.HasPrefix(line, "+") {
			return fmt.Errorf("SELECT %d 失败: %s", db, strings.TrimSpace(line))
		}
	}
	if err := writeRESPCommand(conn, "PING"); err != nil {
		return err
	}
	line, err := br.ReadString('\n')
	if err != nil {
		return fmt.Errorf("PING 响应失败: %w", err)
	}
	if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(line)), "+PONG") {
		return fmt.Errorf("非预期 PING 响应: %q", strings.TrimSpace(line))
	}
	return nil
}

func (deps doctorDeps) hasGoMod(root string) bool {
	if root == "" {
		return false
	}
	_, err := deps.readFile(filepath.Join(root, "go.mod"))
	return err == nil
}

func (deps doctorDeps) checkSchema(root string) checkResult {
	files, err := deps.glob(filepath.Join(root, "public/schema/tables", "*.sql"))
	if err != nil {
		return checkResult{Name: "schema", Status: statusFail, Detail: fmt.Sprintf("读取结构文件失败：%v", err)}
	}
	hash := deps.schemaHash()
	if len(hash) > 12 {
		hash = hash[:12]
	}
	if len(files) == 0 {
		if !deps.hasGoMod(root) && hash != "" {
			return checkResult{Name: "schema", Status: statusOK, Detail: fmt.Sprintf("内嵌摘要 %s（发行目录模式，无源码表目录）", hash)}
		}
		return checkResult{Name: "schema", Status: statusFail, Detail: "public/schema/tables 下没有表文件"}
	}
	return checkResult{Name: "schema", Status: statusOK, Detail: fmt.Sprintf("摘要 %s，表文件 %d 个", hash, len(files))}
}

func (deps doctorDeps) checkLang(root string) checkResult {
	files, err := deps.glob(filepath.Join(root, "public/lang/zh-CN", "*.json"))
	if err != nil {
		return checkResult{Name: "lang", Status: statusFail, Detail: fmt.Sprintf("读取词条源失败：%v", err)}
	}
	hash := deps.langHash()
	if len(hash) > 12 {
		hash = hash[:12]
	}
	if len(files) == 0 {
		if !deps.hasGoMod(root) && hash != "" {
			return checkResult{Name: "lang", Status: statusOK, Detail: fmt.Sprintf("内嵌摘要 %s（发行目录模式，无源码词条目录）", hash)}
		}
		return checkResult{Name: "lang", Status: statusFail, Detail: "public/lang/zh-CN 下没有词条文件"}
	}
	return checkResult{Name: "lang", Status: statusOK, Detail: fmt.Sprintf("摘要 %s，分组 %d 个", hash, len(files))}
}

func (deps doctorDeps) checkWritable(root string) checkResult {
	targets := []string{"public/logs", "public/storage"}
	var bad []string
	var okDirs []string
	for _, rel := range targets {
		dir := filepath.Join(root, rel)
		if err := deps.writeProbe(dir); err != nil {
			bad = append(bad, fmt.Sprintf("%s（%v）", rel, err))
			continue
		}
		okDirs = append(okDirs, rel)
	}
	if len(bad) > 0 {
		return checkResult{Name: "storage", Status: statusWarn, Detail: "不可写：" + strings.Join(bad, "；") + "；可写：" + strings.Join(okDirs, ", ")}
	}
	return checkResult{Name: "storage", Status: statusOK, Detail: "可写：" + strings.Join(okDirs, ", ")}
}

func (d *dispatcher) runDoctor(_ context.Context, args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(d.stderr)
	configPath := fs.String("config", "config.yaml", "配置文件路径")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	report := d.doctor.run(d.root, *configPath)
	fmt.Fprintf(d.stdout, "go_wp 环境体检（仓库：%s，配置：%s）\n", d.root, *configPath)
	for _, item := range report.results {
		fmt.Fprintf(d.stdout, "  %s %-8s %s\n", item.icon(), item.Name, item.Detail)
	}
	ok, warn, fail := report.counts()
	fmt.Fprintf(d.stdout, "结论：%d 项检查，%d 通过，%d 提示，%d 失败\n", len(report.results), ok, warn, fail)
	return report.exitCode()
}
