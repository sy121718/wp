package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"go_wp/pkg/auth"
	"go_wp/pkg/cache"
	"go_wp/pkg/database"
	"go_wp/pkg/geoip"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
	"go_wp/pkg/publish"
	"go_wp/pkg/queue"
	"go_wp/pkg/risk"
	"go_wp/pkg/storage/upload"
	"net/netip"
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
	CDN         CDNConfig
	Diagnostics DiagnosticsConfig
	GeoIP       geoip.Config
}

// CDNConfig 描述访客静态 HTML 的边缘缓存与 CDN 主动刷新配置（默认关闭，未配置不影响运行）。
type CDNConfig struct {
	EdgeMaxAge int
	Cloudflare publish.CloudflareConfig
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

// yamlQueueRedisDBSet 判断 YAML 是否显式配置了 queue.redis.db（区分显式 0 与未设置）。
func yamlQueueRedisDBSet(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	var root struct {
		Queue struct {
			Redis struct {
				DB *int `yaml:"db"`
			} `yaml:"redis"`
		} `yaml:"queue"`
	}
	if err := yaml.Unmarshal(data, &root); err != nil {
		return false
	}
	return root.Queue.Redis.DB != nil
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
		Port                    int      `yaml:"port"`
		Mode                    string   `yaml:"mode"`
		AppName                 string   `yaml:"app_name"`
		ReadHeaderTimeout       string   `yaml:"read_header_timeout"`
		ReadTimeout             string   `yaml:"read_timeout"`
		WriteTimeout            string   `yaml:"write_timeout"`
		IdleTimeout             string   `yaml:"idle_timeout"`
		RequestBodyLimit        string   `yaml:"request_body_limit"`
		UploadBodyLimit         string   `yaml:"upload_body_limit"`
		RateLimitEnabled        *bool    `yaml:"rate_limit_enabled"`
		RateLimitLimit          *int     `yaml:"rate_limit_limit"`
		RateLimitWindow         string   `yaml:"rate_limit_window"`
		PortStrategy            string   `yaml:"port_strategy"`
		DebugAllowPublic        bool     `yaml:"debug_allow_public"`
		CORSAllowedOrigins      []string `yaml:"cors_allowed_origins"`
		MaxConnections          int      `yaml:"max_connections"`
		SiteHTTPS               *bool    `yaml:"site_https"`
		EdgeStaticOffload       bool     `yaml:"edge_static_offload"`
		SecuritySpoolDir        string   `yaml:"security_spool_dir"`
		SecuritySpoolMB         int      `yaml:"security_spool_mb"`
		RiskReputationDays      int      `yaml:"risk_reputation_days"`
		RiskFeedbackDays        int      `yaml:"risk_feedback_days"`
		RiskSiteLogin           bool     `yaml:"risk_site_login"`
		RiskRegister            bool     `yaml:"risk_register"`
		VisitorTurnstileSiteKey string   `yaml:"visitor_turnstile_site_key"`
		VisitorTurnstileHosts   []string `yaml:"visitor_turnstile_hosts"`
		RiskReputation          bool     `yaml:"risk_reputation"`
		RiskWindows             bool     `yaml:"risk_windows"`
		RiskCorrelation         bool     `yaml:"risk_correlation"`
		RiskScoring             bool     `yaml:"risk_scoring"`
		RiskAdaptive            bool     `yaml:"risk_adaptive"`
		RiskFeedback            bool     `yaml:"risk_feedback"`
		RiskShared              bool     `yaml:"risk_shared"`
		AdminTOTP               bool     `yaml:"admin_totp"`
		TurnstileSiteKey        string   `yaml:"turnstile_site_key"`
		TurnstileHostname       string   `yaml:"turnstile_hostname"`
		RiskMode                string   `yaml:"risk_mode"`
		CloudflarePeers         []string `yaml:"cloudflare_peers"`
		EdgeOnePeers            []string `yaml:"edgeone_peers"`
		TrustedProxies          []string `yaml:"trusted_proxies"`
		CSPReportOnly           bool     `yaml:"csp_report_only"`
		Caddy                   struct {
			Enabled   *bool  `yaml:"enabled"`
			HTTPPort  *int   `yaml:"http_port"`
			HTTPSPort *int   `yaml:"https_port"`
			DataDir   string `yaml:"data_dir"`
			Email     string `yaml:"email"`
		} `yaml:"caddy"`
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
	GeoIP    geoip.Config    `yaml:"geoip"`

	Captcha struct {
		Length     int    `yaml:"length"`
		ExpireTime string `yaml:"expire_time"`
		Width      int    `yaml:"width"`
		Height     int    `yaml:"height"`
	} `yaml:"captcha"`

	Cart      CartConfig      `yaml:"cart"`
	Analytics AnalyticsConfig `yaml:"analytics"`

	CDN struct {
		EdgeMaxAge int `yaml:"edge_max_age"`
		Cloudflare struct {
			Enabled  bool              `yaml:"enabled"`
			APIToken string            `yaml:"api_token"`
			ZoneID   string            `yaml:"zone_id"`
			ZoneMap  map[string]string `yaml:"zone_map"`
			Scheme   string            `yaml:"scheme"`
			Debounce string            `yaml:"debounce"`
		} `yaml:"cloudflare"`
	} `yaml:"cdn"`

	Diagnostics struct {
		FlightRecorderEnabled  *bool  `yaml:"flight_recorder_enabled"`
		FlightRecorderDir      string `yaml:"flight_recorder_dir"`
		FlightRecorderCooldown string `yaml:"flight_recorder_cooldown"`
		FlightRecorderMaxFiles int    `yaml:"flight_recorder_max_files"`
		SlowRequestThreshold   string `yaml:"slow_request_threshold"`
	} `yaml:"diagnostics"`
}

// LoadBytes 从 YAML 字节解析并应用 GOWP_* 环境变量覆写，一次性收集所有校验错误。
//
// 解析使用 yaml 的严格模式（KnownFields）：未知键在加载时直接报错并指出键名，
// 不再静默忽略——写错键名在旧实现里会让整段配置静默失效。空输入视为「空配置」，
// 与历史行为一致（得到零值 raw，不报错）。
func LoadBytes(data []byte) (*Config, error) {
	var raw rawConfigFile
	if len(data) > 0 {
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		decoder.KnownFields(true)
		if err := decoder.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
			// yaml 的 TypeError 只给「field prot not found in type struct {...}」，
			// 键名在但层级丢失（且把匿名结构体整段打出来）；这里补一层「配置路径」，
			// 原始错误仍用 %w 透传。
			if unknown := unknownConfigKeyPaths(data); len(unknown) > 0 {
				return nil, fmt.Errorf("解析 YAML 配置失败: 未知配置键 %s: %w", strings.Join(unknown, ", "), err)
			}
			return nil, fmt.Errorf("解析 YAML 配置失败: %w", err)
		}
		var trailing any
		if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
			if err != nil {
				return nil, fmt.Errorf("解析 YAML 配置失败: 后续文档存在语法错误: %w", err)
			}
			return nil, errors.New("解析 YAML 配置失败: 仅支持单个 YAML 文档，检测到后续文档")
		}
	}

	var problems []error
	applyEnvOverridesToRaw(&raw, &problems)
	if raw.Database.Resolver.Enabled {
		problems = append(problems, errors.New("database.resolver.enabled 尚未接入运行时，当前阶段不支持启用读写分离"))
	}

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

	if srv.RiskShared && len(strings.TrimSpace(raw.App.Secret)) < 32 {
		problems = append(problems, fmt.Errorf("共享风控需要至少 32 字节的独立部署 app.secret"))
	}
	if srv.RiskReputationDays < 0 || srv.RiskReputationDays > 30 || (srv.RiskReputationDays > 0 && (!srv.RiskReputation || !srv.RiskShared)) {
		problems = append(problems, fmt.Errorf("risk_reputation_days 须为 0 至 30，延长信誉需要启用信誉和 Redis 共享风控"))
	}
	if srv.RiskFeedbackDays < 0 || srv.RiskFeedbackDays > 90 || (srv.RiskFeedbackDays > 0 && !srv.RiskFeedback) {
		problems = append(problems, fmt.Errorf("risk_feedback_days 须为 0 至 90，持久化需要启用复核"))
	}
	if srv.RiskSiteLogin || srv.RiskRegister {
		if !srv.RiskScoring || strings.TrimSpace(srv.VisitorTurnstileSiteKey) == "" || len(srv.VisitorTurnstileHosts) == 0 || (srv.RiskRegister && !srv.RiskMode.Enforces(risk.Register)) || (srv.RiskSiteLogin && !srv.RiskMode.Enforces(risk.SiteLogin)) {
			problems = append(problems, fmt.Errorf("访客按风险挑战需要评分、访客公钥、站点主机名清单及对应执行模式，登录用 login 或 enforce，注册用 enforce"))
		}
	}
	if srv.RiskShared || srv.RiskSiteLogin || srv.RiskRegister || srv.AdminTOTP || srv.TurnstileSiteKey != "" {
		if !raw.Redis.Enabled {
			problems = append(problems, fmt.Errorf("共享风控、管理登录挑战和二次验证需要启用 Redis"))
		}
		raw.Redis.ContextTimeoutEnabled = true
	}
	diagCfg := parseDiagnosticsFromRaw(&raw, &problems)
	cdnCfg := parseCDNFromRaw(&raw, srv, &problems)

	// release 模式下 RLS 身份校验必须闭环：未要求 require_rls_role 直接拒绝启动，
	// 只有显式声明管理连接（allow_rls_bypass_in_release）才放行；非 release 行为不变。
	if strings.EqualFold(strings.TrimSpace(srv.Mode), "release") &&
		!raw.Database.RequireRLSRole && !raw.Database.AllowRLSBypassInRelease {
		problems = append(problems, fmt.Errorf(
			"生产环境（server.mode=release）要求 database.require_rls_role=true：连接角色必须不可绕过 RLS，否则工程隔离不生效；"+
				"运维 / 迁移的管理连接请显式设置 database.allow_rls_bypass_in_release=true（并保持 require_rls_role=false），启动期会写 WARN 记录风险"))
	}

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
	if queueCfg.Redis.DB == 0 && !yamlQueueRedisDBSet(data) {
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
		CDN:         cdnCfg,
		Diagnostics: diagCfg,
		GeoIP:       geoip.Config{DatabasePath: strings.TrimSpace(raw.GeoIP.DatabasePath)},
	}, nil
}

