package feature

import (
	"context"
	"testing"
	"time"

	aidto "go_wp/internal/module/ai/dto"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	"go_wp/pkg/utils/sitetz"
	"go_wp/public/test/support"
)

// 工具调用审计读模型的真实 PG 判据：身份强制过滤、筛选口径、总数与列表同批行。
//
// 服务用真实 SessionService（零值 + 注入真实 model），因此这条链路覆盖了
// toolCallFilterOf 的归一与 model 的 SQL 条件，而不是各测一半。

const (
	toolCallAuditUserA = int64(11)
	toolCallAuditUserB = int64(22)
)

func toolCallAuditTime(t *testing.T, day string, hour int) time.Time {
	t.Helper()
	at, err := sitetz.ParseDay(day)
	if err != nil {
		t.Fatalf("日期解析失败：%v", err)
	}
	return at.Add(time.Duration(hour) * time.Hour)
}

func toolCallAuditSeed(t *testing.T) (*aimodel.ToolCallLogModel, *aiservice.SessionService) {
	t.Helper()
	db := support.NewMigratedPGTestDB(t)
	m := aimodel.NewToolCallLogModel(db)

	rows := []aimodel.AIToolCallLogEntity{
		{SessionID: 7, UserID: toolCallAuditUserA, ToolName: "content.write", ArgumentsSummary: "{}", ResultSummary: "ok", ResultLen: 2, Status: "ok", LatencyMs: 10,
			CreateTime: toolCallAuditTime(t, "2026-11-10", 10)},
		{SessionID: 7, UserID: toolCallAuditUserA, ToolName: "order.list", ArgumentsSummary: "{}", ResultSummary: "boom", ResultLen: 4, Status: "failed", ErrorKey: "ErrInternal", LatencyMs: 20,
			CreateTime: toolCallAuditTime(t, "2026-11-11", 10)},
		{SessionID: 8, UserID: toolCallAuditUserA, ToolName: "content.write", ArgumentsSummary: "{}", ResultSummary: "ok", ResultLen: 2, Truncated: true, Status: "ok", LatencyMs: 30,
			CreateTime: toolCallAuditTime(t, "2026-11-12", 10)},
		{SessionID: 7, UserID: toolCallAuditUserB, ToolName: "content.write", ArgumentsSummary: "{}", ResultSummary: "ok", ResultLen: 2, Status: "ok", LatencyMs: 40,
			CreateTime: toolCallAuditTime(t, "2026-11-11", 11)},
	}
	for i := range rows {
		if err := m.Insert(t.Context(), &rows[i]); err != nil {
			t.Fatalf("插入工具调用流水失败：%v", err)
		}
	}

	// 审计读端口是构造型依赖：与写入共用同一个 model 实例。
	svc := aiservice.NewSessionService(db, nil, nil, nil, nil, m)
	return m, svc
}

func toolCallAuditPage(t *testing.T, svc *aiservice.SessionService, userID int64, q aidto.ToolCallQuery, page, size int) ([]aidto.ToolCallRow, int64, int, int, error) {
	t.Helper()
	res, err := svc.ToolCallsOf(context.Background(), userID, q, page, size)
	return res.Items, res.Total, res.Page, res.Limit, err
}

func TestAIToolCallAuditIsolatesUsers(t *testing.T) {
	_, svc := toolCallAuditSeed(t)

	rowsA, totalA, pageA, sizeA, err := toolCallAuditPage(t, svc, toolCallAuditUserA, aidto.ToolCallQuery{}, 1, 20)
	if err != nil {
		t.Fatalf("A 读自己的流水失败：%v", err)
	}
	if totalA != 3 || len(rowsA) != 3 {
		t.Fatalf("A 应看到 3 条，实际 total=%d len=%d", totalA, len(rowsA))
	}
	if pageA != 1 || sizeA != 20 {
		t.Fatalf("分页事实不对：page=%d size=%d", pageA, sizeA)
	}
	// 稳定 id DESC：最新一条在首位。
	if rowsA[0].ID <= rowsA[1].ID || rowsA[1].ID <= rowsA[2].ID {
		t.Fatalf("应按 id 倒序：%d %d %d", rowsA[0].ID, rowsA[1].ID, rowsA[2].ID)
	}

	rowsB, totalB, _, _, err := toolCallAuditPage(t, svc, toolCallAuditUserB, aidto.ToolCallQuery{}, 1, 20)
	if err != nil {
		t.Fatalf("B 读自己的流水失败：%v", err)
	}
	if totalB != 1 || len(rowsB) != 1 {
		t.Fatalf("B 只应看到自己的 1 条，实际 total=%d len=%d", totalB, len(rowsB))
	}
	if rowsB[0].ID == rowsA[0].ID || rowsB[0].ID == rowsA[1].ID || rowsB[0].ID == rowsA[2].ID {
		t.Fatalf("B 拿到了 A 的行：%d", rowsB[0].ID)
	}
}

