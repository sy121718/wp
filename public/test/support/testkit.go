package support

import (
	"errors"
	"testing"

	"go_wp/pkg/test"
	"go_wp/pkg/test/testenv"
)

// NewTestkitHarness 构造一个挂好真实数据库的测试套件。
//
// 数据库来自模板库克隆（NewMigratedPGTestDB），不逐用例重放 schema；
// 调用方追加的 Option 可以再覆盖 handler / 假时钟等依赖。
func NewTestkitHarness(t *testing.T, opts ...test.Option) *test.Harness {
	t.Helper()

	db := NewMigratedPGTestDB(t)
	if db == nil {
		return nil
	}

	options := make([]test.Option, 0, len(opts)+1)
	options = append(options, test.WithDB(db))
	options = append(options, opts...)
	return test.New(t, options...)
}

// MigratedTemplateName 返回当前 schema 摘要对应的 PG 模板库名。
//
// 供测试断言「夹具确实复用模板库克隆」；本地 PG 不可用时随 NewMigratedPGTestDB
// 的约定返回空串并跳过。
func MigratedTemplateName(t *testing.T) string {
	t.Helper()

	name, err := ensureTemplateDB(localPGEndpoint())
	if err != nil {
		if !errors.Is(err, testenv.ErrPGUnavailable) {
			t.Fatalf("构造模板测试库失败：%v", err)
		}
		FailIfRequiredPG(t, err)
		t.Skipf("本地 PostgreSQL 不可用，跳过测试：%v", err)
		return ""
	}
	return name
}
