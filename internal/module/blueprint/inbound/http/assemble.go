package blueprinthttp

import (
	blueprintcontract "go_wp/internal/module/blueprint/contract"
	"go_wp/pkg/wiring"
)

// Assemble 是 blueprint 模块的装配入口：构造本模块、挂自己的路由、把能力交出去。
func Assemble(caps *wiring.Caps) {
	svc := SetupBlueprintRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps))
	caps.Provide(blueprintcontract.CapBlueprintService, svc)
}
