package aihttp

import (
	aidto "go_wp/internal/module/ai/dto"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

// Chat 开启一段新对话并把结果按 JSON 返回。
//
// 会话续写走 SessionHandle.Send：这里把 SessionID 清零，语义是「新开一段」。
func (h *Handle) Chat(c *web.Ctx) (any, error) {
	req, err := binding.Form[aidto.ChatReq](c)
	if err != nil {
		return nil, err
	}

	req.UserID = userID(c)
	req.SessionID = 0
	ctx := c.Request().Context()

	result, err := h.svc.Chat(ctx, req)
	if err != nil {
		return nil, aiErrFact(err)
	}

	return result, nil
}
