package aihttp

import (
	aicontract "go_wp/internal/module/ai/contract"
	aimodel "go_wp/internal/module/ai/model"
	aiservice "go_wp/internal/module/ai/service"
	sysconfigcontract "go_wp/internal/module/sysconfig/contract"
	"go_wp/pkg/mcp"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/wiring"
)

// Assemble 是 ai 模块的装配入口。
//
// 权限目录与系统配置来自别的模块，路由绑定索引由装配入口在全部路由登记后
// 写入同一个槽：这里只交出槽地址，不提前截取未完成的索引。
func Assemble(caps *wiring.Caps) {
	bindings := wiring.Must[*wiring.Slot[*mw.PermIndex]](caps, wiring.KeyAIBindings)
	dir := wiring.Must[aicontract.PermDirectory](caps, wiring.KeyPermDirectory)
	sysCfg := wiring.Must[sysconfigcontract.Service](caps, wiring.KeySysConfigService)

	svc := SetupAIRoutes(wiring.AuthorizedAPI(caps), wiring.AdminPages(caps), wiring.DB(caps),
		wiring.Tools(caps), wiring.Router(caps), sysCfg, dir, &bindings.V)
	caps.Provide(aicontract.CapAIService, svc)

	// 写工具的幂等存储：表在 ai 模块，实现也在 ai 模块，别的模块只按接口取用。
	store := aiservice.NewToolIdempotencyStore(aimodel.NewToolIdempotencyModel(wiring.DB(caps)))
	caps.Provide(aicontract.CapIdempotencyStore, mcp.IdempotencyStore(store))
}
