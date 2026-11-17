package artifacthttp

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	artifactcontract "go_wp/internal/module/artifact/contract"
	artifactdto "go_wp/internal/module/artifact/dto"
	artifactenums "go_wp/internal/module/artifact/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
)

// ArtifactDetail 返回产物详情处理器；控制器只做请求绑定，不读原始查询串。
func ArtifactDetail(svc artifactcontract.ArtifactService) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, err := binding.ParseQuery[artifactdto.DetailQueryReq](c)
		if err != nil {
			response.ParamError(c)
			return
		}
		ctx := c.Request.Context()
		if id := strings.TrimSpace(req.ID); id != "" {
			res, err := svc.DetailByID(ctx, &artifactdto.DetailByIDReq{ID: id})
			artifactDetailResponse(c, res, err)
			return
		}
		res, err := svc.Detail(ctx, &artifactdto.DetailReq{
			PageID: strings.TrimSpace(req.PageID),
			Hash:   strings.TrimSpace(req.Hash),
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
