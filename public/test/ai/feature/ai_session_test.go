package feature

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	aidto "go_wp/internal/module/ai/dto"
	aienums "go_wp/internal/module/ai/enums"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/public/test/support"
)

func newAISessionService(t *testing.T) (*aiservice.SessionService, *gorm.DB) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	applyProductionSchema(t, db)
	// 该包的用例只验会话投影与折叠：对话端口、工具与流水都不参与。
	return aiservice.NewSessionService(db, nil, nil, nil, nil, nil), db
}

func appendEvent(t *testing.T, svc *aiservice.SessionService, req aidto.AppendEventReq) *aidto.AppendEventResult {
	t.Helper()
	if req.UserID <= 0 {

		req.UserID = 1
	}
	res, err := svc.AppendEvent(context.Background(), req)
	if err != nil {
		t.Fatalf("追加事件失败：%v", err)
	}
	return res
}

func TestAISessionAppendProjectsEveryVisibleEvent(t *testing.T) {
	svc, _ := newAISessionService(t)
	ctx := context.Background()

	var sid int64
	for i := 1; i <= 3; i++ {
		r := appendEvent(t, svc, aidto.AppendEventReq{
			SessionKey: "proj-1", Kind: string(aienums.EventKindUser),
			Content: fmt.Sprintf("第 %d 条", i), UserID: 1,
		})
		sid = r.Session.ID
		if r.Seq != int64(i) {
			t.Fatalf("第 %d 次追加的序号应为 %d，实际 %d", i, i, r.Seq)
		}
	}

	detail, err := svc.GetSession(ctx, sid, 0)
	if err != nil {
		t.Fatalf("取会话失败：%v", err)
	}
	if detail.VisibleCount != 3 || len(detail.Items) != 3 {
		t.Fatalf("投影应有 3 条可见事件，实际 VisibleCount=%d Items=%d", detail.VisibleCount, len(detail.Items))
	}
	for i, it := range detail.Items {
		if it.Seq != int64(i+1) {
			t.Fatalf("第 %d 项序号应为 %d，实际 %d", i, i+1, it.Seq)
		}
		if it.Folded {
			t.Fatalf("未折叠时不应出现折叠标记（seq=%d）", it.Seq)
		}
	}
	if detail.ContextTokens != detail.VisibleTokens {
		t.Fatalf("会话计量 %d 应等于投影 token 和 %d", detail.ContextTokens, detail.VisibleTokens)
	}
}

func longSegment(t *testing.T, svc *aiservice.SessionService, key string, count int) int64 {
	t.Helper()
	body := strings.Repeat("这是一段用来撑长度的历史内容。", 250)
	var sid int64
	for i := 1; i <= count; i++ {
		r := appendEvent(t, svc, aidto.AppendEventReq{
			SessionKey: key, Kind: string(aienums.EventKindUser),
			Content: fmt.Sprintf("%s#%d", body, i), UserID: 1,
		})
		sid = r.Session.ID
	}
	return sid
}