func parseCDNFromRaw(raw *rawConfigFile, srv ServerConfig, problems *[]error) CDNConfig {
	out := CDNConfig{
		EdgeMaxAge: raw.CDN.EdgeMaxAge,
	}
	if out.EdgeMaxAge < 0 {
		*problems = append(*problems, fmt.Errorf("解析 cdn.edge_max_age 失败: 不能为负数 (%d)", out.EdgeMaxAge))
	}
	cf := raw.CDN.Cloudflare
	scheme := strings.ToLower(strings.TrimSpace(cf.Scheme))
	if scheme != "" && scheme != "http" && scheme != "https" {
		*problems = append(*problems, fmt.Errorf("解析 cdn.cloudflare.scheme 失败: 仅支持 http 或 https，实际 %q", cf.Scheme))
	}
	if scheme == "" {
		if srv.SiteHTTPS != nil {
			if *srv.SiteHTTPS {
				scheme = "https"
			} else {
				scheme = "http"
			}
		} else if strings.EqualFold(strings.TrimSpace(srv.Mode), "release") {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	debounce := time.Second
	if s := strings.TrimSpace(cf.Debounce); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			*problems = append(*problems, fmt.Errorf("解析 cdn.cloudflare.debounce 失败: %q", s))
		} else {
			debounce = d
		}
	}
	zoneMap := make(map[string]string, len(cf.ZoneMap))
	for k, v := range cf.ZoneMap {
		host := strings.ToLower(strings.TrimSpace(k))
		zid := strings.TrimSpace(v)
		if host != "" && zid != "" {
			zoneMap[host] = zid
		}
	}
	out.Cloudflare = publish.CloudflareConfig{
		Enabled:  cf.Enabled,
		APIToken: strings.TrimSpace(cf.APIToken),
		ZoneID:   strings.TrimSpace(cf.ZoneID),
		ZoneMap:  zoneMap,
		Scheme:   scheme,
		Debounce: debounce,
	}
	if out.Cloudflare.Enabled {
		if out.Cloudflare.APIToken == "" {
			*problems = append(*problems, errors.New("cdn.cloudflare.enabled=true 时必须配置 cdn.cloudflare.api_token（或环境变量 GOWP_CDN_CLOUDFLARE_API_TOKEN）"))
		}
		if out.Cloudflare.ZoneID == "" && len(out.Cloudflare.ZoneMap) == 0 {
			*problems = append(*problems, errors.New("cdn.cloudflare.enabled=true 时至少需配置 cdn.cloudflare.zone_id 或 cdn.cloudflare.zone_map"))
		}
	}
	return out
}

