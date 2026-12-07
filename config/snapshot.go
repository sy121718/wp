package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"go_wp/pkg/auth"
	"go_wp/pkg/cache"
	"go_wp/pkg/database"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/queue"
	"go_wp/pkg/storage/upload"
)

// Config 是启动时一次性解析完成的不可变强类型配置快照。
//
// 业务、中间件、组件与组合根统一通过 Current() 读取字段，不再经过任何动态键值反射。
type Config struct {
	Server      ServerConfig
	App         AppConfig
	Database    database.Config
	Redis       cache.Config
	Auth        auth.Config
	Casbin      CasbinConfig
	I18n        i18n.Config
	Queue       queue.Config
	Log         logger.Config
	Upload      upload.Config
	Captcha     CaptchaConfig
	Cart        CartConfig
	Analytics   AnalyticsConfig
	Diagnostics DiagnosticsConfig
}

type CasbinConfig struct {
	Enabled bool `yaml:"enabled"`
}

type CaptchaConfig struct {
	Length     int           `yaml:"length"`
	ExpireTime time.Duration `yaml:"-"`
	Width      int           `yaml:"width"`
	Height     int           `yaml:"height"`
}

type DiagnosticsConfig struct {
	FlightRecorderEnabled  bool
	FlightRecorderDir      string
	FlightRecorderCooldown time.Duration
	FlightRecorderMaxFiles int
	SlowRequestThreshold   time.Duration
}

type AppConfig struct {
	Name   string `yaml:"name"`
	Secret string `yaml:"secret"`
}

type CartConfig struct {
	CookieSecret          string `yaml:"cookie_secret"`
	PaymentCallbackSecret string `yaml:"payment_callback_secret"`
}

type AnalyticsConfig struct {
	Pepper string `yaml:"pepper"`
}

// Current 无锁返回已加载的不可变配置快照。
func Current() (*Config, error) {
	s := snapshot.Load()
	if s == nil {
		return nil, fmt.Errorf("配置未初始化，请先调用 config.Init()")
	}
	return s, nil
}

type rawConfigFile struct {
	Server struct {
		Port               int      `yaml:"port"`
		Mode               string   `yaml:"mode"`
		AppName            string   `yaml:"app_name"`
		ReadHeaderTimeout  string   `yaml:"read_header_timeout"`
		ReadTimeout        string   `yaml:"read_timeout"`
		WriteTimeout       string   `yaml:"write_timeout"`
		IdleTimeout        string   `yaml:"idle_timeout"`
		RequestBodyLimit   string   `yaml:"request_body_limit"`
		UploadBodyLimit    string   `yaml:"upload_body_limit"`
		RateLimitEnabled   *bool    `yaml:"rate_limit_enabled"`
		RateLimitLimit     *int     `yaml:"rate_limit_limit"`
		RateLimitWindow    string   `yaml:"rate_limit_window"`
		PortStrategy       string   `yaml:"port_strategy"`
		DebugAllowPublic   bool     `yaml:"debug_allow_public"`
		CORSAllowedOrigins []string `yaml:"cors_allowed_origins"`
		MaxConnections     int      `yaml:"max_connections"`
		SiteHTTPS          *bool    `yaml:"site_https"`
	} `yaml:"server"`

	App      AppConfig       `yaml:"app"`
	Database database.Config `yaml:"database"`
	Redis    cache.Config    `yaml:"redis"`
	Auth     auth.Config     `yaml:"auth"`
	Casbin   CasbinConfig    `yaml:"casbin"`
	I18n     i18n.Config     `yaml:"i18n"`
	Queue    queue.Config    `yaml:"queue"`
	Log      logger.Config   `yaml:"log"`
	Upload   upload.Config   `yaml:"upload"`

	Captcha struct {
		Length     int    `yaml:"length"`
		ExpireTime string `yaml:"expire_time"`
		Width      int    `yaml:"width"`
		Height     int    `yaml:"height"`
	} `yaml:"captcha"`

	Cart      CartConfig      `yaml:"cart"`
	Analytics AnalyticsConfig `yaml:"analytics"`

	Diagnostics struct {
		FlightRecorderEnabled  *bool  `yaml:"flight_recorder_enabled"`
		FlightRecorderDir      string `yaml:"flight_recorder_dir"`
		FlightRecorderCooldown string `yaml:"flight_recorder_cooldown"`
		FlightRecorderMaxFiles int    `yaml:"flight_recorder_max_files"`
		SlowRequestThreshold   string `yaml:"slow_request_threshold"`
	} `yaml:"diagnostics"`
}

