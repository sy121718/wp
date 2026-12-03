package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"go_wp/pkg/logger"
	"go_wp/pkg/sitehttps"

	"github.com/spf13/viper"
)

var (
	v        *viper.Viper
	snapshot *Config
	mu       sync.Mutex
)

type ServerConfig struct {
	Port               int
	Mode               string
	AppName            string
	ReadHeaderTimeout  time.Duration
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	RequestBodyLimit   int64
	UploadBodyLimit    int64
	RateLimitEnabled   bool
	RateLimitLimit     int
	RateLimitWindow    time.Duration
	PortStrategy       string
	CORSAllowedOrigins []string
	MaxConnections     int

	DebugAllowPublic bool
}

var envBindableKeys = []string{

	"server.mode",

	"database.require_rls_role",

	"database.host",
	"database.port",
	"database.user",
	"database.password",
	"database.dbname",

	"redis.host",
	"redis.port",
	"redis.password",
	"redis.db",

	"auth.session_secret",
	"app.secret",
	"analytics.pepper",

	"cart.cookie_secret",
	"cart.payment_callback_secret",
}

func applyEnvOverrides(cfg *viper.Viper) error {
	merged := make(map[string]map[string]any)

	for _, key := range envBindableKeys {
		envName := "GOWP_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))

		raw, ok := os.LookupEnv(envName)

		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}

		section, field, found := strings.Cut(key, ".")
		if !found {
			return fmt.Errorf("环境变量覆盖键 %s 不是 段.字段 形式", key)
		}

		if merged[section] == nil {

			src := cfg.GetStringMap(section)
			dst := make(map[string]any, len(src)+1)
			for k, val := range src {
				dst[k] = val
			}
			merged[section] = dst
		}
		merged[section][field] = raw
	}

	for section, values := range merged {
		cfg.Set(section, values)
	}
	return nil
}

func Init(configPath string) error {
	mu.Lock()
	defer mu.Unlock()

	if v != nil {
		return nil
	}

	cfg := viper.New()
	cfg.SetConfigFile(configPath)

	if err := cfg.ReadInConfig(); err != nil {
		return fmt.Errorf("读取配置文件失败: %w", err)
	}

	cfg.SetEnvPrefix("GOWP")
	cfg.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	cfg.AutomaticEnv()

	for _, key := range envBindableKeys {
		if err := cfg.BindEnv(key); err != nil {
			return fmt.Errorf("绑定环境变量覆盖键 %s 失败: %w", key, err)
		}
	}
	if err := applyEnvOverrides(cfg); err != nil {
		return err
	}

	snap, err := LoadSnapshot(cfg)
	if err != nil {
		return err
	}

	v = cfg
	snapshot = snap

	sitehttps.Init(cfg)
	logger.Scene("init").With("path", configPath).Info("配置加载成功")
	return nil
}

func GetViper() (*viper.Viper, error) {
	mu.Lock()
	cur := v
	mu.Unlock()
	if cur == nil {
		return nil, fmt.Errorf("配置未初始化，请先调用 config.Init()")
	}
	return cur, nil
}

func GetServer() (ServerConfig, error) {
	cfg, err := GetViper()
	if err != nil {
		return ServerConfig{}, err
	}
	return parseServerConfig(cfg, true)
}

func parseServerDuration(field string, raw string) (time.Duration, error) {
	duration, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("解析 server.%s 失败: %w", field, err)
	}
	return duration, nil
}

func parseByteSize(field string, raw string) (int64, error) {
	if raw == "" {
		return 0, fmt.Errorf("解析 server.%s 失败: 值不能为空", field)
	}

	normalized := strings.ToUpper(strings.TrimSpace(raw))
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
	mu.Lock()
	defer mu.Unlock()
	v = nil
	snapshot = nil
	sitehttps.ResetForTest()
}
