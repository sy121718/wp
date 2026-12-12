package browser

import "testing"

// TestCheckGate 覆盖门禁的判定边界：VT、换页 CLS、交互 CLS、目标未打开、页面故障与视图豁免。
func TestCheckGate(t *testing.T) {
	gate := GateConfig{MaxSwitchCLS: 0.02, MaxInteractionCLS: 0.01}

	ok := []StepResult{
		{Kind: "页面切换", From: "a", Target: "b", VT: "active", CLS: 0.0061},
		{Kind: "抽屉", From: "b", Target: "新建", Opened: true, CLS: 0.004},
		{Kind: "外壳", From: "品牌栏", Target: "切换主题", Opened: true, CLS: 0},
		// 视图切换是用户主动重排：即使偏移很大也不应判失败。
		{Kind: "视图", From: "b", Target: "列表/卡片", CLS: 0.5, Opened: true},
	}
	if err := CheckGate(ok, nil, gate); err != nil {
		t.Fatalf("合规样本不应失败：%v", err)
	}

	cases := []struct {
		name string
		r    StepResult
	}{
		{"换页未走 VT", StepResult{Kind: "页面切换", VT: "none"}},
		{"换页 CLS 超阈", StepResult{Kind: "页面切换", VT: "active", CLS: 0.03}},
		{"换页有错误", StepResult{Kind: "页面切换", VT: "active", Err: "链接未找到"}},
		{"交互 CLS 超阈", StepResult{Kind: "抽屉", Opened: true, CLS: 0.02}},
		{"交互目标未打开", StepResult{Kind: "页签", Opened: false}},
		{"交互有错误", StepResult{Kind: "浮层", Err: "触发器不可用"}},
	}
	for _, tc := range cases {
		if err := CheckGate([]StepResult{tc.r}, nil, gate); err == nil {
			t.Errorf("%s：应判失败，实际通过", tc.name)
		}
	}

	if err := CheckGate(nil, []Issue{{Kind: "异常", Detail: "boom", URL: "/x"}}, gate); err == nil {
		t.Error("存在页面故障时应判失败")
	}
}

// TestCheckGateAllowVTSkip 验证 -allow-vt-skip 只放宽 VT，不放过其它违规。
func TestCheckGateAllowVTSkip(t *testing.T) {
	gate := GateConfig{MaxSwitchCLS: 0.02, MaxInteractionCLS: 0.01, AllowVTSkip: true}
	if err := CheckGate([]StepResult{{Kind: "页面切换", VT: "none"}}, nil, gate); err != nil {
		t.Fatalf("允许跳过 VT 时不应失败：%v", err)
	}
	if err := CheckGate([]StepResult{{Kind: "页面切换", VT: "none", CLS: 0.5}}, nil, gate); err == nil {
		t.Fatal("放宽 VT 后，CLS 超阈仍应失败")
	}
}

func TestCheckGateRequiresScenarioResults(t *testing.T) {
	if CheckGate(nil, nil, GateConfig{}) == nil {
		t.Fatal("空结果必须失败")
	}
	gate := GateConfig{RequiredKinds: []string{"弹窗"}}
	if CheckGate([]StepResult{{Kind: "页面切换", VT: "active"}}, nil, gate) == nil {
		t.Fatal("必测场景缺失必须失败")
	}
}
