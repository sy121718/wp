package mediahttp

import (
	mediacontract "go_wp/internal/module/media/contract"
	"go_wp/pkg/wiring"
)

// Assemble 是 media 模块的装配入口：构造本模块、挂自己的路由、把能力交出去。
//
// 装配层只按顺序调用各模块的 Assemble，不再知道 media 内部怎么组装。
func Assemble(caps *wiring.Caps) {
	svc, tasks := SetupMediaRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps))
	caps.Provide(mediacontract.CapMediaService, svc)
	caps.AddTasks(tasks...)
}
