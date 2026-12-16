// Package testenv 提供真实测试依赖的探测与隔离资源管理。
package testenv

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	driver "go_wp/pkg/database/driver"
)

// PostgresDSN 构造测试数据库的连接串。
func PostgresDSN(host, port, user, password, dbname string) string {
	dsn := driver.PostgresDSN(driver.Config{
		Host: host, Port: mustAtoi(port), User: user, Password: password, DBName: dbname,
	})

	return AppendPostgresParams(dsn, [2]string{"synchronous_commit", "off"})
}

// AppendPostgresParams 保留端点身份并追加连接参数。
func AppendPostgresParams(dsn string, params ...[2]string) string {
	isURL := strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
	for _, kv := range params {
		if isURL {
			separator := "?"
			if strings.Contains(dsn, "?") {
				separator = "&"
			}

			dsn += separator + kv[0] + "=" + strings.ReplaceAll(url.QueryEscape(kv[1]), "+", "%20")
			continue
		}

		value := kv[1]
		if strings.ContainsAny(value, " '\\") {
			value = "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value) + "'"
		}
		dsn += " " + kv[0] + "=" + value
	}
	return dsn
}

func mustAtoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		panic(fmt.Sprintf("测试库端口不是数字: %q", s))
	}
	return n
}

// PGEndpoint 指向测试使用的 PostgreSQL 管理库。
type PGEndpoint struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
}

// ErrPGUnavailable 表示管理库未能建立连接。
var ErrPGUnavailable = errors.New("本地 PostgreSQL 不可用")

// ProbePostgres 检查测试端点是否能连接。
func ProbePostgres(ep PGEndpoint) error {
	db, err := openPostgres(ep)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

func openPostgres(ep PGEndpoint) (*gorm.DB, error) {
	dsn := AppendPostgresParams(PostgresDSN(ep.Host, ep.Port, ep.User, ep.Password, ep.Database), [2]string{"connect_timeout", "5"})
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPGUnavailable, err)
	}
	return db, nil
}

// ProbeRedis 检查真实 Redis 端点并关闭探测连接。
func ProbeRedis(addr string) error {
	client := redis.NewClient(&redis.Options{Addr: addr, DialTimeout: 3 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second})
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return client.Ping(ctx).Err()
}

var databaseName = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// PostgresDatabase 为测试创建空库或克隆指定模板，并注册关闭与删除动作。
func PostgresDatabase(t testing.TB, ep PGEndpoint, template, searchPath string, translateError bool) (*gorm.DB, error) {
	t.Helper()
	if template != "" && !databaseName.MatchString(template) {
		return nil, fmt.Errorf("无效的测试模板库名：%q", template)
	}
	admin, err := openPostgres(ep)
	if err != nil {
		return nil, err
	}
	adminSQL, err := admin.DB()
	if err != nil {
		return nil, err
	}
	name := "t_" + strings.ToLower(rand.Text())
	create := "CREATE DATABASE " + name
	if template != "" {
		create += " TEMPLATE " + template
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	if err := admin.WithContext(ctx).Exec(create).Error; err != nil {
		adminSQL.Close()
		return nil, fmt.Errorf("创建测试库失败：%w", err)
	}
	t.Cleanup(func() {
		defer adminSQL.Close()
		// 全量测试并发创建/删除临时库时，PostgreSQL 的 DROP DATABASE 可能因为
		// 模板克隆 I/O 与元数据锁竞争超过 10 秒；给足够时间并在失败前终止残留会话后重试。
		var lastErr error
		for attempt := 0; attempt < 3; attempt++ {
			dctx, dcancel := context.WithTimeout(context.Background(), 30*time.Second)
			lastErr = admin.WithContext(dctx).Exec("DROP DATABASE " + name).Error
			dcancel()
			if lastErr == nil {
				return
			}
			kctx, kcancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = admin.WithContext(kctx).Exec(
				"SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = ? AND pid <> pg_backend_pid()", name).Error
			kcancel()
			time.Sleep(time.Duration(attempt+1) * 200 * time.Millisecond)
		}
		t.Errorf("清理测试库 %s 失败：%v", name, lastErr)
	})
	dsn := AppendPostgresParams(PostgresDSN(ep.Host, ep.Port, ep.User, ep.Password, name), [2]string{"search_path", searchPath}, [2]string{"connect_timeout", "5"})
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: translateError})
	if err != nil {
		return nil, fmt.Errorf("打开测试库失败：%w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("关闭测试库 %s 失败：%v", name, err)
		}
	})
	return db, nil
}