func TestAISessionFoldHidesRangeAndKeepsRawLog(t *testing.T) {
	svc, _ := newAISessionService(t)
	ctx := context.Background()

	const total = 24
	const keep = 12
	sid := longSegment(t, svc, "fold-1", total)

	before, err := svc.GetSession(ctx, sid, 0)
	if err != nil {
		t.Fatalf("折叠前取会话失败：%v", err)
	}

	plan, err := svc.FoldPlan(ctx, aidto.FoldPlanReq{SessionID: sid, KeepRecent: keep}, 0)
	if err != nil {
		t.Fatalf("折叠预览失败：%v", err)
	}
	if !plan.Worthwhile {
		t.Fatalf("历史足够长时应判为值得折叠，实际 reason=%s（segmentTokens=%d）", plan.Reason, plan.SegmentTokens)
	}
	if plan.FromSeq != 1 || plan.ToSeq != int64(total-keep) {
		t.Fatalf("建议区间应为 1..%d，实际 %d..%d", total-keep, plan.FromSeq, plan.ToSeq)
	}

	res, err := svc.Fold(ctx, aidto.FoldReq{
		SessionID: sid, FromSeq: plan.FromSeq, ToSeq: plan.ToSeq,
		Summary: "前十二条的摘要", SummaryTokens: 200, UserID: 1,
	}, 0)
	if err != nil {
		t.Fatalf("折叠失败：%v", err)
	}
	if res.StartSeq == 0 || res.SummarySeq <= res.StartSeq || res.EndSeq <= res.SummarySeq {
		t.Fatalf("三条折叠事件的序号应递增，实际 start=%d summary=%d end=%d", res.StartSeq, res.SummarySeq, res.EndSeq)
	}

	detail, err := svc.GetSession(ctx, sid, 0)
	if err != nil {
		t.Fatalf("折叠后取会话失败：%v", err)
	}

	if len(detail.Items) != keep+1 {
		t.Fatalf("投影应为 %d 项（1 摘要 + %d 尾），实际 %d", keep+1, keep, len(detail.Items))
	}
	head := detail.Items[0]
	if !head.Folded || head.FoldedFrom != 1 || head.FoldedTo != int64(total-keep) {
		t.Fatalf("首项应是覆盖 1..%d 的折叠块，实际 Folded=%v %d..%d", total-keep, head.Folded, head.FoldedFrom, head.FoldedTo)
	}
	if head.Content != "前十二条的摘要" {
		t.Fatalf("折叠块内容应是摘要，实际 %q", head.Content)
	}
	for _, it := range detail.Items[1:] {
		if it.Seq <= int64(total-keep) {
			t.Fatalf("被折区间内的事件不应出现在投影里（seq=%d）", it.Seq)
		}
		if it.Folded {
			t.Fatalf("尾部事件不应带折叠标记（seq=%d）", it.Seq)
		}
	}

	events, evTotal, err := svc.ListEvents(ctx, sid, 1, 200, 0)
	if err != nil {
		t.Fatalf("取事件日志失败：%v", err)
	}
	if evTotal != total+3 {
		t.Fatalf("事件日志应为 %d 条，实际 %d", total+3, evTotal)
	}
	kinds := map[string]int{}
	for _, ev := range events {
		kinds[ev.Kind]++
	}
	for _, want := range []string{
		string(aienums.EventKindCompactStart),
		string(aienums.EventKindCompactSummary),
		string(aienums.EventKindCompactEnd),
	} {
		if kinds[want] != 1 {
			t.Fatalf("事件日志应含 1 条 %s，实际 %d", want, kinds[want])
		}
	}
	if kinds[string(aienums.EventKindUser)] != total {
		t.Fatalf("原始用户事件应保留 %d 条，实际 %d", total, kinds[string(aienums.EventKindUser)])
	}

	if detail.ContextTokens >= before.ContextTokens {
		t.Fatalf("折叠后计量应下降：前 %d 后 %d", before.ContextTokens, detail.ContextTokens)
	}
	if detail.ContextTokens != detail.VisibleTokens {
		t.Fatalf("会话计量 %d 应等于折叠后投影 token 和 %d", detail.ContextTokens, detail.VisibleTokens)
	}
	if detail.CompactCount != 1 {
		t.Fatalf("压缩次数应为 1，实际 %d", detail.CompactCount)
	}
}

func TestAISessionFoldPlanRefusesShortHistory(t *testing.T) {
	svc, _ := newAISessionService(t)
	ctx := context.Background()

	r := appendEvent(t, svc, aidto.AppendEventReq{
		SessionKey: "fold-short", Kind: string(aienums.EventKindUser), Content: "只有一条", UserID: 1,
	})
	plan, err := svc.FoldPlan(ctx, aidto.FoldPlanReq{SessionID: r.Session.ID}, 0)
	if err != nil {
		t.Fatalf("折叠预览失败：%v", err)
	}
	if plan.Worthwhile {
		t.Fatalf("历史过短时不应建议折叠，实际 reason=%s", plan.Reason)
	}
	if plan.Reason != aiservice.FoldReasonNoSegment {
		t.Fatalf("理由应为 %s，实际 %s", aiservice.FoldReasonNoSegment, plan.Reason)
	}
}

