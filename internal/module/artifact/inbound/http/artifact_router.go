package artifacthttp

import (
	"go_wp/internal/appcore"
	"go_wp/internal/middleware/builtin"
	artifactservice "go_wp/internal/module/artifact/service"
)

// ArtifactDeps 是 artifact 模块构造与挂载所需的依赖。
type ArtifactDeps struct {
	Core *appcore.Core
}

// ArtifactModule 是 artifact 模块的装配结果。
type ArtifactModule struct {
	Service *artifactservice.Service

	core *appcore.Core
}

// NewArtifactModule 构造 artifact 服务。
func NewArtifactModule(d ArtifactDeps) *ArtifactModule {
	return &ArtifactModule{Service: artifactservice.NewService(d.Core.DB), core: d.Core}
}

// Setup 是 artifact 模块唯一入口。
func (m *ArtifactModule) Setup() {
	if m == nil || m.Service == nil || m.core == nil || m.core.Platform == nil || m.core.API == nil {
		return
	}
	group := m.core.API.Group("/artifact", builtin.SessionAuthMiddleware())
	group.GET("/detail", ArtifactDetail(m.Service))
}
