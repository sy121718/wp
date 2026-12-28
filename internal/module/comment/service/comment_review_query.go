package commentservice

import (
	"context"
	"strconv"
	"strings"

	commentcontract "go_wp/internal/module/comment/contract"
	commentdto "go_wp/internal/module/comment/dto"
	commentenums "go_wp/internal/module/comment/enums"
	"go_wp/pkg/utils"
	"go_wp/pkg/utils/export"
)

// ReviewFilter 统一审核列表与导出范围。
func ReviewFilter(projectID string, query *commentdto.CommentsPageQueryReq) (*commentdto.AdminListReq, bool) {
	req := &commentdto.AdminListReq{
		ProjectID: projectID, Statuses: utils.MergeTrimmed(query.Status, query.Statuses),
		EntityTypes: utils.MergeTrimmed(query.EntityType, query.EntityTypes),
		EntityID:    strings.TrimSpace(query.EntityID), Keyword: strings.TrimSpace(query.Keyword),
		Page: query.Page, PageSize: commentenums.DefaultPageSize,
	}
	return req, len(req.Statuses) > 0 || len(req.EntityTypes) > 0 || req.EntityID != "" || req.Keyword != ""
}

// ExportComments 仅遍历真实存在的页。整页结束时不再请求越界页，数据减少时也不重复追加夹回的末页。
func ExportComments(ctx context.Context, reader commentcontract.QueryReader, projectID string, rawIDs []string, query *commentdto.CommentsPageQueryReq) ([]commentdto.AdminItem, error) {
	rows := make([]commentdto.AdminItem, 0)
	ids, err := parseCommentInt64IDs(rawIDs)
	if err != nil {
		return nil, err
	}
	req, _ := ReviewFilter(projectID, query)
	req.IDs = ids
	req.PageSize = commentenums.MaxPageSize
	for page := 1; ; page++ {
		req.Page = page
		res, err := reader.AdminList(ctx, req)
		if err != nil {
			return nil, err
		}
		if res == nil || res.Page != page || len(res.Items) == 0 {
			break
		}
		if res.Total > export.MaxRows || len(rows)+len(res.Items) > export.MaxRows {
			return nil, export.ErrTooManyRows
		}
		rows = append(rows, res.Items...)
		if int64(len(rows)) >= res.Total || len(res.Items) < req.PageSize {
			break
		}
	}
	return rows, nil
}

func parseCommentInt64IDs(rawIDs []string) ([]int64, error) {
	var ids []int64
	for _, raw := range rawIDs {
		for _, part := range strings.Split(raw, ",") {
			n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err != nil || n <= 0 {
				return nil, errParam(commentenums.ErrInvalidParam)
			}
			ids = append(ids, n)
		}
	}
	return ids, nil
}

func ReviewStatuses() []commentdto.CommentOptionResp {
	statuses := commentenums.Statuses()
	out := make([]commentdto.CommentOptionResp, 0, len(statuses))
	for _, status := range statuses {
		pair := commentenums.StatusLabel(status)
		out = append(out, commentdto.CommentOptionResp{Value: status, LabelKey: pair.Key, LabelFallb: pair.Fallback})
	}
	return out
}

// ReviewRows 与筛选选项共用一次读取的实体注册表。
func ReviewRows(types []commentdto.EntityType, items []commentdto.AdminItem) []commentdto.ReviewRow {
	labels := make(map[string]commentdto.EntityType, len(types))
	for _, entity := range types {
		labels[entity.Type] = entity
	}
	rows := make([]commentdto.ReviewRow, 0, len(items))
	for _, item := range items {
		entity := labels[item.EntityType]
		pair := commentenums.StatusLabel(item.Status)
		rows = append(rows, commentdto.ReviewRow{AdminItem: item, EntityKey: entity.Key, EntityLabel: utils.FirstNonEmpty(entity.Fallback, item.EntityType), StatusKey: pair.Key, StatusFallb: pair.Fallback})
	}
	return rows
}