// LoadBytes 从 YAML 字节解析并应用 GOWP_* 环境变量覆写，一次性收集所有校验错误。
func LoadBytes(data []byte) (*Config, error) {
	var raw rawConfigFile
	if len(data) > 0 {
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return nil, fmt.Errorf("解析 YAML 配置失败: %w", err)
		}
	}

	var problems []error
	applyEnvOverridesToRaw(&raw, &problems)

	srv := parseServerFromRaw(&raw, &problems)

	// 兼容 server.app_name（标准位置）与历史 app.name 写法。
	appName := strings.TrimSpace(srv.AppName)
	if appName == "" {
		appName = strings.TrimSpace(raw.App.Name)
	}
	srv.AppName = appName

	if raw.Database.Port < 0 || raw.Database.Port > 65535 {
		problems = append(problems, fmt.Errorf("解析 database.port 失败: 端口必须在 1-65535 之间"))
	}
	if raw.Redis.Port < 0 || raw.Redis.Port > 65535 {
		problems = append(problems, fmt.Errorf("解析 redis.port 失败: 端口必须在 1-65535 之间"))
	}

	diagCfg := parseDiagnosticsFromRaw(&raw, &problems)

	var captchaExpire time.Duration
	if s := strings.TrimSpace(raw.Captcha.ExpireTime); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			problems = append(problems, fmt.Errorf("解析 captcha.expire_time 失败: %q", s))
		} else {
			captchaExpire = d
		}
	}

	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}

	// 透传跨段运行上下文，各基础设施包只需接收自己的纯 Config struct
	dbCfg := raw.Database
	dbCfg.ServerMode = srv.Mode
	dbCfg.CaptureSQL = raw.Log.Capture.SQL

	authCfg := raw.Auth
	authCfg.SessionSecret = strings.TrimSpace(authCfg.SessionSecret)
	authCfg.ServerMode = srv.Mode
	authCfg.RedisEnabled = raw.Redis.Enabled

	uploadCfg := raw.Upload
	uploadCfg.ServerMode = srv.Mode
	uploadCfg.ServerPort = srv.Port

	queueCfg := raw.Queue
	if queueCfg.Redis.Host == "" {
		queueCfg.Redis.Host = raw.Redis.Host
	}
	if queueCfg.Redis.Port == 0 {
		queueCfg.Redis.Port = raw.Redis.Port
	}
	if queueCfg.Redis.Password == "" {
		queueCfg.Redis.Password = raw.Redis.Password
	}
	if queueCfg.Redis.DB == 0 {
		queueCfg.Redis.DB = raw.Redis.DB
	}

	return &Config{
		Server: srv,
		App: AppConfig{
			Name:   appName,
			Secret: raw.App.Secret,
		},
		Database: dbCfg,
		Redis:    raw.Redis,
		Auth:     authCfg,
		Casbin:   raw.Casbin,
		I18n:     raw.I18n,
		Queue:    queueCfg,
		Log:      raw.Log,
		Upload:   uploadCfg,
		Captcha: CaptchaConfig{
			Length:     raw.Captcha.Length,
			ExpireTime: captchaExpire,
			Width:      raw.Captcha.Width,
			Height:     raw.Captcha.Height,
		},
		Cart: CartConfig{
			CookieSecret:          strings.TrimSpace(raw.Cart.CookieSecret),
			PaymentCallbackSecret: strings.TrimSpace(raw.Cart.PaymentCallbackSecret),
		},
		Analytics: AnalyticsConfig{
			Pepper: strings.TrimSpace(raw.Analytics.Pepper),
		},
		Diagnostics: diagCfg,
	}, nil
}