func TestAISessionConcurrentAppendKeepsSeqUnique(t *testing.T) {
	svc, _ := newAISessionService(t)
	ctx := context.Background()

	seed := appendEvent(t, svc, aidto.AppendEventReq{
		SessionKey: "conc-1", Kind: string(aienums.EventKindNote), Content: "起点", UserID: 1,
	})
	sid := seed.Session.ID

	const n = 16
	seqs := make([]int64, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			res, err := svc.AppendEvent(ctx, aidto.AppendEventReq{
				SessionID: sid, Kind: string(aienums.EventKindNote),
				Content: fmt.Sprintf("并发 %d", i), UserID: 1,
			})
			if err != nil {
				errs[i] = err
				return
			}
			seqs[i] = res.Seq
		}(i)
	}
	wg.Wait()

	seen := map[int64]bool{}
	for i, err := range errs {
		if err != nil {
			t.Fatalf("并发追加第 %d 个失败：%v", i, err)
		}
		if seen[seqs[i]] {
			t.Fatalf("序号撞号：%d", seqs[i])
		}
		seen[seqs[i]] = true
	}

	for want := int64(2); want <= int64(n+1); want++ {
		if !seen[want] {
			t.Fatalf("缺少序号 %d（已得 %v）", want, seen)
		}
	}
	detail, err := svc.GetSession(ctx, sid, 0)
	if err != nil {
		t.Fatalf("取会话失败：%v", err)
	}
	if detail.EventCount != int64(n+1) {
		t.Fatalf("事件数应为 %d，实际 %d", n+1, detail.EventCount)
	}
}

func TestAISessionConcurrentEnsureSameKeyKeepsSingleSession(t *testing.T) {
	svc, _ := newAISessionService(t)
	ctx := context.Background()

	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := svc.AppendEvent(ctx, aidto.AppendEventReq{
				SessionKey: "race-key", Kind: string(aienums.EventKindNote),
				Content: fmt.Sprintf("并发建会话 %d", i), UserID: 1,
			})
			errs[i] = err
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("并发建会话第 %d 个失败：%v", i, err)
		}
	}

	result, err := svc.ListSessionsFiltered(ctx, aidto.SessionQuery{Keyword: "race-key", Status: -1}, 1, 50)
	total := result.Total
	if err != nil {
		t.Fatalf("列会话失败：%v", err)
	}
	if total != 1 {
		t.Fatalf("同一 key 的并发写入应只留一条会话，实际 %d 条", total)
	}
}

func TestSessionIsolatedByOwner(t *testing.T) {
	svc, db := newAISessionService(t)
	ctx := context.Background()

	const (
		alice int64 = 1001
		bob   int64 = 1002
		key         = "admin-fab:1001"
	)

	sess, err := svc.EnsureSession(ctx, key, "openai", "gpt-x", "Alice 的会话", alice)
	if err != nil {
		t.Fatalf("Alice 建会话失败: %v", err)
	}
	if sess.CreateBy != alice {
		t.Fatalf("会话归属应为 %d，实际 %d", alice, sess.CreateBy)
	}

	if _, err := svc.AppendEvent(ctx, aidto.AppendEventReq{
		SessionID: sess.ID, Kind: string(aienums.EventKindUser),
		Content: "ALICE-SECRET-QUESTION",
		UserID:  alice,
	}); err != nil {
		t.Fatalf("写 Alice 的用户事件失败: %v", err)
	}

	if _, err := svc.EnsureSession(ctx, key, "openai", "gpt-x", "Bob 想续写", bob); err == nil {
		t.Fatal("Bob 拿 Alice 的 key 建/续会话竟然成功了 —— 会话归属没有校验")
	}

	turns, err := svc.RecentDialogue(ctx, key, 10, bob)
	if err != nil {
		t.Fatalf("读历史不该报错（归属不符按无会话处理），实际: %v", err)
	}
	for _, turn := range turns {
		if strings.Contains(turn.Text, "ALICE-SECRET-QUESTION") {
			t.Fatalf("Bob 读到了 Alice 的对话历史：%q", turn.Text)
		}
	}
	if len(turns) != 0 {
		t.Fatalf("Bob 不该看到任何轮次，实际 %d 条", len(turns))
	}

	own, err := svc.RecentDialogue(ctx, key, 10, alice)
	if err != nil {
		t.Fatalf("Alice 读自己的历史失败: %v", err)
	}
	if len(own) == 0 {
		t.Fatal("Alice 读不到自己的对话历史")
	}

	var count int64
	if err := db.Model(&aimodel.AISessionEntity{}).Where("session_key = ?", key).Count(&count).Error; err != nil {
		t.Fatalf("统计会话数失败: %v", err)
	}
	if count != 1 {
		t.Fatalf("同一把 key 应只有 1 条会话，实际 %d", count)
	}
}

