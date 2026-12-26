package view

import (
	"go_wp/pkg/web"
)

func FailScene(c *web.Ctx, scene string, err error) {
	FailStatus(c, web.ErrorStatus(err), scene, err)
}
