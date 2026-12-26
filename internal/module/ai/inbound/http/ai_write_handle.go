package aihttp

import (
	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/web"
)

const aiErrScene = "ai"

// aiWriteResultTemplate 是「操作成功」结论片段。
const aiWriteResultTemplate = "admin/ai/components/ai_write_result.html"

// userID 取认证上下文里的操作人，读不到时为 0（由 service 按缺身份拒绝）。
func userID(c *web.Ctx) int64 {
	return int64(builtin.CurrentUserID(c))
}
