package artifacthttp

import (
	artifactcontract "go_wp/internal/module/artifact/contract"
	"go_wp/pkg/wiring"
)

// Assemble 是 artifact 模块的装配入口：构造本模块、挂自己的路由、把能力交出去。
//
// 装配层不再知道产物模块内部怎么组装；需要产物能力的模块从容器里取
// artifact.ArtifactService。
func Assemble(caps *wiring.Caps) {
	svc := SetupArtifactRoutes(wiring.AuthorizedAPI(caps), wiring.DB(caps))
	caps.Provide(artifactcontract.CapArtifactService, svc)
}
