package navigationhttp

import (
	"net/http"

	navigationdto "go_wp/internal/module/navigation/dto"
	navigationenums "go_wp/internal/module/navigation/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/web"
)

// DeleteBulk 是批量删除的独立端点：标准表单，ids 重复提交。
//
// 控制器只做表单绑定与“至少有一个值”的基础校验；空串、非法 uuid、不存在项和
// 跨工程批量都由 service 统一判定并整批拒绝，控制器不先过滤/去重，避免把非法项
// 悄悄丢掉后变成一次部分提交。
func (h *Handle) DeleteBulk(c *web.Ctx) (web.Result, error) {
	c.SetHeader("Cache-Control", "no-store")
	form, err := binding.Form[navigationdto.BulkDeleteForm](c)
	if err != nil || len(form.IDs) == 0 {
		return nil, facing.WithStatus(navigationenums.Err(navigationenums.ErrInvalidParam), http.StatusBadRequest)
	}
	if err := h.svc.BulkDelete(c.Request().Context(), &navigationdto.BulkDeleteReq{IDs: form.IDs}); err != nil {
		return nil, err
	}
	return web.Success(), nil
}
