package purchasehttp

import (
	"errors"
	"net/http"

	"go_wp/pkg/facing"
	"go_wp/pkg/logger"
	mw "go_wp/pkg/middleware"
	"go_wp/pkg/response"
	"go_wp/pkg/web"
	"go_wp/pkg/web/bulkids"
	"strconv"
	"strings"
)

const purchaseErrScene = "purchase"

var (
	purchaseSourceBackKeys = []string{"project", "type", "relatedParty", "status", "keyword", "page", "limit"}
	purchaseOrderBackKeys  = []string{"project", "status", "sourceId", "keyword", "page", "limit"}
)

// purchaseMsgErr 把已声明的消息事实转成 400 错误交给共享失败出口。
func purchaseMsgErr(msg facing.Msg) error {
	key := msg.Key
	if len(msg.Args) > 0 {
		key += "|" + strings.Join(msg.Args, "|")
	}
	return facing.WithStatus(facing.NewMessage(key, msg.Fallback), http.StatusBadRequest)
}

// purchaseBulkIDsTooMany 只做请求形状的上限检查：超限在触碰 service 之前拒绝。
// 去重与空项归一仍由 service 的 bulkids.Normalize 负责，这里不改写 id。
func purchaseBulkIDsTooMany(raw []string) *bulkids.IDsError {
	seen := make(map[string]struct{}, len(raw))
	for _, v := range raw {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		seen[v] = struct{}{}
	}
	if len(seen) > bulkids.MaxIDs {
		return &bulkids.IDsError{Count: len(seen), Max: bulkids.MaxIDs}
	}
	return nil
}

func purchaseBulkIDsMsg(c *web.Ctx, err error) facing.Msg {
	var tooMany *bulkids.IDsError
	if !errors.As(err, &tooMany) {
		if err != nil {
			logger.Scene(purchaseErrScene).
				With("path", c.Request().URL.Path).
				Error(err, "批量 id 读取失败：未命中受控错误，只对外给归口文案")
		}
		return response.InternalMsg()
	}
	logger.Scene(purchaseErrScene).
		With("path", c.Request().URL.Path).
		With("count", tooMany.Count).
		With("max", tooMany.Max).
		Warn("批量操作被拒：提交的 id 数量超过上限")
	return facing.Msg{Key: bulkids.MsgTooMany, Fallback: bulkids.TooManyTemplate}.
		WithArgs(strconv.Itoa(tooMany.Max), strconv.Itoa(tooMany.Count))
}

func operatorFromContext(c *web.Ctx) (id string) {
	if name := strings.TrimSpace(mw.GetUsername(c)); name != "" {
		return name
	}
	value, exists := c.Get("user_id")
	if !exists {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	case interface{ String() string }:
		return v.String()
	default:
		return ""
	}
}
