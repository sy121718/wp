package artifacthttp

import (
	"errors"
	"net/http"
	"strings"

	artifactcontract "go_wp/internal/module/artifact/contract"
	artifactdto "go_wp/internal/module/artifact/dto"
	artifactenums "go_wp/internal/module/artifact/enums"
	artifactmodel "go_wp/internal/module/artifact/model"
	artifactservice "go_wp/internal/module/artifact/service"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
	"go_wp/pkg/wiring"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// init 登记本模块的构造配方：容器第一次取用产物能力时才真正构造。
func init() {
	wiring.Register[artifactcontract.ArtifactService](artifactcontract.CapArtifactService, SetupArtifactRoutes)
}

// SetupArtifactRoutes 是产物模块唯一入口：取依赖、构造服务、挂路由、交出能力。
func SetupArtifactRoutes(caps *wiring.Caps) artifactcontract.ArtifactService {
	db := wiring.DB(caps)
	svc := artifactservice.NewService(artifactmodel.NewArtifactModel(db))
	g := wiring.AuthorizedAPI(caps).Group("/artifact", builtin.SessionAuthMiddleware())

	g.GET("/detail", ArtifactDetail(svc))
	caps.Provide(artifactcontract.CapArtifactService, svc)
	return svc
}

func ArtifactDetail(svc artifactcontract.ArtifactService) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()
		if id := strings.TrimSpace(c.Query("id")); id != "" {
			res, err := svc.DetailByID(ctx, &artifactdto.DetailByIDReq{ID: id})
			artifactDetailResponse(c, res, err)
			return
		}
		res, err := svc.Detail(ctx, &artifactdto.DetailReq{
			PageID: strings.TrimSpace(c.Query("pageId")),
			Hash:   strings.TrimSpace(c.Query("hash")),
		})
		artifactDetailResponse(c, res, err)
	}
}

func artifactDetailResponse(c *gin.Context, res *artifactdto.ArtifactResp, err error) {
	switch {
	case err == nil && res != nil:
		response.SuccessWithMessage(c, artifactenums.MsgArtifactFound, res)

	case err != nil && (err.Error() == artifactenums.ErrArtifactNotFound || errors.Is(err, gorm.ErrRecordNotFound)):
		response.ErrorWithMessage(c, http.StatusNotFound, artifactenums.ErrArtifactNotFound)
	case err != nil && err.Error() == artifactenums.ErrInvalidParam:
		response.ErrorWithMessage(c, http.StatusBadRequest, artifactenums.ErrInvalidParam)
	default:
		logger.Scene("artifact").With("path", c.Request.URL.Path).Error(err, "产物详情查询失败")
		response.ErrorWithMessage(c, http.StatusInternalServerError, artifactenums.ErrArtifactNotFound)
	}
}
