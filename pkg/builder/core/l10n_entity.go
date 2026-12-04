package core

import (
	"go_wp/pkg/l10n"
	"strings"
)

// CurrentEntity 返回渲染栈顶实体；空栈返回零值。
func (c *RenderContext) CurrentEntity() l10n.EntityRef {
	if c == nil || len(c.EntityStack) == 0 {
		return l10n.EntityRef{}
	}
	return c.EntityStack[len(c.EntityStack)-1]
}

// InBlockEntity 报告实体栈顶是否全局块：块内节点渲染时 ID 带克隆前缀。
func (c *RenderContext) InBlockEntity() bool {
	if c == nil || len(c.EntityStack) == 0 {
		return false
	}
	return c.EntityStack[len(c.EntityStack)-1].Type == l10n.EntityBlock
}

// blockCloneSeparator 是全局块克隆 ID 的分隔符：「外层节点ID + -b- + 块内原始ID」。
const blockCloneSeparator = "-b-"

// OriginalBlockNodeID 把块内克隆 ID 还原成块文档里的原始节点 ID。
func OriginalBlockNodeID(id string) string {
	i := strings.LastIndex(id, blockCloneSeparator)
	if i < 0 {
		return id
	}
	return id[i+len(blockCloneSeparator):]
}

// EnterEntity 压入实体并返回退出函数，供嵌套区块展开时成对使用。
func (c *RenderContext) EnterEntity(ref l10n.EntityRef) func() {
	if c == nil {
		return func() {}
	}
	if ref.Empty() {
		return func() {}
	}
	c.EntityStack = append(c.EntityStack, ref)
	return func() {
		if n := len(c.EntityStack); n > 0 {
			c.EntityStack = c.EntityStack[:n-1]
		}
	}
}
