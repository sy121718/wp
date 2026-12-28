package aiworkspace

import (
	aihttp "go_wp/internal/module/ai/inbound/http"
	knowledgehttp "go_wp/internal/module/knowledge/inbound/http"
	skillhttp "go_wp/internal/module/skill/inbound/http"
	"go_wp/pkg/modulekit"
)

// PersonalManifests 是个人工作台的模块增量。宿主继续提供账号、权限和公共数据。
func PersonalManifests() []modulekit.Manifest {
	return []modulekit.Manifest{aihttp.PersonalManifest(), knowledgehttp.PersonalManifest(), skillhttp.PersonalManifest()}
}
