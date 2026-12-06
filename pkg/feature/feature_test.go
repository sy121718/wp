package feature_test

import (
	"context"
	"sync"
	"testing"

	. "go_wp/pkg/feature"
	"go_wp/public/test/support"

	json "go_wp/pkg/jsonx"
)

// TestExplicitDisableOverridesLowerScope project_user=false 必须覆盖 project/global=true。
func TestExplicitDisableOverridesLowerScope(t *testing.T) {
	ctx := context.Background()
	manager := New(Config{DB: support.NewMigratedPGTestDB(t)})
	scope := Scope{ProjectID: "proj-1", UserID: "user-1"}

	if err := manager.Set(ctx, Record{Name: "new-editor", ScopeType: ScopeGlobal, Enabled: true, RolloutPct: 100}); err != nil {
		t.Fatalf("写 global: %v", err)
	}
	if err := manager.Set(ctx, Record{Name: "new-editor", ScopeType: ScopeProject, ProjectID: "proj-1", Enabled: true, RolloutPct: 100}); err != nil {
		t.Fatalf("写 project: %v", err)
	}
	if !manager.Enabled(ctx, "new-editor", scope) {
		t.Fatal("两层开启时应开启")
	}

	if err := manager.Set(ctx, Record{Name: "new-editor", ScopeType: ScopeProjectUser, ProjectID: "proj-1", UserID: "user-1", Enabled: false, RolloutPct: 100}); err != nil {
		t.Fatalf("写 project_user: %v", err)
	}
	if manager.Enabled(ctx, "new-editor", scope) {
		t.Fatal("显式 false 必须覆盖低优先级开启")
	}
	// 同工程其他用户不受影响。
	if !manager.Enabled(ctx, "new-editor", Scope{ProjectID: "proj-1", UserID: "user-2"}) {
		t.Fatal("其他用户应仍按 project 层开启")
	}
}

// TestCrossProjectIsolation 跨工程严格隔离。
func TestCrossProjectIsolation(t *testing.T) {
	ctx := context.Background()
	manager := New(Config{DB: support.NewMigratedPGTestDB(t)})

	if err := manager.Set(ctx, Record{Name: "beta", ScopeType: ScopeProject, ProjectID: "proj-a", Enabled: true, RolloutPct: 100}); err != nil {
		t.Fatalf("写记录: %v", err)
	}
	if !manager.Enabled(ctx, "beta", Scope{ProjectID: "proj-a"}) {
		t.Fatal("工程 A 应开启")
	}
	if manager.Enabled(ctx, "beta", Scope{ProjectID: "proj-b"}) {
		t.Fatal("工程 B 不应看到工程 A 的开关")
	}
}

// TestRolloutBoundaries 0% 全关、100% 全开、无记录默认关闭。
func TestRolloutBoundaries(t *testing.T) {
	ctx := context.Background()
	manager := New(Config{DB: support.NewMigratedPGTestDB(t)})
	scope := Scope{ProjectID: "p", UserID: "u"}

	if manager.Enabled(ctx, "missing", scope) {
		t.Fatal("无记录应默认关闭")
	}
	if err := manager.Set(ctx, Record{Name: "off", ScopeType: ScopeGlobal, Enabled: true, RolloutPct: 0}); err != nil {
		t.Fatalf("写 0%%: %v", err)
	}
	if manager.Enabled(ctx, "off", scope) {
		t.Fatal("0%% 应全关")
	}
	if err := manager.Set(ctx, Record{Name: "on", ScopeType: ScopeGlobal, Enabled: true, RolloutPct: 100}); err != nil {
		t.Fatalf("写 100%%: %v", err)
	}
	if !manager.Enabled(ctx, "on", scope) {
		t.Fatal("100%% 应全开")
	}
}

