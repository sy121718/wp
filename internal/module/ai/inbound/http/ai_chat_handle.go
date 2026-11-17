package aihttp

import (
	"github.com/gin-gonic/gin"

	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/response"
	pageview "go_wp/pkg/view"
)

// Chat 开启一段新对话并把结果按 JSON 返回。
//
// 会话续写走 SessionHandle.Send：这里把 SessionID 清零，语义是「新开一段」。
func (h *Handle) Chat(c *gin.Context) {
	req, err := binding.ParseForm[aidto.ChatReq](c)
	if err != nil {
		pageview.FailParam(c, "ai")
		return
	}
	req.UserID = userID(c)
	req.SessionID = 0
	result, err := h.svc.Chat(c.Request.Context(), req)
	if err != nil {
		aiErrExit(c, err)
		return
	}
	response.Success(c, result)
}
