package aienums

import (
	"net/http"

	"go_wp/pkg/facing"
)

// WorkbenchUnavailable 表示工作台依赖未装配，与会话本身不可聊天的请求错误共用提示。
func WorkbenchUnavailable() error {
	return facing.WithStatus(facing.New(ErrSessionChatUnavailable), http.StatusServiceUnavailable)
}
