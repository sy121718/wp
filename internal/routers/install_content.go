package routers

import (
	"github.com/gin-gonic/gin"

	blockhttp "go_wp/internal/module/block/inbound/http"
	contenthttp "go_wp/internal/module/content/inbound/http"
	contenttemplatehttp "go_wp/internal/module/contenttemplate/inbound/http"
	ctports "go_wp/internal/module/contenttemplate/outbound/ports"
	i18nhttp "go_wp/internal/module/i18n/inbound/http"
	masterdatahttp "go_wp/internal/module/masterdata/inbound/http"
	navigationhttp "go_wp/internal/module/navigation/inbound/http"
	pagehttp "go_wp/internal/module/page/inbound/http"
	pageservice "go_wp/internal/module/page/service"
	presentationhttp "go_wp/internal/module/presentation/inbound/http"
	presentationservice "go_wp/internal/module/presentation/service"
	"go_wp/internal/module/sysconfig/outbound/checkoutcountries"
	userhttp "go_wp/internal/module/user/inbound/http"
)

func (a *assembly) installContentCore(w *moduleWiring) {
	db := a.db
	projects := w.projects.Service

	w.masterdata = masterdatahttp.NewMasterDataModule(masterdatahttp.MasterDataConfig{DB: db, Projects: projects})
	contentMod, err := contenthttp.NewContentModule(contenthttp.ContentConfig{
		DB: db, Invalidator: a.fanout,
	})
	if err != nil {
		panic(err)
	}
	w.content = contentMod
	w.templates = contenttemplatehttp.NewContentTemplateModule(contenttemplatehttp.ContentTemplateConfig{
		DB: db, Projects: projects, Entities: contentMod.Entities,
	})
	w.blocks = blockhttp.NewBlockModule(blockhttp.BlockConfig{DB: db, Projects: projects})
	w.navigation = navigationhttp.NewNavigationModule(navigationhttp.NavigationConfig{DB: db, Projects: projects})
}

func (a *assembly) installPublishing(w *moduleWiring) {
	db := a.db
	projects := w.projects.Service
	settings := w.sysconfig.Service
	countries := checkoutcountries.New(settings)

	w.page = pagehttp.NewPageModule(pagehttp.PageDeps{
		DB:           db,
		Artifacts:    w.artifacts.Service,
		Publications: w.publications.Service,
		Projects:     projects,
		Blocks:       w.blocks.Service,
		Collections:  w.content.Collections,
		Navigation:   w.navigation.Service,
		Media:        w.media.Service,
		PageLinkDeps: pageservice.PageLinkDeps{
			Blueprints:        w.blueprints.Service,
			BuildQueue:        w.builds.Service,
			Products:          w.products.Service,
			StructureTemplate: ctports.NewStructureTemplate(w.templates.Service),
			CheckoutCountries: countries.Countries,
		},
	})
	w.pageSvc = w.page.Service
	w.publications.Service.SetPagePathKinds(w.pageSvc)

	w.i18n = i18nhttp.NewModule(i18nhttp.Deps{Pages: w.pageSvc, Dict: settings})

	w.presentations = presentationhttp.NewPresentationModule(presentationhttp.PresentationDeps{
		DB:           db,
		Templates:    w.templates.Service,
		Entities:     w.content.Entities,
		Projects:     projects,
		Blocks:       w.blocks.Service,
		Publications: w.publications.Service,
		LinkPage:     w.page.LinkPage(),
		PresentationLinkDeps: presentationservice.PresentationLinkDeps{
			Page:              w.pageSvc,
			BuildQueue:        w.builds.Service,
			MediaProbe:        w.media.Service.ProbeImageVariants,
			CheckoutCountries: countries.Countries,
			Collections:       w.content.Collections,
			Products:          w.products.Service,
			Navigation:        w.navigation.Service,
		},
		SiteMiddleware: []gin.HandlerFunc{
			userhttp.VisitorIdentityMiddleware(w.users.Service),
			userhttp.VisitorCSRFMiddleware(),
		},
		SiteFormPepper: w.secret,
	})
}