// unknownConfigKeyPaths 按 rawConfigFile 的 yaml tag 结构遍历 YAML 文档，
// 返回所有在结构体里找不到对应字段的键路径（点分，如 server.prot）。
//
// 只在严格解码报错之后调用：它不参与解析成败判定，只负责把「哪个键写错了」讲清楚。
// 结构体以外的类型（map / 标量 / 切片元素非结构体）不再下钻——那里的键本来就自由。
func unknownConfigKeyPaths(data []byte) []string {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var out []string
	collectUnknownKeys(&doc, reflect.TypeOf(rawConfigFile{}), "", &out)
	sort.Strings(out)
	return out
}

func collectUnknownKeys(node *yaml.Node, t reflect.Type, prefix string, out *[]string) {
	if node == nil {
		return
	}
	for t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	switch node.Kind {
	case yaml.DocumentNode:
		for _, child := range node.Content {
			collectUnknownKeys(child, t, prefix, out)
		}
	case yaml.AliasNode:
		collectUnknownKeys(node.Alias, t, prefix, out)
	case yaml.SequenceNode:
		if t.Kind() != reflect.Slice && t.Kind() != reflect.Array {
			return
		}
		for _, child := range node.Content {
			collectUnknownKeys(child, t.Elem(), prefix, out)
		}
	case yaml.MappingNode:
		if t.Kind() == reflect.Map {
			return
		}
		if t.Kind() != reflect.Struct || t == timeType {
			return
		}
		fields := yamlStructFields(t)
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i].Value
			// YAML 合并键的语义交给 yaml 自己判定，这里不把它当未知键。
			if key == "<<" {
				continue
			}
			fieldType, ok := fields[key]
			if !ok {
				path := key
				if prefix != "" {
					path = prefix + "." + key
				}
				*out = append(*out, path)
				continue
			}
			childPrefix := key
			if prefix != "" {
				childPrefix = prefix + "." + key
			}
			collectUnknownKeys(node.Content[i+1], fieldType, childPrefix, out)
		}
	}
}

