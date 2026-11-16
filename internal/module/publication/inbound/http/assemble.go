package pubhttp

import (
	pubcontract "go_wp/internal/module/publication/contract"
	"go_wp/pkg/wiring"
)

// Assemble 是 publication 模块的装配入口：构造本模块、挂自己的路由、把能力交出去。
//
// SEO 审计入口在 publication_router.go 内部随 Setup 一起登记，这里不再单独接线。
func Assemble(caps *wiring.Caps) {
	svc := SetupPublicationRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps))
	caps.Provide(pubcontract.CapPublicationService, svc)
}