// BUG-170：首次折叠后再次 FoldPlan 必须跳过已折叠摘要块，生成合法可执行的二次折叠区间。
func TestAISessionSecondFoldPlanSkipsSummary(t *testing.T) {
	svc, _ := newAISessionService(t)
	ctx := context.Background()

	sid := longSegment(t, svc, "fold-twice", 20)
	firstPlan, err := svc.FoldPlan(ctx, aidto.FoldPlanReq{SessionID: sid, KeepRecent: 10}, 0)
	if err != nil {
		t.Fatalf("首次 FoldPlan 失败：%v", err)
	}
	if _, err := svc.Fold(ctx, aidto.FoldReq{
		SessionID: sid, FromSeq: firstPlan.FromSeq, ToSeq: firstPlan.ToSeq,
		Summary: "第一段摘要", SummaryTokens: 200, UserID: 1,
	}, 0); err != nil {
		t.Fatalf("首次 Fold 失败：%v", err)
	}

	// 追加 10 条新事件：未折叠事件为 11..30（共 20 条，跳过 21/22/23 三条折叠元数据）。
	body := strings.Repeat("二次折叠测试。", 250)
	for i := 1; i <= 10; i++ {
		appendEvent(t, svc, aidto.AppendEventReq{
			SessionID: sid, Kind: string(aienums.EventKindUser),
			Content: fmt.Sprintf("%s#%d", body, i), UserID: 1,
		})
	}
	secondPlan, err := svc.FoldPlan(ctx, aidto.FoldPlanReq{SessionID: sid, KeepRecent: 10}, 0)
	if err != nil {
		t.Fatalf("二次 FoldPlan 失败：%v", err)
	}
	if secondPlan.FromSeq <= firstPlan.ToSeq || secondPlan.ToSeq < secondPlan.FromSeq {
		t.Fatalf("二次 FoldPlan 区间非法：first=%d..%d second=%d..%d",
			firstPlan.FromSeq, firstPlan.ToSeq, secondPlan.FromSeq, secondPlan.ToSeq)
	}
	if _, err := svc.Fold(ctx, aidto.FoldReq{
		SessionID: sid, FromSeq: secondPlan.FromSeq, ToSeq: secondPlan.ToSeq,
		Summary: "第二段摘要", SummaryTokens: 200, UserID: 1,
	}, 0); err != nil {
		t.Fatalf("按二次 FoldPlan 执行 Fold 应成功，实际失败：%v", err)
	}
}