func applyEnvOverridesToRaw(raw *rawConfigFile, problems *[]error) {
	if v, ok := lookupNonEmptyEnv("GOWP_SERVER_MODE"); ok {
		raw.Server.Mode = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_DATABASE_REQUIRE_RLS_ROLE"); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			*problems = append(*problems, fmt.Errorf("解析环境变量 GOWP_DATABASE_REQUIRE_RLS_ROLE 失败: %w", err))
		} else {
			raw.Database.RequireRLSRole = b
		}
	}
	if v, ok := lookupNonEmptyEnv("GOWP_DATABASE_HOST"); ok {
		raw.Database.Host = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_DATABASE_PORT"); ok {
		p, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			*problems = append(*problems, fmt.Errorf("解析环境变量 GOWP_DATABASE_PORT 失败: %w", err))
		} else {
			raw.Database.Port = p
		}
	}
	if v, ok := lookupNonEmptyEnv("GOWP_DATABASE_USER"); ok {
		raw.Database.User = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_DATABASE_PASSWORD"); ok {
		raw.Database.Password = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_DATABASE_DBNAME"); ok {
		raw.Database.DBName = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_REDIS_HOST"); ok {
		raw.Redis.Host = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_REDIS_PORT"); ok {
		p, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			*problems = append(*problems, fmt.Errorf("解析环境变量 GOWP_REDIS_PORT 失败: %w", err))
		} else {
			raw.Redis.Port = p
		}
	}
	if v, ok := lookupNonEmptyEnv("GOWP_REDIS_PASSWORD"); ok {
		raw.Redis.Password = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_REDIS_DB"); ok {
		db, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			*problems = append(*problems, fmt.Errorf("解析环境变量 GOWP_REDIS_DB 失败: %w", err))
		} else {
			raw.Redis.DB = db
		}
	}
	if v, ok := lookupNonEmptyEnv("GOWP_AUTH_SESSION_SECRET"); ok {
		raw.Auth.SessionSecret = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_APP_SECRET"); ok {
		raw.App.Secret = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_ANALYTICS_PEPPER"); ok {
		raw.Analytics.Pepper = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_CART_COOKIE_SECRET"); ok {
		raw.Cart.CookieSecret = v
	}
	if v, ok := lookupNonEmptyEnv("GOWP_CART_PAYMENT_CALLBACK_SECRET"); ok {
		raw.Cart.PaymentCallbackSecret = v
	}
}

func parseDiagnosticsFromRaw(raw *rawConfigFile, problems *[]error) DiagnosticsConfig {
	out := DiagnosticsConfig{
		FlightRecorderEnabled:  true,
		FlightRecorderDir:      "public/logs/traces",
		FlightRecorderCooldown: 5 * time.Minute,
		FlightRecorderMaxFiles: 10,
		SlowRequestThreshold:   2 * time.Second,
	}
	if raw.Diagnostics.FlightRecorderEnabled != nil {
		out.FlightRecorderEnabled = *raw.Diagnostics.FlightRecorderEnabled
	}
	if dir := strings.TrimSpace(raw.Diagnostics.FlightRecorderDir); dir != "" {
		out.FlightRecorderDir = dir
	}
	if raw.Diagnostics.FlightRecorderMaxFiles > 0 {
		out.FlightRecorderMaxFiles = raw.Diagnostics.FlightRecorderMaxFiles
	}
	if s := strings.TrimSpace(raw.Diagnostics.FlightRecorderCooldown); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			*problems = append(*problems, fmt.Errorf("解析 diagnostics.flight_recorder_cooldown 失败: %q", s))
		} else {
			out.FlightRecorderCooldown = d
		}
	}
	if s := strings.TrimSpace(raw.Diagnostics.SlowRequestThreshold); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			*problems = append(*problems, fmt.Errorf("解析 diagnostics.slow_request_threshold 失败: %q", s))
		} else {
			out.SlowRequestThreshold = d
		}
	}
	return out
}

