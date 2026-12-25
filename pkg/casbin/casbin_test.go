package casbin

import "testing"

func TestURLCoderKeyNormalizesMethod(t *testing.T) {
	if got := urlCodeKey("/api/page/list", "get"); got != "/api/page/list||GET" {
		t.Fatalf("urlCodeKey 大小写归一失败: %q", got)
	}
	if got := urlCodeKey("/api/page/create", "POST"); got != "/api/page/create||POST" {
		t.Fatalf("urlCodeKey 拼接失败: %q", got)
	}
}

func TestRuleToPolicyArrayTrimsTrailingEmpty(t *testing.T) {
	a := &Adapter{}
	cases := []struct {
		line CasbinRule
		want []string
	}{
		{CasbinRule{Ptype: "p", V0: "u1", V1: "/api/x", V2: "GET", V3: "code"}, []string{"p", "u1", "/api/x", "GET", "code"}},
		{CasbinRule{Ptype: "g", V0: "u1", V1: "role"}, []string{"g", "u1", "role"}},
		{CasbinRule{Ptype: "p", V0: "u1"}, []string{"p", "u1"}},
	}
	for _, c := range cases {
		got := a.ruleToPolicyArray(c.line)
		if len(got) != len(c.want) {
			t.Fatalf("ruleToPolicyArray 长度不符: got %v want %v", got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("ruleToPolicyArray[%d] 不符: got %v want %v", i, got, c.want)
			}
		}
	}
}

func TestSavePolicyLineFillsMissingEmpty(t *testing.T) {
	a := &Adapter{}
	got := a.savePolicyLine("p", []string{"u1", "/api/x", "GET", "code"})
	if got.Ptype != "p" || got.V0 != "u1" || got.V1 != "/api/x" || got.V2 != "GET" || got.V3 != "code" {
		t.Fatalf("savePolicyLine 组装失败: %+v", got)
	}
	if got.V4 != "" || got.V5 != "" {
		t.Fatalf("savePolicyLine 缺失字段应留空: %+v", got)
	}

	round := a.ruleToPolicyArray(got)
	want := []string{"p", "u1", "/api/x", "GET", "code"}
	if len(round) != len(want) {
		t.Fatalf("往返长度不符: %v", round)
	}
	for i := range round {
		if round[i] != want[i] {
			t.Fatalf("往返[%d] 不符: %v", i, round)
		}
	}
}

func TestGetRoleCodesByUserIDFiltersDisabledRoles(t *testing.T) {
	e, err := NewMemoryEnforcerForTest()
	if err != nil {
		t.Fatalf("构造内存 Enforcer 失败: %v", err)
	}
	restore := InstallEnforcerForTest(e)
	defer restore()

	if _, err := e.AddNamedGroupingPolicy("g", "42", "role_active"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddNamedGroupingPolicy("g", "42", "role_disabled"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.AddNamedGroupingPolicy("g2", "role_active", "active"); err != nil {
		t.Fatal(err)
	}
	// role_disabled 故意不加 g2(role_disabled, "active")

	active, err := GetRoleCodesByUserID("42")
	if err != nil {
		t.Fatalf("GetRoleCodesByUserID 失败: %v", err)
	}
	if len(active) != 1 || active[0] != "role_active" {
		t.Fatalf("GetRoleCodesByUserID 必须过滤禁用角色，实际 %v", active)
	}
	assigned, err := GetAssignedRoleCodesByUserID("42")
	if err != nil {
		t.Fatalf("GetAssignedRoleCodesByUserID 失败: %v", err)
	}
	if len(assigned) != 2 {
		t.Fatalf("GetAssignedRoleCodesByUserID 应返回全部绑定角色（含禁用），实际 %v", assigned)
	}
}
