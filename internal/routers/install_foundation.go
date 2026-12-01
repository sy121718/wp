package routers

import (
	"context"

	adminhttp "go_wp/internal/module/admin/inbound/http"
	"go_wp/internal/module/admin/outbound/assignables"
	artifacthttp "go_wp/internal/module/artifact/inbound/http"
	blueprinthttp "go_wp/internal/module/blueprint/inbound/http"
	buildhttp "go_wp/internal/module/build/inbound/http"
	knowledgehttp "go_wp/internal/module/knowledge/inbound/http"
	mailhttp "go_wp/internal/module/mail/inbound/http"
	mediahttp "go_wp/internal/module/media/inbound/http"
	projecthttp "go_wp/internal/module/project/inbound/http"
	publicationhttp "go_wp/internal/module/publication/inbound/http"
	skillhttp "go_wp/internal/module/skill/inbound/http"
	sysconfighttp "go_wp/internal/module/sysconfig/inbound/http"
	userhttp "go_wp/internal/module/user/inbound/http"
	webhookhttp "go_wp/internal/module/webhook/inbound/http"
	"go_wp/pkg/i18n"
	"go_wp/pkg/logger"
)

func (a *assembly) installFoundation(w *moduleWiring) {
	db := a.db

	w.admin = adminhttp.NewAdminModule(adminhttp.AdminConfig{DB: db})
	a.attachAdminGroups(w)
	w.assignables = assignables.New(w.admin.Service)

	w.projects = projecthttp.NewProjectModule(projecthttp.ProjectDeps{Core: w.core})
	projects := w.projects.Service
	w.core.Projects = projects

	w.knowledge = knowledgehttp.NewKnowledgeModule(knowledgehttp.KnowledgeConfig{DB: db, Projects: projects})
	w.skill = skillhttp.NewSkillModule(skillhttp.SkillConfig{DB: db, Knowledge: w.knowledge.Service, Projects: projects})
	w.artifacts = artifacthttp.NewArtifactModule(artifacthttp.ArtifactConfig{DB: db})
	w.publications = publicationhttp.NewPublicationModule(publicationhttp.PublicationConfig{DB: db})
	w.media = mediahttp.NewMediaModule(mediahttp.MediaDeps{Core: w.core})
	w.blueprints = blueprinthttp.NewBlueprintModule(blueprinthttp.BlueprintConfig{DB: db})
	w.builds = buildhttp.NewBuildModule(buildhttp.BuildConfig{DB: db})
	w.mail = mailhttp.NewMailModule(mailhttp.MailConfig{DB: db, Secret: w.secret, Assignables: w.assignables})
	w.webhooks = webhookhttp.NewWebhookModule(webhookhttp.WebhookConfig{DB: db, Secret: w.secret})

	w.users = userhttp.NewUserModule(userhttp.UserDeps{
		Core: w.core, Mail: w.mail.Service, SiteName: w.appName,
	})
	w.sysconfig = sysconfighttp.NewSysConfigModule(sysconfighttp.SysConfigConfig{
		DB: db,
		OnChanged: func() {
			i18n.Invalidate()
			if w.pageSvc == nil {
				return
			}
			if err := w.pageSvc.MarkStaleForI18n(context.Background()); err != nil {
				logger.Scene("sysconfig").Error(err, "系统配置保存后标记全站待重建失败")
			}
		},
	})
}
