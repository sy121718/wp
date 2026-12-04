package publish

import "testing"

func TestCompileUsageL10nEntities(t *testing.T) {
	u := NewCompileUsage()
	u.UseL10nEntity("page", "p1")
	u.UseL10nEntity("page", "p1")
	u.UseL10nEntity("product", "x1")
	u.UseL10nEntity("", "x1")

	list := u.L10nEntityList()
	if len(list) != 2 {
		t.Fatalf("去重后应 2 条依赖，实际 %d：%v", len(list), list)
	}
	if list[0].Kind != DepKindL10n || list[0].Key != "l10n:page:p1" {
		t.Fatalf("首条应为 l10n:page:p1，实际 %+v", list[0])
	}
	if list[1].Key != "l10n:product:x1" {
		t.Fatalf("次条应为 l10n:product:x1，实际 %+v", list[1])
	}

	var nilUsage *CompileUsage
	if nilUsage.L10nEntityList() != nil {
		t.Fatal("空用量不得产生依赖")
	}
}
