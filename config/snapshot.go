package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config 是启动时一次性解析完成的不可变强类型配置快照。
//
// 业务、中间件与组合根应通过 Current() 读取字段，禁止在请求期或装配期散落调用
// viper.GetString("...") 硬编码字符串键。
type Config struct {
	Server      ServerConfig
	App         AppConfig
	Cart        CartConfig
	Analytics   AnalyticsConfig
	Log         LogConfig
	Diagnostics DiagnosticsConfig
}

type DiagnosticsConfig struct {
	FlightRecorderEnabled  bool
	FlightRecorderDir      string
	FlightRecorderCooldown time.Duration
	FlightRecorderMaxFiles int
	SlowRequestThreshold   time.Duration
}

type AppConfig struct {
	Name   string
	Secret string
}

type CartConfig struct {
	CookieSecret string
}

type AnalyticsConfig struct {
	Pepper string
}

type LogConfig struct {
	CaptureHTTP bool
	CaptureSQL  bool
}

// Current 返回已加载的不可变配置快照。
func Current() (*Config, error) {
	mu.Lock()
	s := snapshot
	mu.Unlock()
	if s == nil {
		return nil, fmt.Errorf("配置未初始化，请先调用 config.Init()")
	}
	return s, nil
}

// LoadSnapshot 从给定 Viper 实例解析强类型不可变配置快照；
// 所有段/字段错误都会被一次收集并通过 errors.Join 返回，避免启动时修一个错才暴露下一个。
func LoadSnapshot(cfg *viper.Viper) (*Config, error) {
	if cfg == nil {
		return nil, fmt.Errorf("配置实例不能为空")
	}

	var problems []error
	srv, err := parseServerConfig(cfg, false)
	if err != nil {
		problems = append(problems, err)
	}

	// 兼容 server.app_name（标准位置）与历史 app.name 写法。
	appName := strings.TrimSpace(srv.AppName)
	if appName == "" {
		appName = strings.TrimSpace(cfg.GetString("app.name"))
	}
	srv.AppName = appName

	if cfg.IsSet("database.port") && cfg.GetInt("database.port") <= 0 {
		problems = append(problems, fmt.Errorf("解析 database.port 失败: 端口必须大于 0"))
	}
	if cfg.IsSet("redis.port") && cfg.GetInt("redis.port") <= 0 {
		problems = append(problems, fmt.Errorf("解析 redis.port 失败: 端口必须大于 0"))
	}

	diagCfg, err := parseDiagnosticsConfig(cfg)
	if err != nil {
		problems = append(problems, err)
	}

	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}

	return &Config{
		Server: srv,
		App: AppConfig{
			Name:   appName,
			Secret: cfg.GetString("app.secret"),
		},
		Cart: CartConfig{
			CookieSecret: strings.TrimSpace(cfg.GetString("cart.cookie_secret")),
		},
		Analytics: AnalyticsConfig{
			Pepper: strings.TrimSpace(cfg.GetString("analytics.pepper")),
		},
		Log: LogConfig{
			CaptureHTTP: cfg.GetBool("log.capture.http"),
			CaptureSQL:  cfg.GetBool("log.capture.sql"),
		},
		Diagnostics: diagCfg,
	}, nil
}

func parseDiagnosticsConfig(cfg *viper.Viper) (DiagnosticsConfig, error) {
	out := DiagnosticsConfig{
		FlightRecorderEnabled:  true,
		FlightRecorderDir:      "public/logs/traces",
		FlightRecorderCooldown: 5 * time.Minute,
		FlightRecorderMaxFiles: 10,
		SlowRequestThreshold:   2 * time.Second,
	}
	if cfg == nil {
		return out, nil
	}
	if cfg.IsSet("diagnostics.flight_recorder_enabled") {
		out.FlightRecorderEnabled = cfg.GetBool("diagnostics.flight_recorder_enabled")
	}
	if dir := strings.TrimSpace(cfg.GetString("diagnostics.flight_recorder_dir")); dir != "" {
		out.FlightRecorderDir = dir
	}
	if maxFiles := cfg.GetInt("diagnostics.flight_recorder_max_files"); maxFiles > 0 {
		out.FlightRecorderMaxFiles = maxFiles
	}
	if raw := strings.TrimSpace(cfg.GetString("diagnostics.flight_recorder_cooldown")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return out, fmt.Errorf("解析 diagnostics.flight_recorder_cooldown 失败: %q", raw)
		}
		out.FlightRecorderCooldown = d
	}
	if raw := strings.TrimSpace(cfg.GetString("diagnostics.slow_request_threshold")); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return out, fmt.Errorf("解析 diagnostics.slow_request_threshold 失败: %q", raw)
		}
		out.SlowRequestThreshold = d
	}
	return out, nil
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