// yamlStructFields 返回结构体上 yaml tag 名到字段类型的映射；
// 无 tag 的字段按 yaml.v3 的默认规则用小写字段名（tag 为 "-" 的字段不参与）。
func yamlStructFields(t reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.PkgPath != "" {
			continue
		}
		name := strings.ToLower(field.Name)
		if tag, ok := field.Tag.Lookup("yaml"); ok {
			tagName := strings.Split(tag, ",")[0]
			if tagName == "-" {
				continue
			}
			if tagName != "" {
				name = tagName
			}
		}
		fields[name] = field.Type
	}
	return fields
}

// envBinding 描述 rawConfigFile 中一个可被 GOWP_* 环境变量覆盖的叶子字段。
type envBinding struct {
	// envKey 是去掉 GOWP_ 前缀后的键名：配置路径各段大写并以 _ 连接。
	envKey string
	// path 是从 rawConfigFile 起的字段索引路径，用于定位可写字段。
	path []int
}

var (
	envBindingsOnce sync.Once
	envBindings     []envBinding
	envBindingNames []string

	timeType     = reflect.TypeOf(time.Time{})
	durationType = reflect.TypeOf(time.Duration(0))
)

// envOverrideBindings 返回全部环境变量覆盖点，首次调用时反射遍历并缓存。
func envOverrideBindings() []envBinding {
	envBindingsOnce.Do(func() {
		envBindings = collectEnvBindings(reflect.TypeOf(rawConfigFile{}), nil, nil)
		envBindingNames = make([]string, len(envBindings))
		for i, binding := range envBindings {
			envBindingNames[i] = binding.envKey
		}
	})
	return envBindings
}

