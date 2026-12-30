package database

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	dbdriver "go_wp/pkg/database/driver"
	"go_wp/pkg/logger"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const (
	defaultDatabaseDriver           = "postgres"
	defaultDatabaseHost             = "127.0.0.1"
	defaultDatabasePort             = 5432
	defaultDatabaseUser             = "root"
	defaultDatabasePassword         = ""
	defaultDatabaseName             = ""
	defaultDatabaseMaxIdleConns     = 10
	defaultDatabaseMaxOpenConns     = 100
	defaultDatabaseConnMaxLifetime  = time.Hour
	defaultDatabaseConnMaxIdleTime  = 10 * time.Minute
	defaultDatabaseStatementTimeout = 30 * time.Second
)

type Config struct {
	Driver                 string `yaml:"driver"`
	Host                   string `yaml:"host"`
	Port                   int    `yaml:"port"`
	User                   string `yaml:"user"`
	Password               string `yaml:"password"`
	DBName                 string `yaml:"dbname"`
	SSLMode                string `yaml:"sslmode"`
	RunMigrations          *bool  `yaml:"run_migrations"`
	MaxIdleConns           int    `yaml:"max_idle_conns"`
	MaxOpenConns           int    `yaml:"max_open_conns"`
	ConnMaxLifetime        string `yaml:"conn_max_lifetime"`
	ConnMaxIdleTime        string `yaml:"conn_max_idle_time"`
	StatementTimeout       string `yaml:"statement_timeout"`
	LogLevel               string `yaml:"log_level"`
	PrepareStmt            bool   `yaml:"prepare_stmt"`
	SkipDefaultTransaction bool   `yaml:"skip_default_transaction"`
	SlowThreshold          string `yaml:"slow_threshold"`

	RequireRLSRole bool `yaml:"require_rls_role"`
	// AllowRLSBypassInRelease 显式声明本进程在 server.mode=release 下使用管理连接
	// （迁移 / 运维通道），允许未开启 require_rls_role 启动；默认 false 即拒绝启动。
	AllowRLSBypassInRelease bool           `yaml:"allow_rls_bypass_in_release"`
	Resolver                ResolverConfig `yaml:"resolver"`

	// 运行上下文字段（由装配层注入，不直接从 database 段反序列化）
	ServerMode string `yaml:"-"`
	CaptureSQL bool   `yaml:"-"`
}

type ResolverConfig struct {
	Enabled  bool     `yaml:"enabled"`
	Policy   string   `yaml:"policy"`
	Sources  []string `yaml:"sources"`
	Replicas []string `yaml:"replicas"`
}

type runtimeOptions struct {
	prepareStmt            bool
	skipDefaultTransaction bool
	slowThreshold          time.Duration
}

var (
	dbPtr atomic.Pointer[gorm.DB]
	mu    sync.Mutex
)

func GetDB() (*gorm.DB, error) {
	cur := dbPtr.Load()
	if cur == nil {
		return nil, fmt.Errorf("数据库未初始化，请先调用 database.Init()")
	}
	return cur, nil
}

func Init(cfg Config) error {
	if dbPtr.Load() != nil {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()

	if dbPtr.Load() != nil {
		return nil
	}
	strict := strings.EqualFold(strings.TrimSpace(cfg.ServerMode), "release")
	if err := ValidateConfig(cfg, strict); err != nil {
		return err
	}
	if strict && cfg.AllowRLSBypassInRelease && !cfg.RequireRLSRole {
		logger.Scene("init").With("user", cfg.User).
			Warn("server.mode=release 下已显式放行管理连接（database.allow_rls_bypass_in_release=true，require_rls_role=false）：" +
				"连接角色可绕过 RLS，工程隔离不生效；仅限迁移 / 运维通道")
	}

	instance, err := initDB(cfg)
	if err != nil {
		return fmt.Errorf("数据库初始化失败: %w", err)
	}

	if err := CheckRLSIdentity(context.Background(), instance, cfg.RequireRLSRole); err != nil {
		if sqlDB, dbErr := instance.DB(); dbErr == nil {
			_ = sqlDB.Close()
		}
		return err
	}

	dbPtr.Store(instance)
	return nil
}

func IsInited() bool {
	return dbPtr.Load() != nil
}

func Ready() error {
	instance, err := GetDB()
	if err != nil {
		return err
	}

	sqlDB, err := instance.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接失败: %w", err)
	}
	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("数据库连接不可用: %w", err)
	}
	return nil
}

