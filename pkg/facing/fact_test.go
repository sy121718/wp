package facing_test

import (
	"errors"
	"fmt"
	"testing"

	"go_wp/pkg/facing"
)

func TestFactOfHalfWidthColonStillWorks(t *testing.T) {
	const key = "ErrReturnQtyHit"
	fact, ok := facing.FactOf(fmt.Errorf("%s: %s", key, "detail"))
	if !ok || fact.Key != key || fact.Tail != "detail" {
		t.Fatalf("半角冒号形态应仍然成立，实际 ok=%v fact=%+v", ok, fact)
	}
}

func TestFactOfSeparatorIsTheFirstOne(t *testing.T) {
	const key = "ErrReturnQtyHit"
	fact, ok := facing.FactOf(fmt.Errorf("%s: 见 https://example.test/a:b", key))
	if !ok || fact.Key != key {
		t.Fatalf("应认出 key，实际 ok=%v key=%q", ok, fact.Key)
	}
	if fact.Tail != "见 https://example.test/a:b" {
		t.Errorf("明细应完整保留（含内部冒号），实际 %q", fact.Tail)
	}
}

func TestFactOfSingleKeyIsBusiness(t *testing.T) {
	fact, ok := facing.FactOf(facing.New("ErrSessionNotFound"))
	if !ok || !fact.Business || fact.Key != "ErrSessionNotFound" {
		t.Fatalf("单段 key 应命中业务判据，实际 ok=%v fact=%+v", ok, fact)
	}
}

func TestFactOfPlainErrorIsNotBusiness(t *testing.T) {
	for _, raw := range []string{
		`pq: relation "sys_config" does not exist`,
		`open /var/lib/data/x.db: permission denied`,
	} {
		if fact, ok := facing.FactOf(fmt.Errorf("%s", raw)); ok && fact.Business {
			t.Errorf("%q 不该被判成业务错误（会原样上屏）", raw)
		}
	}
}

func TestShortKeyRequiresExplicitErrorFact(t *testing.T) {
	const key = "pNotFound"
	if facing.IsBusinessKey(key) || facing.IsBusinessError(errors.New(key)) {
		t.Fatal("裸短字符串不得自动成为业务错误")
	}
	err := fmt.Errorf("private SQLSTATE: %w", facing.New(key))
	if !facing.IsBusinessError(err) {
		t.Fatal("显式错误事实包装后仍应识别为业务错误")
	}
	fact, ok := facing.FactOf(err)
	if !ok || fact.Key != key || fact.Tail != "" {
		t.Fatalf("短 key 或诊断隔离失效: %+v", fact)
	}
}

func TestFactOfWrappedSourceDropsDiagnosticTail(t *testing.T) {
	const key = "admin.err.facing_demo"
	err := fmt.Errorf("SQLSTATE 23505 private_table: %w", facing.New(key))
	fact, ok := facing.FactOf(err)
	if !ok || fact.Key != key || fact.Tail != "" {
		t.Fatalf("包装诊断不应进入业务明细: ok=%v fact=%+v", ok, fact)
	}
}

func TestKeyOfReadsWrappedFactsWithoutArguments(t *testing.T) {
	err := fmt.Errorf("private context: %w", facing.WithStatus(facing.New("aiPDFText|secret"), 422))
	if facing.KeyOf(err) != "aiPDFText" || facing.KeyOf(errors.New("aiPDFText")) != "" || facing.KeyOf(nil) != "" {
		t.Fatal("不能混淆声明键、附加参数与原始错误文本")
	}
	if !errors.Is(err, facing.New("aiPDFText")) {
		t.Fatal("带参数的错误应保留业务键身份")
	}
}
