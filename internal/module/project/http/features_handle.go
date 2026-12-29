package projecthttp

import (
	projectdto "go_wp/internal/module/project/dto"
	projectservice "go_wp/internal/module/project/service"
	"go_wp/pkg/binding"
	"go_wp/pkg/web"
)

type featureHandle struct{ svc *projectservice.Service }

func (h *featureHandle) Settings(c *web.Ctx) (any, error) {
	q, err := binding.Query[projectdto.FeatureQueryReq](c)
	if err != nil {
		return nil, err
	}
	return h.svc.FeatureSettings(c.Context(), q)
}

func (h *featureHandle) Save(c *web.Ctx) error {
	q, err := binding.Form[projectdto.FeatureSaveReq](c)
	if err != nil {
		return err
	}
	return h.svc.SaveFeatures(c.Context(), q)
}
