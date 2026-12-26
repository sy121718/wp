package navigationenums

import (
	"errors"
	"testing"

	"go_wp/pkg/facing"
)

func TestErrCarriesFallbackAndKey(t *testing.T) {
	err := Err(ErrStaleVersion)
	if err.Error() != ErrStaleVersion {
		t.Fatalf("Error() = %q，应为枚举 key", err.Error())
	}
	fact, ok := facing.FactOf(err)
	if !ok || !fact.Business {
		t.Fatalf("FactOf 应判为业务错误，得到 %+v / %v", fact, ok)
	}
	// enums 只声明 key + 状态码，中文归词库；声明处不再带成品兜底。
	if fact.Fallback != "" {
		t.Errorf("声明处不得再带兜底句，实际 %+v", fact)
	}
	if fact.Tail != "" {
		t.Errorf("纯 key 形态不该带定位信息：%q", fact.Tail)
	}
}

func TestErrDetailKeepsItem(t *testing.T) {
	err := ErrDetail(ErrStaleVersion, "产品详情页")
	fact, ok := facing.FactOf(err)
	if !ok || !fact.Business {
		t.Fatalf("带明细的业务错误应判为业务事实，得到 %+v / %v", fact, ok)
	}
	if fact.Key != ErrStaleVersion {
		t.Errorf("Key = %q，应为 %q", fact.Key, ErrStaleVersion)
	}
	var blocked facing.BlockedError
	if fact.Tail != "" || !errors.As(err, &blocked) || len(blocked.BlockedItems()) != 1 || blocked.BlockedItems()[0].Name != "产品详情页" || blocked.BlockedItems()[0].ReasonKey != ErrStaleVersion {
		t.Fatal("菜单定位信息必须作为受控明细交付")
	}

	if got := ErrDetail(ErrStaleVersion, "   ").Error(); got != ErrStaleVersion {
		t.Errorf("空明细应退化成纯 key，实际 %q", got)
	}

	if _, ok := facing.FactOf(errors.New(`ERROR: relation "navigations" (SQLSTATE 42P01)`)); ok {
		t.Error("内部原文不该被判成业务事实")
	}
}