func getDefaultConfig() Config {
	return Config{
		Driver:                 defaultDatabaseDriver,
		Host:                   defaultDatabaseHost,
		Port:                   defaultDatabasePort,
		User:                   defaultDatabaseUser,
		Password:               defaultDatabasePassword,
		DBName:                 defaultDatabaseName,
		MaxIdleConns:           defaultDatabaseMaxIdleConns,
		MaxOpenConns:           defaultDatabaseMaxOpenConns,
		LogLevel:               "",
		PrepareStmt:            false,
		SkipDefaultTransaction: false,
		SlowThreshold:          "",
		RequireRLSRole:         false,
		Resolver: ResolverConfig{
			Enabled:  false,
			Policy:   "",
			Sources:  []string{},
			Replicas: []string{},
		},
	}
}

func resolveLogLevel(serverMode string, dbLogLevel string) gormlogger.LogLevel {
	switch strings.ToLower(dbLogLevel) {
	case "silent":
		return gormlogger.Silent
	case "error":
		return gormlogger.Error
	case "warn", "warning":
		return gormlogger.Warn
	case "info":
		return gormlogger.Info
	}

	switch strings.ToLower(serverMode) {
	case "release":
		return gormlogger.Warn
	case "test":
		return gormlogger.Error
	default:
		return gormlogger.Info
	}
}

func toDriverConfig(cfg Config, statementTimeout time.Duration) dbdriver.Config {
	return dbdriver.Config{
		Driver:           cfg.Driver,
		Host:             cfg.Host,
		Port:             cfg.Port,
		User:             cfg.User,
		Password:         cfg.Password,
		DBName:           cfg.DBName,
		SSLMode:          cfg.SSLMode,
		MaxIdleConns:     cfg.MaxIdleConns,
		MaxOpenConns:     cfg.MaxOpenConns,
		StatementTimeout: statementTimeout,
	}
}

func buildDialector(cfg Config, statementTimeout time.Duration) (gorm.Dialector, error) {
	driverCfg := dbdriver.NormalizeConfig(toDriverConfig(cfg, statementTimeout))
	switch driverCfg.Driver {
	case "mysql":
		return dbdriver.OpenMySQL(driverCfg), nil
	case "postgres", "postgresql":
		return dbdriver.OpenPostgres(driverCfg), nil
	default:
		return nil, fmt.Errorf("不支持的数据库驱动: %s", driverCfg.Driver)
	}
}

func mergeDefaultConfig(in Config) Config {
	def := getDefaultConfig()
	if strings.TrimSpace(in.Driver) == "" {
		in.Driver = def.Driver
	}
	if strings.TrimSpace(in.Host) == "" {
		in.Host = def.Host
	}
	if in.Port == 0 {
		in.Port = def.Port
	}
	if strings.TrimSpace(in.User) == "" {
		in.User = def.User
	}
	if in.MaxIdleConns == 0 {
		in.MaxIdleConns = def.MaxIdleConns
	}
	if in.MaxOpenConns == 0 {
		in.MaxOpenConns = def.MaxOpenConns
	}
	return in
}

