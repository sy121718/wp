package routers_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	aicontract "go_wp/internal/module/ai/contract"
	knowledgedto "go_wp/internal/module/knowledge/dto"
	knowledgemodel "go_wp/internal/module/knowledge/model"
	knowledgeservice "go_wp/internal/module/knowledge/service"
	maildto "go_wp/internal/module/mail/dto"
	mailservice "go_wp/internal/module/mail/service"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/facing"
	"go_wp/pkg/mailer"
	mailprovider "go_wp/pkg/mailer/provider"
	"go_wp/pkg/queue"
	queueprovider "go_wp/pkg/queue/provider"
	"go_wp/pkg/rls"
	"go_wp/public/test/support"
)

type controllableEmbeddingAI struct {
	mu      sync.Mutex
	calls   int
	onEmbed func(ctx context.Context, callNo int, inputs []string) (*aicontract.EmbeddingResult, error)
}

func (f *controllableEmbeddingAI) Embed(ctx context.Context, req *aicontract.EmbeddingReq) (*aicontract.EmbeddingResult, error) {
	f.mu.Lock()
	f.calls++
	n := f.calls
	fn := f.onEmbed
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, n, req.Input)
	}
	vecs := make([][]float64, len(req.Input))
	for i := range req.Input {
		v := make([]float64, 1536)
		v[0] = 1
		vecs[i] = v
	}
	return &aicontract.EmbeddingResult{Vectors: vecs}, nil
}

func (f *controllableEmbeddingAI) ListProviders(context.Context) ([]aicontract.Provider, error) {
	return nil, nil
}

type noopMailRenderer struct{}

func (noopMailRenderer) TrackingPixel(string) (string, error) { return "", nil }
func (noopMailRenderer) BodyEndIndex(string) int              { return -1 }
func (noopMailRenderer) Unsubscribe(string, maildto.TemplateUnsubscribeView) (string, error) {
	return "", nil
}
func (noopMailRenderer) ProductCard(maildto.TemplateProductCardView) (string, error) { return "", nil }
func (noopMailRenderer) TemplateDocument(maildto.TemplateDocumentView) (string, error) {
	return "", nil
}
func (noopMailRenderer) TemplateBlock(maildto.TemplateBlockView) (string, error) { return "", nil }
func (noopMailRenderer) TemplateNodeInner(maildto.TemplateNodeInnerView) (string, error) {
	return "", nil
}
func (noopMailRenderer) TestMessage(_, part string) (string, error) {
	switch part {
	case "subject":
		return "SMTP Policy Test", nil
	case "text":
		return "hello from test", nil
	default:
		return "<p>hello</p>", nil
	}
}