func defaultServerConfig() ServerConfig {
	return ServerConfig{
		Port:              8080,
		Mode:              "debug",
		AppName:           "go_wp",
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		RequestBodyLimit:  2 * 1024 * 1024,
		UploadBodyLimit:   32 * 1024 * 1024,
		RateLimitEnabled:  true,
		RateLimitLimit:    120,
		RateLimitWindow:   time.Minute,
	}
}

func parseServerFromRaw(raw *rawConfigFile, problems *[]error) ServerConfig {
	def := defaultServerConfig()
	s := raw.Server
	out := ServerConfig{
		Port:               s.Port,
		Mode:               strings.TrimSpace(s.Mode),
		AppName:            s.AppName,
		PortStrategy:       s.PortStrategy,
		DebugAllowPublic:   s.DebugAllowPublic,
		CORSAllowedOrigins: append([]string(nil), s.CORSAllowedOrigins...),
		MaxConnections:     s.MaxConnections,
		SiteHTTPS:          s.SiteHTTPS,
		RateLimitEnabled:   def.RateLimitEnabled,
	}

	if out.Port == 0 {
		out.Port = def.Port
	} else if out.Port < 0 || out.Port > 65535 {
		*problems = append(*problems, fmt.Errorf("解析 server.port 失败: 端口必须在 1-65535 之间"))
	}
	if out.Mode == "" {
		out.Mode = def.Mode
	}
	if s.RateLimitEnabled != nil {
		out.RateLimitEnabled = *s.RateLimitEnabled
	}

	out.ReadHeaderTimeout = parseOptionalDuration("read_header_timeout", s.ReadHeaderTimeout, def.ReadHeaderTimeout, problems)
	out.ReadTimeout = parseOptionalDuration("read_timeout", s.ReadTimeout, def.ReadTimeout, problems)
	out.WriteTimeout = parseOptionalDuration("write_timeout", s.WriteTimeout, def.WriteTimeout, problems)
	out.IdleTimeout = parseOptionalDuration("idle_timeout", s.IdleTimeout, def.IdleTimeout, problems)
	out.RateLimitWindow = parseOptionalDuration("rate_limit_window", s.RateLimitWindow, def.RateLimitWindow, problems)

	out.RequestBodyLimit = parseOptionalByteSize("request_body_limit", s.RequestBodyLimit, def.RequestBodyLimit, problems)
	out.UploadBodyLimit = parseOptionalByteSize("upload_body_limit", s.UploadBodyLimit, def.UploadBodyLimit, problems)

	if s.RateLimitLimit != nil {
		if *s.RateLimitLimit <= 0 {
			*problems = append(*problems, fmt.Errorf("解析 server.rate_limit_limit 失败: 值必须大于 0"))
		} else {
			out.RateLimitLimit = *s.RateLimitLimit
		}
	} else {
		out.RateLimitLimit = def.RateLimitLimit
	}

	if s.MaxConnections < 0 {
		*problems = append(*problems, fmt.Errorf("解析 server.max_connections 失败: 不能为负数"))
	}

	return out
}

func parseOptionalDuration(field, raw string, fallback time.Duration, problems *[]error) time.Duration {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	d, err := parseServerDuration(field, raw)
	if err != nil {
		*problems = append(*problems, err)
		return fallback
	}
	return d
}

func parseOptionalByteSize(field, raw string, fallback int64, problems *[]error) int64 {
	if strings.TrimSpace(raw) == "" {
		return fallback
	}
	n, err := parseByteSize(field, raw)
	if err != nil {
		*problems = append(*problems, err)
		return fallback
	}
	return n
}
