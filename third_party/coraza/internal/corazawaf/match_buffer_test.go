package corazawaf

import (
	"reflect"
	"regexp"
	"strconv"
	"testing"

	"github.com/corazawaf/coraza/v3/experimental/plugins/plugintypes"
	"github.com/corazawaf/coraza/v3/internal/corazarules"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/corazawaf/coraza/v3/types/variables"
)

type matchBufferOperator func(*Transaction, string) bool

func (f matchBufferOperator) Evaluate(tx plugintypes.TransactionState, s string) bool {
	return f(tx.(*Transaction), s)
}

func matchBufferRule(t *testing.T, id int) *Rule {
	t.Helper()
	r := NewRule()
	r.ID_, r.Phase_ = id, types.PhaseRequestHeaders
	if err := r.AddVariable(variables.ArgsGet, "item", false); err != nil {
		t.Fatal(err)
	}
	r.SetOperator(matchBufferOperator(func(*Transaction, string) bool { return true }), "test", "")
	return r
}

func closeMatchTransaction(t *testing.T, tx *Transaction) {
	t.Helper()
	if err := tx.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMatchBufferOverflowAndReset(t *testing.T) {
	waf := NewWAF()
	for _, count := range []int{72, 73, 96, 97, 160} {
		tx := waf.NewTransaction()
		item := strconv.Itoa(count)
		tx.AddGetRequestArgument("item", item)
		for i := range count {
			r := matchBufferRule(t, i+1)
			r.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
		}
		b := tx.matches
		if b == nil || b.recorded != min(len(b.rules), count) || b.used != min(len(b.data), count) {
			t.Fatalf("命中 %d 条时工作区容量异常", count)
		}
		if len(tx.matchedRules) != count {
			t.Fatalf("命中 %d 条，实际记录 %d 条", count, len(tx.matchedRules))
		}
		for i, mr := range tx.matchedRules {
			data := mr.MatchedDatas()
			if mr.Rule().ID() != i+1 || mr.TransactionID() != tx.id || len(data) != 1 || data[0].Value() != item || cap(data) != 1 {
				t.Fatalf("规则 %d 出现跨请求或邻槽污染", i+1)
			}
		}
		seen := 0
		tx.MatchedRuleMetadata(func(m types.RuleMetadata) bool {
			seen++
			if m.ID() != seen {
				t.Fatalf("元数据顺序错误，得到 %d", m.ID())
			}
			return seen < 3
		})
		if seen != 3 || b.published {
			t.Fatal("只读遍历未及时停止或泄露了可复用数据")
		}
		closeMatchTransaction(t, tx)
		if tx.matches != b || !reflect.ValueOf(*b).IsZero() || tx.matchedRules != nil {
			t.Fatal("关闭后保留了旧的规则、请求或匹配引用")
		}
	}
}

func TestMatchBufferPublishedChain(t *testing.T) {
	waf := NewWAF()
	tx := waf.NewTransaction()
	tx.AddGetRequestArgument("item", "first")
	tx.AddGetRequestArgument("item", "second")
	parent, link := matchBufferRule(t, 17), matchBufferRule(t, 18)
	parent.Chain, parent.HasChain = link, true
	parent.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	held := tx.MatchedRules()
	if len(held) != 1 || tx.matches == nil || !tx.matches.published {
		t.Fatal("调用方未取得完整命中快照")
	}
	next := matchBufferRule(t, 19)
	next.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	closeMatchTransaction(t, tx)
	if tx.matches != nil {
		t.Fatal("公开结果仍留在事务池中")
	}

	other := waf.NewTransaction()
	other.AddGetRequestArgument("item", "other")
	next.Evaluate(types.PhaseRequestHeaders, other, other.transformationCache)
	closeMatchTransaction(t, other)
	if held[0].Rule().ID() != 17 || len(held[0].MatchedDatas()) != 4 {
		t.Fatal("规则链的公开结果丢失")
	}
	for i, m := range held[0].MatchedDatas() {
		if m.ChainLevel() != i/2 || m.Value() != []string{"first", "second"}[i%2] {
			t.Fatalf("链式多值匹配被覆盖，位置 %d，得到 %v", i, m)
		}
	}
}

func TestMatchBufferCallbackAndAudit(t *testing.T) {
	waf := NewWAF()
	var held []types.MatchedRule
	waf.ErrorLogCb = func(m types.MatchedRule) { held = append(held, m) }
	tx := waf.NewTransaction()
	tx.AuditLogParts = types.AuditLogParts{types.AuditLogPartRulesMatched}
	tx.AddGetRequestArgument("item", "retained")
	plain := matchBufferRule(t, 11)
	plain.Audit = true
	plain.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	logged := matchBufferRule(t, 12)
	logged.Log, logged.HasChain, logged.Chain = true, true, matchBufferRule(t, 13)
	logged.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	external := &corazarules.MatchData{Message_: "external", Value_: "original"}
	tx.MatchRule(logged, []types.MatchData{external})
	audit := tx.AuditLog()
	b := tx.matches
	closeMatchTransaction(t, tx)
	if b == nil || !reflect.ValueOf(*b).IsZero() {
		t.Fatal("独立日志回调占用了可复用槽")
	}
	if len(held) != 2 || len(held[0].MatchedDatas()) != 2 || held[0].MatchedDatas()[1].Value() != "retained" ||
		held[1].MatchedDatas()[0] != external || held[1].Message() != "external" || external.Value() != "original" {
		t.Fatal("回调引用或调用方传入的明细在关闭后丢失")
	}
	if rows := audit.Messages(); len(rows) != 4 || rows[0].Data().ID() != 11 || rows[3].Message() != "external" {
		t.Fatal("审计日志在回收后丢失或顺序变化")
	}
}

func TestMatchBufferReentryAndPanic(t *testing.T) {
	tx := NewWAF().NewTransaction()
	tx.AddGetRequestArgument("item", "value")
	outer, child, inner := matchBufferRule(t, 31), matchBufferRule(t, 32), matchBufferRule(t, 33)
	outer.HasChain, outer.Chain = true, child
	child.SetOperator(matchBufferOperator(func(tx *Transaction, _ string) bool {
		inner.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
		return false
	}), "nested", "")
	outer.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	if len(tx.matchedRules) != 1 || tx.matchedRules[0].Rule().ID() != 33 {
		t.Fatal("外层规则未成链时丢弃了重入命中")
	}
	// 连续失败的链不能一直消耗工作区，也不能回退到已提交的命中槽。
	child.SetOperator(matchBufferOperator(func(*Transaction, string) bool { return false }), "miss", "")
	start := tx.matches.used
	for range 110 {
		outer.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	}
	if tx.matches.used != start || tx.matchedRules[0].MatchedDatas()[0].Value() != "value" {
		t.Fatal("未成链的临时命中污染了后续规则")
	}
	child.SetOperator(matchBufferOperator(func(*Transaction, string) bool { panic("test") }), "panic", "")
	func() {
		defer func() {
			if recover() != "test" {
				t.Fatal("未触发预期的插件异常")
			}
		}()
		outer.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	}()
	b := tx.matches
	closeMatchTransaction(t, tx)
	if !reflect.ValueOf(*b).IsZero() || tx.fieldsInUse {
		t.Fatal("异常退出后仍保留命中或临时字段")
	}
}

func TestMatchBufferTargetExclusions(t *testing.T) {
	waf := NewWAF()
	rx := regexp.MustCompile("^private$")
	for _, n := range []int{48, 49, 64, 65} {
		tx := waf.NewTransaction()
		for id := 1; id <= n; id++ {
			tx.RemoveRuleTargetByID(id, variables.ArgsGet, "item", nil)
		}
		tx.RemoveRuleTargetByID(1, variables.ArgsGet, "item", nil)
		tx.RemoveRuleTargetByID(1, variables.ArgsGet, "", rx)
		if len(tx.ruleRemoveTargetByID[1]) != 2 || tx.ruleRemoveTargetByID[1][1].KeyRx != rx || tx.ruleRemoveTargetByID[2][0].KeyStr != "item" {
			t.Fatal("排除项未去重或扩容改写了邻项")
		}
		tx.AddGetRequestArgument("item", "value")
		matchBufferRule(t, n).Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
		matchBufferRule(t, n+1).Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
		if len(tx.matchedRules) != 1 || tx.matchedRules[0].Rule().ID() != n+1 {
			t.Fatalf("第 %d 条规则的排除范围错误", n)
		}
		held := tx.targets
		closeMatchTransaction(t, tx)
		if len(tx.ruleRemoveTargetByID) != 0 || (tx.ruleRemoveTargetByID == nil) != (n > 64) || len(tx.targets) != 0 || len(held) != 48 {
			t.Fatalf("排除项清理或容量边界错误，数量 %d", n)
		}
		for _, target := range held {
			if !reflect.ValueOf(target).IsZero() {
				t.Fatal("排除项仍持有旧参数")
			}
		}
	}
}

// 调用方可能保留工作区启用前的切片，并通过剩余容量访问后续元素。
func TestMatchBufferEarlierPublicSlice(t *testing.T) {
	for _, count := range []int{0, 3} {
		tx := NewWAF().NewTransaction()
		tx.matchedRules = make([]types.MatchedRule, 0, 4)
		for range count {
			tx.MatchRule(NewRule(), []types.MatchData{&corazarules.MatchData{Value_: "external"}})
		}
		before := tx.MatchedRules()
		if len(before) != count || cap(before) != 4 {
			t.Fatal("测试未构造带剩余容量的旧列表")
		}
		tx.AddGetRequestArgument("item", "private")
		matchBufferRule(t, 18).Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
		if len(tx.matchedRules) != count+1 || tx.matchedRules[count].MatchedDatas()[0].Value() != "private" {
			t.Fatal("启用工作区后丢失命中")
		}
		if before[:cap(before)][count] != nil {
			t.Fatal("早先公开的列表可读取后续事务工作区")
		}
		closeMatchTransaction(t, tx)
		for _, m := range before {
			if m.MatchedDatas()[0].Value() != "external" {
				t.Fatal("关闭时覆盖了早先公开的数据")
			}
		}
	}
}

func TestMatchBufferCallbackPanicAfterLogChange(t *testing.T) {
	waf := NewWAF()
	var held types.MatchedRule
	waf.ErrorLogCb = func(m types.MatchedRule) {
		held = m
		panic("log")
	}
	tx := waf.NewTransaction()
	tx.AddGetRequestArgument("item", "snapshot")
	r := matchBufferRule(t, 91)
	r.SetOperator(matchBufferOperator(func(*Transaction, string) bool {
		r.Log = true
		return true
	}), "change", "")
	func() {
		defer func() {
			if recover() != "log" {
				t.Fatal("未触发日志异常")
			}
		}()
		r.Evaluate(types.PhaseRequestHeaders, tx, tx.transformationCache)
	}()
	closeMatchTransaction(t, tx)
	if tx.matches != nil || held == nil || held.Rule().ID() != 91 || held.MatchedDatas()[0].Value() != "snapshot" {
		t.Fatal("日志设置变更或回调异常后仍回收了已公开数据")
	}
}
