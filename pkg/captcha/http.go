package captcha

import (
	"go_wp/pkg/response"
	"go_wp/pkg/web"
)

// HTTPServe 是通用验证码 HTTP 出口：只产出验证码事实，路由/豁免/限流归应用装配。
func HTTPServe(c *web.Ctx) {
	c.SetHeader("Cache-Control", "no-store")
	svc := Get()
	id, image := svc.GenerateImage()
	response.Success(c, map[string]any{
		"captcha_id":     id,
		"captcha_image":  image,
		"expire_seconds": svc.ExpireSeconds(),
	})
}
