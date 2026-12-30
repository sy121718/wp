// go_wp 新增的请求内临时匹配缓冲。
// SPDX-License-Identifier: Apache-2.0

package collections

import (
	"regexp"

	"github.com/corazawaf/coraza/v3/collection"
	"github.com/corazawaf/coraza/v3/internal/corazarules"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/corazawaf/coraza/v3/types/variables"
)

// FieldBuffer 只承载一次规则变量查询的临时结果。公开查询传 nil，始终返回独立快照。
type FieldBuffer struct {
	data [12]corazarules.MatchData
	refs [12]types.MatchData
	used int
}

func (b *FieldBuffer) alloc(n int) ([]corazarules.MatchData, []types.MatchData) {
	if b == nil || n > len(b.data)-b.used {
		return make([]corazarules.MatchData, n), make([]types.MatchData, n)
	}
	// 请求头还要查询合并值，两次查询必须分配互不覆盖的区间。
	i := b.used
	b.used += n
	return b.data[i:b.used:b.used], b.refs[i:b.used:b.used]
}

// Reset 解除临时结果对请求内容的引用。
func (b *FieldBuffer) Reset() {
	clear(b.data[:b.used])
	clear(b.refs[:b.used])
	b.used = 0
}

// Single 返回单值或计数结果。
func (b *FieldBuffer) Single(variable variables.RuleVariable, key, value string) []types.MatchData {
	buf, result := b.alloc(1)
	buf[0] = corazarules.MatchData{Variable_: variable, Key_: key, Value_: value}
	result[0] = &buf[0]
	return result
}

func (b *FieldBuffer) FindAll(c collection.Collection) []types.MatchData {
	switch m := c.(type) {
	case *Single:
		return b.Single(m.variable, "", m.data)
	case *Map:
		return m.findAll(b)
	case *NamedCollection:
		return m.findAll(b)
	case *NamedCollectionNames:
		return m.findAll(b)
	default:
		return c.FindAll()
	}
}

func (b *FieldBuffer) FindString(c collection.Keyed, key string) []types.MatchData {
	switch m := c.(type) {
	case *Map:
		return m.findString(key, b)
	case *NamedCollection:
		return m.findString(key, b)
	case *NamedCollectionNames:
		return m.findString(key, b)
	default:
		return c.FindString(key)
	}
}

func (b *FieldBuffer) FindRegex(c collection.Keyed, key *regexp.Regexp) []types.MatchData {
	switch m := c.(type) {
	case *Map:
		return m.findRegex(key, b)
	case *NamedCollection:
		return m.findRegex(key, b)
	case *NamedCollectionNames:
		return m.findRegex(key, b)
	default:
		return c.FindRegex(key)
	}
}
