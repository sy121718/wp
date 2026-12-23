package webhookservice

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"go_wp/config"
	webhookmodel "go_wp/internal/module/webhook/model"
	"go_wp/pkg/queue"
	queueprovider "go_wp/pkg/queue/provider"
	"go_wp/public/schema"
)

func buildWebhookTestDSN(host, port, user, pass, dbname string) string {
	parts := []string{"host=" + host, "port=" + port, "user=" + user, "dbname=" + dbname, "sslmode=disable"}
	if pass != "" {
		parts = append(parts, "password="+pass)
	}
	return strings.Join(parts, " ")
}

func openIsolatedWebhookDB(t *testing.T) *gorm.DB {
	t.Helper()
	raw, err := os.ReadFile("../../../../config.yaml")
	if err != nil {
		t.Skipf("读取 config.yaml 失败，跳过隔离 PG 测试: %v", err)
	}
	cfg, err := config.LoadBytes(raw)
	if err != nil {
		t.Fatalf("解析 config.yaml 失败: %v", err)
	}
	host := cfg.Database.Host
	if v := strings.TrimSpace(os.Getenv("GOWP_DATABASE_HOST")); v != "" {
		host = v
	}
	port := fmt.Sprintf("%d", cfg.Database.Port)
	if v := strings.TrimSpace(os.Getenv("GOWP_DATABASE_PORT")); v != "" {
		port = v
	}
	user := cfg.Database.User
	if v := strings.TrimSpace(os.Getenv("GOWP_DATABASE_USER")); v != "" {
		user = v
	}
	pass := cfg.Database.Password
	if v, ok := os.LookupEnv("GOWP_DATABASE_PASSWORD"); ok {
		pass = v
	}
	adminDSN := buildWebhookTestDSN(host, port, user, pass, "postgres")
	admin, err := gorm.Open(postgres.Open(adminDSN), &gorm.Config{})
	if err != nil {
		t.Skipf("本地 PostgreSQL 不可用，跳过测试: %v", err)
	}
	adminSQL, _ := admin.DB()
	t.Cleanup(func() { _ = adminSQL.Close() })

	var b [4]byte
	_, _ = rand.Read(b[:])
	dbName := "fw015_webhook_" + hex.EncodeToString(b[:])
	if err := admin.Exec(fmt.Sprintf(`CREATE DATABASE "%s"`, dbName)).Error; err != nil {
		t.Fatalf("建临时库失败: %v", err)
	}
	t.Cleanup(func() {
		_ = admin.Exec(fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, dbName)).Error
	})
	dsn := buildWebhookTestDSN(host, port, user, pass, dbName)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("连接临时库失败: %v", err)
	}
	dbSQL, _ := db.DB()
	t.Cleanup(func() { _ = dbSQL.Close() })

	if err := db.Exec("CREATE SCHEMA IF NOT EXISTS ext_shared").Error; err != nil {
		t.Fatalf("创建 ext_shared 失败: %v", err)
	}
	if err := schema.Apply(db); err != nil {
		t.Fatalf("载入 schema 失败: %v", err)
	}
	return db
}

type failingTxProvider struct {
	queueprovider.Provider
	failOn int
	calls  int
}

func (f *failingTxProvider) IsInited() bool { return true }

func (f *failingTxProvider) EnqueueTx(_ context.Context, _ *gorm.DB, _ string, _ any, _ ...queue.Option) error {
	f.calls++
	if f.calls == f.failOn {
		return errors.New("模拟事务入队失败")
	}
	return nil
}

