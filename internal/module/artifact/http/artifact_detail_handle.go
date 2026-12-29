package artifacthttp

import (
	"context"
	"strings"

	"go_wp/pkg/web"

	artifactdto "go_wp/internal/module/artifact/dto"
	artifactenums "go_wp/internal/module/artifact/enums"
	"go_wp/pkg/binding"
	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	"go_wp/pkg/response"
)

type artifactReader interface {
	Detail(ctx context.Context, req *artifactdto.DetailReq) (res *artifactdto.ArtifactResp, err error)
	DetailByID(ctx context.Context, req *artifactdto.DetailByIDReq) (res *artifactdto.ArtifactResp, err error)
}

// ArtifactDetail 返回产物详情处理器；控制器只做请求绑定，不读原始查询串。
func ArtifactDetail(svc artifactReader) func(*web.Ctx) (any, error) {
	return func(c *web.Ctx) (any, error) {
		req, err := binding.Query[artifactdto.DetailQueryReq](c)
		if err != nil {
			return nil, err
		}
		ctx := c.Context()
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

func artifactDetailResult(c *web.Ctx, res *artifactdto.ArtifactResp, err error) (any, error) {
	switch {
	case err == nil && res != nil:
		return res, nil

	case facing.KeyOf(err) == artifactenums.ErrArtifactNotFound, facing.KeyOf(err) == artifactenums.ErrInvalidParam:
		return nil, err
	default:
		logger.Scene("artifact").With("path", c.Request().URL.Path).Error(err, "产物详情查询失败")
		return nil, response.ErrInternal
	}
}
