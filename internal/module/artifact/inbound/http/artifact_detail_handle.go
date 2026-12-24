package artifacthttp

import (
	"net/http"
	"strings"

	"go_wp/pkg/web"

	artifactcontract "go_wp/internal/module/artifact/contract"
	artifactdto "go_wp/internal/module/artifact/dto"
	artifactenums "go_wp/internal/module/artifact/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
)

// ArtifactDetail 返回产物详情处理器；控制器只做请求绑定，不读原始查询串。
func ArtifactDetail(svc artifactcontract.ArtifactService) web.ResultHandler {
	return func(c *web.Ctx) (web.Result, error) {
		req, err := binding.Query[artifactdto.DetailQueryReq](c)
		if err != nil {
			return nil, err
		}
		ctx := c.Request().Context()
		if id := strings.TrimSpace(req.ID); id != "" {
			res, err := svc.DetailByID(ctx, &artifactdto.DetailByIDReq{ID: id})
			return artifactDetailResult(c, res, err)
		}
		res, err := svc.Detail(ctx, &artifactdto.DetailReq{
			PageID: strings.TrimSpace(req.PageID),
			Hash:   strings.TrimSpace(req.Hash),
		})
		return artifactDetailResult(c, res, err)
	}
}

func artifactDetailResult(c *web.Ctx, res *artifactdto.ArtifactResp, err error) (web.Result, error) {
	switch {
	case err == nil && res != nil:
		return web.OKMsg(artifactenums.MsgArtifactFound, res), nil

	case err != nil && err.Error() == artifactenums.ErrArtifactNotFound:
		return nil, facing.WithStatus(facing.New(artifactenums.ErrArtifactNotFound), http.StatusNotFound)
	case err != nil && err.Error() == artifactenums.ErrInvalidParam:
		return nil, facing.WithStatus(facing.New(artifactenums.ErrInvalidParam), http.StatusBadRequest)
	default:
		logger.Scene("artifact").With("path", c.Request().URL.Path).Error(err, "产物详情查询失败")
		return nil, facing.WithStatus(facing.New(response.InternalKey), http.StatusInternalServerError)
	}
}
