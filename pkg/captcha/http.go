package captcha

import (
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// HTTPServe 是通用验证码 HTTP 出口：只产出验证码事实，路由/豁免/限流归应用装配。
func HTTPServe(c *web.Ctx) {
	c.NoStore()
	svc := Get()
	id, image, err := svc.GenerateImage(c.Context())
	if err != nil {
		response.ErrorAuto(c, web.ErrorStatus(err), "captcha", err)
		return
	}
	response.Success(c, map[string]any{
		"captcha_id":     id,
		"captcha_image":  image,
		"expire_seconds": svc.ExpireSeconds(),
	})
}