func initDB(in Config) (*gorm.DB, error) {
	cfg := mergeDefaultConfig(in)
	if cfg.Resolver.Enabled {
		return nil, fmt.Errorf("database.resolver.enabled 尚未接入运行时，当前阶段不支持启用读写分离")
	}

	connMaxLifetime, err := parseDatabaseDuration("conn_max_lifetime", cfg.ConnMaxLifetime, defaultDatabaseConnMaxLifetime)
	if err != nil {
		return nil, err
	}
	connMaxIdleTime, err := parseDatabaseDuration("conn_max_idle_time", cfg.ConnMaxIdleTime, defaultDatabaseConnMaxIdleTime)
	if err != nil {
		return nil, err
	}
	statementTimeout, err := parseDatabaseDuration("statement_timeout", cfg.StatementTimeout, defaultDatabaseStatementTimeout)
	if err != nil {
		return nil, err
	}

	driverCfg := dbdriver.NormalizeConfig(toDriverConfig(cfg, statementTimeout))
	cfg.Driver = driverCfg.Driver
	cfg.Host = driverCfg.Host
	cfg.Port = driverCfg.Port
	cfg.User = driverCfg.User
	cfg.Password = driverCfg.Password
	cfg.DBName = driverCfg.DBName
	cfg.MaxIdleConns = driverCfg.MaxIdleConns
	cfg.MaxOpenConns = driverCfg.MaxOpenConns

	dialector, err := buildDialector(cfg, statementTimeout)
	if err != nil {
		return nil, err
	}

	runtimeCfg, err := parseRuntimeOptions(cfg)
	if err != nil {
		return nil, err
	}

	sqlScene := ""
	if cfg.CaptureSQL {
		sqlScene = "sql"
	}

	isRelease := strings.EqualFold(cfg.ServerMode, "release") || strings.EqualFold(cfg.ServerMode, "prod") || strings.EqualFold(cfg.ServerMode, "production")
	gormBaseLogger := gormlogger.New(log.New(os.Stdout, "\r\n", log.LstdFlags), gormlogger.Config{
		SlowThreshold:             runtimeCfg.slowThreshold,
		LogLevel:                  resolveLogLevel(cfg.ServerMode, cfg.LogLevel),
		IgnoreRecordNotFoundError: isRelease,
	})
	gormDB, err := gorm.Open(dialector, &gorm.Config{
		Logger: newSceneGormLogger(gormBaseLogger, sqlScene, runtimeCfg.slowThreshold),

		// 连接池参数设置完毕后统一探活，避免 GORM 先发一次 Ping。
		DisableAutomaticPing:   true,
		TranslateError:         true,
		PrepareStmt:            runtimeCfg.prepareStmt,
		SkipDefaultTransaction: runtimeCfg.skipDefaultTransaction,
	})
	if err != nil {
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return nil, fmt.Errorf("获取数据库连接失败: %w", err)
	}

	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	sqlDB.SetConnMaxLifetime(connMaxLifetime)
	sqlDB.SetConnMaxIdleTime(connMaxIdleTime)

	if err := sqlDB.Ping(); err != nil {
		if closeErr := sqlDB.Close(); closeErr != nil {
			return nil, fmt.Errorf("数据库连接测试失败: %w，关闭连接池失败: %w", err, closeErr)
		}
		return nil, fmt.Errorf("数据库连接测试失败: %w", err)
	}

	logger.Scene("init").With("driver", strings.ToLower(cfg.Driver)).Info("数据库初始化成功")
	return gormDB, nil
}

func parseDatabaseDuration(field, raw string, fallback time.Duration) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	duration, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("解析 database.%s 失败: %w", field, err)
	}
	if duration <= 0 {
		return 0, fmt.Errorf("解析 database.%s 失败: 值必须大于 0", field)
	}
	return duration, nil
}

func parseRuntimeOptions(cfg Config) (runtimeOptions, error) {
	options := runtimeOptions{
		prepareStmt:            cfg.PrepareStmt,
		skipDefaultTransaction: cfg.SkipDefaultTransaction,
		slowThreshold:          defaultSQLSlowThreshold,
	}

	rawThreshold := strings.TrimSpace(cfg.SlowThreshold)
	if rawThreshold != "" {
		duration, err := time.ParseDuration(rawThreshold)
		if err != nil {
			return runtimeOptions{}, fmt.Errorf("解析 database.slow_threshold 失败: %w", err)
		}
		if duration <= 0 {
			return runtimeOptions{}, fmt.Errorf("解析 database.slow_threshold 失败: 值必须大于 0")
		}
		options.slowThreshold = duration
	}
	return options, nil
}

func ValidateConfig(in Config, strict bool) error {
	cfg := mergeDefaultConfig(in)

	if !strict {
		return nil
	}

	if cfg.DBName == "" {
		return fmt.Errorf("database.dbname 不能为空")
	}
	if cfg.DBName == defaultDatabaseName {
		return fmt.Errorf("database.dbname 不能使用默认值")
	}
	if cfg.Password == "" {
		return fmt.Errorf("database.password 不能为空")
	}
	if !cfg.RequireRLSRole && !cfg.AllowRLSBypassInRelease {
		return fmt.Errorf("生产环境（server.mode=release）要求 database.require_rls_role=true：连接角色必须不可绕过 RLS，否则工程隔离不生效；" +
			"若本次是运维 / 迁移管理连接，请显式设置 database.allow_rls_bypass_in_release=true（并保持 require_rls_role=false），启动期会写 WARN 记录风险")
	}
	return nil
}

func Close() error {
	mu.Lock()
	defer mu.Unlock()

	cur := dbPtr.Swap(nil)
	if cur == nil {
		return nil
	}

	sqlDB, err := cur.DB()
	if err != nil {
		return fmt.Errorf("获取数据库连接失败: %w", err)
	}

	return sqlDB.Close()
}
