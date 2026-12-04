package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/viper"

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
	loaded       bool
	loadErr      error
	serverPort   int
	dbHost       string
	dbPort       int
	dbName       string
	dbUser       string
	redisEnabled bool
	redisAddr    string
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
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		cfg.loadErr = err
		return cfg
	}

	cfg.loaded = true
	if port := v.GetInt("server.port"); port > 0 {
		cfg.serverPort = port
	}
	if host := v.GetString("database.host"); host != "" {
		cfg.dbHost = host
	}
	if port := v.GetInt("database.port"); port > 0 {
		cfg.dbPort = port
	}
	if name := v.GetString("database.dbname"); name != "" {
		cfg.dbName = name
	}
	cfg.dbUser = v.GetString("database.user")
	cfg.redisEnabled = v.GetBool("redis.enabled")
	if host := v.GetString("redis.host"); host != "" {
		port := v.GetInt("redis.port")
		if port <= 0 {
			port = 6379
		}
		cfg.redisAddr = net.JoinHostPort(host, fmt.Sprintf("%d", port))
	}
	return cfg
}

func (deps doctorDeps) run(root, configPath string) doctorReport {
	cfg := loadDoctorConfig(root, configPath)
	report := doctorReport{}

	report.results = append(report.results, deps.checkRuntime(root))
	report.results = append(report.results, checkConfig(cfg, configPath))
	report.results = append(report.results, checkReachable(deps.dial, "postgres", net.JoinHostPort(cfg.dbHost, fmt.Sprintf("%d", cfg.dbPort)), true))
	report.results = append(report.results, deps.checkRedis(cfg))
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
		return checkResult{Name: "config", Status: statusWarn, Detail: fmt.Sprintf("未加载 %s（%v），按默认地址探测", path, cfg.loadErr)}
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
	if !cfg.redisEnabled {
		return checkResult{Name: "redis", Status: statusWarn, Detail: "not_enabled（配置中 redis.enabled=false）"}
	}
	return checkReachable(deps.dial, "redis", cfg.redisAddr, false)
}

func (deps doctorDeps) checkSchema(root string) checkResult {
	files, err := deps.glob(filepath.Join(root, "public/schema/tables", "*.sql"))
	if err != nil {
		return checkResult{Name: "schema", Status: statusFail, Detail: fmt.Sprintf("读取结构文件失败：%v", err)}
	}
	if len(files) == 0 {
		return checkResult{Name: "schema", Status: statusFail, Detail: "public/schema/tables 下没有表文件"}
	}
	hash := deps.schemaHash()
	if len(hash) > 12 {
		hash = hash[:12]
	}
	return checkResult{Name: "schema", Status: statusOK, Detail: fmt.Sprintf("摘要 %s，表文件 %d 个", hash, len(files))}
}

func (deps doctorDeps) checkLang(root string) checkResult {
	files, err := deps.glob(filepath.Join(root, "public/lang/zh-CN", "*.json"))
	if err != nil {
		return checkResult{Name: "lang", Status: statusFail, Detail: fmt.Sprintf("读取词条源失败：%v", err)}
	}
	if len(files) == 0 {
		return checkResult{Name: "lang", Status: statusFail, Detail: "public/lang/zh-CN 下没有词条文件"}
	}
	hash := deps.langHash()
	if len(hash) > 12 {
		hash = hash[:12]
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