func TestAIToolCallAuditFiltersShareTotalAndListQuery(t *testing.T) {
	_, svc := toolCallAuditSeed(t)

	cases := []struct {
		name string
		q    aidto.ToolCallQuery
		want int64
	}{
		{"按工具", aidto.ToolCallQuery{Tool: "content.write"}, 2},
		{"按状态", aidto.ToolCallQuery{Status: "failed"}, 1},
		{"按会话", aidto.ToolCallQuery{Session: 8}, 1},
		{"起始日含当天及之后", aidto.ToolCallQuery{From: "2026-11-11"}, 2},
		{"结束日含当天", aidto.ToolCallQuery{To: "2026-11-10"}, 1},
		{"区间与工具组合", aidto.ToolCallQuery{Tool: "content.write", From: "2026-11-11", To: "2026-11-12"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows, total, _, _, err := toolCallAuditPage(t, svc, toolCallAuditUserA, tc.q, 1, 20)
			if err != nil {
				t.Fatalf("筛选失败：%v", err)
			}
			if total != tc.want || int64(len(rows)) != tc.want {
				t.Fatalf("total 与列表必须是同一批行：total=%d len=%d want=%d", total, len(rows), tc.want)
			}
		})
	}
}

func TestAIToolCallAuditPagingReturnsLastPageOnOverflow(t *testing.T) {
	_, svc := toolCallAuditSeed(t)

	rows, total, page, size, err := toolCallAuditPage(t, svc, toolCallAuditUserA, aidto.ToolCallQuery{}, 9, 2)
	if err != nil {
		t.Fatalf("越界页读取失败：%v", err)
	}
	if total != 3 {
		t.Fatalf("越界页的 total 仍是命中总数：%d", total)
	}
	if len(rows) != 1 {
		t.Fatalf("越界应返回末页剩余一行：%d", len(rows))
	}
	if page != 2 || size != 2 {
		t.Fatalf("分页事实应和末页对齐：page=%d size=%d", page, size)
	}

	// size 超上限按 100 夹住；page<1 归 1。
	_, _, page, size, err = toolCallAuditPage(t, svc, toolCallAuditUserA, aidto.ToolCallQuery{}, 0, 500)
	if err != nil {
		t.Fatalf("页大小夹取失败：%v", err)
	}
	if page != 1 || size != aiservice.ToolCallPageSizeMax {
		t.Fatalf("夹取结果不对：page=%d size=%d", page, size)
	}
}

func TestAIToolCallAuditRejectsUntrustedInput(t *testing.T) {
	_, svc := toolCallAuditSeed(t)

	// userID=0 为超管全站审计口径，应返回全部 4 条流水（BUG-168）。
	allRows, allTotal, _, _, err := toolCallAuditPage(t, svc, 0, aidto.ToolCallQuery{}, 1, 20)
	if err != nil {
		t.Fatalf("userID=0 是共享审计的全站口径，不应报错：%v", err)
	}
	if allTotal != 4 || len(allRows) != 4 {
		t.Fatalf("超管全站审计应返回全部 4 条流水，实际 total=%d len=%d", allTotal, len(allRows))
	}
	// 负数身份必须拒绝。
	if _, _, _, _, err := toolCallAuditPage(t, svc, -1, aidto.ToolCallQuery{}, 1, 20); err == nil {
		t.Fatal("负数 userID 必须被拒绝")
	}
	badQueries := []aidto.ToolCallQuery{
		{Tool: "content write"},                // 空格不在允许字符集
		{Status: "unknown"},                    // 未声明的状态
		{Session: -1},                          // 负会话 id
		{From: "2026-11-12", To: "2026-11-10"}, // 区间反向
		{From: "not-a-date"},                   // 非法日期
	}
	for i, q := range badQueries {
		if _, _, _, _, err := toolCallAuditPage(t, svc, toolCallAuditUserA, q, 1, 20); err == nil {
			t.Fatalf("第 %d 个非法筛选应被拒绝：%+v", i, q)
		}
	}
}