// envOverrideKeys 返回与 envOverrideBindings 一一对应的键名（大写下划线，不含 GOWP_ 前缀）。
func envOverrideKeys() []string {
	envOverrideBindings()
	return envBindingNames
}

// collectEnvBindings 按 yaml tag 递归收集可覆盖字段：无 yaml tag 或 tag 为 "-" 的字段不参与，
// 嵌套 struct 继续下钻，受支持的叶子类型生成一个覆盖点，map / time 等类型直接跳过。
func collectEnvBindings(t reflect.Type, path []int, segments []string) []envBinding {
	bindings := make([]envBinding, 0, t.NumField())
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		name, ok := envYAMLFieldName(field)
		if !ok {
			continue
		}

		fieldPath := make([]int, len(path)+1)
		copy(fieldPath, path)
		fieldPath[len(path)] = i

		fieldSegments := make([]string, len(segments)+1)
		copy(fieldSegments, segments)
		fieldSegments[len(segments)] = name

		if field.Type.Kind() == reflect.Struct && field.Type != timeType {
			bindings = append(bindings, collectEnvBindings(field.Type, fieldPath, fieldSegments)...)
			continue
		}
		if !envFieldBindable(field.Type) {
			continue
		}
		bindings = append(bindings, envBinding{
			envKey: strings.ToUpper(strings.Join(fieldSegments, "_")),
			path:   fieldPath,
		})
	}
	return bindings
}

func envYAMLFieldName(field reflect.StructField) (string, bool) {
	tag, ok := field.Tag.Lookup("yaml")
	if !ok {
		return "", false
	}
	name := strings.Split(tag, ",")[0]
	if name == "" || name == "-" {
		return "", false
	}
	return name, true
}

// envFieldBindable 判断字段类型能否从字符串解析（指针按指向类型判断）。
func envFieldBindable(t reflect.Type) bool {
	if t == durationType || t == timeType {
		return false
	}
	switch t.Kind() {
	case reflect.Ptr:
		return envFieldBindable(t.Elem())
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	case reflect.Slice:
		return t.Elem().Kind() == reflect.String
	}
	return false
}

// applyEnvOverridesToRaw 按缓存的字段清单把 GOWP_* 环境变量写回原始配置，
// 空值保持配置文件原值，解析失败逐个收集错误而不提前返回。
func applyEnvOverridesToRaw(raw *rawConfigFile, problems *[]error) {
	root := reflect.ValueOf(raw).Elem()
	for _, binding := range envOverrideBindings() {
		value, ok := lookupNonEmptyEnv("GOWP_" + binding.envKey)
		if !ok {
			continue
		}
		if err := setEnvFieldValue(root.FieldByIndex(binding.path), value); err != nil {
			*problems = append(*problems, fmt.Errorf("解析环境变量 GOWP_%s 失败: 原始值 %q 非法: %w", binding.envKey, value, err))
		}
	}
}

