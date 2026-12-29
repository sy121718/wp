package artifacthttp

import (
	artifactenums "go_wp/internal/module/artifact/enums"
	artifactservice "go_wp/internal/module/artifact/service"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
)

// ArtifactDeps 是 artifact 模块构造与挂载所需的依赖。
type ArtifactDeps struct {
	Platform *platform.Platform
}

// ArtifactModule 是 artifact 模块的装配结果。
type ArtifactModule struct {
	Service *artifactservice.Service

	platform *platform.Platform
}

// NewArtifactModule 构造 artifact 服务。
func NewArtifactModule(d ArtifactDeps) *ArtifactModule {
	return &ArtifactModule{Service: artifactservice.NewService(d.Platform.DB), platform: d.Platform}
}

// Setup 是 artifact 模块唯一入口。
func (m *ArtifactModule) Setup() {
	if m == nil || m.Service == nil || m.platform == nil || m.platform.API == nil {
		return
	}
	group := m.platform.API.Group("/artifact", mw.SessionAuthMiddleware()).Scene("artifact").JSON()
	group.GET("/detail", ArtifactDetail(m.Service)).OnSuccess(artifactenums.MsgArtifactFound)
}
