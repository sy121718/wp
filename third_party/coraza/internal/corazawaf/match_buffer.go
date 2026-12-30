package corazawaf

import (
	"github.com/corazawaf/coraza/v3/internal/corazarules"
	"github.com/corazawaf/coraza/v3/types"
)

// 匹配数据随事务存活，阶段之间及链规则重入期间都不能覆盖。仅为常见
// 数量保留空间，超出部分照常分配。与查询变量的短期 FieldBuffer 分开。
type matchBuffer struct {
	data           [96]corazarules.MatchData
	single         [96]types.MatchData
	rules          [72]corazarules.MatchedRule
	list           [72]types.MatchedRule
	used, recorded int
	published      bool
}

func (tx *Transaction) newMatchData(values *[]types.MatchData, reuse bool) *corazarules.MatchData {
	if !reuse {
		return new(corazarules.MatchData)
	}
	if tx.matches == nil {
		// 首次借用前可能已通过 MatchRule 发布过独立列表。此后追加的
		// 临时记录不能落入旧列表可重新切片访问的剩余容量中。
		n := len(tx.matchedRules)
		tx.matchedRules = tx.matchedRules[:n:n]
		tx.matches = new(matchBuffer)
	}
	b := tx.matches
	if b.used == len(b.data) {
		return new(corazarules.MatchData)
	}
	i := b.used
	b.used++
	if len(*values) == 0 {
		// 只借一个槽。追加链结果或多值时必须扩容，不能写入下一条记录。
		*values = b.single[i : i : i+1]
	}
	return &b.data[i]
}

func (b *matchBuffer) newRule() *corazarules.MatchedRule {
	if b == nil || b.recorded == len(b.rules) {
		return new(corazarules.MatchedRule)
	}
	b.recorded++
	return &b.rules[b.recorded-1]
}

// 未成链的临时命中及标记无需保留到下一条规则。
func (b *matchBuffer) rewind(start int) {
	clear(b.data[start:b.used])
	clear(b.single[start:b.used])
	b.used = start
}

// 对外发布的切片、命中规则及其明细可能在 Close 后继续使用，整体移交
// 所有权。没有发布时清空全部已用槽，包括异常退出和列表扩容前的旧引用。
func (tx *Transaction) resetMatches() {
	if b := tx.matches; b != nil {
		if b.published {
			tx.matches = nil
		} else {
			b.rewind(0)
			clear(b.rules[:b.recorded])
			clear(b.list[:min(len(tx.matchedRules), len(b.list))])
			b.recorded = 0
		}
	}
	tx.matchedRules = nil

	clear(tx.targets)
	tx.targets = tx.targets[:0]
	if len(tx.ruleRemoveTargetByID) > 64 {
		tx.ruleRemoveTargetByID = nil
	} else {
		clear(tx.ruleRemoveTargetByID)
	}
}

// MatchedRuleMetadata 只公开规则自身的元数据，不借出事务的命中明细。
func (tx *Transaction) MatchedRuleMetadata(yield func(types.RuleMetadata) bool) {
	for _, match := range tx.matchedRules {
		if !yield(match.Rule()) {
			return
		}
	}
}