// setEnvFieldValue 按字段类型解析环境变量值；指针字段先分配再赋值，[]string 按逗号切分并丢弃空项。
func setEnvFieldValue(field reflect.Value, raw string) error {
	if field.Kind() == reflect.Ptr {
		elem := reflect.New(field.Type().Elem())
		if err := setEnvFieldValue(elem.Elem(), raw); err != nil {
			return err
		}
		field.Set(elem)
		return nil
	}

	switch field.Kind() {
	case reflect.String:
		field.SetString(raw)
	case reflect.Bool:
		parsed, err := strconv.ParseBool(strings.TrimSpace(raw))
		if err != nil {
			return err
		}
		field.SetBool(parsed)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		parsed, err := strconv.ParseInt(strings.TrimSpace(raw), 10, field.Type().Bits())
		if err != nil {
			return err
		}
		field.SetInt(parsed)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		parsed, err := strconv.ParseUint(strings.TrimSpace(raw), 10, field.Type().Bits())
		if err != nil {
			return err
		}
		field.SetUint(parsed)
	case reflect.Float32, reflect.Float64:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(raw), field.Type().Bits())
		if err != nil {
			return err
		}
		field.SetFloat(parsed)
	case reflect.Slice:
		items := make([]string, 0, strings.Count(raw, ",")+1)
		for _, part := range strings.Split(raw, ",") {
			if item := strings.TrimSpace(part); item != "" {
				items = append(items, item)
			}
		}
		field.Set(reflect.ValueOf(items).Convert(field.Type()))
	}
	return nil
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
		Caddy: CaddyConfig{
			Enabled:   CaddyBuiltIn,
			HTTPPort:  80,
			HTTPSPort: 443,
			DataDir:   "data/caddy",
		},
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
		CSPReportOnly:      s.CSPReportOnly,
		RateLimitEnabled:   def.RateLimitEnabled,
	}

	if out.Port == 0 {
		out.Port = def.Port
	} else if out.Port < 0 || out.Port > 65535 {
		*problems = append(*problems, fmt.Errorf("解析 server.port 失败: 端口必须在 1-65535 之间"))
	}
	if out.Mode == "" {
		out.Mode = def.Mode
	} else {
		mode := strings.ToLower(out.Mode)
		switch mode {
		case "debug", "test", "release":
			out.Mode = mode
		default:
			*problems = append(*problems, fmt.Errorf("解析 server.mode 失败: 不支持的运行模式 %q（仅允许 debug、test、release）", out.Mode))
		}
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

	out.SecuritySpoolDir = strings.TrimSpace(s.SecuritySpoolDir)
	out.SecuritySpoolMB = s.SecuritySpoolMB
	if out.SecuritySpoolMB == 0 {
		out.SecuritySpoolMB = 256
	}
	if out.SecuritySpoolDir != "" && (!filepath.IsAbs(out.SecuritySpoolDir) || filepath.Clean(out.SecuritySpoolDir) != out.SecuritySpoolDir || filepath.Dir(out.SecuritySpoolDir) == out.SecuritySpoolDir) {
		*problems = append(*problems, fmt.Errorf("security_spool_dir 需要独立的规范绝对目录"))
	}
	if out.SecuritySpoolMB < 8 || out.SecuritySpoolMB > 4096 {
		*problems = append(*problems, fmt.Errorf("security_spool_mb 必须为 8 至 4096 MiB"))
	}
	out.RiskReputationDays = s.RiskReputationDays
	out.RiskFeedbackDays = s.RiskFeedbackDays
	out.RiskSiteLogin = s.RiskSiteLogin
	out.RiskRegister = s.RiskRegister
	out.VisitorTurnstileSiteKey = s.VisitorTurnstileSiteKey
	out.VisitorTurnstileHosts = append([]string(nil), s.VisitorTurnstileHosts...)
	out.RiskReputation = s.RiskReputation
	out.RiskWindows = s.RiskWindows
	out.RiskCorrelation = s.RiskCorrelation
	out.RiskScoring = s.RiskScoring
	out.RiskAdaptive = s.RiskAdaptive
	out.RiskFeedback = s.RiskFeedback
	out.RiskShared = s.RiskShared
	out.AdminTOTP = s.AdminTOTP
	out.TurnstileSiteKey = strings.TrimSpace(s.TurnstileSiteKey)
	out.TurnstileHostname = strings.TrimSpace(s.TurnstileHostname)
	if (out.TurnstileSiteKey == "") != (out.TurnstileHostname == "") {
		*problems = append(*problems, fmt.Errorf("Turnstile 必须同时提供站点公钥与后台主机名"))
	}
	out.RiskMode = risk.Mode(strings.TrimSpace(s.RiskMode))
	switch out.RiskMode {
	case "":
		out.RiskMode = risk.Observe
	case risk.Off, risk.Observe, risk.LoginOnly, risk.Enforce:
	default:
		*problems = append(*problems, fmt.Errorf("server.risk_mode 仅允许 off、observe、login、enforce"))
	}
	if out.RiskAdaptive && (!out.RiskScoring || !out.RiskMode.Enforces(risk.AdminLogin) || out.TurnstileSiteKey == "") {
		*problems = append(*problems, fmt.Errorf("按风险挑战需要启用评分、Turnstile，并使用 login 或 enforce 模式"))
	}

	out.EdgeStaticOffload = s.EdgeStaticOffload
	if out.EdgeStaticOffload && len(s.CloudflarePeers)+len(s.EdgeOnePeers) == 0 {
		*problems = append(*problems, fmt.Errorf("server.edge_static_offload 需要专用可信回源网段"))
	}
	out.CloudflarePeers = append([]string(nil), s.CloudflarePeers...)
	out.EdgeOnePeers = append([]string(nil), s.EdgeOnePeers...)
	for _, raw := range s.TrustedProxies {
		cidr := strings.TrimSpace(raw)
		if cidr == "" {
			continue
		}
		if _, err := netip.ParsePrefix(cidr); err != nil {
			*problems = append(*problems, fmt.Errorf("解析 server.trusted_proxies 失败: %q 不是合法的 CIDR（如 10.0.0.0/8、127.0.0.1/32）", raw))
			continue
		}
		out.TrustedProxies = append(out.TrustedProxies, cidr)
	}
	if s.MaxConnections < 0 {
		*problems = append(*problems, fmt.Errorf("解析 server.max_connections 失败: 不能为负数"))
	}

	caddyCfg := def.Caddy
	if s.Caddy.Enabled != nil {
		caddyCfg.Enabled = *s.Caddy.Enabled
		caddyCfg.Explicit = true
	}
	if s.Caddy.HTTPPort != nil {
		caddyCfg.HTTPPort = *s.Caddy.HTTPPort
	}
	if s.Caddy.HTTPSPort != nil {
		caddyCfg.HTTPSPort = *s.Caddy.HTTPSPort
	}
	if dir := strings.TrimSpace(s.Caddy.DataDir); dir != "" {
		caddyCfg.DataDir = dir
	}
	if email := strings.TrimSpace(s.Caddy.Email); email != "" {
		caddyCfg.Email = email
	}

	if !CaddyBuiltIn && caddyCfg.Enabled {
		*problems = append(*problems, fmt.Errorf(
			"当前为精简构建（nocaddy），不包含内嵌 Caddy，不能设置 server.caddy.enabled=true"))
	}

	isRelease := strings.EqualFold(out.Mode, "release")
	if caddyCfg.Enabled && isRelease {
		if out.SiteHTTPS != nil && !*out.SiteHTTPS {
			*problems = append(*problems, fmt.Errorf(
				"生产环境启用内嵌 Caddy 时 server.site_https 必须为 true（显式 false 与自动 HTTPS 冲突）"))
		}
		if caddyCfg.HTTPPort < 1 || caddyCfg.HTTPPort > 65535 {
			*problems = append(*problems, fmt.Errorf(
				"解析 server.caddy.http_port 失败: 端口必须在 1-65535 之间（当前 %d）", caddyCfg.HTTPPort))
		}
		if caddyCfg.HTTPSPort < 1 || caddyCfg.HTTPSPort > 65535 {
			*problems = append(*problems, fmt.Errorf(
				"解析 server.caddy.https_port 失败: 端口必须在 1-65535 之间（当前 %d）", caddyCfg.HTTPSPort))
		}
		if caddyCfg.HTTPPort == caddyCfg.HTTPSPort {
			*problems = append(*problems, fmt.Errorf(
				"解析 server.caddy 失败: http_port (%d) 与 https_port (%d) 不能相同", caddyCfg.HTTPPort, caddyCfg.HTTPSPort))
		}
	}
	out.Caddy = caddyCfg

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
