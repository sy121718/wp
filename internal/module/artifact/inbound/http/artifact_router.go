package artifacthttp

import (
	"errors"
	"net/http"
	"strings"

	"gorm.io/gorm"

	artifactcontract "go_wp/internal/module/artifact/contract"
	artifactdto "go_wp/internal/module/artifact/dto"
	artifactenums "go_wp/internal/module/artifact/enums"
	artifactservice "go_wp/internal/module/artifact/service"

	"go_wp/internal/middleware/builtin"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/platform"
	"go_wp/pkg/response"

	"github.com/gin-gonic/gin"
)

// SetupArtifactRoutes 只挂端点：产物服务由应用启动层构造后传入。
func SetupArtifactRoutes(g *mw.RouteGroup, svc *artifactservice.Service) {
	if g == nil || svc == nil {
		return
	}
	group := g.Group("/artifact", builtin.SessionAuthMiddleware())
	group.GET("/detail", ArtifactDetail(svc))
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

// Setup 挂载 artifact 的 HTTP 入口。
func (m *ArtifactModule) Setup(p *platform.Platform) {
	SetupArtifactRoutes(p.API, m.Service)
}