func seedKBProjectSpaceAndChunk(t *testing.T, db *gorm.DB) (projID, spaceID string) {
	t.Helper()
	projID = uuid.NewString()
	spaceID = uuid.NewString()
	docID := uuid.NewString()
	verID := uuid.NewString()
	chunkID := uuid.NewString()
	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time)
		VALUES (?, 'KB Test', '{}'::jsonb, now(), now())`, projID).Error; err != nil {
		t.Fatalf("seed project: %v", err)
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := rls.ScopeTx(tx, projID); err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO kb_embedding_spaces
			(id, project_id, space_key, name, provider_id, provider_key, model, dimensions, distance, normalization, status, last_error, create_time, update_time)
			VALUES (?, ?, 'main', 'Main', 1, 'fake', 'mock', 1536, 'cosine', 'l2', 'inactive', '', now(), now())`, spaceID, projID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO kb_documents
			(id, project_id, doc_key, title, create_time, update_time)
			VALUES (?, ?, 'doc-1', 'Doc 1', now(), now())`, docID, projID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO kb_document_versions
			(id, project_id, document_id, version_no, content, content_sha256, is_current, create_time)
			VALUES (?, ?, ?, 1, 'hello knowledge base', 'h1', true, now())`, verID, projID, docID).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO kb_chunks
			(id, project_id, document_id, document_version_id, chunk_no, content, start_offset, end_offset, create_time)
			VALUES (?, ?, ?, ?, 0, 'hello knowledge base', 0, 20, now())`, chunkID, projID, docID, verID).Error
	}); err != nil {
		t.Fatalf("seed kb fixture: %v", err)
	}
	return projID, spaceID
}

func TestOPS002DurableQueueBuildLifecycle(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	var vecCount int64
	_ = db.Table("pg_extension").Where("extname = 'vector'").Count(&vecCount).Error
	if vecCount == 0 {
		t.Fatal("pgvector extension required for OPS-002 acceptance test")
	}

	projA, spaceA := seedKBProjectSpaceAndChunk(t, db)
	projB := uuid.NewString()
	if err := db.Exec(`INSERT INTO projects (id, name, settings, create_time, update_time)
		VALUES (?, 'Other Project', '{}'::jsonb, now(), now())`, projB).Error; err != nil {
		t.Fatalf("seed project B: %v", err)
	}

	pgQueue := queue.NewPostgresProvider(db,
		queueprovider.WithPostgresWorkerID("worker-1"),
		queueprovider.WithPostgresPollInterval(25*time.Millisecond),
		queueprovider.WithPostgresLease(250*time.Millisecond, 60*time.Millisecond),
		queueprovider.WithPostgresBackoff(40*time.Millisecond, 100*time.Millisecond),
	)
	if err := pgQueue.Init(queue.Config{Provider: "postgres"}); err != nil {
		t.Fatalf("init pgQueue: %v", err)
	}
	restore := queue.UseProvider(pgQueue)
	defer restore()

	ai := &controllableEmbeddingAI{}
	projSvc := projectservice.NewService(db)
	kbSvc := knowledgeservice.New(db, projSvc)
	kbSvc.Link(knowledgeservice.KnowledgeLinkDeps{AI: ai})
	kbSvc.RegisterTaskHandlers()

	// 0. 队列前置条件：未启用或默认 asynq（非事务队列）必须给出明确 503 拒绝
	for _, tc := range []struct {
		name  string
		setup func() func()
	}{
		{
			name: "uninited_default_asynq",
			setup: func() func() {
				return queue.UseProvider(queueprovider.NewAsynqProvider())
			},
		},
		{
			name: "memory_non_tx",
			setup: func() func() {
				m := queueprovider.NewMemoryProvider()
				_ = m.Init(queue.Config{Provider: "memory"})
				return queue.UseProvider(m)
			},
		},
		{
			name: "postgres_not_inited",
			setup: func() func() {
				return queue.UseProvider(queue.NewPostgresProvider(db))
			},
		},
	} {
		undo := tc.setup()
		_, qerr := kbSvc.EnqueueBuildSpace(ctx, projA, spaceA)
		undo()
		if qerr == nil {
			t.Fatalf("前置条件 %s 必须拒绝入队", tc.name)
		}
		if st, ok := facing.StatusOf(qerr); !ok || st != http.StatusServiceUnavailable {
			t.Fatalf("前置条件 %s 期望 503，实际 ok=%v status=%d err=%v", tc.name, ok, st, qerr)
		}
		if !strings.Contains(qerr.Error(), "queue.provider=postgres") || !strings.Contains(qerr.Error(), "queue.run_worker=true") {
			t.Fatalf("前置条件 %s 错误信息应包含配置指引，实际：%v", tc.name, qerr)
		}
	}

	// 1. 跨工程隔离：B 工程无法入队或查询 A 工程空间状态
	if _, err := kbSvc.BuildSpaceStatus(ctx, projB, spaceA); err == nil {
		t.Fatal("跨工程查询 BuildSpaceStatus 必须失败")
	}
	if _, err := kbSvc.EnqueueBuildSpace(ctx, projB, spaceA); err == nil {
		t.Fatal("跨工程 EnqueueBuildSpace 必须失败")
	}

	// 2. 入队 + 幂等重复触发（只产生 1 条活动 sys_jobs 行）
	j1, err := kbSvc.EnqueueBuildSpace(ctx, projA, spaceA)
	if err != nil {
		t.Fatalf("EnqueueBuildSpace 1: %v", err)
	}
	j2, err := kbSvc.EnqueueBuildSpace(ctx, projA, spaceA)
	if err != nil {
		t.Fatalf("EnqueueBuildSpace 2: %v", err)
	}
	if j1.JobID == 0 || j1.JobID != j2.JobID || j1.JobState != queue.JobStateAvailable {
		t.Fatalf("重复触发必须幂等返回同一 available 作业：j1=%+v j2=%+v", j1, j2)
	}
	var activeJobs int64
	if err := db.Table("public.sys_jobs").
		Where("kind = ? AND state IN ('available','running','retryable')", knowledgeservice.TaskKnowledgeBuildSpace).
		Count(&activeJobs).Error; err != nil {
		t.Fatal(err)
	}
	if activeJobs != 1 {
		t.Fatalf("期望仅 1 条活动构建作业，实际 %d", activeJobs)
	}

	// 3. 模拟旧 worker 在任务执行中崩溃退出（running + 过期租约），再起新 worker 恢复并完成
	expiredAt := time.Now().UTC().Add(-time.Minute)
	if err := db.Exec(`UPDATE public.sys_jobs SET state = 'running', lease_owner = 'crashed-worker', lease_epoch = 1, lease_until = ? WHERE id = ?`,
		expiredAt, j1.JobID).Error; err != nil {
		t.Fatal(err)
	}
	worker2 := queue.NewPostgresProvider(db,
		queueprovider.WithPostgresWorkerID("worker-2"),
		queueprovider.WithPostgresPollInterval(25*time.Millisecond),
		queueprovider.WithPostgresLease(2*time.Second, 200*time.Millisecond),
		queueprovider.WithPostgresBackoff(40*time.Millisecond, 100*time.Millisecond),
	)
	restore2 := queue.UseProvider(worker2)
	defer restore2()
	if err := worker2.Start(); err != nil {
		t.Fatalf("start worker2: %v", err)
	}
	defer func() { _ = worker2.Shutdown() }()

	deadline := time.Now().Add(5 * time.Second)
	var status *knowledgedto.BuildSpaceJobResp
	for time.Now().Before(deadline) {
		status, err = kbSvc.BuildSpaceStatus(ctx, projA, spaceA)
		if err != nil {
			t.Fatalf("BuildSpaceStatus: %v", err)
		}
		if status.JobState == queue.JobStateCompleted && status.SpaceStatus == "active" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if status == nil || status.JobState != queue.JobStateCompleted || status.SpaceStatus != "active" {
		t.Fatalf("新 worker 应回收过期租约并完成构建，实际 status=%+v", status)
	}
	kbModel := knowledgemodel.New(db)
	embCnt, err := kbModel.CountEmbeddings(ctx, projA, spaceA)
	if err != nil || embCnt != 1 {
		t.Fatalf("期望 1 条向量已落库，实际 %d err=%v", embCnt, err)
	}

	// 4. 围栏保护：旧构建持有的 claimTime 被新构建取代后，旧构建不得覆写向量或状态
	claimedA, claimTimeA, err := kbModel.TryClaimSpaceBuilding(ctx, projA, spaceA, time.Now().UTC().Add(-time.Minute))
	if err != nil || !claimedA {
		t.Fatalf("claim A 失败：claimed=%v err=%v", claimedA, err)
	}
	// 模拟新构建在旧构建过期后重新抢占
	time.Sleep(2 * time.Millisecond)
	claimedB, claimTimeB, err := kbModel.TryClaimSpaceBuilding(ctx, projA, spaceA, time.Now().UTC().Add(time.Minute))
	if err != nil || !claimedB || claimTimeB.Equal(claimTimeA) {
		t.Fatalf("claim B 失败：claimed=%v tA=%v tB=%v err=%v", claimedB, claimTimeA, claimTimeB, err)
	}
	if err := kbModel.ReplaceEmbeddingsIfClaimed(ctx, projA, spaceA, claimTimeA, nil); !errors.Is(err, knowledgeservice.ErrBuildSuperseded) {
		t.Fatalf("过期构建必须被围栏拒绝（ErrBuildSuperseded），实际 %v", err)
	}
	updated, err := kbModel.MarkSpaceStatusIfClaimed(ctx, projA, spaceA, claimTimeA, "inactive", "stale_worker")
	if err != nil || updated {
		t.Fatalf("过期构建不得改写新构建状态：updated=%v err=%v", updated, err)
	}
	embCntAfter, err := kbModel.CountEmbeddings(ctx, projA, spaceA)
	if err != nil || embCntAfter != 1 {
		t.Fatalf("被拒旧构建不得清空已有向量，实际 %d err=%v", embCntAfter, err)
	}

	// 5. 失败保留既有向量并进入确定终态（inactive + embedding_failed）
	ai.mu.Lock()
	ai.onEmbed = func(context.Context, int, []string) (*aicontract.EmbeddingResult, error) {
		return nil, errors.New("upstream embedding 503")
	}
	ai.mu.Unlock()
	// 释放 claimB 后再跑一次失败构建
	_, _ = kbModel.MarkSpaceStatusIfClaimed(ctx, projA, spaceA, claimTimeB, "active", "")
	if err := kbSvc.BuildSpace(ctx, projA, spaceA); err == nil {
		t.Fatal("上游 Embed 失败应返回错误")
	}
	afterFail, err := kbSvc.BuildSpaceStatus(ctx, projA, spaceA)
	if err != nil || afterFail.SpaceStatus != "inactive" || afterFail.LastError != "embedding_failed" {
		t.Fatalf("失败后应落确定终态 inactive/embedding_failed，实际 %+v err=%v", afterFail, err)
	}
	embCntPreserved, _ := kbModel.CountEmbeddings(ctx, projA, spaceA)
	if embCntPreserved != 1 {
		t.Fatalf("失败构建不得删除已有向量，实际 %d", embCntPreserved)
	}
}

func startFakeSMTPServer(t *testing.T) (port int, connCount *atomic.Int64, msgCount *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake smtp: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	port = ln.Addr().(*net.TCPAddr).Port
	connCount = &atomic.Int64{}
	msgCount = &atomic.Int64{}

	go func() {
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			connCount.Add(1)
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				_, _ = c.Write([]byte("220 fake.smtp ESMTP ready\r\n"))
				br := bufio.NewReader(c)
				inData := false
				for {
					line, rerr := br.ReadString('\n')
					if rerr != nil {
						return
					}
					if inData {
						if line == ".\r\n" || line == ".\n" {
							inData = false
							msgCount.Add(1)
							_, _ = c.Write([]byte("250 2.0.0 Ok\r\n"))
						}
						continue
					}
					upper := strings.ToUpper(strings.TrimSpace(line))
					switch {
					case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
						_, _ = c.Write([]byte("250-fake.smtp\r\n250 OK\r\n"))
					case strings.HasPrefix(upper, "MAIL FROM"), strings.HasPrefix(upper, "RCPT TO"):
						_, _ = c.Write([]byte("250 OK\r\n"))
					case upper == "DATA":
						inData = true
						_, _ = c.Write([]byte("354 End data with <CR><LF>.<CR><LF>\r\n"))
					case upper == "QUIT":
						_, _ = c.Write([]byte("221 Bye\r\n"))
						return
					default:
						_, _ = c.Write([]byte("250 OK\r\n"))
					}
				}
			}(conn)
		}
	}()
	return port, connCount, msgCount
}

func TestOPS003UnifiedSMTPOutboundPolicy(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()
	port, conns, msgs := startFakeSMTPServer(t)

	// 替身 DNS：rebind.example -> 127.0.0.1；dual.example -> 公网 + 私网；relay.internal -> 127.0.0.1
	stubDNS := func(_ context.Context, host string) ([]net.IPAddr, error) {
		switch host {
		case "rebind.example", "relay.internal":
			return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
		case "dual.example":
			return []net.IPAddr{
				{IP: net.ParseIP("93.184.216.34")},
				{IP: net.ParseIP("10.0.0.1")},
			}, nil
		default:
			return nil, errors.New("unknown host")
		}
	}

	// 1. 默认空允许清单：回环、私网、元数据、DNS 重绑定到回环、混杂私网记录全部在拨号前被拒绝，fake SMTP 0 连接
	strictSvc := mailservice.NewService(db, "0123456789abcdef0123456789abcdef", noopMailRenderer{})
	strictSvc.Link(mailservice.MailLinkDeps{
		SMTPAllowedHosts: []string{},
		SMTPLookupIP:     stubDNS,
	})
	for _, host := range []string{"127.0.0.1", "10.0.0.5", "192.168.1.25", "169.254.169.254", "rebind.example", "dual.example"} {
		_, err := strictSvc.CreateAccount(ctx, &maildto.SaveAccountReq{
			Name: "Blocked", FromEmail: "a@example.com", Provider: "smtp",
			Host: host, Port: port, Encryption: "none",
		})
		if err == nil {
			t.Fatalf("未授权 SMTP 目标 %s 在保存阶段必须被拒绝", host)
		}
		sender, serr := mailprovider.NewSMTPSender(mailprovider.SMTPConfig{
			Host: host, Port: port, Encryption: "none",
			From:     mailer.Address{Email: "a@example.com"},
			Password: "ULTRA_SECRET_SMTP_PASS",
			LookupIP: stubDNS,
		})
		if serr != nil {
			t.Fatalf("NewSMTPSender(%s): %v", host, serr)
		}
		_, sendErr := sender.Send(ctx, &mailer.Message{
			To: []mailer.Address{{Email: "b@example.com"}}, Subject: "x", Text: "y",
		})
		if sendErr == nil {
			t.Fatalf("未授权 SMTP 目标 %s 在发送阶段必须被拒绝", host)
		}
		if strings.Contains(sendErr.Error(), "ULTRA_SECRET_SMTP_PASS") {
			t.Fatalf("错误响应泄露了 SMTP 密码：%v", sendErr)
		}
	}
	if conns.Load() != 0 {
		t.Fatalf("被策略拒绝的目标绝不能建立 TCP 连接，实际收到 %d 个连接", conns.Load())
	}

	// 2. 管理员明确批准 relay.internal：保存、TestSend、后台 Send 均使用同一策略并成功投递
	approvedSvc := mailservice.NewService(db, "0123456789abcdef0123456789abcdef", noopMailRenderer{})
	approvedSvc.Link(mailservice.MailLinkDeps{
		SMTPAllowedHosts: []string{"relay.internal"},
		SMTPLookupIP:     stubDNS,
	})
	acc, err := approvedSvc.CreateAccount(ctx, &maildto.SaveAccountReq{
		Name: "Approved Relay", FromEmail: "ops@example.com", Provider: "smtp",
		Host: "relay.internal", Port: port, Encryption: "none",
		Password: "ULTRA_SECRET_SMTP_PASS",
	})
	if err != nil {
		t.Fatalf("管理员批准中继保存应成功：%v", err)
	}
	// UpdateAccount 也必须拒绝未授权目标，不修改现有账号
	if _, err := approvedSvc.UpdateAccount(ctx, &maildto.SaveAccountReq{
		ID: acc.ID, Name: "Approved Relay", FromEmail: "ops@example.com", Provider: "smtp",
		Host: "rebind.example", Port: port, Encryption: "none",
	}); err == nil {
		t.Fatalf("UpdateAccount 切换至未授权目标 rebind.example 必须被拒绝")
	}
	testRes, err := approvedSvc.TestSend(ctx, &maildto.TestSendReq{
		AccountID: acc.ID, ToEmail: "dest@example.com",
	})
	if err != nil || testRes == nil || !testRes.OK {
		t.Fatalf("管理员批准中继 TestSend 应成功：res=%+v err=%v", testRes, err)
	}
	// 第三条路径：与 worker 同一出口 DeliverSync
	var logID uint64
	if err := db.Raw(
		`INSERT INTO mail_logs (account_id, to_email, subject, status, provider) VALUES (?, ?, ?, 'pending', 'smtp') RETURNING id`,
		acc.ID, "worker@example.com", "worker-ok",
	).Scan(&logID).Error; err != nil {
		t.Fatalf("创建 mail_logs 行失败：%v", err)
	}
	outcome, derr := approvedSvc.DeliverSync(ctx, mailservice.OutboundInput{
		Source: mailservice.SendSourceTransactional, Purpose: mailservice.SendPurposeTransactional,
		AccountID: acc.ID, To: "worker@example.com", Subject: "worker-ok", Text: "body",
	}, logID)
	if derr != nil || !outcome.Delivered {
		t.Fatalf("管理员批准中继 worker 发送出口 DeliverSync 应成功：outcome=%+v err=%v", outcome, derr)
	}
	if msgs.Load() != 2 {
		t.Fatalf("期望 fake SMTP 收到 2 封邮件（TestSend + worker），实际 %d", msgs.Load())
	}
	connsAfterApproved := conns.Load()

	// 2b. 策略收紧后（或历史库已存账号），TestSend 与 worker DeliverSync 同样必须在拨号前拒绝且 0 新连接
	strictTestRes, _ := strictSvc.TestSend(ctx, &maildto.TestSendReq{
		AccountID: acc.ID, ToEmail: "dest@example.com",
	})
	if strictTestRes != nil && strictTestRes.OK {
		t.Fatalf("策略收紧后 TestSend 必须被拒绝：%#v", strictTestRes)
	}
	var logID2 uint64
	if err := db.Raw(
		`INSERT INTO mail_logs (account_id, to_email, subject, status, provider) VALUES (?, ?, ?, 'pending', 'smtp') RETURNING id`,
		acc.ID, "worker2@example.com", "worker-blocked",
	).Scan(&logID2).Error; err != nil {
		t.Fatalf("创建第二条 mail_logs 行失败：%v", err)
	}
	strictOutcome, _ := strictSvc.DeliverSync(ctx, mailservice.OutboundInput{
		Source: mailservice.SendSourceTransactional, Purpose: mailservice.SendPurposeTransactional,
		AccountID: acc.ID, To: "worker2@example.com", Subject: "worker-blocked", Text: "body",
	}, logID2)
	if strictOutcome.Delivered {
		t.Fatalf("策略收紧后 worker DeliverSync 必须被拒绝：%#v", strictOutcome)
	}
	if conns.Load() != connsAfterApproved {
		t.Fatalf("策略收紧后 TestSend/DeliverSync 不得发起新连接：before=%d after=%d", connsAfterApproved, conns.Load())
	}

	// 3. 取消 ctx 立即终止且不泄漏密码
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	sCancel, _ := mailprovider.NewSMTPSender(mailprovider.SMTPConfig{
		Host: "relay.internal", Port: port, Encryption: "none",
		From: mailer.Address{Email: "a@example.com"}, Password: "ULTRA_SECRET_SMTP_PASS",
		AllowedHosts: []string{"relay.internal"}, LookupIP: stubDNS,
	})
	_, cerr := sCancel.Send(canceledCtx, &mailer.Message{
		To: []mailer.Address{{Email: "b@example.com"}}, Subject: "x", Text: "y",
	})
	if cerr == nil || strings.Contains(cerr.Error(), "ULTRA_SECRET_SMTP_PASS") {
		t.Fatalf("取消 ctx 应失败且不得泄漏密码：%v", cerr)
	}
	fmt.Println("OPS-003_FAKE_SMTP_VERIFIED", conns.Load(), msgs.Load())
}

func (noopMailRenderer) FormNotice(_ string, _ maildto.FormNoticeView) (string, error) {
	return "", nil
}