// BUG-173：完全包络旧区间的折叠及并发相同区间折叠都必须被拦截。
func TestAISessionFoldRejectsEnvelopingAndConcurrentOverlap(t *testing.T) {
	svc, _ := newAISessionService(t)
	ctx := context.Background()

	sid := longSegment(t, svc, "fold-overlap", 12)
	if _, err := svc.Fold(ctx, aidto.FoldReq{
		SessionID: sid, FromSeq: 3, ToSeq: 5,
		Summary: "中段摘要", SummaryTokens: 50, UserID: 1,
	}, 0); err != nil {
		t.Fatalf("前置折叠 3..5 失败：%v", err)
	}
	// 完全包络 3..5 的 1..7 必须被拒。
	if _, err := svc.Fold(ctx, aidto.FoldReq{
		SessionID: sid, FromSeq: 1, ToSeq: 7,
		Summary: "包络摘要", SummaryTokens: 50, UserID: 1,
	}, 0); !errors.Is(err, aiservice.ErrFoldRangeInvalid) {
		t.Fatalf("包络区间应返回 ErrFoldRangeInvalid，实际 %v", err)
	}

	// 并发对同一未折叠区间 8..10 执行折叠，必须且只能成功一次。
	var wg sync.WaitGroup
	errs := make([]error, 6)
	start := make(chan struct{})
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = svc.Fold(ctx, aidto.FoldReq{
				SessionID: sid, FromSeq: 8, ToSeq: 10,
				Summary: fmt.Sprintf("并发摘要-%d", i), SummaryTokens: 50, UserID: 1,
			}, 0)
		}(i)
	}
	close(start)
	wg.Wait()
	okCount, invalidCount := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			okCount++
		case errors.Is(err, aiservice.ErrFoldRangeInvalid):
			invalidCount++
		default:
			t.Fatalf("并发折叠出现意外错误：%v", err)
		}
	}
	if okCount != 1 || invalidCount != len(errs)-1 {
		t.Fatalf("并发同区间折叠应恰好成功 1 次、其余 ErrFoldRangeInvalid，实际 ok=%d invalid=%d", okCount, invalidCount)
	}
}

// BUG-381：超过 8 个模型组合时，Peak 必须在合并 other 序列之后计算。
func TestAISessionTrendPeakIncludesOtherBucket(t *testing.T) {
	svc, db := newAISessionService(t)
	ctx := context.Background()

	today := time.Now().UTC().Truncate(24 * time.Hour)
	// 插入 10 个模型：前 7 个各 100 token，后 3 个各 60 token -> 合并后 other 合计 180 > 单序列峰值 100。
	for i := 0; i < 10; i++ {
		toks := int64(100)
		if i >= 7 {
			toks = 60
		}
		res := appendEvent(t, svc, aidto.AppendEventReq{
			SessionKey:  fmt.Sprintf("trend-sess-%d", i),
			Kind:        string(aienums.EventKindUser),
			Content:     "hi",
			Tokens:      toks,
			ProviderKey: "prov",
			ModelID:     fmt.Sprintf("model-%02d", i),
			UserID:      1,
		})
		if err := db.Model(&aimodel.AIEventEntity{}).
			Where("session_id = ? AND seq = ?", res.Session.ID, res.Seq).
			Update("create_time", today.Add(time.Hour)).Error; err != nil {
			t.Fatalf("调整事件时间失败：%v", err)
		}
	}
	trend, err := svc.SessionTrend(ctx, aidto.SessionQuery{Status: -1}, 7)
	if err != nil {
		t.Fatalf("SessionTrend 失败：%v", err)
	}
	if len(trend.Series) != 8 {
		t.Fatalf("超过 8 个系列应合并为 8 条，实际 %d", len(trend.Series))
	}
	if trend.Peak != 180 {
		t.Fatalf("Peak 应包含合并后的 other 桶峰值 180，实际 %d", trend.Peak)
	}
}

// BUG-473：RenameSession 必须拒绝未声明的 status 枚举值。
func TestAISessionRenameRejectsInvalidStatus(t *testing.T) {
	svc, _ := newAISessionService(t)
	ctx := context.Background()

	sess, err := svc.EnsureSession(ctx, "rename-status-1", "openai", "gpt-4o", "状态校验", 1)
	if err != nil {
		t.Fatalf("建会话失败：%v", err)
	}
	for _, bad := range []int16{-1, 2, 99} {
		v := bad
		if _, err := svc.RenameSession(ctx, aidto.RenameSessionReq{
			ID: sess.ID, Version: sess.Version, Status: &v, UserID: 1,
		}, 1); !errors.Is(err, aiservice.ErrInvalidParam) {
			t.Fatalf("非法 status=%d 应返回 ErrInvalidParam，实际 %v", bad, err)
		}
	}
	archived := int16(aienums.SessionArchived)
	updated, err := svc.RenameSession(ctx, aidto.RenameSessionReq{
		ID: sess.ID, Version: sess.Version, Status: &archived, UserID: 1,
	}, 1)
	if err != nil || updated.Status != archived {
		t.Fatalf("合法归档状态应成功，实际 status=%+v err=%v", updated, err)
	}
}
