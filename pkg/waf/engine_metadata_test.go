package waf

import (
	"slices"
	"testing"

	"github.com/corazawaf/coraza/v3/types"
)

type metadataRule struct {
	types.RuleMetadata
	id int
}

func (r metadataRule) ID() int { return r.id }

type metadataHit struct {
	types.MatchedRule
	rule metadataRule
}

func (h metadataHit) Rule() types.RuleMetadata { return h.rule }

type metadataTransaction struct {
	types.Transaction
	hits []types.MatchedRule
}

func (tx metadataTransaction) MatchedRules() []types.MatchedRule { return tx.hits }

type projectedTransaction struct {
	metadataTransaction
	visited int
}

func (tx *projectedTransaction) MatchedRules() []types.MatchedRule {
	panic("只读元数据路径不应获取完整事务命中")
}

func (tx *projectedTransaction) MatchedRuleMetadata(yield func(types.RuleMetadata) bool) {
	for _, hit := range tx.hits {
		tx.visited++
		if !yield(hit.Rule()) {
			return
		}
	}
}

func TestMatchedRuleMetadataOrderAndEarlyStop(t *testing.T) {
	base := metadataTransaction{}
	for _, id := range []int{9, 4, 4, 5} {
		base.hits = append(base.hits, metadataHit{rule: metadataRule{id: id}})
	}
	local := &projectedTransaction{metadataTransaction: base}
	for _, tx := range []types.Transaction{base, local} {
		var ids []int
		for rule := range matchedRuleMetadata(tx) {
			ids = append(ids, rule.ID())
			if len(ids) == 3 {
				break
			}
		}
		if !slices.Equal(ids, []int{9, 4, 4}) {
			t.Fatalf("事务 %T 的命中顺序或早停不符，实际 %v", tx, ids)
		}
	}
	if local.visited != 3 {
		t.Fatalf("元数据路径访问 %d 项，应为 3 项", local.visited)
	}
}