func seedTwoEndpoints(t *testing.T, db *gorm.DB, eventType string) {
	t.Helper()
	now := time.Now().UTC()
	for i := 1; i <= 2; i++ {
		ep := &webhookmodel.WebhookEndpointEntity{
			EventType:    eventType,
			TargetURL:    fmt.Sprintf("https://example.com/hook-%d", i),
			SecretCipher: "cipher-stub",
			Status:       1,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if err := db.Create(ep).Error; err != nil {
			t.Fatalf("写入端点失败: %v", err)
		}
	}
}

func TestDispatchEvent_AtomicWithPostgresQueue(t *testing.T) {
	db := openIsolatedWebhookDB(t)
	seedTwoEndpoints(t, db, "order.paid")

	pgQ := queue.NewPostgresProvider(db)
	if err := pgQ.Init(queue.Config{Enabled: true, Provider: "postgres", RunWorker: false}); err != nil {
		t.Fatalf("初始化 PG 队列失败: %v", err)
	}
	restore := queue.UseProvider(pgQ)
	t.Cleanup(restore)

	svc := NewService(db, "test-secret")
	n, err := svc.DispatchEvent(context.Background(), "order.paid", map[string]any{"order_id": 42})
	if err != nil {
		t.Fatalf("DispatchEvent 失败: %v", err)
	}
	if n != 2 {
		t.Fatalf("期望原子投递 2 条，实际 %d", n)
	}

	var deliveries, jobs int64
	db.Raw("SELECT count(*) FROM webhook_deliveries").Scan(&deliveries)
	db.Raw("SELECT count(*) FROM sys_jobs WHERE kind = ?", TaskWebhookDeliver).Scan(&jobs)
	if deliveries != 2 || jobs != 2 {
		t.Fatalf("期望 deliveries=2 且 sys_jobs=2，实际 deliveries=%d jobs=%d", deliveries, jobs)
	}
}

func TestDispatchEvent_RollsBackWhenTxEnqueueFails(t *testing.T) {
	db := openIsolatedWebhookDB(t)
	seedTwoEndpoints(t, db, "order.refund")

	baseMem := queueprovider.NewMemoryProvider()
	restore := queue.UseProvider(&failingTxProvider{Provider: baseMem, failOn: 2})
	t.Cleanup(restore)

	svc := NewService(db, "test-secret")
	n, err := svc.DispatchEvent(context.Background(), "order.refund", map[string]any{"order_id": 7})
	if err == nil || !strings.Contains(err.Error(), "模拟事务入队失败") {
		t.Fatalf("期望事务入队失败错误，实际 n=%d err=%v", n, err)
	}
	if n != 0 {
		t.Fatalf("事务回滚时应返回 n=0，实际 %d", n)
	}
	var deliveries int64
	db.Raw("SELECT count(*) FROM webhook_deliveries").Scan(&deliveries)
	if deliveries != 0 {
		t.Fatalf("事务入队失败必须回滚投递记录，实际残留 %d 行", deliveries)
	}
}

func TestDispatchEvent_MemoryQueueFallbackEnqueuesAll(t *testing.T) {
	db := openIsolatedWebhookDB(t)
	seedTwoEndpoints(t, db, "order.shipped")

	mem := queue.UseMemory(t)
	svc := NewService(db, "test-secret")
	n, err := svc.DispatchEvent(context.Background(), "order.shipped", map[string]any{"order_id": 9})
	if err != nil {
		t.Fatalf("Memory 队列回退应成功，实际: %v", err)
	}
	if n != 2 {
		t.Fatalf("期望回退入队 2 条，实际 %d", n)
	}
	if got := len(mem.Records()); got != 2 {
		t.Fatalf("期望内存队列收到 2 条任务，实际 %d", got)
	}
}

func TestDeliveryLongFailureSettlesAfterThreeAttempts(t *testing.T) {
	db := openIsolatedWebhookDB(t)
	svc := NewService(db, "test-secret")
	cipher, err := svc.encryptSecret("test-delivery")
	if err != nil {
		t.Fatal(err)
	}
	ep := &webhookmodel.WebhookEndpointEntity{EventType: "test.event", TargetURL: "https://example.org/mock", SecretCipher: cipher}
	if err = db.Create(ep).Error; err != nil {
		t.Fatal(err)
	}
	d := &webhookmodel.WebhookDeliveryEntity{EndpointID: ep.ID, EventType: ep.EventType, Payload: "{}"}
	if err = db.Create(d).Error; err != nil {
		t.Fatal(err)
	}
	orig := validateURL
	t.Cleanup(func() { validateURL = orig })
	validateURL = func(string) error { return errors.New("测试\x00" + strings.Repeat("长", 1500)) }
	for i, status := range []string{"pending", "pending", "failed"} {
		if err = svc.DeliverDelivery(context.Background(), d.ID); err == nil {
			t.Fatal("预期投递失败")
		}
		row, err := svc.m.GetDelivery(context.Background(), d.ID)
		if err != nil || row.Status != status || row.Attempts != i+1 || len([]rune(row.LastError)) != 1024 {
			t.Fatalf("尝试 %d: %+v %v", i+1, row, err)
		}
	}
	if err = svc.DeliverDelivery(context.Background(), d.ID); err != nil {
		t.Fatal(err)
	}
}
