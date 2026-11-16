package contenthttp

import (
	"github.com/gin-gonic/gin"
	"go_wp/internal/middleware/builtin"
	"gorm.io/gorm"
	"time"

	contentcontract "go_wp/internal/module/content/contract"
	contentmodel "go_wp/internal/module/content/model"
	contentservice "go_wp/internal/module/content/service"
	"go_wp/pkg/builder/core"
	"go_wp/pkg/i18n"
	mw "go_wp/pkg/middleware"
)

func SetupContentRoutes(rg *mw.RouteGroup, db *gorm.DB, collections core.CollectionSchemaProvider) contentcontract.ContentService {
	svc := contentservice.NewService(contentmodel.NewModel(db))

	svc.SetContentStore(i18n.NewDBContentStore(db))
	handle := NewHandle(svc)
	handle.SetCollectionSchemas(collections)

	g := rg.Group("/content")
	g.POST("/create", handle.Create)
	g.POST("/update", handle.Update)
	g.GET("/get", handle.Get)
	g.GET("/list", handle.List)

	g.GET("/collections", handle.Collections)
	g.POST("/delete", handle.Delete)
	return svc
}

func SetupContentPublicRoutes(reg *mw.Registry, router *gin.Engine, reader contentcontract.PublicSearchReader) {
	mw.NewRouteGroupIn(reg, router.Group("")).GET("/api/site/search", builtin.RequestRateLimitMiddleware(90, time.Minute), NewContentPublicHandle(reader).Search)
}