func parseServerConfig(cfg *viper.Viper, strict bool) (ServerConfig, error) {
	type serverConfigRaw struct {
		Port               int      `mapstructure:"port"`
		Mode               string   `mapstructure:"mode"`
		AppName            string   `mapstructure:"app_name"`
		ReadHeaderTimeout  string   `mapstructure:"read_header_timeout"`
		ReadTimeout        string   `mapstructure:"read_timeout"`
		WriteTimeout       string   `mapstructure:"write_timeout"`
		IdleTimeout        string   `mapstructure:"idle_timeout"`
		RequestBodyLimit   string   `mapstructure:"request_body_limit"`
		UploadBodyLimit    string   `mapstructure:"upload_body_limit"`
		RateLimitEnabled   bool     `mapstructure:"rate_limit_enabled"`
		RateLimitLimit     int      `mapstructure:"rate_limit_limit"`
		RateLimitWindow    string   `mapstructure:"rate_limit_window"`
		PortStrategy       string   `mapstructure:"port_strategy"`
		DebugAllowPublic   bool     `mapstructure:"debug_allow_public"`
		CORSAllowedOrigins []string `mapstructure:"cors_allowed_origins"`
		MaxConnections     int      `mapstructure:"max_connections"`
	}

	var raw serverConfigRaw
	if err := cfg.UnmarshalKey("server", &raw); err != nil {
		return ServerConfig{}, fmt.Errorf("解析 Server 配置失败: %w", err)
	}

	def := defaultServerConfig()
	out := ServerConfig{
		Port:               raw.Port,
		Mode:               raw.Mode,
		AppName:            raw.AppName,
		PortStrategy:       raw.PortStrategy,
		DebugAllowPublic:   raw.DebugAllowPublic,
		CORSAllowedOrigins: append([]string(nil), raw.CORSAllowedOrigins...),
		MaxConnections:     raw.MaxConnections,
	}
	if !strict {
		if out.Port == 0 {
			out.Port = def.Port
		}
		if strings.TrimSpace(out.Mode) == "" {
			out.Mode = def.Mode
		}
	}
	if cfg.IsSet("server.rate_limit_enabled") {
		out.RateLimitEnabled = raw.RateLimitEnabled
	} else {
		out.RateLimitEnabled = def.RateLimitEnabled
	}

	var problems []error

	if strict || raw.ReadHeaderTimeout != "" {
		d, err := parseServerDuration("read_header_timeout", raw.ReadHeaderTimeout)
		if err != nil {
			problems = append(problems, err)
		} else {
			out.ReadHeaderTimeout = d
		}
	} else {
		out.ReadHeaderTimeout = def.ReadHeaderTimeout
	}

	if strict || raw.ReadTimeout != "" {
		d, err := parseServerDuration("read_timeout", raw.ReadTimeout)
		if err != nil {
			problems = append(problems, err)
		} else {
			out.ReadTimeout = d
		}
	} else {
		out.ReadTimeout = def.ReadTimeout
	}

	if strict || raw.WriteTimeout != "" {
		d, err := parseServerDuration("write_timeout", raw.WriteTimeout)
		if err != nil {
			problems = append(problems, err)
		} else {
			out.WriteTimeout = d
		}
	} else {
		out.WriteTimeout = def.WriteTimeout
	}

	if strict || raw.IdleTimeout != "" {
		d, err := parseServerDuration("idle_timeout", raw.IdleTimeout)
		if err != nil {
			problems = append(problems, err)
		} else {
			out.IdleTimeout = d
		}
	} else {
		out.IdleTimeout = def.IdleTimeout
	}

	if strict || raw.RequestBodyLimit != "" {
		n, err := parseByteSize("request_body_limit", raw.RequestBodyLimit)
		if err != nil {
			problems = append(problems, err)
		} else {
			out.RequestBodyLimit = n
		}
	} else {
		out.RequestBodyLimit = def.RequestBodyLimit
	}

	if strict || raw.UploadBodyLimit != "" {
		n, err := parseByteSize("upload_body_limit", raw.UploadBodyLimit)
		if err != nil {
			problems = append(problems, err)
		} else {
			out.UploadBodyLimit = n
		}
	} else {
		out.UploadBodyLimit = def.UploadBodyLimit
	}

	if strict || raw.RateLimitWindow != "" {
		d, err := parseServerDuration("rate_limit_window", raw.RateLimitWindow)
		if err != nil {
			problems = append(problems, err)
		} else {
			out.RateLimitWindow = d
		}
	} else {
		out.RateLimitWindow = def.RateLimitWindow
	}

	if strict || cfg.IsSet("server.rate_limit_limit") {
		if raw.RateLimitLimit <= 0 {
			problems = append(problems, fmt.Errorf("解析 server.rate_limit_limit 失败: 值必须大于 0"))
		} else {
			out.RateLimitLimit = raw.RateLimitLimit
		}
	} else {
		out.RateLimitLimit = def.RateLimitLimit
	}

	if raw.MaxConnections < 0 {
		problems = append(problems, fmt.Errorf("解析 server.max_connections 失败: 不能为负数"))
	}

	if len(problems) > 0 {
		return ServerConfig{}, errors.Join(problems...)
	}
	return out, nil
}
