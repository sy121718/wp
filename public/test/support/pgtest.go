package support

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"go_wp/pkg/i18n"
	"go_wp/pkg/test/testenv"
	"go_wp/public/lang"
	"go_wp/public/schema"
)

const DefaultPGHost = "127.0.0.1"

const DefaultPGPort = "5432"

const DefaultPGUser = "root"

const DefaultPGPassword = "root"

const DefaultPGDatabase = "wp_test"

func pgEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func localPGEndpoint() testenv.PGEndpoint {
	return testenv.PGEndpoint{
		Host:     pgEnv("PGHOST", DefaultPGHost),
		Port:     pgEnv("PGPORT", DefaultPGPort),
		User:     pgEnv("PGUSER", DefaultPGUser),
		Password: pgEnv("PGPASSWORD", DefaultPGPassword),
		Database: pgEnv("PGDATABASE", DefaultPGDatabase),
	}
}

func NewPGTestDB(t *testing.T) (*gorm.DB, error) {
	t.Helper()
	db, err := newTestDatabase(t, localPGEndpoint(), false, false)

	FailIfRequiredPG(t, err)
	return db, err
}

func NewPGTestDBAt(t *testing.T, ep testenv.PGEndpoint) (*gorm.DB, error) {
	t.Helper()
	db, err := newTestDatabase(t, ep, false, false)
	FailIfRequiredPG(t, err)
	return db, err
}

func newTestDatabase(t *testing.T, ep testenv.PGEndpoint, useTemplate, translateError bool) (*gorm.DB, error) {
	t.Helper()
	var template string
	if useTemplate {
		name, err := ensureTemplateDB(ep)
		if err != nil {
			return nil, err
		}
		template = name
	}
	return testenv.PostgresDatabase(t, ep, template, "public,"+sharedExtSchema, translateError)
}

const sharedExtSchema = "ext_shared"

const templatePrefix = "wp_test_tpl_"

const templateLockKey int64 = 0x6770775f74657374

const templateCleanupEnv = "WP_TEST_TPL_CLEANUP"

var (
	templateMu sync.Mutex
	templateDB = map[testenv.PGEndpoint]string{}
)

func ensureTemplateDB(ep testenv.PGEndpoint) (string, error) {
	i18n.SetSeed(lang.MustLoad())
	templateMu.Lock()
	defer templateMu.Unlock()
	if name := templateDB[ep]; name != "" {
		return name, nil
	}
	admin, err := openTemplateConnection(ep, ep.Database)
	if err != nil {
		return "", fmt.Errorf("%w: %v", testenv.ErrPGUnavailable, err)
	}
	if sqlDB, err := admin.DB(); err == nil {
		defer sqlDB.Close()
	}
	name := templatePrefix + schema.Digest()[:16] + "_" + lang.Digest()[:8] + "_v2"
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	err = admin.WithContext(ctx).Connection(func(conn *gorm.DB) error {
		if err := conn.Exec("SELECT pg_advisory_lock(?)", templateLockKey).Error; err != nil {
			return err
		}
		defer conn.WithContext(context.Background()).Exec("SELECT pg_advisory_unlock(?)", templateLockKey)
		var state struct {
			Exists bool
			Ready  bool
		}
		if err := conn.Raw(`SELECT true AS exists, COALESCE(shobj_description(oid, 'pg_database') = 'gowp test template ready', false) AS ready FROM pg_database WHERE datname = ?`, name).Scan(&state).Error; err != nil {
			return err
		}
		if !state.Ready {
			if state.Exists {
				if err := conn.Exec("DROP DATABASE " + name).Error; err != nil {
					return err
				}
			}
			if err := conn.Exec("CREATE DATABASE " + name).Error; err != nil {
				return fmt.Errorf("创建模板库 %s 失败：%w", name, err)
			}
			if err := initializeTemplate(ctx, ep, name); err != nil {
				return err
			}
			if err := conn.Exec("COMMENT ON DATABASE " + name + " IS 'gowp test template ready'").Error; err != nil {
				return err
			}
		}
		if os.Getenv(templateCleanupEnv) == "1" {
			var stale []string
			conn.Raw("SELECT datname FROM pg_database WHERE left(datname, ?) = ? AND datname <> ?", len(templatePrefix), templatePrefix, name).Scan(&stale)
			for _, old := range stale {
				conn.Exec("DROP DATABASE IF EXISTS " + quoteIdent(old))
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	templateDB[ep] = name
	return name, nil
}

func openTemplateConnection(ep testenv.PGEndpoint, name string) (*gorm.DB, error) {
	dsn := testenv.AppendPostgresParams(testenv.PostgresDSN(ep.Host, ep.Port, ep.User, ep.Password, name), [2]string{"connect_timeout", "5"})
	return gorm.Open(postgres.Open(dsn), &gorm.Config{})
}

func initializeTemplate(ctx context.Context, ep testenv.PGEndpoint, name string) error {
	tpl, err := openTemplateConnection(ep, name)
	if err != nil {
		return fmt.Errorf("连接模板库失败：%w", err)
	}
	if db, err := tpl.DB(); err == nil {
		defer db.Close()
	}
	tpl = tpl.WithContext(ctx)
	if err := schema.Apply(tpl); err != nil {
		return fmt.Errorf("模板库载入 schema 失败：%w", err)
	}
	if _, err := i18n.SyncDefaults(ctx, tpl); err != nil {
		return fmt.Errorf("模板库装载词条失败：%w", err)
	}
	if err := stripSeededDefaultProject(tpl); err != nil {
		return fmt.Errorf("清理模板库默认站点失败：%w", err)
	}
	return nil
}
