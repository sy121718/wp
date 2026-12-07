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
	"go_wp/pkg/web/sitehttps"

	"github.com/spf13/viper"
)

var (
	v        atomic.Pointer[viper.Viper]
	snapshot atomic.Pointer[Config]
	initMu   sync.Mutex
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
}

func applyEnvOverrides(cfg *viper.Viper) error {
	merged := make(map[string]map[string]any)

	for _, key := range envBindableKeys {
		envName := "GOWP_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))

		raw, ok := os.LookupEnv(envName)
		if !ok || strings.TrimSpace(raw) == "" {
			continue
		}

		parts := strings.Split(key, ".")
		if len(parts) < 2 {
			return fmt.Errorf("环境变量覆盖键 %s 不是 段.字段 形式", key)
		}
		section := parts[0]
		if merged[section] == nil {
			merged[section] = cloneStringMap(cfg.GetStringMap(section))
		}
		setNestedMapValue(merged[section], parts[1:], raw)
	}

	for section, values := range merged {
		cfg.Set(section, values)
	}
	return nil
}

func cloneStringMap(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src)+1)
	for k, val := range src {
		if sub, ok := val.(map[string]any); ok {
			dst[k] = cloneStringMap(sub)
		} else {
			dst[k] = val
		}
	}
	return dst
}

func setNestedMapValue(root map[string]any, path []string, val any) {
	cur := root
	for i := 0; i < len(path)-1; i++ {
		seg := path[i]
		next, ok := cur[seg].(map[string]any)
		if !ok {
			next = make(map[string]any, 1)
			cur[seg] = next
		}
		cur = next
	}
	cur[path[len(path)-1]] = val
}

func Init(configPath string) error {
	if v.Load() != nil {
		return nil
	}
	initMu.Lock()
	defer initMu.Unlock()

	if v.Load() != nil {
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

	snapshot.Store(snap)
	v.Store(cfg)

	sitehttps.Init(cfg)
	logger.Scene("init").With("path", configPath).Info("配置加载成功")
	return nil
}

func GetViper() (*viper.Viper, error) {
	cur := v.Load()
	if cur == nil {
		return nil, fmt.Errorf("配置未初始化，请先调用 config.Init()")
	}
	return cur, nil
}

// GetServer 直接返回启动期已解析并校验过的 ServerConfig，避免重复反射与双轨校验口径。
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
	v.Store(nil)
	snapshot.Store(nil)
	sitehttps.ResetForTest()
}
