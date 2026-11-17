package artifacthttp

import (
	"gorm.io/gorm"

	"go_wp/internal/middleware/builtin"
	artifactservice "go_wp/internal/module/artifact/service"
	"go_wp/pkg/platform"
)

// ArtifactConfig 是 artifact 模块构造自身所需的依赖。
type ArtifactConfig struct {
	DB *gorm.DB
}

// ArtifactModule 是 artifact 模块的装配结果。
type ArtifactModule struct {
	Service *artifactservice.Service
}

// NewArtifactModule 构造 artifact 服务。
func NewArtifactModule(c ArtifactConfig) *ArtifactModule {
	return &ArtifactModule{Service: artifactservice.NewService(c.DB)}
}

// Setup 是 artifact 模块唯一入口。
func (m *ArtifactModule) Setup(p *platform.Platform) {
	if p == nil || m == nil || m.Service == nil || p.API == nil {
		return
	}
	group := p.API.Group("/artifact", builtin.SessionAuthMiddleware())
	group.GET("/detail", ArtifactDetail(m.Service))
}