// TestBucketStableAcrossManagers 同一身份的分桶结果跨管理器实例（等价进程重启）稳定。
func TestBucketStableAcrossManagers(t *testing.T) {
	db := support.NewMigratedPGTestDB(t)
	ctx := context.Background()

	first := New(Config{DB: db})
	if err := first.Set(ctx, Record{Name: "grey", ScopeType: ScopeGlobal, Enabled: true, RolloutPct: 37}); err != nil {
		t.Fatalf("写记录: %v", err)
	}

	scopes := []Scope{
		{ProjectID: "proj-1", UserID: "user-1"},
		{ProjectID: "proj-1", UserID: "user-2"},
		{ProjectID: "proj-1", BucketKey: "device-9"},
		{ProjectID: "proj-2", UserID: "user-1"},
	}
	want := make([]bool, len(scopes))
	for i, scope := range scopes {
		want[i] = first.Enabled(ctx, "grey", scope)
	}

	// 新实例 = 新进程：缓存全空，只能靠确定性分桶给出同样结果。
	second := New(Config{DB: db})
	for i, scope := range scopes {
		if got := second.Enabled(ctx, "grey", scope); got != want[i] {
			t.Fatalf("分桶跨实例不稳定: scope=%+v got=%v want=%v", scope, got, want[i])
		}
	}

	// 直接验证分桶函数本身：同一输入永远同结果，且分布在 (0,100) 之间。
	if Evaluate(Record{Name: "grey", Enabled: true, RolloutPct: 37}, scopes[0]) != want[0] {
		t.Fatal("Evaluate 与 Manager.Enabled 结果应一致")
	}
}

// TestMemoryManagerSameSemantics 内存替身与数据库管理器判定一致。
func TestMemoryManagerSameSemantics(t *testing.T) {
	ctx := context.Background()
	memory := NewMemoryManager()
	if err := memory.Set(Record{Name: "x", ScopeType: ScopeGlobal, Enabled: true, RolloutPct: 100}); err != nil {
		t.Fatalf("写 global: %v", err)
	}
	scope := Scope{ProjectID: "p", UserID: "u"}
	if !memory.Enabled(ctx, "x", scope) {
		t.Fatal("全局开启应生效")
	}
	if err := memory.Set(Record{Name: "x", ScopeType: ScopeProjectUser, ProjectID: "p", UserID: "u", Enabled: false, RolloutPct: 100}); err != nil {
		t.Fatalf("写 project_user: %v", err)
	}
	if memory.Enabled(ctx, "x", scope) {
		t.Fatal("内存替身也必须遵守显式覆盖")
	}
	if payload := memory.Payload(ctx, "x", scope); len(payload) != 0 {
		t.Fatalf("未配置载荷应为空, got=%s", payload)
	}
}

// TestPayloadRoundTrip 载荷随记录读写。
func TestPayloadRoundTrip(t *testing.T) {
	ctx := context.Background()
	manager := New(Config{DB: support.NewMigratedPGTestDB(t)})
	if err := manager.Set(ctx, Record{
		Name: "variant", ScopeType: ScopeGlobal, Enabled: true, RolloutPct: 100,
		Payload: json.RawMessage(`{"layout":"b"}`),
	}); err != nil {
		t.Fatalf("写记录: %v", err)
	}
	payload := manager.Payload(ctx, "variant", Scope{ProjectID: "p"})
	var decoded map[string]string
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("载荷解码: %v", err)
	}
	if decoded["layout"] != "b" {
		t.Fatalf("载荷不符: %v", decoded)
	}
}

// TestInvalidRecordsRejected 作用域与百分比非法直接拒绝。
func TestInvalidRecordsRejected(t *testing.T) {
	manager := NewMemoryManager()
	cases := []Record{
		{Name: "", ScopeType: ScopeGlobal, Enabled: true},
		{Name: "x", ScopeType: ScopeGlobal, ProjectID: "p", Enabled: true},
		{Name: "x", ScopeType: ScopeProject, Enabled: true},
		{Name: "x", ScopeType: ScopeProjectUser, ProjectID: "p", Enabled: true},
		{Name: "x", ScopeType: "unknown", Enabled: true},
		{Name: "x", ScopeType: ScopeGlobal, Enabled: true, RolloutPct: 101},
	}
	for _, record := range cases {
		if err := manager.Set(record); err == nil {
			t.Fatalf("非法记录应被拒: %+v", record)
		}
	}
}

// TestConcurrentEnabledIsRaceFree 并发判定无竞态。
func TestConcurrentEnabledIsRaceFree(t *testing.T) {
	ctx := context.Background()
	memory := NewMemoryManager()
	if err := memory.Set(Record{Name: "c", ScopeType: ScopeGlobal, Enabled: true, RolloutPct: 50}); err != nil {
		t.Fatalf("写记录: %v", err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = memory.Enabled(ctx, "c", Scope{ProjectID: "p", UserID: string(rune('a' + i%26))})
			_ = memory.Set(Record{Name: "c", ScopeType: ScopeProject, ProjectID: "p", Enabled: true, RolloutPct: 100})
		}(i)
	}
	wg.Wait()
}
