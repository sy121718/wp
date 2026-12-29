package config

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go_wp/pkg/logger"
	"go_wp/pkg/risk"
	"go_wp/pkg/web/sitehttps"
)

var (
	snapshot atomic.Pointer[Config]
	initMu   sync.Mutex
)

type ServerConfig struct {
	Port                    int
	Mode                    string
	AppName                 string
	ReadHeaderTimeout       time.Duration
	ReadTimeout             time.Duration
	WriteTimeout            time.Duration
	IdleTimeout             time.Duration
	RequestBodyLimit        int64
	UploadBodyLimit         int64
	RateLimitEnabled        bool
	RateLimitLimit          int
	RateLimitWindow         time.Duration
	PortStrategy            string
	CORSAllowedOrigins      []string
	MaxConnections          int
	SiteHTTPS               *bool
	DebugAllowPublic        bool
	EdgeStaticOffload       bool
	SecuritySpoolDir        string
	SecuritySpoolMB         int
	RiskReputationDays      int
	RiskFeedbackDays        int
	RiskSiteLogin           bool
	RiskRegister            bool
	VisitorTurnstileSiteKey string
	VisitorTurnstileHosts   []string
	RiskReputation          bool
	RiskWindows             bool
	RiskCorrelation         bool
	RiskScoring             bool
	RiskAdaptive            bool
	RiskFeedback            bool
	RiskShared              bool
	AdminTOTP               bool
	TurnstileSiteKey        string
	TurnstileHostname       string
	RiskMode                risk.Mode
	CloudflarePeers         []string
	EdgeOnePeers            []string
	TrustedProxies          []string
	// CSPReportOnly 为 true 时，控制面下发既有宽松策略，收紧策略只走 Report-Only 响应头。
	CSPReportOnly bool `yaml:"csp_report_only"`
	// Caddy 控制内嵌 Caddy Web 入口配置（标准构建默认启用，nocaddy 构建默认关闭且禁止开启）。
	Caddy CaddyConfig
}

// CaddyConfig 描述 server.caddy 强类型配置。
type CaddyConfig struct {
	Enabled   bool
	Explicit  bool // 区分配置文件/环境变量是否显式设置了 enabled
	HTTPPort  int
	HTTPSPort int
	DataDir   string
	Email     string // ACME 证书续签与异常告警邮箱（可选）
}

// envBindableKeys 返回全部可被 GOWP_* 环境变量覆盖的键名（大写下划线形式，不含 GOWP_ 前缀）。
//
// 清单由 rawConfigFile 的 yaml tag 反射遍历生成并缓存一次（见 snapshot.go 的 envOverrideKeys），
// 新增配置字段自动获得环境变量覆盖能力，不再手工维护键表。
func envBindableKeys() []string {
	return envOverrideKeys()
}

func lookupNonEmptyEnv(name string) (string, bool) {
	raw, ok := os.LookupEnv(name)
	if !ok || strings.TrimSpace(raw) == "" {
		return "", false
	}
	return raw, true
}

// Init 读取 YAML 配置文件、应用环境变量覆写并一次性构建不可变强类型快照。
func Init(configPath string) error {
	if snapshot.Load() != nil {
		return nil
	}
	initMu.Lock()
	defer initMu.Unlock()

	if snapshot.Load() != nil {
		return nil
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	snap, err := LoadBytes(data)
	if err != nil {
		return err
	}

	snapshot.Store(snap)
	sitehttps.Init(sitehttps.Config{
		Enabled: snap.Server.SiteHTTPS,
		Mode:    snap.Server.Mode,
	})
	logger.Scene("init").With("path", configPath).Info("配置加载成功")
	return nil
}

// GetServer 直接返回启动期已解析并校验过的 ServerConfig。
func GetServer() (ServerConfig, error) {
	snap, err := Current()
	if err != nil {
		return ServerConfig{}, err
	}
	return snap.Server, nil
}

func parseServerDuration(field string, raw string) (time.Duration, error) {
	duration, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("解析 server.%s 失败: %w", field, err)
	}
	if duration <= 0 {
		return 0, fmt.Errorf("解析 server.%s 失败: 值必须大于 0", field)
	}
	return duration, nil
}

func parseByteSize(field string, raw string) (int64, error) {
	normalized := strings.ToUpper(strings.TrimSpace(raw))
	if normalized == "" {
		return 0, fmt.Errorf("解析 server.%s 失败: 值不能为空", field)
	}

	units := []struct {
		Suffix string
		Scale  int64
	}{
		{Suffix: "KB", Scale: 1024},
		{Suffix: "MB", Scale: 1024 * 1024},
		{Suffix: "GB", Scale: 1024 * 1024 * 1024},
		{Suffix: "B", Scale: 1},
	}

	for _, unit := range units {
		if strings.HasSuffix(normalized, unit.Suffix) {
			number := strings.TrimSpace(strings.TrimSuffix(normalized, unit.Suffix))
			value, err := strconv.ParseInt(number, 10, 64)
			if err != nil {
				return 0, fmt.Errorf("解析 server.%s 失败: %w", field, err)
			}
			if value <= 0 {
				return 0, fmt.Errorf("解析 server.%s 失败: 值必须大于 0", field)
			}
			if value > math.MaxInt64/unit.Scale {
				return 0, fmt.Errorf("解析 server.%s 失败: 数值超出范围", field)
			}
			return value * unit.Scale, nil
		}
	}

	value, err := strconv.ParseInt(normalized, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("解析 server.%s 失败: %w", field, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("解析 server.%s 失败: 值必须大于 0", field)
	}
	return value, nil
}

func ResetForTest() {
	initMu.Lock()
	defer initMu.Unlock()
	snapshot.Store(nil)
	forceMigrations.Store(false)
	disableMigrations.Store(false)
	suppressWorkers.Store(false)
	sitehttps.ResetForTest()
}
